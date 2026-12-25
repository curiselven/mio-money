package mcp_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/curiselven/mio-money/internal/domain"
	mioserver "github.com/curiselven/mio-money/internal/mcp"
	"github.com/curiselven/mio-money/internal/store"
)

// 防止 Agent 写入的收支被算进收入或支出，或只读服务暴露写工具。
func TestMCPCashFlowsRoundTripAndReadOnlyGating(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:mcp_cash_flows?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, name := range []string{"示例成员A", "示例成员B"} {
		if _, err := st.AddFamilyMember(ctx, name); err != nil {
			t.Fatal(err)
		}
	}
	svc := domain.NewService(st, 0)
	server := mioserver.NewServer(svc, st)
	a, b := sdk.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := sdk.NewClient(&sdk.Implementation{Name: "fixture", Version: "1"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	var submitted mioserver.SubmitCashFlowsOutput
	call(t, session, "submit_cash_flows", map[string]any{
		"source": "手动",
		"items": []any{
			map[string]any{"month": "2026-11", "member": "示例成员A", "direction": "income",
				"category": "工资", "amount_cents": 2_000_000},
			map[string]any{"month": "2026-11", "occurred_on": "2026-11-08", "member": "示例成员A",
				"direction": "expense", "category": "生活", "amount_cents": 500_000, "note": "虚构超市"},
			map[string]any{"month": "2026-11", "member": "示例成员A", "direction": "transfer",
				"category": "内部转账", "amount_cents": 500_000, "note": "给秋宝"},
		},
	}, &submitted)
	if submitted.Count != 3 || len(submitted.Created) != 3 || submitted.Created[0].ID == "" {
		t.Fatalf("submitted = %+v", submitted)
	}

	var list mioserver.ListCashFlowsOutput
	call(t, session, "list_cash_flows", map[string]any{"from_month": "2026-11", "to_month": "2026-11"}, &list)
	if len(list.Items) != 3 || list.Totals.IncomeCents != 2_000_000 || list.Totals.ExpenseCents != 500_000 ||
		list.Totals.NetCents != 1_500_000 || list.Totals.TransferCents != 500_000 {
		t.Fatalf("list = %+v", list)
	}

	var summary domain.CashFlowSummary
	call(t, session, "get_cash_flow_summary", map[string]any{"group_by": "category"}, &summary)
	if summary.GroupBy != "category" || summary.Grand.TransferCents != 500_000 ||
		summary.Grand.NetCents != 1_500_000 || len(summary.Groups) != 3 {
		t.Fatalf("summary = %+v", summary)
	}

	var updated domain.CashFlow
	call(t, session, "update_cash_flow", map[string]any{
		"id": submitted.Created[1].ID, "month": "2026-12", "member": "示例成员B",
		"direction": "expense", "category": "教育", "amount_cents": 600_000,
	}, &updated)
	if updated.Member != "示例成员B" || updated.Month != "2026-12" || updated.AmountCents != 600_000 {
		t.Fatalf("updated = %+v", updated)
	}

	var deleted mioserver.DeleteCashFlowOutput
	call(t, session, "delete_cash_flow", map[string]any{"id": submitted.Created[2].ID}, &deleted)
	if !deleted.Deleted {
		t.Fatalf("deleted = %+v", deleted)
	}

	result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "delete_cash_flow",
		Arguments: map[string]any{"id": "cf_missing"}})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Fatal("missing id must be an explicit error")
	}

	// 只读服务只在迁移 0027 后暴露读取，且始终不暴露写入、编辑和删除。
	for _, tc := range []struct{ cashFlows, want bool }{{false, false}, {true, true}} {
		readOnly := mioserver.NewReadOnlyServer(domain.NewService(st, 0), st, nil, true, true, true, tc.cashFlows, true, true)
		c, d := sdk.NewInMemoryTransports()
		if _, err := readOnly.Connect(ctx, c, nil); err != nil {
			t.Fatal(err)
		}
		readSession, err := sdk.NewClient(&sdk.Implementation{Name: "fixture", Version: "1"}, nil).Connect(ctx, d, nil)
		if err != nil {
			t.Fatal(err)
		}
		tools, err := readSession.ListTools(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]bool{}
		for _, tool := range tools.Tools {
			names[tool.Name] = true
		}
		if names["list_cash_flows"] != tc.want || names["get_cash_flow_summary"] != tc.want ||
			names["submit_cash_flows"] || names["update_cash_flow"] || names["delete_cash_flow"] {
			t.Fatalf("cash_flows=%v tools = %v", tc.cashFlows, names)
		}
		if tc.want {
			var rows mioserver.ListCashFlowsOutput
			call(t, readSession, "list_cash_flows", map[string]any{"member": "示例成员A"}, &rows)
			if len(rows.Items) != 1 || rows.Items[0].Category != "工资" {
				t.Fatalf("read-only list = %+v", rows)
			}
		}
		readSession.Close()
	}
}

// 防止 submit_cash_flows 在非法成员或越界日期上写入半批。
func TestMCPSubmitCashFlowsRejectsBadBatch(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:mcp_cash_flows_bad?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.AddFamilyMember(ctx, "示例成员A"); err != nil {
		t.Fatal(err)
	}
	server := mioserver.NewServer(domain.NewService(st, 0), st)
	a, b := sdk.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := sdk.NewClient(&sdk.Implementation{Name: "fixture", Version: "1"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	for _, tc := range []struct {
		name  string
		items []any
		want  string
	}{
		{"unknown member", []any{map[string]any{"month": "2026-11", "member": "示例成员X",
			"direction": "income", "category": "工资", "amount_cents": 1}}, "不存在"},
		{"date outside month", []any{map[string]any{"month": "2026-11", "occurred_on": "2026-10-01",
			"member": "示例成员A", "direction": "income", "category": "工资", "amount_cents": 1}}, "occurred_on"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "submit_cash_flows",
				Arguments: map[string]any{"source": "手动", "items": tc.items}})
			if err != nil {
				t.Fatal(err)
			}
			if !result.IsError || !strings.Contains(errorContent(t, result), tc.want) {
				t.Fatalf("result = %+v", result)
			}
		})
	}
	rows, err := st.ListCashFlows(ctx, domain.CashFlowQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("rejected batches wrote rows: %+v", rows)
	}
}

func errorContent(t *testing.T, result *sdk.CallToolResult) string {
	t.Helper()
	raw, err := json.Marshal(result.Content)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
