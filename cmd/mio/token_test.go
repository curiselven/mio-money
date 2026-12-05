package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/httpserver"
)

func TestMCPTokenCommandIdempotent(t *testing.T) {
	db := filepath.Join(t.TempDir(), "fictional.db")
	var out bytes.Buffer
	if err := runMCPToken([]string{"--db", db}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "已生成") {
		t.Fatalf("first run did not report creation: %q", out.String())
	}
	first, err := os.ReadFile(httpserver.TokenPath(db))
	if err != nil {
		t.Fatal(err)
	}

	out.Reset()
	if err := runMCPToken([]string{"--db", db}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "保持不变") {
		t.Fatalf("second run did not report an existing token: %q", out.String())
	}
	second, err := os.ReadFile(httpserver.TokenPath(db))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("second run changed the token")
	}
}
