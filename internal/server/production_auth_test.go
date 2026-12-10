package server

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
)

func TestProductionAuthentication(t *testing.T) {
	_, db := setup(t)
	const host = "admin.example.org"
	const email = "validation@example.org"
	const password = "phrase de validation locale"
	keyPath := filepath.Join(t.TempDir(), "vault")
	if err := os.WriteFile(keyPath, []byte(base64.StdEncoding.EncodeToString(make([]byte, 32))), 0600); err != nil {
		t.Fatal(err)
	}
	vault, err := security.LoadVault(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	secret, codes, err := BootstrapTOTP(db, email, password, vault)
	if err != nil || len(codes) != 8 {
		t.Fatal(err, "codes de secours absents")
	}

	login := func(otp string) *httptest.ResponseRecorder {
		t.Helper()
		// Un nouveau routeur simule un redémarrage et conserve les compteurs SQLite.
		engine, err := New(db, Config{AdminHost: host, Secure: true, Vault: vault})
		if err != nil {
			t.Fatal(err)
		}
		form := request(engine, "GET", host, "/admin/login", "", "", nil)
		if form.Code != http.StatusOK {
			t.Fatal(form.Code)
		}
		challenge := form.Result().Cookies()[0]
		if challenge.SameSite != http.SameSiteLaxMode || !challenge.Secure || !challenge.HttpOnly {
			t.Fatal("attributs du cookie de vérification incorrects")
		}
		values := url.Values{"email": {email}, "password": {password}, "otp": {otp}, "csrf": {challenge.Value}}
		req := httptest.NewRequest(http.MethodPost, "https://"+host+"/admin/login", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(challenge)
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, req)
		return recorder
	}

	if status := login("").Code; status != 401 {
		t.Fatalf("connexion sans second facteur : %d", status)
	}
	otp := fixtureOTP(t, secret, time.Now())
	accepted := login(otp)
	if accepted.Code != 303 {
		t.Fatalf("connexion TOTP : %d", accepted.Code)
	}
	var sessionCookie *http.Cookie
	for _, cookie := range accepted.Result().Cookies() {
		if cookie.Name == "supportops_admin" {
			sessionCookie = cookie
			break
		}
	}
	if sessionCookie == nil || !sessionCookie.Secure || !sessionCookie.HttpOnly || sessionCookie.SameSite != http.SameSiteLaxMode {
		t.Fatal("attributs du cookie de production incorrects")
	}
	if status := login(otp).Code; status != 401 {
		t.Fatalf("rejeu TOTP : %d", status)
	}
	if status := login(codes[0]).Code; status != 303 {
		t.Fatalf("code de secours : %d", status)
	}
	if status := login(codes[0]).Code; status != 401 {
		t.Fatalf("rejeu du code de secours : %d", status)
	}
	for attempt := 0; attempt < 7; attempt++ {
		if status := login("").Code; status != 401 {
			t.Fatalf("tentative %d : %d", attempt, status)
		}
	}
	if limited := login(codes[1]); limited.Code != 429 || limited.Header().Get("Retry-After") == "" {
		t.Fatalf("la limite d'authentification persistante a répondu %d", limited.Code)
	}
}

func fixtureOTP(t *testing.T, secret string, now time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(now.Unix()/30))
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(counter[:])
	digest := mac.Sum(nil)
	offset := digest[len(digest)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(digest[offset:])&0x7fffffff)%1000000)
}
