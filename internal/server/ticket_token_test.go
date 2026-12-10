package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
	"github.com/gin-gonic/gin"
)

func TestAPIReplyToken(t *testing.T) {
	engine, db := setup(t)
	key := security.Token()
	insertKey(t, db, 1, security.Digest(key), "read,write")
	create := func(subject string) (string, string) {
		t.Helper()
		response := request(engine, "POST", "admin.example.org", "/api/v1/tickets", key, `{"email":"client@example.org","subject":"`+subject+`","message":"Description"}`, nil)
		if response.Code != 201 {
			t.Fatal(response.Code, response.Body.String())
		}
		var data struct{ ID, ReplyToken string }
		if err := json.Unmarshal(response.Body.Bytes(), &data); err != nil || data.ID == "" || data.ReplyToken == "" {
			t.Fatal(err, "réponse de création incomplète")
		}
		return data.ID, data.ReplyToken
	}
	first, token := create("Premier ticket")
	second, _ := create("Deuxième ticket")
	for _, test := range []struct {
		id, token string
		want      int
	}{{first, "", 403}, {second, token, 403}, {first, token, 201}} {
		response := request(engine, "POST", "admin.example.org", "/api/v1/tickets/"+test.id+"/messages", key, `{"message":"Réponse test"}`, map[string]string{"X-Ticket-Token": test.token})
		if response.Code != test.want {
			t.Fatalf("statut %d, attendu %d", response.Code, test.want)
		}
	}
	fresh := security.Token()
	if err := db.Exec("INSERT INTO api_keys(application_id,digest,permissions) VALUES(1,?,'read,write')", security.Digest(fresh)).Error; err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/tickets/" + first
	if response := request(engine, "POST", "admin.example.org", path+"/messages", fresh, `{"message":"Réponse"}`, map[string]string{"X-Ticket-Token": token}); response.Code != 403 {
		t.Fatal(response.Code)
	}
	response := request(engine, "POST", "admin.example.org", path+"/reply-token", fresh, "", nil)
	var issued struct{ ReplyToken string }
	if err := json.Unmarshal(response.Body.Bytes(), &issued); response.Code != 200 || err != nil || issued.ReplyToken == token {
		t.Fatal(response.Code, err)
	}
	if response := request(engine, "POST", "admin.example.org", path+"/messages", fresh, `{"message":"Réponse"}`, map[string]string{"X-Ticket-Token": issued.ReplyToken}); response.Code != 201 {
		t.Fatal(response.Code)
	}
}

var inputValue = regexp.MustCompile(`name="(csrf|reply_token)" value="([^"]+)"`)

func portalForm(engine *gin.Engine, host, path string, fields url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "http://"+host+path, strings.NewReader(fields.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, req)
	return response
}

func TestPortalReplyToken(t *testing.T) {
	engine, db := setup(t)
	const email = "client@example.org"
	const host = "support1.example.org"
	raw := security.Token()
	if err := db.Exec("INSERT INTO magic_link_tokens VALUES(?,1,?,?,unixepoch()+900)", security.Digest(raw), host, email).Error; err != nil {
		t.Fatal(err)
	}
	confirmURL := "/confirm?token=" + raw
	for range 2 {
		if form := request(engine, "GET", host, confirmURL, "", "", nil); form.Code != 200 {
			t.Fatal(form.Code)
		}
	}
	form := request(engine, "GET", host, confirmURL, "", "", nil)
	challenge := form.Result().Cookies()[0]
	params := url.Values{"csrf": {challenge.Value}, "token": {raw}}
	confirmed := portalForm(engine, host, "/confirm", params, challenge)
	if confirmed.Code != 303 {
		t.Fatal(confirmed.Code, confirmed.Body.String())
	}
	cookie := confirmed.Result().Cookies()[0]
	if reused := portalForm(engine, host, "/confirm", params, challenge); reused.Code != 400 {
		t.Fatal(reused.Code)
	}
	service := tickets.Service{DB: db}
	staff := tickets.Scope{ApplicationID: 1, Staff: true}
	create := func(customer string) tickets.Ticket {
		t.Helper()
		ticket, _, err := service.Create(t.Context(), staff, tickets.Input{Email: customer, Subject: "Incident", Message: "Description"}, "customer", "admin", 0, "")
		if err != nil {
			t.Fatal(err)
		}
		return ticket
	}
	one, two, other := create(email), create(email), create("autre@example.org")
	if err := service.Reply(t.Context(), staff, one.ID, "note privée", true); err != nil {
		t.Fatal(err)
	}
	get := func(host, path string) *httptest.ResponseRecorder {
		return request(engine, "GET", host, path, "", "", map[string]string{"Cookie": cookie.Name + "=" + cookie.Value})
	}
	response := get(host, "/tickets/"+one.Number)
	if response.Code != 200 || strings.Contains(response.Body.String(), "note privée") {
		t.Fatal(response.Code, response.Body.String())
	}
	if hidden := get(host, "/tickets/"+other.Number); hidden.Code != 404 {
		t.Fatal(hidden.Code)
	}
	if otherHost := get("support2.example.org", "/tickets/"+one.Number); otherHost.Code != 303 {
		t.Fatal(otherHost.Code)
	}
	fields := url.Values{"message": {"Réponse depuis le portail"}}
	for _, match := range inputValue.FindAllStringSubmatch(response.Body.String(), -1) {
		fields.Set(match[1], match[2])
	}
	if fields.Get("reply_token") == "" || fields.Get("csrf") == "" {
		t.Fatal("jetons manquants dans le formulaire")
	}
	if wrong := portalForm(engine, host, "/tickets/"+two.Number+"/reply", fields, cookie); wrong.Code != 403 {
		t.Fatal(wrong.Code)
	}
	if reply := portalForm(engine, host, "/tickets/"+one.Number+"/reply", fields, cookie); reply.Code != 303 {
		t.Fatal(reply.Code, reply.Body.String())
	}
}
