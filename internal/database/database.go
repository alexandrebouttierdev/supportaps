// Package database ouvre SQLite et applique les migrations embarquées.
package database

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

//go:embed 001_initial.sql
var initialMigration string

//go:embed 002_portal.sql
var portalMigration string

//go:embed 003_attachments.sql
var attachmentsMigration string

//go:embed 004_totp.sql
var totpMigration string

//go:embed 005_listing.sql
var listingMigration string

//go:embed 006_access.sql
var accessMigration string

//go:embed 007_attachment_visibility.sql
var attachmentVisibilityMigration string

//go:embed 008_ticket_workflow.sql
var ticketWorkflowMigration string

//go:embed 009_application_settings.sql
var applicationSettingsMigration string

//go:embed 010_privacy.sql
var privacyMigration string

//go:embed 011_notifications.sql
var notificationsMigration string

//go:embed 012_application_smtp.sql
var smtpMigration string

//go:embed 013_auth_limits.sql
var authLimitsMigration string

// Open active les clés étrangères et WAL sur chaque connexion.
func Open(ctx context.Context, path string) (*gorm.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(filepath.Dir(absolute))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := root.OpenFile(filepath.Base(absolute), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: absolute, RawQuery: "_journal_mode=WAL&_foreign_keys=on&_busy_timeout=5000&_txlock=immediate"}
	db, err := gorm.Open(sqlite.Open(dsn.String()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, err
	}
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	if err := migrate(ctx, pool); err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("migration SQLite : %w", err)
	}
	return db, nil
}

func migrate(ctx context.Context, pool *sql.DB) error {
	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL)"); err != nil {
		return err
	}
	var version int
	if err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(version),0) FROM schema_migrations").Scan(&version); err != nil {
		return err
	}
	migrations := []string{initialMigration, portalMigration, attachmentsMigration, totpMigration, listingMigration, accessMigration, attachmentVisibilityMigration, ticketWorkflowMigration, applicationSettingsMigration, privacyMigration, notificationsMigration, smtpMigration, authLimitsMigration}
	if version > len(migrations) {
		return fmt.Errorf("schéma plus récent que le binaire")
	}
	for i := version; i < len(migrations); i++ {
		if _, err = tx.ExecContext(ctx, migrations[i]); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO schema_migrations VALUES (?,unixepoch())", i+1); err != nil {
			return err
		}
	}
	return tx.Commit()
}
