package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/alexandrebouttierdev/supportaps/internal/database"
	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func setup(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	path := filepath.Join(t.TempDir(), "supportops.db")
	db, err := database.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	for id := 1; id <= 2; id++ {
		if err := db.Exec("INSERT INTO applications(id,name,slug,prefix) VALUES(?,?,?,?)", id, fmt.Sprint("Application ", id), fmt.Sprint("app-", id), fmt.Sprint("APP", id)).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("INSERT INTO application_domains VALUES(?,?,1)", fmt.Sprintf("support%d.example.org", id), id).Error; err != nil {
			t.Fatal(err)
		}
	}
	engine, err := New(db, Config{AdminHost: "admin.example.org", Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	return engine, db
}

func request(engine *gin.Engine, method, host, path, token, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, req)
	return response
}

func insertKey(t *testing.T, db *gorm.DB, id int, digest, permissions string) {
	t.Helper()
	if err := db.Exec("INSERT INTO api_keys(id,application_id,digest,permissions) VALUES(?,?,?,?)", id, id, digest, permissions).Error; err != nil {
		t.Fatal(err)
	}
}

func TestThemeShell(t *testing.T) {
	engine, db := setup(t)
	login := request(engine, "GET", "admin.example.org", "/admin/login", "", "", map[string]string{"Accept": "text/html"})
	body := login.Body.String()
	script := strings.Index(body, "/assets/theme.js")
	css := strings.Index(body, "/assets/app.css")
	if login.Code != 200 || script < 0 || css < 0 || script > css || !strings.Contains(body, "data-theme-toggle") {
		t.Fatal("le thème doit être appliqué avant la feuille de style")
	}
	asset := request(engine, "GET", "admin.example.org", "/assets/theme.js", "", "", nil)
	if asset.Code != 200 || !strings.Contains(asset.Body.String(), "supportops-theme") || !strings.Contains(asset.Body.String(), "prefers-color-scheme") {
		t.Fatal(asset.Code)
	}
	missing := request(engine, "GET", "admin.example.org", "/introuvable", "", "", map[string]string{"Accept": "text/html"})
	if missing.Code != 404 || !strings.Contains(missing.Body.String(), "Page introuvable.") || !strings.Contains(missing.Body.String(), "data-theme-toggle") {
		t.Fatal(missing.Code)
	}
	csrf := security.Token()
	cookie := staffCookie(t, db, "admin.example.org", csrf)
	dashboard := request(engine, "GET", "admin.example.org", "/admin", "", "", map[string]string{"Cookie": cookie.Name + "=" + cookie.Value, "Accept": "text/html"})
	page := dashboard.Body.String()
	if dashboard.Code != 200 || strings.Count(page, "<span>File de tickets</span>") != 1 || !strings.Contains(page, "<h1>File de tickets</h1>") || !strings.Contains(page, "Aucun ticket.") || strings.Contains(page, `action="/admin/tickets" method="post"`) {
		t.Fatal(dashboard.Code, "file incomplète")
	}
	form := request(engine, "GET", "admin.example.org", "/admin/tickets/new", "", "", map[string]string{"Cookie": cookie.Name + "=" + cookie.Value, "Accept": "text/html"})
	if form.Code != 200 || !strings.Contains(form.Body.String(), "<h1>Nouveau ticket</h1>") || !strings.Contains(form.Body.String(), `action="/admin/tickets" method="post"`) {
		t.Fatal(form.Code, "création absente")
	}
}

func TestSettingsPageWithoutMailer(t *testing.T) {
	engine, db := setup(t)
	csrf := security.Token()
	cookie := staffCookie(t, db, "admin.example.org", csrf)
	req := httptest.NewRequest("GET", "http://admin.example.org/admin/applications/1/settings", nil)
	req.AddCookie(cookie)
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, req)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "Portail") {
		t.Fatalf("réglages %d", response.Code)
	}
}

func TestAPIIsolation(t *testing.T) {
	engine, db := setup(t)
	first, second := security.Token(), security.Token()
	insertKey(t, db, 1, security.Digest(first), "read,write")
	insertKey(t, db, 2, security.Digest(second), "read")
	call := func(method, path, token, body string) *httptest.ResponseRecorder {
		return request(engine, method, "admin.example.org", "/api/v1/tickets"+path, token, body, map[string]string{"Idempotency-Key": "creation"})
	}
	input := `{"email":"client@example.org","subject":"Synchronisation","message":"Erreur"}`
	created := call("POST", "", first, input)
	if created.Code != 201 {
		t.Fatal(created.Code, created.Body.String())
	}
	var ticket struct{ ID, URL string }
	if err := json.Unmarshal(created.Body.Bytes(), &ticket); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ticket.URL, "https://support1.example.org/") {
		t.Fatal(ticket.URL)
	}
	if reply := call("POST", "", first, input); reply.Code != 200 {
		t.Fatal(reply.Code, reply.Body.String())
	}
	if reply := call("POST", "", first, strings.Replace(input, "Erreur", "Autre erreur", 1)); reply.Code != 409 {
		t.Fatal(reply.Code, reply.Body.String())
	}
	if reply := call("GET", "/"+ticket.ID, second, ""); reply.Code != 404 {
		t.Fatal(reply.Code)
	}
	if reply := call("POST", "", second, input); reply.Code != 403 {
		t.Fatal(reply.Code)
	}
	service := tickets.Service{DB: db}
	staff := tickets.Scope{ApplicationID: 1, Staff: true}
	if err := service.Reply(t.Context(), staff, ticket.ID, "note privée", true); err != nil {
		t.Fatal(err)
	}
	if err := service.Reply(t.Context(), staff, ticket.ID, "message public", false); err != nil {
		t.Fatal(err)
	}
	result := call("GET", "/"+ticket.ID+"/messages", first, "")
	if result.Code != 200 || strings.Contains(result.Body.String(), "note privée") || !strings.Contains(result.Body.String(), "message public") {
		t.Fatal(result.Code, result.Body.String())
	}
	internal, _, err := service.Create(t.Context(), staff, tickets.Input{Subject: "Interne", Message: "Travail"}, "internal", "admin", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if reply := call("GET", "/"+internal.ID, first, ""); reply.Code != 404 {
		t.Fatal(reply.Code)
	}
	if err := db.Exec("UPDATE api_keys SET revoked_at=unixepoch() WHERE id=1").Error; err != nil {
		t.Fatal(err)
	}
	if reply := call("GET", "/"+ticket.ID, first, ""); reply.Code != 401 {
		t.Fatal(reply.Code)
	}
}

