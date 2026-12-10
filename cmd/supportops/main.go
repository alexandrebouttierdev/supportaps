package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/alexandrebouttierdev/supportaps/internal/backup"
	"github.com/alexandrebouttierdev/supportaps/internal/database"
	"github.com/alexandrebouttierdev/supportaps/internal/notifications"
	"github.com/alexandrebouttierdev/supportaps/internal/privacy"
	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/alexandrebouttierdev/supportaps/internal/server"
	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
	"github.com/gin-gonic/gin"
)

var version = "dev"

func main() {
	if err := run(); err != nil {
		slog.Error("arrêt de SupportOps", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := configureLogs(); err != nil {
		return err
	}
	gin.SetMode(gin.ReleaseMode)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		return healthcheck(ctx)
	}
	path := os.Getenv("DATABASE_PATH")
	if path == "" {
		path = "var/supportops.db"
	}
	lock, err := database.Lock(path)
	if err != nil {
		return err
	}
	defer lock.Close()
	if len(os.Args) > 1 && os.Args[1] == "restore" {
		return restoreBackup(ctx, os.Args[1:], path)
	}
	db, err := database.Open(ctx, path)
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	defer pool.Close()
	if len(os.Args) > 1 && os.Args[1] == "backup" {
		if len(os.Args) != 3 {
			return errors.New("usage : supportops backup archive.tar.gz.age")
		}
		recipient, err := backupRecipient()
		if err != nil {
			return err
		}
		return backup.Write(ctx, pool, attachmentPath(path), os.Args[2], recipient)
	}
	environment := os.Getenv("APP_ENV")
	var vault *security.Vault
	if key := os.Getenv("TOTP_KEY_FILE"); key != "" {
		vault, err = security.LoadVault(key)
		if err != nil {
			return err
		}
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "migrate":
			return nil
		case "bootstrap":
			if len(os.Args) != 3 {
				return errors.New("usage : supportops bootstrap adresse-email")
			}
			pass, err := readPassword("Mot de passe administrateur : ")
			if err != nil {
				return err
			}
			defer clear(pass)
			if vault == nil {
				if environment != "development" {
					return errors.New("TOTP_KEY_FILE requis")
				}
				return server.Bootstrap(db, os.Args[2], string(pass))
			}
			secret, codes, err := server.BootstrapTOTP(db, os.Args[2], string(pass), vault)
			if err != nil {
				return err
			}
			printFactors(secret, codes)
			return nil
		case "account-add", "account-reset":
			return manageAccount(db, os.Args[1:], environment, vault)
		default:
			return errors.New("commande inconnue")
		}
	}

	if environment != "" && environment != "production" && environment != "development" {
		return errors.New("APP_ENV invalide")
	}
	secure := environment != "development"
	if secure && vault == nil {
		return errors.New("TOTP_KEY_FILE requis")
	}
	host := os.Getenv("APP_ADMIN_HOST")
	if host == "" && !secure {
		host = "localhost"
	}
	if host == "" || security.Host(host) != host || strings.Contains(host, ":") {
		return errors.New("APP_ADMIN_HOST invalide")
	}
	bind := os.Getenv("APP_HOST")
	if bind == "" {
		bind = "127.0.0.1"
	}
	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "3000"
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return errors.New("APP_PORT invalide")
	}
	mailer, err := notifications.Configure()
	if err != nil {
		return err
	}
	attachments := attachmentPath(path)
	schedule, err := configuredBackup(path, attachments)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(attachments, 0700); err != nil {
		return err
	}
	retention := time.Duration(0)
	if value := os.Getenv("DATA_RETENTION_DAYS"); value != "" {
		days, parseErr := strconv.Atoi(value)
		if parseErr != nil || days < 0 || days > 3650 {
			return errors.New("DATA_RETENTION_DAYS doit être compris entre 0 et 3650")
		}
		retention = time.Duration(days) * 24 * time.Hour
	}
	location := time.UTC
	if zone := os.Getenv("APP_TIMEZONE"); zone != "" {
		location, err = time.LoadLocation(zone)
		if err != nil {
			return errors.New("APP_TIMEZONE invalide")
		}
	}
	metrics, err := configuredMetrics()
	if err != nil {
		return err
	}
	config := server.Config{MetricsDigest: metrics, Location: location, AdminHost: host, Secure: secure, Version: version, AttachmentsPath: attachments, Vault: vault}
	if mailer != nil {
		config.PortalEmail = true
		config.Mailer = mailer
		config.SealEmail = mailer.Seal
	}
	handler, err := server.New(db, config)
	if err != nil {
		return err
	}
	httpServer := &http.Server{Addr: net.JoinHostPort(bind, port), Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	listener, err := net.Listen("tcp", httpServer.Addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	slog.Info("SupportOps écoute", "address", listener.Addr())
	if mailer != nil {
		workerContext, cancelWorker := context.WithCancel(ctx)
		workerDone := make(chan struct{})
		go func() { defer close(workerDone); mailer.Run(workerContext, db) }()
		defer func() { cancelWorker(); <-workerDone }()
	}
	if schedule != nil {
		backupContext, cancelBackup := context.WithCancel(ctx)
		backupDone := make(chan struct{})
		go func() { defer close(backupDone); schedule.Run(backupContext, pool) }()
		defer func() { cancelBackup(); <-backupDone }()
	}
	taskContext, cancelTasks := context.WithCancel(ctx)
	taskDone := make(chan struct{})
	go func() {
		defer close(taskDone)
		(tickets.Service{DB: db, SealEmail: config.SealEmail}).RunScheduled(taskContext, host)
	}()
	defer func() { cancelTasks(); <-taskDone }()
	privacyDone := make(chan struct{})
	go func() { defer close(privacyDone); (privacy.Service{DB: db}).Run(taskContext, attachments, retention) }()
	defer func() { cancelTasks(); <-privacyDone }()
	done := make(chan error, 1)
	go func() { done <- httpServer.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdown)
	}
}

func healthcheck(ctx context.Context) error {
	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "3000"
	}
	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 {
		return errors.New("APP_PORT invalide")
	}
	// La sonde contacte seulement le port numérique de la boucle locale.
	address := net.JoinHostPort("127.0.0.1", strconv.FormatUint(number, 10))
	dialer := net.Dialer{Timeout: 2 * time.Second}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, "tcp", address)
	}}
	defer transport.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1/ready", nil)
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 3 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New("instance indisponible")
	}
	return nil
}
