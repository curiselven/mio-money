package httpserver

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/mcp"
	"github.com/curiselven/mio-money/internal/store"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	DefaultAddr        = "127.0.0.1:7420"
	DefaultAllow       = "127.0.0.1/32,::1/128"
	DefaultSessionIdle = 30 * time.Minute
)

// ReadToken never creates credentials. A Finder launch can use the same token as the CLI.
func ReadToken(dbPath string) (string, error) {
	data, err := os.ReadFile(TokenPath(dbPath))
	token := strings.TrimRight(string(data), "\r\n")
	if errors.Is(err, os.ErrNotExist) {
		token = os.Getenv("MIO_HTTP_TOKEN")
	} else if err != nil {
		return "", errors.New("无法读取 mcp-http-token，请检查文件权限后重启 Mio")
	}
	if len(token) < MinTokenLength || strings.IndexFunc(token, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
		return "", fmt.Errorf("请配置 mcp-http-token 或 MIO_HTTP_TOKEN（至少 %d 个可见字符），然后重启 Mio", MinTokenLength)
	}
	return token, nil
}

func ListenLoopback(addr string) (net.Listener, error) {
	ap, err := netip.ParseAddrPort(addr)
	if err != nil || !ap.Addr().IsLoopback() {
		return nil, errors.New("MCP 只允许监听本机回环地址")
	}
	return net.Listen("tcp", addr)
}

// ServeReadOnly owns the listener and a separate read-only database connection.
// On a migrated database it authenticates grants and records last_seen_at
// through a small read-write grant connection; pre-grant databases keep the
// legacy token check until the desktop migrates them.
func ServeReadOnly(ctx context.Context, ln net.Listener, dbPath, token string, ready func()) error {
	defer ln.Close()
	st, err := store.OpenLiveReadOnly(dbPath)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.CheckReadOnlySchema(ctx); err != nil {
		return err
	}
	version, err := st.SchemaVersion(ctx)
	if err != nil {
		return err
	}
	cfg := LocalConfig(token)
	var recorder mcp.GrantClientRecorder
	if version >= store.GrantsSchemaVersion {
		grants, err := store.OpenGrantStore(dbPath)
		if err != nil {
			return err
		}
		defer grants.Close()
		if _, err := grants.EnsureGrantForToken(ctx, token, "默认", store.GrantKindOther, time.Now()); err != nil {
			return err
		}
		cfg.Auth = grants
		recorder = grants
	} else {
		cfg.Auth = legacyToken(token)
	}
	return serveMCP(ctx, ln, dbPath,
		mcp.NewReadOnlyServer(domain.NewService(st, 0), st, recorder,
			version >= store.PlansSchemaVersion, version >= store.IndexQuotesSchemaVersion,
			version >= store.IndexDailySchemaVersion, version >= store.CashFlowsSchemaVersion,
			version >= store.TransfersSchemaVersion, version >= store.RecurringPlansSchemaVersion),
		cfg, readOnlyProof, ready)
}

// legacyToken matches the single file credential used before grants existed.
type legacyToken string

func (t legacyToken) AuthenticateGrant(_ context.Context, token string) (string, error) {
	if subtle.ConstantTimeCompare([]byte(token), []byte(t)) != 1 {
		return "", store.ErrGrantInvalid
	}
	return "", nil
}

func LocalConfig(token string) Config {
	return Config{Token: token, AllowedCIDRs: strings.Split(DefaultAllow, ","), SessionIdle: DefaultSessionIdle}
}

// ServeWritable uses the caller's database, anomaly threshold and startup loan
// sync. The token read at startup becomes the default grant once, so existing
// clients keep working after the upgrade.
func ServeWritable(ctx context.Context, ln net.Listener, dbPath string, svc *domain.Service, st *store.Store, cfg Config, ready func()) error {
	if _, err := st.EnsureGrantForToken(ctx, cfg.Token, "默认", store.GrantKindOther, time.Now()); err != nil {
		return err
	}
	cfg.Auth = st
	return serveMCP(ctx, ln, dbPath, mcp.NewServer(svc, st), cfg, writableProof, ready)
}

func serveMCP(ctx context.Context, ln net.Listener, dbPath string, server *sdk.Server, cfg Config, proofRole string, ready func()) error {
	defer ln.Close()
	defer func() {
		for session := range server.Sessions() {
			session.Close()
		}
	}()
	// Non-file SQLite DSNs can still serve MCP without advertising a file identity.
	if identity, err := newPeerIdentity(dbPath, cfg.Token); err == nil {
		cfg.peer = &identity
		cfg.proofRole = proofRole
	}
	handler, err := NewHandler(server, cfg)
	if err != nil {
		return err
	}
	ready()
	return serve(ctx, ln, handler)
}

// serve drains owned HTTP requests on cancellation, including long-lived MCP streams.
func serve(ctx context.Context, ln net.Listener, handler http.Handler) error {
	srv := &http.Server{
		Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 2 * time.Minute,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	stopped := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(stopped)
		deadline, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := srv.Shutdown(deadline); err != nil {
			srv.Close()
		}
	})
	err := srv.Serve(ln)
	if !stop() {
		<-stopped
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
