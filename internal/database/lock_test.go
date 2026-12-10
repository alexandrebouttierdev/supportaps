package database

import (
	"path/filepath"
	"testing"
)

func TestExclusiveInstanceLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	current, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := Lock(path); err == nil {
		_ = second.Close()
		t.Fatal("un deuxième processus a obtenu le verrou")
	}
	if err := current.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
}
