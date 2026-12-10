package backup

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"filippo.io/age"
	"github.com/alexandrebouttierdev/supportaps/internal/database"
	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
)

func TestBackupAndRestore(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	path := filepath.Join(root, "live.db")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.Exec("INSERT INTO applications VALUES(1,'Support','support','SUP',1)").Error; err != nil {
		t.Fatal(err)
	}
	service := tickets.Service{DB: db}
	scope := tickets.Scope{ApplicationID: 1, Staff: true}
	ticket, _, err := service.Create(ctx, scope, tickets.Input{Subject: "Incident conservé", Message: "Informations privées"}, "internal", "admin", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("octets de la pièce jointe")
	id := security.Token()
	attachments := filepath.Join(root, "files")
	if err := os.Mkdir(attachments, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(attachments, id), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO ticket_attachments(id,ticket_id,name,size,content_type,created_at) VALUES(?,?,?,?,?,unixepoch())", id, ticket.ID, "image.png", len(data), "image/png").Error; err != nil {
		t.Fatal(err)
	}
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "backup.age")
	if err := Write(ctx, pool, attachments, archive, identity.Recipient()); err != nil {
		t.Fatal(err)
	}
	if err := Write(ctx, pool, attachments, archive, identity.Recipient()); !errors.Is(err, os.ErrExist) {
		t.Fatalf("l’archive doit rester intacte : %v", err)
	}
	contents, err := os.ReadFile(archive)
	if err != nil || bytes.Contains(contents, data) {
		t.Fatal("archive absente ou en clair")
	}
	restoredDB := filepath.Join(root, "restored.db")
	restoredFiles := filepath.Join(root, "restored-files")
	invalid, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if err := Restore(ctx, archive, restoredDB, restoredFiles, invalid); err == nil {
		t.Fatal("clé incorrecte acceptée")
	}
	truncated := filepath.Join(root, "truncated.age")
	if err := os.WriteFile(truncated, contents[:len(contents)-1], 0600); err != nil {
		t.Fatal(err)
	}
	if err := Restore(ctx, truncated, restoredDB, restoredFiles, identity); err == nil {
		t.Fatal("archive tronquée acceptée")
	}
	if err := Restore(ctx, archive, restoredDB, restoredFiles, identity); err != nil {
		t.Fatal(err)
	}
	if err := Restore(ctx, archive, restoredDB, restoredFiles, identity); err == nil {
		t.Fatal("restauration sur base existante acceptée")
	}
	verified, err := database.Open(ctx, restoredDB)
	if err != nil {
		t.Fatal(err)
	}
	verifiedPool, err := verified.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer verifiedPool.Close()
	restored, err := (tickets.Service{DB: verified}).Get(ctx, scope, ticket.ID)
	if err != nil || restored.Subject != ticket.Subject {
		t.Fatal(restored, err)
	}
	file, err := os.ReadFile(filepath.Join(restoredFiles, id))
	if err != nil || !bytes.Equal(file, data) {
		t.Fatal("pièce jointe non restaurée", err)
	}
}
