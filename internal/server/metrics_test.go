package server

import (
	"strings"
	"testing"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
)

func TestMetricsAccess(t *testing.T) {
	_, db := setup(t)
	secret := security.Token()
	engine, err := New(db, Config{AdminHost: "admin.example.org", MetricsDigest: security.Digest(secret)})
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct {
		host, token string
		want        int
	}{
		{"admin.example.org", "", 401},
		{"support1.example.org", secret, 404},
		{"admin.example.org", secret, 200},
	} {
		r := request(engine, "GET", entry.host, "/metrics", entry.token, "", nil)
		if r.Code != entry.want {
			t.Fatal(r.Code, entry.want)
		}
		if r.Code == 200 && (!strings.Contains(r.Body.String(), "supportops_go_heap_alloc_bytes") || strings.Contains(r.Body.String(), secret)) {
			t.Fatal("métriques invalides")
		}
	}
}
