// Package backup sauvegarde SQLite et les fichiers référencés dans une archive chiffrée.
package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"filippo.io/age"
	"golang.org/x/sys/unix"
)

const databaseName = "supportops.db"
const filesDir = "attachments"
const manifestName = "manifest.json"
const maxAttachmentSize = 10 << 20

type manifest struct {
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
}

// Write publie l’archive seulement après la réussite du chiffrement et de la synchronisation.
func Write(ctx context.Context, pool *sql.DB, attachments, destination string, recipient age.Recipient) error {
	work, err := os.MkdirTemp(filepath.Dir(destination), ".supportops-backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	snapshot := filepath.Join(work, databaseName)
	if _, err := pool.ExecContext(ctx, "VACUUM INTO ?", snapshot); err != nil {
		return fmt.Errorf("instantané SQLite : %w", err)
	}
	db, err := openSnapshot(ctx, snapshot)
	if err != nil {
		return err
	}
	defer db.Close()
	root, err := os.OpenRoot(work)
	if err != nil {
		return err
	}
	defer root.Close()
	output, err := root.OpenFile("archive.age", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer output.Close()
	if err := writeArchive(ctx, output, db, snapshot, attachments, recipient); err != nil {
		return err
	}
	if err := output.Sync(); err != nil {
		return err
	}
	if err := output.Close(); err != nil {
		return err
	}
	if err := renameNew(filepath.Join(work, "archive.age"), destination); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(destination))
}

func writeArchive(ctx context.Context, output io.Writer, db *sql.DB, snapshot, attachments string, recipient age.Recipient) error {
	encrypted, err := age.Encrypt(output, recipient)
	if err != nil {
		return err
	}
	compressed := gzip.NewWriter(encrypted)
	archive := tar.NewWriter(compressed)
	metadata, err := json.Marshal(manifest{Version: 1, CreatedAt: time.Now().UTC()})
	if err != nil {
		return err
	}
	if err := archive.WriteHeader(&tar.Header{Name: manifestName, Mode: 0600, Size: int64(len(metadata))}); err != nil {
		return err
	}
	if _, err := archive.Write(metadata); err != nil {
		return err
	}
	if err := addFile(archive, databaseName, snapshot, -1); err != nil {
		return err
	}
	rows, err := attachmentRows(ctx, db)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		id, size, err := scanAttachment(rows)
		if err != nil {
			return err
		}
		if err := addFile(archive, filesDir+"/"+id, filepath.Join(attachments, id), size); err != nil {
			return fmt.Errorf("pièce jointe référencée : %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := archive.Close(); err != nil {
		return err
	}
	if err := compressed.Close(); err != nil {
		return err
	}
	return encrypted.Close()
}

func addFile(archive *tar.Writer, name, path string, expected int64) error {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || (expected >= 0 && info.Size() != expected) {
		return errors.New("fichier absent, irrégulier ou de taille incohérente")
	}
	if err := archive.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: info.Size()}); err != nil {
		return err
	}
	_, err = io.CopyN(archive, file, info.Size())
	return err
}

func openSnapshot(ctx context.Context, path string) (*sql.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: absolute, RawQuery: "mode=ro&immutable=1&_query_only=on"}
	db, err := sql.Open("sqlite3", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	for _, pragma := range []string{"PRAGMA trusted_schema=OFF", "PRAGMA cell_size_check=ON"} {
		if _, err := db.ExecContext(ctx, pragma); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	var check string
	err = db.QueryRowContext(ctx, "PRAGMA quick_check(1)").Scan(&check)
	if err != nil || check != "ok" {
		_ = db.Close()
		return nil, errors.New("intégrité SQLite invalide")
	}
	return db, nil
}

func attachmentRows(ctx context.Context, db *sql.DB) (*sql.Rows, error) {
	return db.QueryContext(ctx, "SELECT id,size FROM ticket_attachments ORDER BY id")
}

func scanAttachment(rows *sql.Rows) (string, int64, error) {
	var id string
	var size int64
	if err := rows.Scan(&id, &size); err != nil {
		return "", 0, err
	}
	if !validID(id) || size <= 0 || size > maxAttachmentSize {
		return "", 0, errors.New("référence de pièce jointe invalide")
	}
	return id, size, nil
}

func validID(id string) bool {
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(id)
	return err == nil && len(decoded) == 32 && base64.RawURLEncoding.EncodeToString(decoded) == id
}

func renameNew(source, target string) error {
	return unix.Renameat2(unix.AT_FDCWD, source, unix.AT_FDCWD, target, unix.RENAME_NOREPLACE)
}

func syncDirectory(path string) error {
	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
