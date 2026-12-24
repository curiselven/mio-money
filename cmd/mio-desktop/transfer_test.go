package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

// 防止桌面端内部转账服务绕过领域规则，或总览账户行拿不到转账来源说明。
func TestTransferServiceAndOverviewSourceNote(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "transfer.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetConfirmLargeChanges(ctx, false); err != nil {
		t.Fatal(err)
	}
	svc := domain.NewService(st, 0.2)
	accounts := NewAccountService(svc, st)
	transfers := NewTransferService(svc)
	overview := NewOverviewService(svc)

	bank, err := accounts.SaveAccount(AccountFormInput{Name: "示例银行现金", Type: domain.AccountCash, Currency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	fund, err := accounts.SaveAccount(AccountFormInput{Name: "示例投顾现金", Type: domain.AccountCash, Currency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	cash := int64(100_000)
	for _, account := range []*domain.Account{bank, fund} {
		if _, err := svc.Submit(ctx, domain.SubmitInput{
			AccountID: account.ID, AsOf: "2026-12-22", Source: domain.SourceManual, CashCents: &cash,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := transfers.Create(bank.ID, bank.ID, 1_000, "2026-12-23", ""); err == nil || !strings.Contains(err.Error(), "不能相同") {
		t.Fatalf("same account error = %v", err)
	}
	created, err := transfers.Create(bank.ID, fund.ID, 20_000, "2026-12-23", "虚构调拨")
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != domain.TransferConfirmed || created.FromSnapshot.CashCents == nil ||
		*created.FromSnapshot.CashCents != 80_000 || created.ToSnapshot.CashCents == nil ||
		*created.ToSnapshot.CashCents != 120_000 {
		t.Fatalf("created = %+v", created)
	}
	list, err := transfers.List(20)
	if err != nil || len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("list = %+v, %v", list, err)
	}
	page, err := overview.Get("")
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]OverviewAccount{}
	for _, account := range page.Accounts {
		byID[account.AccountID] = account
	}
	if byID[bank.ID].TransferCents != -20_000 || !strings.Contains(byID[bank.ID].SourceNote, "内部转账") ||
		!strings.Contains(byID[bank.ID].SourceNote, fund.Name) || !strings.Contains(byID[bank.ID].SourceNote, "虚构调拨") ||
		byID[fund.ID].TransferCents != 20_000 || !strings.Contains(byID[fund.ID].SourceNote, bank.Name) {
		t.Fatalf("overview accounts = %+v / %+v", byID[bank.ID], byID[fund.ID])
	}
	undone, err := transfers.Undo(created.ID)
	if err != nil || undone.Status != domain.TransferUndone || undone.UndoneAt == nil {
		t.Fatalf("undo = %+v, %v", undone, err)
	}
	page, err = overview.Get("")
	if err != nil {
		t.Fatal(err)
	}
	for _, account := range page.Accounts {
		if account.AccountID == bank.ID || account.AccountID == fund.ID {
			if account.TransferCents != 0 || account.SourceNote != "" || account.ValueCents != 100_000 {
				t.Fatalf("overview after undo = %+v", account)
			}
		}
	}
}
