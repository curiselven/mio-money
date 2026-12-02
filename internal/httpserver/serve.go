package httpserver

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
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
	data, err := os.ReadFile(filepath.Join(filepath.Dir(dbPath), "mcp-http-token"))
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
	return serveMCP(ctx, ln, dbPath, mcp.NewReadOnlyServer(domain.NewService(st, 0), st), LocalConfig(token), readOnlyProof, ready)
}

func LocalConfig(token string) Config {
	return Config{Token: token, AllowedCIDRs: strings.Split(DefaultAllow, ","), SessionIdle: DefaultSessionIdle}
}

// ServeWritable uses the caller's database, anomaly threshold and startup loan sync.
func ServeWritable(ctx context.Context, ln net.Listener, dbPath string, svc *domain.Service, st *store.Store, cfg Config, ready func()) error {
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
