package server

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
)

func TestStaffRolesAndApplications(t *testing.T) {
	engine, db := setup(t)
	const host = "admin.example.org"
	cookies := make(map[string]*http.Cookie)
	csrf := security.Token()
	for index, role := range []string{"super", "admin", "agent", "reader"} {
		id := index + 1
		if err := db.Exec("INSERT INTO administrators(id,email,password_hash,role) VALUES(?,?,?,?)", id, role+"@example.org", "test", role).Error; err != nil {
			t.Fatal(err)
		}
		raw := security.Token()
		if err := db.Exec("INSERT INTO sessions VALUES(?,?,?,?,unixepoch()+600)", security.Digest(raw), id, host, csrf).Error; err != nil {
			t.Fatal(err)
		}
		cookies[role] = &http.Cookie{Name: "supportops_admin", Value: raw}
	}
	for _, member := range []string{"3", "4"} {
		response := portalForm(engine, host, "/admin/administrators/"+member+"/applications", url.Values{"app": {"1"}, "action": {"grant"}, "csrf": {csrf}}, cookies["super"])
		if response.Code != 303 {
			t.Fatalf("affectation : %d %s", response.Code, response.Body.String())
		}
	}
	service := tickets.Service{DB: db}
	rows := make([]tickets.Ticket, 2)
	for i := range rows {
		ticket, _, err := service.Create(t.Context(), tickets.Scope{ApplicationID: int64(i + 1), Staff: true}, tickets.Input{Subject: fmt.Sprintf("Incident distinct %d", i+1), Message: "Exemple"}, "internal", "admin", 0, "")
		if err != nil {
			t.Fatal(err)
		}
		rows[i] = ticket
	}
	get := func(role, path string) (int, string) {
		response := request(engine, "GET", host, path, "", "", map[string]string{"Cookie": cookies[role].Name + "=" + cookies[role].Value})
		return response.Code, response.Body.String()
	}
	for _, role := range []string{"agent", "reader"} {
		code, body := get(role, "/admin")
		if code != 200 || !strings.Contains(body, rows[0].Subject) || strings.Contains(body, rows[1].Subject) {
			t.Fatalf("%s : tableau de bord mal cloisonné (%d)", role, code)
		}
		if code, _ := get(role, "/admin/tickets/"+rows[1].ID+"?app=2"); code != 404 {
			t.Fatalf("%s voit un autre tenant : %d", role, code)
		}
		if code, _ := get(role, "/admin/kanban?app=2"); code != 404 {
			t.Fatalf("%s voit un autre kanban : %d", role, code)
		}
		if code, _ := get(role, "/admin/applications"); code != 403 {
			t.Fatalf("%s accède à la gestion des applications : %d", role, code)
		}
		if code, _ := get(role, "/admin/administrators"); code != 403 {
			t.Fatalf("%s accède à la gestion des comptes : %d", role, code)
		}
		write := portalForm(engine, host, "/admin/applications/1/key", url.Values{"permissions": {"read"}, "csrf": {csrf}}, cookies[role])
		if write.Code != 403 {
			t.Fatalf("%s peut créer une clé API : %d", role, write.Code)
		}
	}
	if code, body := get("agent", "/admin/tickets/new"); code != 200 || !strings.Contains(body, "Créer le ticket") {
		t.Fatalf("création agent : %d", code)
	}
	if code, _ := get("reader", "/admin/tickets/new"); code != 403 {
		t.Fatalf("lecteur sur la création : %d", code)
	}
	if code, body := get("agent", "/admin/tickets/"+rows[0].ID+"/edit?app=1"); code != 200 || !strings.Contains(body, "Enregistrer le suivi") {
		t.Fatalf("modification agent : %d", code)
	}
	if code, _ := get("reader", "/admin/tickets/"+rows[0].ID+"/edit?app=1"); code != 403 {
		t.Fatalf("lecteur sur la modification : %d", code)
	}
	if code, _ := get("agent", "/admin/applications"); code != 403 {
		t.Fatalf("agent sur les applications : %d", code)
	}
	if code, body := get("admin", "/admin/applications"); code != 200 || !strings.Contains(body, "Nouvelle application") {
		t.Fatalf("applications : %d", code)
	}
	target := "/admin/tickets/" + rows[0].ID + "/reply?app=1"
	fields := url.Values{"csrf": {csrf}, "message": {"Réponse agent"}, "internal": {"1"}}
	if response := portalForm(engine, host, target, fields, cookies["reader"]); response.Code != 403 {
		t.Fatal(response.Code)
	}
	if response := portalForm(engine, host, target, fields, cookies["agent"]); response.Code != 303 {
		t.Fatal(response.Code, response.Body.String())
	}
	remove := portalForm(engine, host, "/admin/administrators/3/applications", url.Values{"app": {"1"}, "action": {"revoke"}, "csrf": {csrf}}, cookies["super"])
	if remove.Code != 303 {
		t.Fatal(remove.Code)
	}
	if code, _ := get("agent", "/admin/kanban?app=1"); code != 404 {
		t.Fatal("affectation révoquée encore valide", code)
	}
	if code, _ := get("admin", "/admin/tickets/"+rows[1].ID+"?app=2"); code != 200 {
		t.Fatal(code)
	}
	revoke := portalForm(engine, host, "/admin/administrators/4/sessions/revoke", url.Values{"csrf": {csrf}}, cookies["super"])
	if revoke.Code != 303 {
		t.Fatal(revoke.Code)
	}
	if code, _ := get("reader", "/admin"); code != 303 {
		t.Fatal("session révoquée encore valide", code)
	}
}
