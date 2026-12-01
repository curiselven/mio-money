package httpserver_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/httpserver"
)

func TestReadOnlyTokenSource(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "fictional.db")
	t.Setenv("MIO_HTTP_TOKEN", testToken)
	if got, err := httpserver.ReadToken(db); err != nil || got != testToken {
		t.Fatal("environment fallback failed")
	}
	const fileToken = "fictional-file-credential-abcdefghijkl"
	path := filepath.Join(dir, "mcp-http-token")
	if err := os.WriteFile(path, []byte(fileToken+"\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := httpserver.ReadToken(db); err != nil || got != fileToken {
		t.Fatal("existing credential file not used")
	}
	if err := os.WriteFile(path, []byte(fileToken+"\ninvalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := httpserver.ReadToken(db); err == nil || strings.Contains(err.Error(), fileToken) {
		t.Fatal("invalid credential was accepted or exposed")
	}
}

func TestReadOnlyListenerRequiresLoopback(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:0", "[::]:0", ":0", "example.invalid:0"} {
		if ln, err := httpserver.ListenLoopback(addr); err == nil {
			ln.Close()
			t.Fatalf("accepted %s", addr)
		}
	}
}
