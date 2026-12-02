package main

import (
	"context"
	"errors"
	"log"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/httpserver"
	"github.com/curiselven/mio-money/internal/store"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type MCPSettings struct {
	Connected bool   `json:"connected"`
	AutoStart bool   `json:"auto_start"`
	Message   string `json:"message"`
	Warning   bool   `json:"warning"`
}

type MCPService struct {
	store    *store.Store
	svc      *domain.Service
	dbPath   string
	addr     string
	cancel   context.CancelFunc
	ready    chan struct{}
	done     chan struct{}
	once     sync.Once
	mu       sync.Mutex
	settings MCPSettings
}

func newMCPService(dbPath, addr string, svc *domain.Service, st *store.Store) *MCPService {
	return &MCPService{store: st, svc: svc, dbPath: dbPath, addr: addr, ready: make(chan struct{}), done: make(chan struct{})}
}

func (s *MCPService) ServiceStartup(parent context.Context, _ application.ServiceOptions) error {
	ctx, cancel := context.WithCancel(parent)
	s.cancel = cancel
	go func() {
		defer close(s.done)
		s.run(ctx)
	}()
	return nil
}

func (s *MCPService) ServiceShutdown() error {
	s.cancel()
	<-s.done
	return nil
}

func (s *MCPService) disabledPath() string {
	return filepath.Join(filepath.Dir(s.dbPath), "mcp-autostart.disabled")
}

func (s *MCPService) run(ctx context.Context) {
	_, err := os.Stat(s.disabledPath())
	switch {
	case err == nil:
		s.report("本次启动已跳过 MCP。", mcpOffline)
		return
	case !errors.Is(err, os.ErrNotExist):
		s.report("无法读取 MCP 设置，请检查数据目录权限。", mcpWarning)
		return
	}
	s.settings.AutoStart = true
	host, _, err := net.SplitHostPort(s.addr)
	if err != nil || host != "127.0.0.1" {
		s.report("桌面 MCP 只允许监听 127.0.0.1，请检查启动参数。", mcpWarning)
		return
	}
	token, tokenErr := httpserver.ReadToken(s.dbPath)
	ln, err := httpserver.ListenLoopback(s.addr)
	if errors.Is(err, syscall.EADDRINUSE) {
		if httpserver.IsMioPeer(ctx, s.addr, s.dbPath, token) {
			s.report("正在使用已有的 Mio MCP 服务。", mcpConnected)
		} else if ctx.Err() != nil {
			s.report("MCP 已停止。", mcpOffline)
		} else {
			s.report("MCP 端口已占用，未能验证为当前数据库的 Mio 服务。请检查占用程序后重启 Mio。", mcpWarning)
		}
		return
	}
	if err != nil {
		s.report("无法监听本机 MCP 端口，请检查网络设置后重启 Mio。", mcpWarning)
		return
	}
	if tokenErr != nil {
		ln.Close()
		s.report(tokenErr.Error(), mcpWarning)
		return
	}
	if err := httpserver.ServeWritable(ctx, ln, s.dbPath, s.svc, s.store, httpserver.LocalConfig(token), func() {
		s.report("可写 MCP 已启动，退出 Mio 时关闭。", mcpConnected)
	}); err != nil {
		s.report("MCP 启动或运行失败，请检查数据库和本机端口后重启 Mio。", mcpWarning)
	}
}

type mcpState int

const (
	mcpOffline mcpState = iota
	mcpConnected
	mcpWarning
)

func (s *MCPService) report(message string, state mcpState) {
	if state == mcpWarning {
		log.Printf("MCP: %s", message)
	}
	s.mu.Lock()
	s.settings.Message = message
	s.settings.Warning = state == mcpWarning
	s.settings.Connected = state == mcpConnected
	s.mu.Unlock()
	s.once.Do(func() { close(s.ready) })
}

func (s *MCPService) Get() MCPSettings {
	<-s.ready
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

// SetAutoStart only affects the next launch. The marker's absence is the default.
func (s *MCPService) SetAutoStart(enabled bool) error {
	<-s.ready
	s.mu.Lock()
	defer s.mu.Unlock()
	var err error
	if enabled {
		err = os.Remove(s.disabledPath())
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
	} else {
		var file *os.File
		file, err = os.OpenFile(s.disabledPath(), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			err = file.Close()
		} else if errors.Is(err, os.ErrExist) {
			err = nil
		}
	}
	if err != nil {
		return errors.New("MCP 设置未保存，请检查数据目录权限")
	}
	s.settings.AutoStart = enabled
	return nil
}
