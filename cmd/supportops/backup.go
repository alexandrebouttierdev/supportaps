package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"filippo.io/age"
	"github.com/alexandrebouttierdev/supportaps/internal/backup"
	"github.com/alexandrebouttierdev/supportaps/internal/security"
)

func attachmentPath(databasePath string) string {
	if override := os.Getenv("ATTACHMENTS_PATH"); override != "" {
		return override
	}
	return filepath.Join(filepath.Dir(databasePath), "attachments")
}

func backupRecipient() (age.Recipient, error) {
	raw := os.Getenv("BACKUP_RECIPIENT")
	if raw == "" {
		return nil, errors.New("BACKUP_RECIPIENT requis")
	}
	recipient, err := age.ParseX25519Recipient(raw)
	if err != nil {
		return nil, errors.New("BACKUP_RECIPIENT doit contenir un destinataire age X25519")
	}
	return recipient, nil
}

func restoreBackup(ctx context.Context, args []string, databasePath string) error {
	if len(args) != 3 {
		return errors.New("usage : supportops restore archive.tar.gz.age fichier-identité")
	}
	data, err := security.ReadSecret(args[2], 16384)
	if err != nil {
		return fmt.Errorf("lecture du fichier d’identité : %w", err)
	}
	identities, err := age.ParseIdentities(strings.NewReader(string(data)))
	if err != nil || len(identities) != 1 {
		return errors.New("le fichier d’identité doit contenir une clé privée age X25519")
	}
	identity, ok := identities[0].(*age.X25519Identity)
	if !ok {
		return errors.New("le fichier d’identité doit contenir une clé privée age X25519")
	}
	return backup.Restore(ctx, args[1], databasePath, attachmentPath(databasePath), identity)
}

func configuredBackup(databasePath, attachments string) (*backup.Schedule, error) {
	enabled := os.Getenv("BACKUP_ENABLED")
	if enabled == "" || enabled == "false" {
		return nil, nil
	}
	if enabled != "true" {
		return nil, errors.New("BACKUP_ENABLED invalide")
	}
	recipient, err := backupRecipient()
	if err != nil {
		return nil, err
	}
	directory := os.Getenv("BACKUPS_PATH")
	if directory == "" {
		directory = filepath.Join(filepath.Dir(databasePath), "backups")
	}
	interval := 24 * time.Hour
	if raw := os.Getenv("BACKUP_INTERVAL"); raw != "" {
		interval, err = time.ParseDuration(raw)
		if err != nil || interval < time.Hour || interval > 30*24*time.Hour {
			return nil, errors.New("BACKUP_INTERVAL doit être compris entre 1h et 720h")
		}
	}
	days := 30
	if raw := os.Getenv("BACKUP_RETENTION_DAYS"); raw != "" {
		days, err = strconv.Atoi(raw)
		if err != nil || days < 1 || days > 3650 {
			return nil, errors.New("BACKUP_RETENTION_DAYS doit être compris entre 1 et 3650")
		}
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return nil, err
	}
	return &backup.Schedule{Directory: directory, Attachments: attachments, Recipient: recipient, Interval: interval, Retention: time.Duration(days) * 24 * time.Hour}, nil
}
