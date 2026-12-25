package mcp_test

import (
	"context"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/curiselven/mio-money/internal/domain"
	mioserver "github.com/curiselven/mio-money/internal/mcp"
	"github.com/curiselven/mio-money/internal/store"
)

// 防止 MCP 的 create_transfer/list_transfers/undo_transfer 没把两侧快照写全、
// 净资产跳动、撤销没回到原样，或只读服务暴露写工具。
func TestMCPInternalTransferRoundTripAndReadOnlyGating(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:mcp_internal_transfer?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetConfirmLargeChanges(ctx, false); err != nil {
		t.Fatal(err)
	}
	svc := domain.NewService(st, 0.2)
	server := mioserver.NewServer(svc, st)
	serverTransport, clientTransport := sdk.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	session, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	var bank, parent domain.Account
	call(t, session, "upsert_account", map[string]any{"name": "示例银行现金", "type": "cash"}, &bank)
	call(t, session, "upsert_account", map[string]any{"name": "示例有知有行", "type": "fund"}, &parent)
	var child domain.Account
	call(t, session, "upsert_account", map[string]any{"name": "示例稳钱", "parent_id": parent.ID}, &child)
	call(t, session, "submit_snapshot", map[string]any{
		"account_id": bank.ID, "as_of": "2026-12-22", "source": "mcp", "cash_cents": 3_612_748, "items": []any{},
	}, &domain.SubmitResult{})
	call(t, session, "submit_snapshot", map[string]any{
		"account_id": child.ID, "as_of": "2026-12-22", "source": "mcp", "items": []map[string]any{
			{"name": "虚构稳钱甲", "code": "000101", "market_value_cents": 6_000_000},
			{"name": "虚构稳钱乙", "code": "000102", "market_value_cents": 4_000_000},
		},
	}, &domain.SubmitResult{})

	var created domain.Transfer
	call(t, session, "create_transfer", map[string]any{
		"from_account_id": bank.ID, "to_account_id": child.ID,
		"amount_cents": 200_000, "as_of": "2026-12-23", "note": "稳钱",
	}, &created)
	if !strings.HasPrefix(created.ID, "trf_") || created.Status != domain.TransferConfirmed ||
		created.FromAccountName != "示例银行现金" || created.ToAccountName != "示例稳钱" ||
		created.FromSnapshot == nil || created.ToSnapshot == nil {
		t.Fatalf("created = %+v", created)
	}
	if created.FromSnapshot.TransferCents != -200_000 || created.FromSnapshot.CashCents == nil ||
		*created.FromSnapshot.CashCents != 3_412_748 || created.ToSnapshot.TransferCents != 200_000 ||
		len(created.ToSnapshot.Items) != 2 || created.ToSnapshot.Items[0].MarketValueCents != 6_120_000 ||
		created.ToSnapshot.Items[1].MarketValueCents != 4_080_000 {
		t.Fatalf("created snapshots = %+v / %+v", created.FromSnapshot, created.ToSnapshot)
	}

	var list mioserver.ListTransfersOutput
	call(t, session, "list_transfers", map[string]any{"limit": 5}, &list)
	if len(list.Transfers) != 1 || list.Transfers[0].ID != created.ID ||
		list.Transfers[0].FromSnapshotID != created.FromSnapshot.ID || list.Transfers[0].Status != domain.TransferConfirmed {
		t.Fatalf("list = %+v", list)
	}

	var history domain.History
	call(t, session, "get_history", map[string]any{}, &history)
	last := history.Points[len(history.Points)-1]
	if last.AsOf != "2026-12-23" || last.TransferCents != 0 || last.MarketChangeCents == nil || *last.MarketChangeCents != 0 {
		t.Fatalf("history = %+v", history.Points)
	}
	var explanation domain.ChangeExplanation
	call(t, session, "explain_change", map[string]any{"from": "2026-12-22", "to": "2026-12-23"}, &explanation)
	if explanation.ChangeCents != 0 || explanation.TransferCents != 0 || explanation.MarketChangeCents != 0 {
		t.Fatalf("explanation = %+v", explanation)
	}

	var undone domain.Transfer
	call(t, session, "undo_transfer", map[string]any{"transfer_id": created.ID}, &undone)
	if undone.Status != domain.TransferUndone || undone.UndoneAt == nil ||
		undone.FromSnapshot.Status != domain.StatusUndone || undone.ToSnapshot.Status != domain.StatusUndone {
		t.Fatalf("undone = %+v", undone)
	}
	call(t, session, "get_history", map[string]any{}, &history)
	if len(history.Points) != 1 || history.Points[0].AsOf != "2026-12-22" {
		t.Fatalf("history after undo = %+v", history.Points)
	}
	call(t, session, "list_transfers", map[string]any{}, &list)
	if len(list.Transfers) != 1 || list.Transfers[0].Status != domain.TransferUndone {
		t.Fatalf("list after undo = %+v", list)
	}

	same, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "create_transfer", Arguments: map[string]any{
		"from_account_id": bank.ID, "to_account_id": bank.ID, "amount_cents": 100, "as_of": "2026-12-24",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !same.IsError {
		t.Fatal("same-account transfer must fail over MCP")
	}

	for _, tc := range []struct{ transfers, want bool }{{false, false}, {true, true}} {
		readOnly := mioserver.NewReadOnlyServer(domain.NewService(st, 0), st, nil, true, true, true, true, tc.transfers, true)
		c, d := sdk.NewInMemoryTransports()
		if _, err := readOnly.Connect(ctx, c, nil); err != nil {
			t.Fatal(err)
		}
		readSession, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, d, nil)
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
		if names["list_transfers"] != tc.want || names["create_transfer"] || names["undo_transfer"] {
			t.Fatalf("transfers=%v tools = %v", tc.transfers, names)
		}
		if tc.want {
			var rows mioserver.ListTransfersOutput
			call(t, readSession, "list_transfers", map[string]any{"limit": 1}, &rows)
			if len(rows.Transfers) != 1 {
				t.Fatalf("read-only list = %+v", rows)
			}
		}
		readSession.Close()
	}
}
