package notifications

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/mail"
	"strings"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"gorm.io/gorm"
)

// Override est chiffrée intégralement avant enregistrement.
type Override struct {
	Address, Mode, From, Name, ReplyTo, Username, Password string
}

var ErrInvalidOverride = errors.New("configuration SMTP non autorisée ou invalide")

func smtpHostname(address string) (string, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil || host == "" || security.Host(address) != host {
		return "", ErrInvalidOverride
	}
	return host, nil
}

func (m *Mailer) ApprovesOverrides() bool { return m != nil && len(m.approved) > 0 }

// LoadOverride renvoie les paramètres enregistrés, sans les confondre avec les valeurs globales.
func (m *Mailer) LoadOverride(ctx context.Context, db *gorm.DB, applicationID int64) (Override, error) {
	var data string
	err := db.WithContext(ctx).Table("application_smtp").Select("configuration").Where("application_id=?", applicationID).Row().Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return Override{}, nil
	}
	if err != nil {
		return Override{}, err
	}
	plaintext, err := m.open(data)
	if err != nil {
		return Override{}, err
	}
	var configuration Override
	err = json.Unmarshal(plaintext, &configuration)
	return configuration, err
}

func (m *Mailer) SaveOverride(ctx context.Context, db *gorm.DB, applicationID int64, config Override) error {
	if _, err := smtpHostname(config.Address); err != nil || !m.approved[config.Address] ||
		(config.Mode != "implicit" && config.Mode != "starttls") || !validAddress(config.From) ||
		(config.ReplyTo != "" && !validAddress(config.ReplyTo)) ||
		len(config.Name) > 100 || strings.ContainsAny(config.Name, "\r\n") || len(config.Username) > 254 || len(config.Password) > 1024 {
		return ErrInvalidOverride
	}
	if config.Username != "" && config.Password == "" {
		previous, err := m.LoadOverride(ctx, db, applicationID)
		if err != nil {
			return err
		}
		if previous.Address != config.Address || previous.Username != config.Username || previous.Password == "" {
			return ErrInvalidOverride
		}
		config.Password = previous.Password
	}
	if config.Username == "" {
		config.Password = ""
	}
	data, err := json.Marshal(config) // #nosec G117 -- Le tampon est chiffré avant toute écriture en base.
	if err != nil {
		return err
	}
	ciphertext, err := m.Seal(string(data))
	if err != nil {
		return err
	}
	return db.WithContext(ctx).Exec(`INSERT INTO application_smtp VALUES(?,?)
  ON CONFLICT(application_id) DO UPDATE SET configuration=excluded.configuration`, applicationID, ciphertext).Error
}

func validAddress(value string) bool {
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value && len(value) <= 254
}

func (m *Mailer) forApplication(ctx context.Context, db *gorm.DB, applicationID int64) (*Mailer, error) {
	if applicationID == 0 {
		return m, nil
	}
	config, err := m.LoadOverride(ctx, db, applicationID)
	if err != nil {
		return nil, err
	}
	if config.Address == "" {
		return m, nil
	}
	host, err := smtpHostname(config.Address)
	if err != nil || !m.approved[config.Address] {
		return nil, ErrInvalidOverride
	}
	override := *m
	override.address, override.host, override.transport = config.Address, host, config.Mode
	override.sender, override.senderName, override.replyTo = config.From, config.Name, config.ReplyTo
	override.username, override.password = config.Username, config.Password
	return &override, nil
}
