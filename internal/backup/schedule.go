package backup

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"filippo.io/age"
)

const filenamePrefix = "supportops-"
const filenameSuffix = ".tar.gz.age"
const timestampLayout = "20060102T150405.000000000Z"

type Schedule struct {
	Directory   string
	Attachments string
	Recipient   age.Recipient
	Interval    time.Duration
	Retention   time.Duration
}

// Run reprend le calendrier à partir de la dernière archive publiée.
func (s Schedule) Run(ctx context.Context, pool *sql.DB) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			delay, err := s.tick(ctx, pool, time.Now().UTC())
			if err != nil && ctx.Err() == nil {
				slog.Error("sauvegarde planifiée en échec", "error", err)
			}
			timer.Reset(delay)
		}
	}
}

func (s Schedule) tick(ctx context.Context, pool *sql.DB, now time.Time) (time.Duration, error) {
	const retry = time.Minute
	archives, err := os.ReadDir(s.Directory)
	if err != nil {
		return retry, err
	}
	var latest time.Time
	for _, entry := range archives {
		date := archiveDate(entry)
		if date.After(latest) {
			latest = date
		}
	}
	if delay := latest.Add(s.Interval).Sub(now); delay > 0 {
		return delay, nil
	}
	path := filepath.Join(s.Directory, filenamePrefix+now.Format(timestampLayout)+filenameSuffix)
	if err := Write(ctx, pool, s.Attachments, path, s.Recipient); err != nil {
		return retry, err
	}
	slog.Info("sauvegarde planifiée publiée")
	var pruneErr error
	for _, entry := range archives {
		date := archiveDate(entry)
		if !date.IsZero() && date.Before(now.Add(-s.Retention)) {
			pruneErr = errors.Join(pruneErr, os.Remove(filepath.Join(s.Directory, entry.Name())))
		}
	}
	return s.Interval, pruneErr
}

func archiveDate(entry os.DirEntry) time.Time {
	if !entry.Type().IsRegular() {
		return time.Time{}
	}
	name, ok := strings.CutPrefix(entry.Name(), filenamePrefix)
	if !ok {
		return time.Time{}
	}
	name, ok = strings.CutSuffix(name, filenameSuffix)
	if !ok {
		return time.Time{}
	}
	value, _ := time.Parse(timestampLayout, name)
	return value
}
