package server

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func staffCookie(t *testing.T, db *gorm.DB, host, csrf string) *http.Cookie {
	t.Helper()
	if err := db.Exec("INSERT INTO administrators(id,email,password_hash,role) VALUES(1,'agent@example.org','test','super')").Error; err != nil {
		t.Fatal(err)
	}
	token := security.Token()
	if err := db.Exec("INSERT INTO sessions VALUES(?,1,?,?,unixepoch()+600)", security.Digest(token), host, csrf).Error; err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: "supportops_admin", Value: token}
}

func createWorkflowTicket(t *testing.T, service tickets.Service, scope tickets.Scope, kind, email string) tickets.Ticket {
	t.Helper()
	ticket, _, err := service.Create(t.Context(), scope, tickets.Input{Subject: "Incident", Message: "Description", Email: email}, kind, "admin", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	return ticket
}

func TestWorkflowResolutionAndScheduler(t *testing.T) {
	engine, db := setup(t)
	const host = "admin.example.org"
	csrf := security.Token()
	cookie := staffCookie(t, db, host, csrf)
	scope := tickets.Scope{ApplicationID: 1, Staff: true, ActorID: 1}
	service := tickets.Service{DB: db}
	internal := createWorkflowTicket(t, service, scope, "internal", "")
	client := createWorkflowTicket(t, service, scope, "customer", "client@example.org")
	elsewhere := createWorkflowTicket(t, service, tickets.Scope{ApplicationID: 2, Staff: true}, "customer", "client@example.org")
	path := "/admin/tickets/" + internal.ID + "/workflow?app=1"
	submit := func(action string, fields url.Values, want int) {
		t.Helper()
		fields.Set("action", action)
		fields.Set("csrf", csrf)
		response := portalForm(engine, host, path, fields, cookie)
		if response.Code != want {
			t.Fatalf("%s : %d %s", action, response.Code, response.Body.String())
		}
	}
	submit("details", url.Values{"priority": {"HIGH"}, "category": {"bug"}, "assigned_to": {"1"}}, 303)
	submit("checklist", url.Values{"content": {"Réparer la synchronisation"}}, 303)
	view := request(engine, "GET", host, "/admin/tickets/"+internal.ID+"?app=1", "", "", map[string]string{"Cookie": cookie.Name + "=" + cookie.Value})
	if view.Code != 200 || !strings.Contains(view.Body.String(), "Réparer la synchronisation") || strings.Contains(view.Body.String(), "Enregistrer le suivi") {
		t.Fatal(view.Code, "vue du ticket incomplète")
	}
	edit := request(engine, "GET", host, "/admin/tickets/"+internal.ID+"/edit?app=1", "", "", map[string]string{"Cookie": cookie.Name + "=" + cookie.Value})
	if edit.Code != 200 || !strings.Contains(edit.Body.String(), "Enregistrer le suivi") || !strings.Contains(edit.Body.String(), "Réparer la synchronisation") {
		t.Fatal(edit.Code, "page de modification incomplète")
	}
	submit("link", url.Values{"other": {elsewhere.Number}}, 404)
	submit("link", url.Values{"other": {client.Number}}, 303)
	submit("resolve-linked", url.Values{"confirm": {"1"}}, 409)
	if err := service.Transition(t.Context(), scope, internal.ID, "RESOLVED"); err != nil {
		t.Fatal(err)
	}
	submit("resolve-linked", url.Values{}, 400)
	submit("resolve-linked", url.Values{"confirm": {"1"}}, 303)
	resolved, err := service.Get(t.Context(), scope, client.ID)
	if err != nil || resolved.Status != "RESOLVED" {
		t.Fatal(resolved, err)
	}
	future := time.Now().UTC().Add(48 * time.Hour)
	submit("reminder", url.Values{"reminder_at": {time.Now().UTC().Add(time.Hour).Format(formTimeLayout)}}, 303)
	submit("recurrence", url.Values{"days": {"1"}}, 303)
	for range 2 {
		if err := service.ProcessScheduled(t.Context(), host, future); err != nil {
			t.Fatal(err)
		}
	}
	var occurrences int64
	if err := db.Table("tickets").Where("source='recurrence'").Count(&occurrences).Error; err != nil || occurrences != 1 {
		t.Fatal(occurrences, err)
	}
	reminders, err := service.Reminders(t.Context(), 1)
	if err != nil || len(reminders) != 1 || reminders[0].DeliveredAt == nil {
		t.Fatal(reminders, err)
	}
}

func multipartUpload(t *testing.T, engine *gin.Engine, host, path, csrf, visibility string, data []byte, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if csrf != "" {
		if err := writer.WriteField("csrf", csrf); err != nil {
			t.Fatal(err)
		}
	}
	if visibility != "" {
		if err := writer.WriteField("visibility", visibility); err != nil {
			t.Fatal(err)
		}
	}
	part, err := writer.CreateFormFile("file", "image.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "http://"+host+path, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.AddCookie(cookie)
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, req)
	return response
}

func TestPortalAttachmentsAndInternalVisibility(t *testing.T) {
	_, db := setup(t)
	const adminHost = "admin.example.org"
	const portalHost = "support1.example.org"
	engine, err := New(db, Config{AdminHost: adminHost, AttachmentsPath: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	csrf := security.Token()
	staff := staffCookie(t, db, adminHost, csrf)
	service := tickets.Service{DB: db}
	ticket := createWorkflowTicket(t, service, tickets.Scope{ApplicationID: 1, Staff: true}, "customer", "client@example.org")
	token, portalCSRF := security.Token(), security.Token()
	if err := db.Exec("INSERT INTO portal_sessions SELECT ?,1,id,?,?,unixepoch()+600 FROM customers WHERE application_id=1", security.Digest(token), portalHost, portalCSRF).Error; err != nil {
		t.Fatal(err)
	}
	portal := &http.Cookie{Name: "supportops_portal", Value: token}
	staffPath := "/admin/tickets/" + ticket.ID + "/attachments?app=1"
	portalPath := "/tickets/" + ticket.Number + "/attachments"
	data := []byte("\x89PNG\r\n\x1a\nchemin de test")
	if response := multipartUpload(t, engine, portalHost, portalPath, "incorrect", "", data, portal); response.Code != 403 {
		t.Fatal(response.Code)
	}
	if response := multipartUpload(t, engine, portalHost, portalPath, portalCSRF, "", []byte("<script>"), portal); response.Code != 415 {
		t.Fatal(response.Code)
	}
	if response := multipartUpload(t, engine, adminHost, staffPath, csrf, "internal", data, staff); response.Code != 303 {
		t.Fatal(response.Code, response.Body.String())
	}
	if response := multipartUpload(t, engine, portalHost, portalPath, portalCSRF, "", data, portal); response.Code != 303 {
		t.Fatal(response.Code, response.Body.String())
	}
	var stored []attachment
	if err := db.Table("ticket_attachments").Where("ticket_id=?", ticket.ID).Order("internal DESC").Find(&stored).Error; err != nil || len(stored) != 2 || !stored[0].Internal {
		t.Fatal(stored, err)
	}
	cookieHeader := map[string]string{"Cookie": portal.Name + "=" + portal.Value}
	if response := request(engine, "GET", portalHost, portalPath+"/"+stored[0].ID, "", "", cookieHeader); response.Code != 404 {
		t.Fatal(response.Code)
	}
	response := request(engine, "GET", portalHost, portalPath+"/"+stored[1].ID, "", "", cookieHeader)
	if response.Code != 200 || !bytes.Equal(response.Body.Bytes(), data) || !strings.HasPrefix(response.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal(response.Code)
	}
}
