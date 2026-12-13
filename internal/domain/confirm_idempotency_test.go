package domain_test

import (
	"context"
	"errors"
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

// A caller that ignores the submit response can confirm an already confirmed
// snapshot. That call must succeed instead of reporting a false error.
func TestConfirmTwiceSucceeds(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例现金", Type: domain.AccountCash})
	if err != nil {
		t.Fatal(err)
	}
	pending := pendingCashSnapshot(t, svc, account.ID, "2026-12-13", 12_345)

	if _, err := svc.Confirm(ctx, pending.SnapshotID); err != nil {
		t.Fatalf("first confirm: %v", err)
	}
	if _, err := svc.Confirm(ctx, pending.SnapshotID); err != nil {
		t.Fatalf("second confirm of a confirmed snapshot: %v", err)
	}
}

// Repeating a reject on an already rejected snapshot must also succeed.
func TestRejectTwiceSucceeds(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例现金", Type: domain.AccountCash})
	if err != nil {
		t.Fatal(err)
	}
	pending := pendingCashSnapshot(t, svc, account.ID, "2026-12-13", 12_345)

	if _, err := svc.Reject(ctx, pending.SnapshotID, "录错了"); err != nil {
		t.Fatalf("first reject: %v", err)
	}
	if _, err := svc.Reject(ctx, pending.SnapshotID, "录错了"); err != nil {
		t.Fatalf("second reject of a rejected snapshot: %v", err)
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
