package main

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/curiselven/mio-money/internal/store"
)

// GrantService exposes independently revocable MCP credentials to the desktop
// access page. The plaintext token is returned only by Create.
type GrantService struct {
	store *store.Store
	addr  string
}

func NewGrantService(st *store.Store, addr string) *GrantService {
	return &GrantService{store: st, addr: addr}
}

// GrantCreated is the one-time response of a new grant. The token is not
// stored in plaintext anywhere else.
type GrantCreated struct {
	Grant store.Grant `json:"grant"`
	Token string      `json:"token"`
}

func (s *GrantService) List() ([]store.Grant, error) {
	return s.store.ListGrants(context.Background())
}

// Endpoint is the loopback MCP URL shown in the connection prompt.
func (s *GrantService) Endpoint() string {
	return "http://" + s.addr
}

func (s *GrantService) Create(label, clientKind string) (GrantCreated, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		return GrantCreated{}, errors.New("授权名称不能为空")
	}
	if utf8.RuneCountInString(label) > 60 {
		return GrantCreated{}, errors.New("授权名称最多 60 个字")
	}
	if !validGrantKind(clientKind) {
		return GrantCreated{}, errors.New("未知的客户端类型")
	}
	token := rand.Text()
	grant, err := s.store.CreateGrant(context.Background(), "grt_"+strings.ToLower(rand.Text()),
		label, clientKind, token, time.Now().UTC())
	if err != nil {
		return GrantCreated{}, err
	}
	return GrantCreated{Grant: grant, Token: token}, nil
}

func (s *GrantService) Revoke(id string) error {
	if strings.TrimSpace(id) == "" {
		return store.ErrNotFound
	}
	return s.store.RevokeGrant(context.Background(), id, time.Now().UTC())
}

func validGrantKind(kind string) bool {
	switch kind {
	case store.GrantKindClaudeCode, store.GrantKindCodex, store.GrantKindOrca, store.GrantKindOther:
		return true
	}
	return false
}
