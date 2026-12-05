package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

func openSnapshotStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "mio.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func insertSnapshotFixture(t *testing.T, st *store.Store, accountID, snapshotID string, status domain.SnapshotStatus, confirmedAt *time.Time) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	if err := st.UpsertAccount(ctx, &domain.Account{
		ID: accountID, Name: "虚构账户 " + accountID, Type: domain.AccountCash,
		Currency: "CNY", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("upsert account: %v", err)
	}
	if err := st.InsertSnapshot(ctx, &domain.Snapshot{
		ID: snapshotID, AccountID: accountID, AsOf: "2026-11-01",
		Status: status, Source: domain.SourceManual, Currency: "CNY",
		CreatedAt: now, ConfirmedAt: confirmedAt,
	}); err != nil {
		t.Fatalf("insert snapshot %s: %v", snapshotID, err)
	}
}

func TestTransitionSnapshotRequiresExpectedStatus(t *testing.T) {
	ctx := context.Background()
	st := openSnapshotStore(t)
	insertSnapshotFixture(t, st, "acc_transition", "snp_transition", domain.StatusPending, nil)
	confirmedAt := time.Now().UTC()

	if ok, err := st.TransitionSnapshot(ctx, "snp_transition", domain.StatusRejected, domain.StatusConfirmed, &confirmedAt); err != nil || ok {
		t.Fatalf("wrong-status transition = %v, err=%v; want false, nil", ok, err)
	}
	pending, err := st.GetSnapshot(ctx, "snp_transition")
	if err != nil {
		t.Fatalf("get snapshot: %v", err)
	}
	if pending.Status != domain.StatusPending || pending.ConfirmedAt != nil {
		t.Fatalf("after wrong-status transition = %s, confirmed_at=%v; want pending, nil", pending.Status, pending.ConfirmedAt)
	}

	if ok, err := st.TransitionSnapshot(ctx, "snp_transition", domain.StatusPending, domain.StatusConfirmed, &confirmedAt); err != nil || !ok {
		t.Fatalf("pending transition = %v, err=%v; want true, nil", ok, err)
	}
	confirmed, err := st.GetSnapshot(ctx, "snp_transition")
	if err != nil {
		t.Fatalf("get snapshot: %v", err)
	}
	if confirmed.Status != domain.StatusConfirmed || confirmed.ConfirmedAt == nil || !confirmed.ConfirmedAt.Equal(confirmedAt) {
		t.Fatalf("after pending transition = %s, confirmed_at=%v; want confirmed, %v", confirmed.Status, confirmed.ConfirmedAt, confirmedAt)
	}

	if ok, err := st.TransitionSnapshot(ctx, "snp_transition", domain.StatusPending, domain.StatusConfirmed, &confirmedAt); err != nil || ok {
		t.Fatalf("repeated transition = %v, err=%v; want false, nil", ok, err)
	}
	if ok, err := st.TransitionSnapshot(ctx, "snp_missing", domain.StatusPending, domain.StatusConfirmed, nil); err != nil || ok {
		t.Fatalf("missing snapshot transition = %v, err=%v; want false, nil", ok, err)
	}
}

func TestUndoSnapshotIfCurrentOnlyUndoesCurrent(t *testing.T) {
	ctx := context.Background()
	st := openSnapshotStore(t)
	now := time.Now().UTC()
	olderAt := now.Add(-2 * time.Hour)
	newerAt := now.Add(-1 * time.Hour)
	insertSnapshotFixture(t, st, "acc_undo", "snp_undo_older", domain.StatusConfirmed, &olderAt)
	insertSnapshotFixture(t, st, "acc_undo", "snp_undo_newer", domain.StatusConfirmed, &newerAt)

	if ok, err := st.UndoSnapshotIfCurrent(ctx, "acc_undo", "snp_undo_older"); err != nil || ok {
		t.Fatalf("undo non-current = %v, err=%v; want false, nil", ok, err)
	}
	older, err := st.GetSnapshot(ctx, "snp_undo_older")
	if err != nil {
		t.Fatalf("get older snapshot: %v", err)
	}
	newer, err := st.GetSnapshot(ctx, "snp_undo_newer")
	if err != nil {
		t.Fatalf("get newer snapshot: %v", err)
	}
	if older.Status != domain.StatusConfirmed || newer.Status != domain.StatusConfirmed {
		t.Fatalf("after rejected undo = %s, %s; want confirmed, confirmed", older.Status, newer.Status)
	}

	if ok, err := st.UndoSnapshotIfCurrent(ctx, "acc_undo", "snp_undo_newer"); err != nil || !ok {
		t.Fatalf("undo current = %v, err=%v; want true, nil", ok, err)
	}
	newer, err = st.GetSnapshot(ctx, "snp_undo_newer")
	if err != nil {
		t.Fatalf("get newer snapshot: %v", err)
	}
	if newer.Status != domain.StatusUndone || newer.ConfirmedAt == nil || !newer.ConfirmedAt.Equal(newerAt) {
		t.Fatalf("after undo = %s, confirmed_at=%v; want undone, %v", newer.Status, newer.ConfirmedAt, newerAt)
	}

	if ok, err := st.UndoSnapshotIfCurrent(ctx, "acc_undo", "snp_undo_newer"); err != nil || ok {
		t.Fatalf("repeated undo = %v, err=%v; want false, nil", ok, err)
	}
}
