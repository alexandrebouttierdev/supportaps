package security

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestReadSecret(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "secret")
	if err := os.WriteFile(path, []byte("valeur de test"), 0600); err != nil {
		t.Fatal(err)
	}
	value, err := ReadSecret(path, 32)
	if err != nil || string(value) != "valeur de test" {
		t.Fatal("lecture du fichier ordinaire en échec", err)
	}
	if _, err := ReadSecret(path, 4); err == nil {
		t.Fatal("fichier trop grand accepté")
	}
	pipe := filepath.Join(directory, "pipe")
	if err := unix.Mkfifo(pipe, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSecret(pipe, 32); err == nil {
		t.Fatal("tube accepté comme fichier de secret")
	}
}
