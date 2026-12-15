package mcp_test

import (
	"context"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/curiselven/mio-money/internal/domain"
	mioserver "github.com/curiselven/mio-money/internal/mcp"
	"github.com/curiselven/mio-money/internal/store"
)

// 防止 Agent 无法经 MCP 登记或清除指数代码，或非法输入被写入。
func TestMCPIndexCodeRoundTrip(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:mcp_index_codes?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	server := mioserver.NewServer(domain.NewService(st, 0.2), st)
	serverTransport, clientTransport := sdk.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	session, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	var saved domain.IndexCode
	call(t, session, "set_index_code", map[string]any{"index_name": " 原油 ", "code": " CL "}, &saved)
	if saved.IndexName != "原油" || saved.Code != "CL" {
		t.Fatalf("saved = %+v", saved)
	}
	var cleared domain.IndexCode
	call(t, session, "set_index_code", map[string]any{"index_name": "原油", "code": ""}, &cleared)
	if cleared.IndexName != "原油" || cleared.Code != "" {
		t.Fatalf("cleared = %+v", cleared)
	}
	for _, args := range []map[string]any{
		{"index_name": " ", "code": "000300"},
		{"index_name": "沪深300", "code": "000 300"},
	} {
		result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "set_index_code", Arguments: args})
		if err == nil && !result.IsError {
			t.Fatalf("unexpected success: %+v", args)
		}
	}
}
