package mcp_test

import (
	"context"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/curiselven/mio-money/internal/domain"
	mioserver "github.com/curiselven/mio-money/internal/mcp"
	"github.com/curiselven/mio-money/internal/store"
)

// snapshotActionResult mirrors the JSON returned by confirm_snapshot and
// reject_snapshot: every Snapshot field at the top level plus outcome.
type snapshotActionResult struct {
	domain.Snapshot
	Outcome domain.SnapshotOutcome `json:"outcome"`
}

func TestConfirmAndRejectAreIdempotentOverMCP(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:mcp_confirm_idempotent?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetConfirmLargeChanges(ctx, true); err != nil {
		t.Fatal(err)
	}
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

	var account domain.Account
	call(t, session, "upsert_account", map[string]any{"name": "示例现金", "type": "cash"}, &account)
	submit := func(asOf string, cents int64) domain.SubmitResult {
		t.Helper()
		var submitted domain.SubmitResult
		call(t, session, "submit_snapshot", map[string]any{
			"account_id": account.ID,
			"as_of":      asOf,
			"source":     "mcp",
			"cash_cents": cents,
			"items":      []any{},
		}, &submitted)
		return submitted
	}

	confirmed := submit("2026-12-13", 12_345)
	var first snapshotActionResult
	call(t, session, "confirm_snapshot", map[string]any{"snapshot_id": confirmed.SnapshotID}, &first)
	if first.Status != domain.StatusConfirmed || first.Outcome != domain.OutcomeConfirmed {
		t.Fatalf("first confirm = %+v", first)
	}
	if first.ID != confirmed.SnapshotID || first.AccountID != account.ID ||
		first.CashCents == nil || *first.CashCents != 12_345 || first.ConfirmedAt == nil {
		t.Fatalf("existing snapshot fields missing from result: %+v", first)
	}

	var again snapshotActionResult
	call(t, session, "confirm_snapshot", map[string]any{"snapshot_id": confirmed.SnapshotID}, &again)
	if again.Status != domain.StatusConfirmed || again.Outcome != domain.OutcomeAlreadyConfirmed {
		t.Fatalf("second confirm = %+v", again)
	}
	if again.ConfirmedAt == nil || !again.ConfirmedAt.Equal(*first.ConfirmedAt) {
		t.Fatalf("confirmed_at changed: %v then %v", first.ConfirmedAt, again.ConfirmedAt)
	}

	rejected := submit("2026-12-14", 13_000)
	var rejectFirst snapshotActionResult
	call(t, session, "reject_snapshot", map[string]any{"snapshot_id": rejected.SnapshotID, "reason": "录错了"}, &rejectFirst)
	if rejectFirst.Status != domain.StatusRejected || rejectFirst.Outcome != domain.OutcomeRejected {
		t.Fatalf("first reject = %+v", rejectFirst)
	}
	var rejectAgain snapshotActionResult
	call(t, session, "reject_snapshot", map[string]any{"snapshot_id": rejected.SnapshotID, "reason": "录错了"}, &rejectAgain)
	if rejectAgain.Status != domain.StatusRejected || rejectAgain.Outcome != domain.OutcomeAlreadyRejected {
		t.Fatalf("second reject = %+v", rejectAgain)
	}
}

func TestConfirmSnapshotAnomalyStillBlocksOverMCP(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:mcp_confirm_anomaly?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetConfirmLargeChanges(ctx, true); err != nil {
		t.Fatal(err)
	}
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

	var account domain.Account
	call(t, session, "upsert_account", map[string]any{"name": "示例现金", "type": "cash"}, &account)
	var first domain.SubmitResult
	call(t, session, "submit_snapshot", map[string]any{
		"account_id": account.ID, "as_of": "2026-12-01", "source": "mcp", "cash_cents": 100_000, "items": []any{},
	}, &first)
	call(t, session, "confirm_snapshot", map[string]any{"snapshot_id": first.SnapshotID}, &snapshotActionResult{})

	var large domain.SubmitResult
	call(t, session, "submit_snapshot", map[string]any{
		"account_id": account.ID, "as_of": "2026-12-02", "source": "mcp", "cash_cents": 150_000, "items": []any{},
	}, &large)
	result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "confirm_snapshot", Arguments: map[string]any{"snapshot_id": large.SnapshotID}})
	if err != nil {
		t.Fatalf("confirm call: %v", err)
	}
	if !result.IsError {
		t.Fatal("anomalous confirmation must fail over MCP")
	}
}
