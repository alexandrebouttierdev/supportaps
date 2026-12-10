package privacy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexandrebouttierdev/supportaps/internal/database"
	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
)

func TestEraseAndExportStayWithinApplication(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	db, err := database.Open(ctx, filepath.Join(root, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.Exec("INSERT INTO applications VALUES(1,'Premier','premier','PRE',1),(2,'Second','second','SEC',1)").Error; err != nil {
		t.Fatal(err)
	}
	service := tickets.Service{DB: db}
	customerService := Service{DB: db}
	const email = "personne@example.org"
	scope := tickets.Scope{ApplicationID: 1, Staff: true}
	first, _, err := service.Create(ctx, scope, tickets.Input{Email: email, Subject: "Premier", Message: "Description"}, "customer", "admin", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := service.Create(ctx, tickets.Scope{ApplicationID: 2, Staff: true}, tickets.Input{Email: email, Subject: "Autre application", Message: "Description"}, "customer", "admin", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Reply(ctx, scope, first.ID, "Note privée", true); err != nil {
		t.Fatal(err)
	}
	if err := service.Reply(ctx, scope, first.ID, "Conversation publique", false); err != nil {
		t.Fatal(err)
	}
	var customer int64
	if err := db.Raw("SELECT customer_id FROM tickets WHERE id=?", first.ID).Scan(&customer).Error; err != nil {
		t.Fatal(err)
	}
	exported, err := customerService.ExportPage(ctx, 1, customer, 0, 0)
	if err != nil || len(exported.Tickets) != 1 || exported.Tickets[0].ID != first.ID || len(exported.Messages) != 1 || !strings.Contains(exported.Messages[0].Body, "publique") {
		t.Fatal(exported, err)
	}
	id := security.Token()
	if err := os.WriteFile(filepath.Join(root, id), []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO ticket_attachments(id,ticket_id,name,size,content_type,created_at) VALUES(?,?, 'a.png',4,'image/png',unixepoch())", id, first.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := customerService.Request(ctx, 1, customer); err != nil {
		t.Fatal(err)
	}
	if err := customerService.Erase(ctx, "1", 1, customer); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get(ctx, scope, first.ID); err == nil {
		t.Fatal("ticket encore présent")
	}
	if _, err := service.Get(ctx, tickets.Scope{ApplicationID: 2, Staff: true}, second.ID); err != nil {
		t.Fatal("ticket d’une autre application supprimé", err)
	}
	if err := customerService.Sweep(ctx, root, 0, time.Now().Add(25*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, id)); !os.IsNotExist(err) {
		t.Fatal("fichier encore présent", err)
	}
}
