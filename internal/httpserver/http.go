package httpserver

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/curiselven/mio-money/internal/mcp"
	"github.com/curiselven/mio-money/internal/store"
)

const MinTokenLength = 24

// GrantAuthenticator resolves a bearer token to an active grant. store.Store
// implements it; a pre-grant read-only database uses the legacy token check.
type GrantAuthenticator interface {
	AuthenticateGrant(ctx context.Context, token string) (string, error)
}

type Config struct {
	Token        string
	Auth         GrantAuthenticator
	AllowedCIDRs []string
	SessionIdle  time.Duration
	peer         *peerIdentity
	proofRole    string
}

func (c Config) Validate() error {
	_, err := prepare(c)
	return err
}

func prepare(cfg Config) ([]netip.Prefix, error) {
	allowed, err := parseAllowed(cfg.AllowedCIDRs)
	if err != nil {
		return nil, err
	}
	if len(cfg.Token) < MinTokenLength {
		return nil, fmt.Errorf("MIO_HTTP_TOKEN must be at least %d characters", MinTokenLength)
	}
	if cfg.SessionIdle <= 0 {
		return nil, errors.New("--session-idle must be > 0")
	}
	return allowed, nil
}

func NewHandler(server *sdk.Server, cfg Config) (http.Handler, error) {
	allowed, err := prepare(cfg)
	if err != nil {
		return nil, err
	}
	if cfg.Auth == nil {
		return nil, errors.New("grant authenticator is required")
	}

	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server {
		return server
	}, &sdk.StreamableHTTPOptions{SessionTimeout: cfg.SessionIdle})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !remoteAllowed(r.RemoteAddr, allowed) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if cfg.peer != nil && r.Method == http.MethodHead && r.URL.Path == probePath {
			cfg.peer.respond(w, r, cfg.proofRole)
			return
		}
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		grantID, err := cfg.Auth.AuthenticateGrant(r.Context(), token)
		if errors.Is(err, store.ErrGrantInvalid) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, "authorization unavailable", http.StatusInternalServerError)
			return
		}
		handler.ServeHTTP(w, r.WithContext(mcp.WithGrantID(r.Context(), grantID)))
	}), nil
}

func parseAllowed(cidrs []string) ([]netip.Prefix, error) {
	if len(cidrs) == 0 {
		return nil, errors.New("--allow must not be empty")
	}
	allowed := make([]netip.Prefix, 0, len(cidrs))
	for _, raw := range cidrs {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(raw))
		if err != nil {
			return nil, fmt.Errorf("invalid CIDR %q: %w", raw, err)
		}
		allowed = append(allowed, prefix)
	}
	return allowed, nil
}

func remoteAllowed(remoteAddr string, allowed []netip.Prefix) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return false
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, prefix := range allowed {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}
