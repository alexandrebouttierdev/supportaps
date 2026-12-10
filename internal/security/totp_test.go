package security

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTOTPVector(t *testing.T) {
	secret := totpEncoding.EncodeToString([]byte("12345678901234567890"))
	if step, ok := TOTP(secret, "287082", time.Unix(59, 0)); step != 1 || !ok {
		t.Fatal(step, ok)
	}
	if _, ok := TOTP(secret, "287082", time.Unix(180, 0)); ok {
		t.Fatal("ancien code accepté")
	}
}

func TestVaultScope(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(make([]byte, 32))), 0600); err != nil {
		t.Fatal(err)
	}
	vault, err := LoadVault(path)
	if err != nil {
		t.Fatal(err)
	}
	value := NewTOTP()
	encoded := vault.Seal(value, "admin@example.org")
	if value == encoded {
		t.Fatal("valeur en clair")
	}
	if actual, err := vault.Open(encoded, "admin@example.org"); err != nil || actual != value {
		t.Fatal(err)
	}
	if _, err := vault.Open(encoded, "autre@example.org"); err == nil {
		t.Fatal("secret déchiffré hors périmètre")
	}
}
