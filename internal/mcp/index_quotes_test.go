package mcp_test

import (
	"context"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/curiselven/mio-money/internal/domain"
	mioserver "github.com/curiselven/mio-money/internal/mcp"
	"github.com/curiselven/mio-money/internal/store"
)

// 防止 Agent 无法经 MCP 写入行情，或缺少估值的债券指数被拒绝。
func TestMCPIndexQuotesRoundTrip(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:mcp_index_quotes?mode=memory&cache=shared")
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

	var written mioserver.IndexQuotesOutput
	call(t, session, "submit_index_quotes", map[string]any{
		"source": "妙想（虚构）",
		"items": []map[string]any{
			{"index_name": "沪深300", "as_of": "2026-12-15", "close": 4012.34, "change_pct": -0.17,
				"pe_ttm": 12.6, "pb": 1.35, "pe_percentile_3y": 48.2},
			{"index_name": "中债1-3年国开债", "as_of": "2026-12-15", "close": 101.2},
		},
	}, &written)
	if len(written.Quotes) != 2 {
		t.Fatalf("submit result = %+v", written.Quotes)
	}
	byName := map[string]domain.IndexQuote{}
	for _, quote := range written.Quotes {
		byName[quote.IndexName] = quote
	}
	csi := byName["沪深300"]
	if csi.Close == nil || *csi.Close != 4012.34 || csi.PETTM == nil || *csi.PETTM != 12.6 ||
		csi.PEPercentile3Y == nil || *csi.PEPercentile3Y != 48.2 || csi.Source != "妙想（虚构）" ||
		csi.FetchedAt.IsZero() {
		t.Fatalf("沪深300 = %+v", csi)
	}
	bond := byName["中债1-3年国开债"]
	if bond.Close == nil || *bond.Close != 101.2 || bond.PETTM != nil || bond.PEPercentile3Y != nil {
		t.Fatalf("bond = %+v", bond)
	}

	var latest mioserver.IndexQuotesOutput
	call(t, session, "get_index_quotes", map[string]any{}, &latest)
	if len(latest.Quotes) != 2 {
		t.Fatalf("latest = %+v", latest.Quotes)
	}

	call(t, session, "submit_index_quotes", map[string]any{
		"source": "妙想（虚构）",
		"items": []map[string]any{
			{"index_name": "沪深300", "as_of": "2026-12-16", "close": 4020, "pe_percentile_3y": 50},
		},
	}, &written)

	var history mioserver.IndexQuotesOutput
	call(t, session, "get_index_quotes", map[string]any{"index_name": "沪深300"}, &history)
	if len(history.Quotes) != 2 || history.Quotes[0].AsOf != "2026-12-15" || history.Quotes[1].AsOf != "2026-12-16" {
		t.Fatalf("history = %+v", history.Quotes)
	}

	// Invalid entries are rejected with a message naming the bad field.
	result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "submit_index_quotes", Arguments: map[string]any{
		"source": "妙想（虚构）",
		"items":  []map[string]any{{"index_name": "沪深300", "as_of": "2026-12-17", "pe_percentile_3y": 120}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Fatalf("out-of-range percentile was accepted: %+v", result)
	}
	var after mioserver.IndexQuotesOutput
	call(t, session, "get_index_quotes", map[string]any{"index_name": "沪深300"}, &after)
	if len(after.Quotes) != 2 {
		t.Fatalf("rejected batch wrote rows: %+v", after.Quotes)
	}
}

// 只读服务在迁移后的库上也提供行情查询，且不暴露写入工具。
func TestMCPReadOnlyIndexQuotes(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:mcp_index_quotes_ro?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := domain.NewService(st, 0).SubmitIndexQuotes(ctx, domain.SubmitIndexQuotesInput{
		Source: "虚构行情源",
		Items:  []domain.IndexQuoteInput{{IndexName: "中证医疗", AsOf: "2026-12-15"}},
	}); err != nil {
		t.Fatal(err)
	}
	server := mioserver.NewReadOnlyServer(domain.NewService(st, 0), st, nil, true, true, true, true, true, true)
	a, b := sdk.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := sdk.NewClient(&sdk.Implementation{Name: "fixture", Version: "1"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}
	if !names["get_index_quotes"] || names["submit_index_quotes"] {
		t.Fatalf("read-only tools = %v", names)
	}
	var quotes mioserver.IndexQuotesOutput
	call(t, session, "get_index_quotes", map[string]any{}, &quotes)
	if len(quotes.Quotes) != 1 || quotes.Quotes[0].IndexName != "中证医疗" ||
		quotes.Quotes[0].Close != nil {
		t.Fatalf("quotes = %+v", quotes.Quotes)
	}
}
