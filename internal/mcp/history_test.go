package mcp_test

import (
	"context"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/curiselven/mio-money/internal/domain"
	mioserver "github.com/curiselven/mio-money/internal/mcp"
	"github.com/curiselven/mio-money/internal/store"
)

// 防止 get_history 漏掉新账户入账字段，或 get_data_health 默认阈值退回 30 天。
func TestMCPHistoryOnboardingAndHealthDefault(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:mcp_history_onboarding?mode=memory&cache=shared")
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

	var existing, added domain.Account
	call(t, session, "upsert_account", map[string]any{"name": "示例现金", "type": "cash"}, &existing)
	call(t, session, "upsert_account", map[string]any{"name": "示例补录账户", "type": "other"}, &added)
	call(t, session, "submit_snapshot", map[string]any{
		"account_id": existing.ID, "as_of": "2026-11-01", "source": "mcp", "cash_cents": 100_000, "items": []map[string]any{},
	}, &domain.SubmitResult{})
	call(t, session, "submit_snapshot", map[string]any{
		"account_id": existing.ID, "as_of": "2026-11-02", "source": "mcp", "cash_cents": 110_000, "items": []map[string]any{},
	}, &domain.SubmitResult{})
	call(t, session, "submit_snapshot", map[string]any{
		"account_id": added.ID, "as_of": "2026-11-02", "source": "mcp", "cash_cents": 500_000, "items": []map[string]any{},
	}, &domain.SubmitResult{})

	var history domain.History
	call(t, session, "get_history", map[string]any{}, &history)
	if len(history.Points) != 2 {
		t.Fatalf("points = %+v", history.Points)
	}
	if history.Points[0].ValueCents != 100_000 || history.Points[0].OnboardingCents != 100_000 ||
		history.Points[0].ComparableChangeCents != nil {
		t.Fatalf("first point = %+v", history.Points[0])
	}
	second := history.Points[1]
	if second.ValueCents != 610_000 || second.OnboardingCents != 500_000 ||
		second.ComparableChangeCents == nil || *second.ComparableChangeCents != 10_000 {
		t.Fatalf("second point = %+v", second)
	}

	var health domain.DataHealth
	call(t, session, "get_data_health", map[string]any{}, &health)
	if health.StaleAfterDays != 14 {
		t.Fatalf("default stale_after_days = %d, want 14", health.StaleAfterDays)
	}
}
