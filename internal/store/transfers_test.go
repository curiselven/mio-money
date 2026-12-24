package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
)

// 防止基础快照在读取后被并发更新时仍按旧余额写入转账。
func TestInsertTransferRejectsChangedBase(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "transfers.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UTC()
	for _, account := range []*domain.Account{
		{ID: "acc_a", Name: "示例转出", Type: domain.AccountCash, Currency: "CNY", CreatedAt: now, UpdatedAt: now},
		{ID: "acc_b", Name: "示例转入", Type: domain.AccountCash, Currency: "CNY", CreatedAt: now, UpdatedAt: now},
	} {
		if err := st.UpsertAccount(ctx, account); err != nil {
			t.Fatal(err)
		}
	}
	baseA := &domain.Snapshot{
		ID: "snp_base_a", AccountID: "acc_a", AsOf: "2026-12-22", Status: domain.StatusConfirmed,
		Source: domain.SourceManual, Currency: "CNY", CashCents: ptrInt64(100_000), CreatedAt: now, ConfirmedAt: &now,
	}
	baseB := &domain.Snapshot{
		ID: "snp_base_b", AccountID: "acc_b", AsOf: "2026-12-22", Status: domain.StatusConfirmed,
		Source: domain.SourceManual, Currency: "CNY", CashCents: ptrInt64(50_000), CreatedAt: now, ConfirmedAt: &now,
	}
	for _, sn := range []*domain.Snapshot{baseA, baseB} {
		if err := st.InsertSnapshot(ctx, sn); err != nil {
			t.Fatal(err)
		}
	}
	newerAt := now.Add(time.Minute)
	if err := st.InsertSnapshot(ctx, &domain.Snapshot{
		ID: "snp_newer_a", AccountID: "acc_a", AsOf: "2026-12-23", Status: domain.StatusConfirmed,
		Source: domain.SourceManual, Currency: "CNY", CashCents: ptrInt64(90_000), CreatedAt: newerAt, ConfirmedAt: &newerAt,
	}); err != nil {
		t.Fatal(err)
	}
	fromCash, toCash := int64(90_000), int64(60_000)
	fromSnap := &domain.Snapshot{
		ID: "snp_trf_from", AccountID: "acc_a", AsOf: "2026-12-23", Status: domain.StatusConfirmed,
		Source: domain.SourceManual, Currency: "CNY", CashCents: &fromCash, TransferCents: -10_000, CreatedAt: newerAt, ConfirmedAt: &newerAt,
	}
	toSnap := &domain.Snapshot{
		ID: "snp_trf_to", AccountID: "acc_b", AsOf: "2026-12-23", Status: domain.StatusConfirmed,
		Source: domain.SourceManual, Currency: "CNY", CashCents: &toCash, TransferCents: 10_000, CreatedAt: newerAt, ConfirmedAt: &newerAt,
	}
	transfer := &domain.Transfer{
		ID: "trf_conflict", AsOf: "2026-12-23", FromAccountID: "acc_a", ToAccountID: "acc_b",
		AmountCents: 10_000, Status: domain.TransferConfirmed,
		FromSnapshotID: fromSnap.ID, ToSnapshotID: toSnap.ID, CreatedAt: newerAt,
	}
	err = st.InsertTransfer(ctx, transfer, fromSnap, toSnap, baseA.ID, baseB.ID, nil)
	if !errors.Is(err, domain.ErrTransferConflict) {
		t.Fatalf("error = %v, want ErrTransferConflict", err)
	}
	if _, err := st.GetSnapshot(ctx, fromSnap.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("snapshot written despite conflict: %v", err)
	}
	if list, err := st.ListTransfers(ctx, 10); err != nil || len(list) != 0 {
		t.Fatalf("transfers written despite conflict: %+v, %v", list, err)
	}
}
