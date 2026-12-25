package mcp_test

import (
	"context"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/curiselven/mio-money/internal/domain"
	mioserver "github.com/curiselven/mio-money/internal/mcp"
	"github.com/curiselven/mio-money/internal/store"
)

func float64p(value float64) *float64 { return &value }

// 防止 Agent 无法经 MCP 写入历史日线、按范围读取，或非法批次只写了一半。
func TestMCPIndexHistoryRoundTrip(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:mcp_index_history?mode=memory&cache=shared")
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

	var written mioserver.SubmitIndexHistoryOutput
	call(t, session, "submit_index_history", map[string]any{
		"source": "妙想（虚构）",
		"items": []map[string]any{
			{"index_name": "沪深300", "trade_date": "2026-12-14", "close": 4000},
			{"index_name": "沪深300", "trade_date": "2026-12-15", "close": 4012.34},
			{"index_name": "中证医疗", "trade_date": "2026-12-15", "close": 8123.4},
		},
	}, &written)
	if written.Written != 3 {
		t.Fatalf("written = %d", written.Written)
	}

	var history mioserver.IndexHistoryOutput
	call(t, session, "get_index_history", map[string]any{"index_name": "沪深300"}, &history)
	if len(history.Rows) != 2 || history.Rows[0].TradeDate != "2026-12-14" ||
		history.Rows[1].Close != 4012.34 || history.Rows[0].Source != "妙想（虚构）" ||
		history.Rows[0].FetchedAt.IsZero() {
		t.Fatalf("history = %+v", history.Rows)
	}
	call(t, session, "get_index_history", map[string]any{
		"index_name": "沪深300", "from": "2026-12-15", "to": "2026-12-15",
	}, &history)
	if len(history.Rows) != 1 || history.Rows[0].TradeDate != "2026-12-15" {
		t.Fatalf("filtered history = %+v", history.Rows)
	}
	call(t, session, "get_index_history", map[string]any{"index_name": "沪深300", "limit": 1}, &history)
	if len(history.Rows) != 1 || history.Rows[0].TradeDate != "2026-12-15" {
		t.Fatalf("limited history = %+v", history.Rows)
	}

	// Repeating the same pair replaces the row instead of duplicating it.
	call(t, session, "submit_index_history", map[string]any{
		"source": "妙想（虚构）",
		"items":  []map[string]any{{"index_name": "沪深300", "trade_date": "2026-12-14", "close": 3999}},
	}, &written)
	call(t, session, "get_index_history", map[string]any{"index_name": "沪深300"}, &history)
	if len(history.Rows) != 2 || history.Rows[0].Close != 3999 {
		t.Fatalf("upsert history = %+v", history.Rows)
	}

	for _, args := range []map[string]any{
		{"source": "妙想（虚构）", "items": []map[string]any{
			{"index_name": "沪深300", "trade_date": "2026-12-16", "close": 4020},
			{"index_name": "沪深300", "trade_date": "2026-12-17", "close": -1},
		}},
		{"source": "妙想（虚构）", "items": []map[string]any{
			{"index_name": "沪深300", "trade_date": "2026/12/16", "close": 4020},
		}},
		{"source": "妙想（虚构）", "items": []map[string]any{
			{"index_name": "沪深300", "trade_date": "2026-12-16", "close": 4020},
			{"index_name": "沪深300", "trade_date": "2026-12-16", "close": 4021},
		}},
	} {
		result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "submit_index_history", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if !result.IsError {
			t.Fatalf("invalid history was accepted: %+v", result)
		}
	}
	call(t, session, "get_index_history", map[string]any{"index_name": "沪深300"}, &history)
	if len(history.Rows) != 2 {
		t.Fatalf("rejected batches wrote rows: %+v", history.Rows)
	}
}

// 只读服务只在迁移 0025 后暴露日线读取，且始终不暴露写入工具。
func TestMCPReadOnlyIndexHistory(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:mcp_index_history_ro?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := domain.NewService(st, 0).SubmitIndexHistory(ctx, domain.SubmitIndexHistoryInput{
		Source: "虚构行情源",
		Items:  []domain.IndexDailyInput{{IndexName: "中证医疗", TradeDate: "2026-12-15", Close: float64p(8000)}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		history bool
		want    bool
	}{{false, false}, {true, true}} {
		server := mioserver.NewReadOnlyServer(domain.NewService(st, 0), st, nil, true, true, tc.history, true, true, true)
		a, b := sdk.NewInMemoryTransports()
		if _, err := server.Connect(ctx, a, nil); err != nil {
			t.Fatal(err)
		}
		session, err := sdk.NewClient(&sdk.Implementation{Name: "fixture", Version: "1"}, nil).Connect(ctx, b, nil)
		if err != nil {
			t.Fatal(err)
		}
		tools, err := session.ListTools(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]bool{}
		for _, tool := range tools.Tools {
			names[tool.Name] = true
		}
		if names["get_index_history"] != tc.want || names["submit_index_history"] {
			t.Fatalf("history=%v tools = %v", tc.history, names)
		}
		if tc.want {
			var rows mioserver.IndexHistoryOutput
			call(t, session, "get_index_history", map[string]any{"index_name": "中证医疗"}, &rows)
			if len(rows.Rows) != 1 || rows.Rows[0].Close != 8000 {
				t.Fatalf("rows = %+v", rows.Rows)
			}
		}
		session.Close()
	}
}
