package mcp_test

import (
	"context"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/curiselven/mio-money/internal/domain"
	mioserver "github.com/curiselven/mio-money/internal/mcp"
	"github.com/curiselven/mio-money/internal/store"
)

// 防止 MCP 的 submit_snapshot 丢掉 transfer_cents，或 get_history、
// explain_change 不返回转入/转出与涨跌（不含转入）。
func TestMCPTransferCentsRoundTrip(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:mcp_transfer?mode=memory&cache=shared")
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

	var bank, fund domain.Account
	call(t, session, "upsert_account", map[string]any{"name": "示例银行现金", "type": "cash"}, &bank)
	call(t, session, "upsert_account", map[string]any{"name": "示例投顾组合", "type": "cash"}, &fund)

	var submitted domain.SubmitResult
	call(t, session, "submit_snapshot", map[string]any{
		"account_id": bank.ID, "as_of": "2026-12-15", "source": "mcp", "cash_cents": 1_000_000, "items": []map[string]any{},
	}, &submitted)
	snapshot, err := st.GetSnapshot(ctx, submitted.SnapshotID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.TransferCents != 0 {
		t.Fatalf("omitted transfer = %d, want 0", snapshot.TransferCents)
	}
	call(t, session, "submit_snapshot", map[string]any{
		"account_id": fund.ID, "as_of": "2026-12-15", "source": "mcp", "cash_cents": 1_000_000, "items": []map[string]any{},
	}, &submitted)
	// 只更新转入方：当天净资产变化 +5000 全部是转入，涨跌为 0。
	call(t, session, "submit_snapshot", map[string]any{
		"account_id": fund.ID, "as_of": "2026-12-23", "source": "mcp",
		"cash_cents": 1_500_000, "transfer_cents": 500_000, "items": []map[string]any{},
	}, &submitted)
	snapshot, err = st.GetSnapshot(ctx, submitted.SnapshotID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.TransferCents != 500_000 {
		t.Fatalf("stored transfer = %d, want 500000", snapshot.TransferCents)
	}

	var history domain.History
	call(t, session, "get_history", map[string]any{}, &history)
	if len(history.Points) != 2 {
		t.Fatalf("points = %+v", history.Points)
	}
	last := history.Points[1]
	if last.TransferCents != 500_000 || last.MarketChangeCents == nil || *last.MarketChangeCents != 0 {
		t.Fatalf("last point = %+v", last)
	}
	if last.ComparableChangeCents == nil || *last.ComparableChangeCents != 500_000 {
		t.Fatalf("comparable change = %+v", last)
	}

	var explanation domain.ChangeExplanation
	call(t, session, "explain_change", map[string]any{"from": "2026-12-15", "to": "2026-12-23"}, &explanation)
	if explanation.TransferCents != 500_000 || explanation.MarketChangeCents != 0 {
		t.Fatalf("explanation = %+v", explanation)
	}
	found := false
	for _, account := range explanation.Accounts {
		if account.AccountID != fund.ID {
			continue
		}
		found = true
		if account.TransferCents != 500_000 || account.MarketChangeCents != 0 {
			t.Fatalf("account = %+v", account)
		}
	}
	if !found {
		t.Fatalf("receiver missing from accounts: %+v", explanation.Accounts)
	}
}
