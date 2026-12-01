package main

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/httpserver"
)

func TestDesktopMCPReusesCLIWithoutProbe(t *testing.T) {
	db, addr := mcpFixture(t), freeAddress(t)
	bin := filepath.Join(t.TempDir(), "fixture-cli")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "../mio")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI fixture: %s: %v", out, err)
	}
	// A SQLite URI opens the same file without advertising the signed path
	// probe. Its HTTP response matches the original mio --http listener.
	cmd := exec.Command(bin, "--http", "--db", "file:"+db.path, "--addr", addr)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Signal(os.Interrupt)
		if err := cmd.Wait(); err != nil {
			t.Error(err)
		}
	})

	client := &http.Client{Timeout: 200 * time.Millisecond}
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := client.Head("http://" + addr + "/.well-known/mio-readonly")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode != http.StatusUnauthorized || resp.Header.Get("Mio-Probe-Version") != "" {
				t.Fatal("fixture must have legacy HTTP behavior")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("CLI did not start")
		}
		time.Sleep(20 * time.Millisecond)
	}
	s := db.startDesktop(t, addr)
	if state := s.Get(); state.Warning || !strings.Contains(state.Message, "已有") {
		t.Fatalf("legacy reuse: %+v", state)
	}
	s.ServiceShutdown()
	if !httpserver.IsMioPeer(t.Context(), addr, db.path, fictionalToken) {
		t.Fatal("desktop quit interrupted legacy CLI")
	}
	t.Setenv("MIO_HTTP_TOKEN", "")
	if state := db.startDesktop(t, addr).Get(); state.Warning || !strings.Contains(state.Message, "已有") {
		t.Fatalf("CLI with independently managed credentials: %+v", state)
	}
	if httpserver.IsMioPeer(t.Context(), addr, mcpFixture(t).path, fictionalToken) {
		t.Fatal("legacy peer accepted for a different database")
	}
}
