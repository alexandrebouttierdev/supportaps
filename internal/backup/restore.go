package backup

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
	"golang.org/x/sys/unix"
)

// Restore valide et installe une sauvegarde dans une destination neuve.
func Restore(ctx context.Context, source, databasePath, attachments string, identity age.Identity) error {
	for _, path := range []string{databasePath, databasePath + "-wal", databasePath + "-shm", databasePath + "-journal", attachments} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			if err != nil {
				return err
			}
			return errors.New("la restauration exige une base et un répertoire de pièces jointes neufs")
		}
	}
	if err := os.MkdirAll(filepath.Dir(databasePath), 0700); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(attachments), 0700); err != nil {
		return err
	}
	baseWork, err := os.MkdirTemp(filepath.Dir(databasePath), ".supportops-db-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(baseWork)
	filesWork, err := os.MkdirTemp(filepath.Dir(attachments), ".supportops-files-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(filesWork)
	snapshot := filepath.Join(baseWork, databaseName)
	if err := extract(ctx, source, snapshot, filesWork, identity); err != nil {
		return err
	}
	if err := validateFiles(ctx, snapshot, filesWork); err != nil {
		return err
	}
	if err := syncDirectory(filesWork); err != nil {
		return err
	}
	if err := renameNew(filesWork, attachments); err != nil {
		return err
	}
	if err := syncDirectory(filepath.Dir(attachments)); err != nil {
		return errors.Join(err, os.RemoveAll(attachments))
	}
	// La base rend la restauration visible au service seulement après les pièces jointes.
	if err := renameNew(snapshot, databasePath); err != nil {
		return errors.Join(err, os.RemoveAll(attachments))
	}
	return syncDirectory(filepath.Dir(databasePath))
}

func extract(ctx context.Context, source, snapshot, dir string, identity age.Identity) error {
	input, err := os.Open(source) // #nosec G304 -- Archive indiquée sur la ligne de commande locale.
	if err != nil {
		return err
	}
	defer input.Close()
	plain, err := age.Decrypt(input, identity)
	if err != nil {
		return err
	}
	buffered := bufio.NewReader(plain)
	compressed, err := gzip.NewReader(buffered)
	if err != nil {
		return err
	}
	defer compressed.Close()
	compressed.Multistream(false)
	archive := tar.NewReader(compressed)
	header, err := archive.Next()
	if err != nil || header.Name != manifestName || header.Typeflag != tar.TypeReg || header.Size < 1 || header.Size > 4096 {
		return errors.New("manifeste de sauvegarde invalide")
	}
	var metadata manifest
	if err := json.NewDecoder(archive).Decode(&metadata); err != nil || metadata.Version != 1 || metadata.CreatedAt.IsZero() {
		return errors.New("version ou date de sauvegarde invalide")
	}
	hasDatabase := false
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if header.Typeflag != tar.TypeReg || header.Size <= 0 {
			return errors.New("entrée de sauvegarde invalide")
		}
		path := snapshot
		if header.Name == databaseName {
			hasDatabase = true
		} else {
			id, ok := strings.CutPrefix(header.Name, filesDir+"/")
			if !ok || !validID(id) || header.Size > maxAttachmentSize {
				return errors.New("nom ou taille de pièce jointe invalide")
			}
			path = filepath.Join(dir, id)
		}
		if err := extractFile(archive, path, header.Size); err != nil {
			return err
		}
	}
	if !hasDatabase {
		return errors.New("base absente de la sauvegarde")
	}
	// Lire jusqu’à la fin pour vérifier les bandes finales gzip et age.
	var extra [1]byte
	n, err := io.ReadFull(compressed, extra[:])
	if n != 0 || !errors.Is(err, io.EOF) {
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		return errors.New("données supplémentaires dans la sauvegarde")
	}
	if _, err := buffered.Peek(1); !errors.Is(err, io.EOF) {
		if err != nil {
			return err
		}
		return errors.New("flux supplémentaire dans la sauvegarde")
	}
	return nil
}

func extractFile(reader io.Reader, path string, size int64) error {
	var volume unix.Statfs_t
	if err := unix.Statfs(filepath.Dir(path), &volume); err != nil {
		return err
	}
	if volume.Bsize <= 0 || size <= 0 {
		return errors.New("taille de restauration invalide")
	}
	const reserve = 32 << 20
	blockSize := uint64(volume.Bsize)
	available := volume.Bavail
	if available <= reserve/blockSize || uint64(size)/blockSize >= available-reserve/blockSize {
		return errors.New("espace disponible insuffisant pour la restauration")
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()
	file, err := root.OpenFile(filepath.Base(path), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.CopyN(file, reader, size)
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}

func validateFiles(ctx context.Context, path, dir string) error {
	db, err := openSnapshot(ctx, path)
	if err != nil {
		return err
	}
	defer db.Close()
	rows, err := attachmentRows(ctx, db)
	if err != nil {
		return err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		id, size, err := scanAttachment(rows)
		if err != nil {
			return err
		}
		info, err := os.Lstat(filepath.Join(dir, id))
		if err != nil || !info.Mode().IsRegular() || info.Size() != size {
			return fmt.Errorf("pièces jointes incohérentes avec la base")
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if count != len(entries) {
		return errors.New("pièces jointes non référencées dans l’archive")
	}
	return nil
}
