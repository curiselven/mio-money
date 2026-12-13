package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/httpserver"
	"github.com/curiselven/mio-money/internal/store"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// 防止接入页接受空名称或未知客户端类型，或返回不可用的 token。
func TestGrantServiceCreateValidatesAndLists(t *testing.T) {
	db := mcpFixture(t)
	svc := NewGrantService(db.st, "127.0.0.1:7420")
	if _, err := svc.Create("  ", store.GrantKindClaudeCode); err == nil {
		t.Fatal("blank label was accepted")
	}
	if _, err := svc.Create("示例", "unknown-client"); err == nil {
		t.Fatal("unknown client kind was accepted")
	}

	created, err := svc.Create("  示例 Claude  ", store.GrantKindClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	if created.Grant.Label != "示例 Claude" || created.Grant.ClientKind != store.GrantKindClaudeCode {
		t.Fatalf("created = %+v", created)
	}
	if len(created.Token) < httpserver.MinTokenLength {
		t.Fatalf("token is too short: %q", created.Token)
	}
	if strings.IndexFunc(created.Token, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
		t.Fatalf("token has non-printable characters: %q", created.Token)
	}
	if got := svc.Endpoint(); got != "http://127.0.0.1:7420" {
		t.Fatalf("endpoint = %q", got)
	}

	grants, err := svc.List()
	if err != nil || len(grants) != 1 || grants[0].ID != created.Grant.ID {
		t.Fatalf("grants = %+v, err=%v", grants, err)
	}
	if err := svc.Revoke(created.Grant.ID); err != nil {
		t.Fatal(err)
	}
	grants, err = svc.List()
	if err != nil || grants[0].RevokedAt == nil {
		t.Fatalf("grant was not revoked: %+v, err=%v", grants, err)
	}
}

// 验收路径：新建授权、用它连接、列表显示最近连接、撤销后立即拒绝。
func TestGrantConnectsAndIsRevokedImmediately(t *testing.T) {
	db, addr := mcpFixture(t), freeAddress(t)
	db.startDesktop(t, addr)
	svc := NewGrantService(db.st, addr)

	created, err := svc.Create("虚构 Codex", store.GrantKindCodex)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	session := connectGrantMCP(t, ctx, addr, created.Token, "fictional-grant-client")
	if result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "list_accounts", Arguments: map[string]any{}}); err != nil || result.IsError {
		t.Fatalf("new grant could not read: %v, %v", result, err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		grants, err := svc.List()
		if err != nil {
			t.Fatal(err)
		}
		var grant *store.Grant
		for i := range grants {
			if grants[i].ID == created.Grant.ID {
				grant = &grants[i]
			}
		}
		if grant == nil {
			t.Fatal("new grant disappeared from the list")
		}
		if grant.LastSeenAt != nil && grant.ClientName == "fictional-grant-client" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("grant after connection = %+v", grant)
		}
		time.Sleep(10 * time.Millisecond)
	}

	// 升级前的默认授权必须继续可用。
	existing := connectTestMCP(t, ctx, addr)
	if result, err := existing.CallTool(ctx, &sdk.CallToolParams{Name: "list_accounts", Arguments: map[string]any{}}); err != nil || result.IsError {
		t.Fatalf("default grant stopped working: %v, %v", result, err)
	}

	if err := svc.Revoke(created.Grant.ID); err != nil {
		t.Fatal(err)
	}
	if result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "list_accounts", Arguments: map[string]any{}}); err == nil && !result.IsError {
		t.Fatal("revoked grant still served a tool call")
	}
	if _, err := sdk.NewClient(&sdk.Implementation{Name: "fictional-grant-client", Version: "1"}, nil).Connect(ctx,
		&sdk.StreamableClientTransport{
			Endpoint:             "http://" + addr,
			HTTPClient:           &http.Client{Transport: grantBearer{token: created.Token}},
			DisableStandaloneSSE: true,
		}, nil); err == nil {
		t.Fatal("revoked token opened a new session")
	}
}

type grantBearer struct{ token string }

func (b grantBearer) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(clone)
}

func connectGrantMCP(t *testing.T, ctx context.Context, addr, token, name string) *sdk.ClientSession {
	t.Helper()
	session, err := sdk.NewClient(&sdk.Implementation{Name: name, Version: "1"}, nil).Connect(ctx,
		&sdk.StreamableClientTransport{
			Endpoint:             "http://" + addr,
			HTTPClient:           &http.Client{Transport: grantBearer{token: token}},
			DisableStandaloneSSE: true,
		}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}
