// Package notifications traite la file SQLite avec un worker SMTP borné.
package notifications

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"strings"
	"time"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/alexandrebouttierdev/supportaps/web"
	"gorm.io/gorm"
)

type Mailer struct {
	address, host, sender, username, password string
	cipher                                    cipher.AEAD
	transport, replyTo, senderName            string
	approved                                  map[string]bool
}

// Configure charge une destination unique depuis la configuration du service.
func Configure() (*Mailer, error) {
	address := os.Getenv("SMTP_ADDRESS")
	if address == "" {
		return nil, nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil || security.Host(address) != strings.ToLower(host) || host == "" {
		return nil, errors.New("SMTP_ADDRESS invalide")
	}
	sender := os.Getenv("SMTP_FROM")
	parsed, err := mail.ParseAddress(sender)
	if err != nil || parsed.Address != sender {
		return nil, errors.New("SMTP_FROM invalide")
	}
	secretPath := os.Getenv("EMAIL_ENCRYPTION_KEY_FILE")
	keyFile, err := security.ReadSecret(secretPath, 256)
	if err != nil {
		return nil, errors.New("clé de chiffrement des emails inaccessible")
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(keyFile)))
	if err != nil || len(key) != 32 {
		return nil, errors.New("clé de chiffrement des emails invalide")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	username := os.Getenv("SMTP_USERNAME")
	var password string
	if username != "" {
		data, err := security.ReadSecret(os.Getenv("SMTP_PASSWORD_FILE"), 4096)
		if err != nil {
			return nil, errors.New("mot de passe SMTP inaccessible")
		}
		password = strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
		if password == "" {
			return nil, errors.New("mot de passe SMTP vide")
		}
	}
	transport := os.Getenv("SMTP_TLS_MODE")
	if transport == "" {
		transport = "implicit"
	}
	if transport != "implicit" && transport != "starttls" {
		return nil, errors.New("SMTP_TLS_MODE invalide")
	}
	replyTo := os.Getenv("SMTP_REPLY_TO")
	if replyTo != "" {
		parsed, err := mail.ParseAddress(replyTo)
		if err != nil || parsed.Address != replyTo {
			return nil, errors.New("SMTP_REPLY_TO invalide")
		}
	}
	senderName := os.Getenv("SMTP_FROM_NAME")
	if len(senderName) > 100 || strings.ContainsAny(senderName, "\r\n") {
		return nil, errors.New("SMTP_FROM_NAME invalide")
	}
	approved := make(map[string]bool)
	for _, candidate := range strings.Split(os.Getenv("SMTP_ALLOWED_OVERRIDES"), ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		if _, err := smtpHostname(candidate); err != nil {
			return nil, err
		}
		approved[candidate] = true
	}
	return &Mailer{approved: approved, transport: transport, replyTo: replyTo, senderName: senderName, address: address, host: host, sender: sender, username: username, password: password, cipher: aead}, nil
}

func (m *Mailer) Seal(body string) (string, error) {
	nonce := make([]byte, m.cipher.NonceSize())
	rand.Read(nonce)
	return base64.RawStdEncoding.EncodeToString(m.cipher.Seal(nonce, nonce, []byte(body), nil)), nil
}

func (m *Mailer) open(body string) ([]byte, error) {
	binary, err := base64.RawStdEncoding.DecodeString(body)
	size := m.cipher.NonceSize()
	if err != nil || len(binary) < size {
		return nil, errors.New("corps chiffré invalide")
	}
	return m.cipher.Open(nil, binary[:size], binary[size:], nil)
}

type queued struct {
	ID, Recipient, Subject, Body, Purpose string
	Attempts                              int
	ApplicationID                         int64
}

func (m *Mailer) send(ctx context.Context, item queued) error {
	body, err := m.open(item.Body)
	if err != nil {
		return err
	}
	tlsConfig := &tls.Config{ServerName: m.host, MinVersion: tls.VersionTLS12}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	var conn net.Conn
	if m.transport == "starttls" {
		conn, err = dialer.DialContext(ctx, "tcp", m.address)
	} else {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: tlsConfig}).DialContext(ctx, "tcp", m.address)
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(20 * time.Second)); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	client, err := smtp.NewClient(conn, m.host)
	if err != nil {
		return err
	}
	defer client.Close()
	if m.transport == "starttls" {
		if err := client.StartTLS(tlsConfig); err != nil {
			return err
		}
	}
	if m.username != "" {
		if err := client.Auth(smtp.PlainAuth("", m.username, m.password, m.host)); err != nil {
			return err
		}
	}
	if err := client.Mail(m.sender); err != nil {
		return err
	}
	if err := client.Rcpt(item.Recipient); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if err := m.writeMessage(writer, item, body); err != nil {
		return err
	}
	return writer.Close()
}

