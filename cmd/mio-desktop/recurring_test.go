package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

func newRecurringDesktopFixture(t *testing.T) (*domain.Service, *store.Store, *RecurringService) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "recurring-desktop.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SetConfirmLargeChanges(ctx, false); err != nil {
		t.Fatal(err)
	}
	svc := domain.NewService(st, 0.2)
	return svc, st, NewRecurringService(svc)
}

// 防止桌面周期计划服务绕过领域规则，或列表、启停、跳过、撤销、删除行为不一致。
func TestRecurringServiceRoundTrip(t *testing.T) {
	ctx := context.Background()
	svc, st, recurring := newRecurringDesktopFixture(t)
	accounts := NewAccountService(svc, st)
	bank, err := accounts.SaveAccount(AccountFormInput{Name: "示例招行", Type: domain.AccountCash, Currency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	fund, err := accounts.SaveAccount(AccountFormInput{Name: "示例公积金", Type: domain.AccountCash, Currency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	currentMonth := now.Format("2006-01")
	baseDate := now.AddDate(0, -1, 0).Format("2006-01") + "-01"
	cash := int64(5_000_000)
	for _, account := range []*domain.Account{bank, fund} {
		if _, err := svc.Submit(ctx, domain.SubmitInput{
			AccountID: account.ID, AsOf: baseDate, Source: domain.SourceManual, CashCents: &cash,
		}); err != nil {
			t.Fatal(err)
		}
	}
	deposit, err := recurring.Save(RecurringPlanFormInput{
		Name: "公积金缴存", Kind: "deposit", ToAccountID: fund.ID,
		AmountCents: 425_000, DayOfMonth: 1, StartMonth: currentMonth, Note: "每月缴存",
	})
	if err != nil {
		t.Fatal(err)
	}
	transfer, err := recurring.Save(RecurringPlanFormInput{
		Name: "招行转公积金", Kind: "transfer", FromAccountID: bank.ID, ToAccountID: fund.ID,
		AmountCents: 100_000, DayOfMonth: 1, StartMonth: currentMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	edited, err := recurring.Save(RecurringPlanFormInput{
		ID: deposit.ID, Name: "公积金缴存新版", Kind: "deposit", ToAccountID: fund.ID,
		AmountCents: 500_000, DayOfMonth: 2, StartMonth: currentMonth, Note: "调高",
	})
	if err != nil || edited.Name != "公积金缴存新版" || edited.AmountCents != 500_000 || edited.DayOfMonth != 2 {
		t.Fatalf("edited = %+v, %v", edited, err)
	}
	if _, err := recurring.Save(RecurringPlanFormInput{
		Name: "坏计划", Kind: "deposit", FromAccountID: bank.ID, ToAccountID: fund.ID,
		AmountCents: 100, DayOfMonth: 1, StartMonth: currentMonth,
	}); err == nil || !strings.Contains(err.Error(), "from_account_id") {
		t.Fatalf("invalid deposit error = %v", err)
	}
	plans, err := recurring.List()
	if err != nil || len(plans) != 2 {
		t.Fatalf("plans = %+v, %v", plans, err)
	}
	if _, err := svc.SyncRecurringPlans(ctx, now.Format("2006-01-02")); err != nil {
		t.Fatal(err)
	}
	runs, err := recurring.Runs("", 20)
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
	for _, run := range runs {
		if run.Status != domain.RunConfirmed || run.Month != currentMonth {
			t.Fatalf("run = %+v", run)
		}
	}
	if _, err := recurring.SetActive(transfer.ID, false); err != nil {
		t.Fatal(err)
	}
	plans, err = recurring.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, plan := range plans {
		if plan.ID == transfer.ID && (plan.Active || plan.LastRunStatus != domain.RunConfirmed) {
			t.Fatalf("paused plan = %+v", plan)
		}
	}
	skipPlan, err := recurring.Save(RecurringPlanFormInput{
		Name: "本月跳过", Kind: "deposit", ToAccountID: fund.ID,
		AmountCents: 1_000, DayOfMonth: 1, StartMonth: currentMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	skipped, err := recurring.SkipMonth(skipPlan.ID, currentMonth)
	if err != nil || skipped.Status != domain.RunSkipped {
		t.Fatalf("skipped = %+v, %v", skipped, err)
	}
	depositRunID := ""
	for _, run := range runs {
		if run.PlanID == deposit.ID {
			depositRunID = run.ID
		}
	}
	undone, err := recurring.UndoRun(depositRunID)
	if err != nil || undone.Status != domain.RunUndone {
		t.Fatalf("undone = %+v, %v", undone, err)
	}
	if err := recurring.Delete(skipPlan.ID); err != nil {
		t.Fatal(err)
	}
	if err := recurring.Delete(skipPlan.ID); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("second delete error = %v", err)
	}
}

// 防止桌面端周期检查只跑一次或没有按时触发。
func TestRecurringSyncLoopRunsPeriodically(t *testing.T) {
	ctx := context.Background()
	svc, st, _ := newRecurringDesktopFixture(t)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例公积金", Type: domain.AccountCash})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	currentMonth := now.Format("2006-01")
	baseDate := now.AddDate(0, -1, 0).Format("2006-01") + "-01"
	cash := int64(100_000)
	if _, err := svc.Submit(ctx, domain.SubmitInput{
		AccountID: account.ID, AsOf: baseDate, Source: domain.SourceManual, CashCents: &cash,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateRecurringPlan(ctx, domain.CreateRecurringPlanInput{
		Name: "公积金缴存", Kind: domain.PlanKindDeposit, ToAccountID: account.ID,
		AmountCents: 10_000, DayOfMonth: 1, StartMonth: currentMonth,
	}); err != nil {
		t.Fatal(err)
	}
	loopCtx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		startRecurringSyncLoop(loopCtx, 10*time.Millisecond, svc)
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		snapshot, err := st.LastConfirmedBefore(ctx, account.ID, "")
		if err != nil {
			t.Fatal(err)
		}
		if snapshot != nil && snapshot.AsOf == currentMonth+"-01" && snapshot.TransferCents == 10_000 {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatalf("loop did not generate due plan, latest = %+v", snapshot)
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("recurring sync loop did not stop after cancel")
	}
}
