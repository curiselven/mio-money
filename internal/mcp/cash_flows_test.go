package mcp_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/curiselven/mio-money/internal/billimport"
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
			names["submit_cash_flows"] || names["update_cash_flow"] || names["delete_cash_flow"] ||
			names["import_cash_flow_csv"] {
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

// 防止 MCP 的导入工具绕过校验、dry_run 写库、重复导入重复入库或暴露给只读服务。
func TestMCPImportCashFlowCSV(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "mcp_import.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, name := range []string{"示例成员A"} {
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

	path := filepath.Join(t.TempDir(), "wechat.csv")
	if err := os.WriteFile(path, []byte(wechatCSVForMCP), 0o600); err != nil {
		t.Fatal(err)
	}

	var dry billimport.ImportSummary
	call(t, session, "import_cash_flow_csv", map[string]any{
		"path": path, "member": "示例成员A", "dry_run": true,
	}, &dry)
	if !dry.DryRun || dry.Source != "wechat" || dry.SourceLabel != "微信账单" || dry.Imported != 0 ||
		dry.WouldImport == nil || *dry.WouldImport != 2 || dry.RowsTotal != 5 ||
		dry.SkippedExcluded != 1 || dry.SkippedInvalid != 2 || dry.SkippedDuplicate != 0 {
		t.Fatalf("dry = %+v", dry)
	}
	var list mioserver.ListCashFlowsOutput
	call(t, session, "list_cash_flows", map[string]any{}, &list)
	if len(list.Items) != 0 {
		t.Fatalf("dry run wrote rows: %+v", list.Items)
	}

	var first billimport.ImportSummary
	call(t, session, "import_cash_flow_csv", map[string]any{
		"path": path, "member": "示例成员A",
	}, &first)
	if first.Imported != 2 || first.WouldImport != nil || first.SkippedDuplicate != 0 || len(first.Sample) != 2 {
		t.Fatalf("first = %+v", first)
	}
	call(t, session, "list_cash_flows", map[string]any{}, &list)
	if len(list.Items) != 2 || list.Items[0].Source != "微信账单" || list.Items[0].ExternalID == "" {
		t.Fatalf("list = %+v", list)
	}

	var again billimport.ImportSummary
	call(t, session, "import_cash_flow_csv", map[string]any{
		"path": path, "member": "示例成员A",
	}, &again)
	if again.Imported != 0 || again.SkippedDuplicate != 2 {
		t.Fatalf("again = %+v", again)
	}

	for _, tc := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"missing member", map[string]any{"path": path, "member": "不存在成员"}, "不存在"},
		{"missing file", map[string]any{"path": filepath.Join(t.TempDir(), "missing.csv"), "member": "示例成员A"}, "账单文件不存在"},
		{"relative path", map[string]any{"path": "wechat.csv", "member": "示例成员A"}, "绝对路径"},
		{"bad source", map[string]any{"path": path, "member": "示例成员A", "source": "other"}, "不支持的账单来源"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "import_cash_flow_csv", Arguments: tc.args})
			if err != nil {
				t.Fatal(err)
			}
			if !result.IsError || !strings.Contains(errorContent(t, result), tc.want) {
				t.Fatalf("result = %+v", result)
			}
		})
	}
	call(t, session, "list_cash_flows", map[string]any{}, &list)
	if len(list.Items) != 2 {
		t.Fatalf("errors changed rows: %+v", list.Items)
	}
}

const wechatCSVForMCP = `微信支付账单明细,,,,,,,,
共2笔记录,,,,,,,,
交易时间,交易类型,交易对方,商品,收/支,金额(元),支付方式,当前状态,交易单号,商户单号,备注
2026-01-05 12:30:45,商户消费,虚构超市,"虚构商品,大包装",支出,¥12.50,零钱,支付成功,4200000000000000001,1000000001,/
2026-01-10 09:00:00,微信红包,示例好友,/,收入,¥100.00,零钱,已存入零钱,4200000000000000002,/,/
2026-01-12 18:20:00,零钱通转入,零钱通,转入零钱通,不计收支,¥50.00,零钱,支付成功,4200000000000000003,/,/
2026-01-13 08:00:00,商户消费,虚构小店,虚构商品B,支出,12.345,零钱,支付成功,4200000000000000004,/,/
2026-02-30 12:00:00,商户消费,虚构小店,虚构商品C,支出,10.00,零钱,支付成功,4200000000000000005,/,/
`

func errorContent(t *testing.T, result *sdk.CallToolResult) string {
	t.Helper()
	raw, err := json.Marshal(result.Content)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