func (m *Mailer) writeMessage(writer io.Writer, item queued, body []byte) error {
	var parts bytes.Buffer
	envelope := multipart.NewWriter(&parts)
	html, err := web.EmailHTML(string(body))
	if err != nil {
		return err
	}
	for _, part := range []struct {
		mime    string
		payload []byte
	}{{"text/plain", body}, {"text/html", html}} {
		headers := make(textproto.MIMEHeader)
		headers.Set("Content-Type", part.mime+"; charset=UTF-8")
		headers.Set("Content-Transfer-Encoding", "quoted-printable")
		section, err := envelope.CreatePart(headers)
		if err != nil {
			return err
		}
		encoded := quotedprintable.NewWriter(section)
		if _, err := encoded.Write(part.payload); err != nil {
			return err
		}
		if err := encoded.Close(); err != nil {
			return err
		}
	}
	if err := envelope.Close(); err != nil {
		return err
	}
	address := (&mail.Address{Name: m.senderName, Address: m.sender}).String()
	if _, err := fmt.Fprintf(writer, "From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=%q\r\n", address, item.Recipient, mime.QEncoding.Encode("UTF-8", item.Subject), envelope.Boundary()); err != nil {
		return err
	}
	if m.replyTo != "" {
		if _, err := fmt.Fprintf(writer, "Reply-To: %s\r\n", m.replyTo); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(writer, "\r\n"); err != nil {
		return err
	}
	_, err = parts.WriteTo(writer)
	return err
}

// Run traite un lot borné par réveil. Un bail expiré rend un envoi à nouveau visible.
func (m *Mailer) Run(ctx context.Context, db *gorm.DB) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for range 5 {
				if !m.process(ctx, db) {
					break
				}
			}
		}
	}
}

func (m *Mailer) process(ctx context.Context, db *gorm.DB) bool {
	var item queued
	now := time.Now().Unix()
	if err := db.WithContext(ctx).Exec("UPDATE email_outbox SET state='failed',body='' WHERE state='pending' AND expires_at<=?", now).Error; err != nil {
		return false
	}
	err := db.WithContext(ctx).Raw("UPDATE email_outbox SET next_attempt=? WHERE id=(SELECT id FROM email_outbox WHERE state='pending' AND next_attempt<=? ORDER BY next_attempt,id LIMIT 1) RETURNING id,recipient,subject,body,attempts,purpose,application_id", now+60, now).Scan(&item).Error
	if err != nil {
		slog.Warn("lecture de la file email en échec")
		return false
	}
	if item.ID == "" {
		return false
	}
	state := "sent"
	body := ""
	mailer, err := m.forApplication(ctx, db, item.ApplicationID)
	if err == nil {
		err = mailer.send(ctx, item)
	}
	if err != nil {
		state = "pending"
		body = item.Body
		if item.Attempts >= 4 {
			state = "failed"
			if item.Purpose == "login" {
				body = ""
			}
			slog.Warn("échec définitif d’un email", "job", item.ID)
		}
	}
	next := now + int64(30<<item.Attempts)
	if err := db.WithContext(ctx).Exec("UPDATE email_outbox SET state=?,body=?,attempts=attempts+1,next_attempt=? WHERE id=?", state, body, next, item.ID).Error; err != nil {
		slog.Warn("mise à jour de la file email en échec")
	}
	return true
}
