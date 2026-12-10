package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- HMAC-SHA-1 est limité au protocole TOTP RFC 6238.
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Vault chiffre les secrets persistants avec une clé détenue hors de SQLite.
type Vault struct{ aead cipher.AEAD }

func LoadVault(path string) (*Vault, error) {
	encoded, err := ReadSecret(path, 256)
	if err != nil {
		return nil, errors.New("clé TOTP inaccessible")
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(encoded)))
	if err != nil || len(key) != 32 {
		return nil, errors.New("clé TOTP invalide")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Vault{aead: aead}, nil
}

func (v *Vault) Seal(secret, email string) string {
	nonce := make([]byte, v.aead.NonceSize())
	rand.Read(nonce)
	return base64.RawStdEncoding.EncodeToString(v.aead.Seal(nonce, nonce, []byte(secret), []byte(email)))
}

func (v *Vault) Open(encoded, email string) (string, error) {
	data, err := base64.RawStdEncoding.DecodeString(encoded)
	n := v.aead.NonceSize()
	if err != nil || len(data) < n {
		return "", errors.New("secret TOTP invalide")
	}
	plain, err := v.aead.Open(nil, data[:n], data[n:], []byte(email))
	return string(plain), err
}

var totpEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

func NewTOTP() string {
	raw := make([]byte, 20)
	rand.Read(raw)
	return totpEncoding.EncodeToString(raw)
}

// TOTP vérifie RFC 6238 sur trois fenêtres et renvoie le pas à consommer.
func TOTP(secret, code string, now time.Time) (int64, bool) {
	key, err := totpEncoding.DecodeString(secret)
	if err != nil || len(key) != 20 || len(code) != 6 {
		return 0, false
	}
	step := now.Unix() / 30
	for _, candidate := range []int64{step, step - 1, step + 1} {
		if candidate < 0 {
			continue
		}
		var counter [8]byte
		binary.BigEndian.PutUint64(counter[:], uint64(candidate))
		// RFC 6238 utilise ici HMAC-SHA-1 pour la compatibilité des applications TOTP.
		mac := hmac.New(sha1.New, key)
		mac.Write(counter[:])
		sum := mac.Sum(nil)
		offset := int(sum[len(sum)-1] & 15)
		value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
		expected := fmt.Sprintf("%06d", value%1000000)
		if hmac.Equal([]byte(code), []byte(expected)) {
			return candidate, true
		}
	}
	return 0, false
}
