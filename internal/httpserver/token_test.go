package httpserver_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/httpserver"
)

func TestEnsureTokenCreatesReadableCredential(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "fictional.db")
	created, err := httpserver.EnsureToken(db)
	if err != nil || !created {
		t.Fatalf("first install: created=%v err=%v", created, err)
	}
	path := httpserver.TokenPath(db)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("token mode = %o, want 600", perm)
	}
	token, err := httpserver.ReadToken(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(token) < httpserver.MinTokenLength || strings.IndexFunc(token, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
		t.Fatalf("generated token is not a usable credential: %q", token)
	}
}

func TestEnsureTokenKeepsExistingToken(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "fictional.db")
	const existing = "keep-this-fictional-token-value-0123456789"
	path := httpserver.TokenPath(db)
	if err := os.WriteFile(path, []byte(existing+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	created, err := httpserver.EnsureToken(db)
	if err != nil || created {
		t.Fatalf("reinstall: created=%v err=%v", created, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) != existing {
		t.Fatalf("existing token overwritten: %q", data)
	}
	if token, err := httpserver.ReadToken(db); err != nil || token != existing {
		t.Fatalf("reader no longer sees the original token: %q %v", token, err)
	}
}

func TestEnsureTokenCreatesDataDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "MioMoney")
	db := filepath.Join(dir, "mio.db")
	if _, err := httpserver.EnsureToken(db); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Fatalf("data directory mode = %o, want 700", perm)
	}
}
