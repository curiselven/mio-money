package domain_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

func pendingCashSnapshot(t *testing.T, svc *domain.Service, accountID, asOf string, cents int64) domain.SubmitResult {
	t.Helper()
	result, err := svc.Submit(context.Background(), domain.SubmitInput{
		AccountID: accountID,
		AsOf:      asOf,
		Source:    domain.SourceMCP,
		CashCents: int64p(cents),
		Items:     []domain.Item{},
	})
	if err != nil {
		t.Fatalf("submit snapshot: %v", err)
	}
	if result.Status != domain.StatusPending {
		t.Fatalf("submit status = %s, want pending", result.Status)
	}
	return *result
}

func cashAccount(t *testing.T, svc *domain.Service, name string) *domain.Account {
	t.Helper()
	account, err := svc.UpsertAccount(context.Background(), domain.UpsertAccountInput{Name: name, Type: domain.AccountCash})
	if err != nil {
		t.Fatalf("create account: %v", err)
	}
	return account
}

func auditCount(t *testing.T, st *store.Store, snapshotID, action string) int {
	t.Helper()
	entries, err := st.ListAudit(context.Background(), snapshotID)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	count := 0
	for _, entry := range entries {
		if entry.Action == action {
			count++
		}
	}
	return count
}

// A caller that ignores the submit response can confirm an already confirmed
// snapshot. That call must succeed and leave the snapshot unchanged.
func TestConfirmTwiceSucceeds(t *testing.T) {
	ctx := context.Background()
	svc, st := newTestServiceAndStore(t)
	account := cashAccount(t, svc, "示例现金")
	pending := pendingCashSnapshot(t, svc, account.ID, "2026-12-13", 12_345)

	first, err := svc.Confirm(ctx, pending.SnapshotID)
	if err != nil {
		t.Fatalf("first confirm: %v", err)
	}
	if first.Status != domain.StatusConfirmed || first.Outcome != domain.OutcomeConfirmed {
		t.Fatalf("first result = %+v", first)
	}
	if first.ConfirmedAt == nil {
		t.Fatal("confirmed_at is nil after confirm")
	}

	second, err := svc.Confirm(ctx, pending.SnapshotID)
	if err != nil {
		t.Fatalf("second confirm of a confirmed snapshot: %v", err)
	}
	if second.Status != domain.StatusConfirmed || second.Outcome != domain.OutcomeAlreadyConfirmed {
		t.Fatalf("second result = %+v", second)
	}
	if second.ConfirmedAt == nil || !second.ConfirmedAt.Equal(*first.ConfirmedAt) {
		t.Fatalf("confirmed_at changed: %v then %v", first.ConfirmedAt, second.ConfirmedAt)
	}
	if got := auditCount(t, st, pending.SnapshotID, "confirm"); got != 1 {
		t.Fatalf("confirm audit entries = %d, want 1", got)
	}
}

// Repeating a reject on an already rejected snapshot must succeed and leave
// the snapshot unchanged.
func TestRejectTwiceSucceeds(t *testing.T) {
	ctx := context.Background()
	svc, st := newTestServiceAndStore(t)
	account := cashAccount(t, svc, "示例现金")
	pending := pendingCashSnapshot(t, svc, account.ID, "2026-12-13", 12_345)

	first, err := svc.Reject(ctx, pending.SnapshotID, "录错了")
	if err != nil {
		t.Fatalf("first reject: %v", err)
	}
	if first.Status != domain.StatusRejected || first.Outcome != domain.OutcomeRejected {
		t.Fatalf("first result = %+v", first)
	}

	second, err := svc.Reject(ctx, pending.SnapshotID, "录错了")
	if err != nil {
		t.Fatalf("second reject of a rejected snapshot: %v", err)
	}
	if second.Status != domain.StatusRejected || second.Outcome != domain.OutcomeAlreadyRejected {
		t.Fatalf("second result = %+v", second)
	}
	if got := auditCount(t, st, pending.SnapshotID, "reject"); got != 1 {
		t.Fatalf("reject audit entries = %d, want 1", got)
	}
}

func TestConfirmAndRejectExplainTerminalStates(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)
	account := cashAccount(t, svc, "示例现金")

	// Rejected snapshots cannot be confirmed.
	rejected := pendingCashSnapshot(t, svc, account.ID, "2026-12-01", 10_000)
	if _, err := svc.Reject(ctx, rejected.SnapshotID, "录错了"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Confirm(ctx, rejected.SnapshotID); err == nil ||
		!strings.Contains(err.Error(), "rejected") || !strings.Contains(err.Error(), "Submit a new snapshot") {
		t.Fatalf("confirm rejected error = %v", err)
	}

	// Confirmed snapshots cannot be rejected. The message points at undo.
	confirmed := pendingCashSnapshot(t, svc, account.ID, "2026-12-02", 11_000)
	if _, err := svc.Confirm(ctx, confirmed.SnapshotID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Reject(ctx, confirmed.SnapshotID, "录错了"); err == nil ||
		!strings.Contains(err.Error(), "confirmed") || !strings.Contains(err.Error(), "undo_snapshot") {
		t.Fatalf("reject confirmed error = %v", err)
	}

	// Undone snapshots cannot be confirmed or rejected again.
	undone := pendingCashSnapshot(t, svc, account.ID, "2026-12-03", 12_000)
	if _, err := svc.Confirm(ctx, undone.SnapshotID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Undo(ctx, account.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Confirm(ctx, undone.SnapshotID); err == nil ||
		!strings.Contains(err.Error(), "undone") || !strings.Contains(err.Error(), "Submit a new snapshot") {
		t.Fatalf("confirm undone error = %v", err)
	}
	if _, err := svc.Reject(ctx, undone.SnapshotID, "录错了"); err == nil ||
		!strings.Contains(err.Error(), "undone") || !strings.Contains(err.Error(), "Submit a new snapshot") {
		t.Fatalf("reject undone error = %v", err)
	}
}

// Idempotency must not hide a missing snapshot.
func TestConfirmUnknownSnapshotFails(t *testing.T) {
	svc := newTestService(t)
	_, err := svc.Confirm(context.Background(), "snp_missing")
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("confirm unknown snapshot error = %v, want ErrNotFound", err)
	}
}

func TestRejectUnknownSnapshotFails(t *testing.T) {
	svc := newTestService(t)
	_, err := svc.Reject(context.Background(), "snp_missing", "录错了")
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("reject unknown snapshot error = %v, want ErrNotFound", err)
	}
}