func TestDomainsAndHeaders(t *testing.T) {
	engine, _ := setup(t)
	for _, tc := range []struct {
		host, path string
		status     int
	}{
		{"support1.example.org", "/", 200},
		{"support1.example.org", "/admin", 404},
		{"unknown.example.org", "/", 404},
		{"admin.example.org", "/admin/login", 200},
	} {
		reply := request(engine, "GET", tc.host, tc.path, "", "", map[string]string{"X-Forwarded-Host": "support2.example.org"})
		if reply.Code != tc.status || reply.Header().Get("Content-Security-Policy") == "" {
			t.Fatal(tc, reply.Code)
		}
		if reply.Code == 200 && strings.Contains(reply.Body.String(), "Application 2") {
			t.Fatal("mauvais portail")
		}
	}
	req := httptest.NewRequest("GET", "http://admin.example.org/", nil)
	req.Host = "support1.example.org,evil.example.org"
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, req)
	if response.Code != 400 {
		t.Fatal(response.Code)
	}
}

func TestConcurrentTicketNumbers(t *testing.T) {
	_, db := setup(t)
	service := tickets.Service{DB: db}
	scope := tickets.Scope{ApplicationID: 1, Staff: true}
	var wg sync.WaitGroup
	numbers := make(chan string, 32)
	for range 32 {
		wg.Go(func() {
			ticket, _, err := service.Create(t.Context(), scope, tickets.Input{Subject: "Incident", Message: "Description"}, "internal", "admin", 0, "")
			if err != nil {
				t.Error(err)
				return
			}
			numbers <- ticket.Number
		})
	}
	wg.Wait()
	close(numbers)
	unique := map[string]bool{}
	for number := range numbers {
		unique[number] = true
	}
	if len(unique) != 32 {
		t.Fatal(len(unique))
	}
}

func BenchmarkTicketList(b *testing.B) {
	gin.SetMode(gin.TestMode)
	for _, volume := range []int{1000, 10000, 100000} {
		for _, parallel := range []bool{false, true} {
			b.Run(fmt.Sprintf("%d/parallele=%t", volume, parallel), func(b *testing.B) {
				db, err := database.Open(b.Context(), filepath.Join(b.TempDir(), "supportops.db"))
				if err != nil {
					b.Fatal(err)
				}
				pool, err := db.DB()
				if err != nil {
					b.Fatal(err)
				}
				b.Cleanup(func() { _ = pool.Close() })
				if err := db.Exec("INSERT INTO applications VALUES(1,'Application','application','APP',1)").Error; err != nil {
					b.Fatal(err)
				}
				seed := `WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n<?)
    INSERT INTO tickets(id,application_id,number,kind,subject,description,source,category,priority,status,created_at,updated_at)
    SELECT printf('ticket-%d',n),1,printf('APP-%06d',n),'internal','Incident','Description','admin','autre','NORMAL','OPEN',n,n FROM seq`
				if err := db.Exec(seed, volume).Error; err != nil {
					b.Fatal(err)
				}
				service := tickets.Service{DB: db}
				scope := tickets.Scope{ApplicationID: 1, Staff: true}
				verify := func() {
					result, err := service.List(b.Context(), scope, "", 0)
					if err != nil || len(result) != 50 {
						b.Error(err, len(result))
					}
				}
				if parallel {
					b.ResetTimer()
					b.RunParallel(func(pb *testing.PB) {
						for pb.Next() {
							verify()
						}
					})
				} else {
					for b.Loop() {
						verify()
					}
				}
			})
		}
	}
}

func TestLoginAndCSRF(t *testing.T) {
	engine, db := setup(t)
	const password = "phrase locale de test uniquement"
	if err := Bootstrap(db, "admin@example.org", password); err != nil {
		t.Fatal(err)
	}
	login := request(engine, "GET", "admin.example.org", "/admin/login", "", "", nil)
	challenge := login.Result().Cookies()[0]
	body := "email=admin%40example.org&password=phrase+locale+de+test+uniquement&csrf=" + challenge.Value
	req := httptest.NewRequest("POST", "http://admin.example.org/admin/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(challenge)
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, req)
	_ = response.Result().Body.Close()
	if response.Code != 303 {
		t.Fatal(response.Code, response.Body.String())
	}
	var cookieName string
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == "supportops_admin" {
			cookieName = cookie.String()
		}
	}
	if cookieName == "" {
		t.Fatal("cookie de session absent")
	}
	denied := request(engine, "POST", "admin.example.org", "/admin/tickets", "", "", map[string]string{"Cookie": strings.Split(cookieName, ";")[0]})
	if denied.Code != 403 {
		output, _ := io.ReadAll(denied.Body)
		t.Fatal(denied.Code, string(output))
	}
}
