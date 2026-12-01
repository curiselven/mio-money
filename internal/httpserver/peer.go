package httpserver

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"path/filepath"
	"time"
)

// Keep the original wire format for existing read-only instances. A writable
// proof uses a distinct role so an older desktop cannot mistake it for read-only.
const (
	probePath     = "/.well-known/mio-readonly"
	readOnlyProof = "server"
	writableProof = "writable-server"
)

// Bind the proof to the database and a fresh challenge without sending the bearer
// credential (or the database path) to an unknown process on the occupied port.
type peerIdentity struct {
	path  string
	token string
}

func newPeerIdentity(dbPath, token string) (peerIdentity, error) {
	abs, err := filepath.Abs(dbPath)
	if err != nil {
		return peerIdentity{}, err
	}
	path, err := filepath.EvalSymlinks(abs)
	return peerIdentity{path, token}, err
}

func (p peerIdentity) proof(role, nonce string) string {
	mac := hmac.New(sha256.New, []byte(p.token))
	mac.Write([]byte("mio-readonly-v1\x00" + p.path + "\x00" + role + "\x00" + nonce))
	return hex.EncodeToString(mac.Sum(nil))
}

func (p peerIdentity) respond(w http.ResponseWriter, r *http.Request, role string) {
	w.Header().Set("Mio-Probe-Version", "1")
	nonce := r.Header.Get("Mio-Nonce")
	if len(nonce) != 32 || !hmac.Equal([]byte(r.Header.Get("Mio-Proof")), []byte(p.proof("client", nonce))) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Header().Set("Mio-Proof", p.proof(role, nonce))
	w.WriteHeader(http.StatusNoContent)
}

func IsMioPeer(ctx context.Context, addr, dbPath, token string) bool {
	p, err := newPeerIdentity(dbPath, token)
	if err != nil {
		return false
	}
	// A separately managed CLI may have its own credential. Its database
	// and listener can still be identified locally without a desktop token.
	if token == "" {
		return legacyMioListener(ctx, addr, p.path)
	}
	var random [16]byte
	rand.Read(random[:])
	nonce := hex.EncodeToString(random[:])
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, "http://"+addr+probePath, nil)
	if err != nil {
		return false
	}
	req.Header.Set("Mio-Nonce", nonce)
	req.Header.Set("Mio-Proof", p.proof("client", nonce))
	client := &http.Client{
		Timeout:       2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req.Close = true
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		proof := []byte(resp.Header.Get("Mio-Proof"))
		return hmac.Equal(proof, []byte(p.proof(writableProof, nonce))) || hmac.Equal(proof, []byte(p.proof(readOnlyProof, nonce)))
	}
	// Before the probe existed, mio --http rejected every unauthenticated request.
	return resp.StatusCode == http.StatusUnauthorized && resp.Header.Get("Mio-Probe-Version") == "" && legacyMioListener(ctx, addr, p.path)
}
