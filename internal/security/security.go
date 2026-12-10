// Package security contient les primitives de jetons, mots de passe et domaines.
package security

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

var hostnamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// Token produit un secret opaque de 256 bits.
func Token() string {
	var raw [32]byte
	rand.Read(raw[:])
	return base64.RawURLEncoding.EncodeToString(raw[:])
}

// Digest ne conserve que l'empreinte d'un jeton à forte entropie.
func Digest(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

// Host valide une autorité HTTP puis renvoie son nom DNS en minuscules.
func Host(authority string) string {
	host := strings.ToLower(authority)
	if strings.Contains(host, ":") {
		name, port, err := net.SplitHostPort(host)
		n, numberErr := strconv.Atoi(port)
		if err != nil || numberErr != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return ""
		}
		host = name
	}
	if len(host) > 253 || host == "" {
		return ""
	}
	for _, part := range strings.Split(host, ".") {
		if !hostnamePattern.MatchString(part) {
			return ""
		}
	}
	return host
}

// HashPassword utilise un sel indépendant et des paramètres Argon2id bornés.
func HashPassword(password string) (string, error) {
	if len(password) < 14 || len(password) > 256 {
		return "", fmt.Errorf("le mot de passe doit avoir entre 14 et 256 octets")
	}
	var salt [16]byte
	rand.Read(salt[:])
	derived := argon2.IDKey([]byte(password), salt[:], 3, 32*1024, 1, 32)
	return hex.EncodeToString(salt[:]) + ":" + hex.EncodeToString(derived), nil
}

// CheckPassword compare en temps constant et effectue aussi le calcul pour un compte absent.
func CheckPassword(password, encoded string) bool {
	if len(password) > 256 {
		return false
	}
	saltHex, hashHex, ok := strings.Cut(encoded, ":")
	salt, saltErr := hex.DecodeString(saltHex)
	expected, hashErr := hex.DecodeString(hashHex)
	valid := ok && saltErr == nil && hashErr == nil && len(salt) == 16 && len(expected) == 32
	if !valid {
		salt = make([]byte, 16)
		expected = make([]byte, 32)
	}
	derived := argon2.IDKey([]byte(password), salt, 3, 32*1024, 1, 32)
	return subtle.ConstantTimeCompare(derived, expected) == 1 && valid
}

// SameDigest effectue une comparaison en temps constant pour les empreintes de même taille.
func SameDigest(left, right string) bool {
	return subtle.ConstantTimeCompare([]byte(left), []byte(right)) == 1
}
