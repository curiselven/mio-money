package domain_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

func int64pRecurring(v int64) *int64 { return &v }

func requirePlan(t *testing.T, svc *domain.Service, in domain.CreateRecurringPlanInput) *domain.RecurringPlan {
	t.Helper()
	plan, err := svc.CreateRecurringPlan(context.Background(), in)
	if err != nil {
		t.Fatalf("create recurring plan %s: %v", in.Name, err)
	}
	return plan
}

func requireSync(t *testing.T, svc *domain.Service, today string) *domain.RecurringSyncResult {
	t.Helper()
	result, err := svc.SyncRecurringPlans(context.Background(), today)
	if err != nil {
		t.Fatalf("sync recurring plans %s: %v", today, err)
	}
	return result
}

func setPlanActive(t *testing.T, svc *domain.Service, id string, active bool) *domain.RecurringPlan {
	t.Helper()
	plan, err := svc.UpdateRecurringPlan(context.Background(), domain.UpdateRecurringPlanInput{PlanID: id, Active: &active})
	if err != nil {
		t.Fatalf("set active %v: %v", active, err)
	}
	return plan
}

func newRecurringService(t *testing.T) (*domain.Service, *store.Store) {
	t.Helper()
	svc, st := newTestServiceAndStore(t)
	if err := st.SetConfirmLargeChanges(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	return svc, st
}

func latestSnapshot(t *testing.T, st *store.Store, accountID string) *domain.Snapshot {
	t.Helper()
	snapshot, err := st.LastConfirmedBefore(context.Background(), accountID, "")
	if err != nil {
		t.Fatalf("latest snapshot %s: %v", accountID, err)
	}
	if snapshot == nil {
		t.Fatalf("account %s has no confirmed snapshot", accountID)
	}
	return snapshot
}

// 防止招行 → 有知有行三只同日生成时只记一笔、比例失衡、招行 transfer_cents
// 方向写反或净资产跳动；也验证重跑不重复。
func TestRecurringTransferPlansCascadeSameDayAndAreIdempotent(t *testing.T) {
	svc, st := newRecurringService(t)
	ctx := context.Background()
	bank := newChangeAccount(t, svc, "示例招行", domain.AccountCash, "")
	parent := newChangeAccount(t, svc, "示例有知有行", domain.AccountFund, "")
	wenqian := newChildAccount(t, svc, parent.ID, "示例稳钱")
	changqian := newChildAccount(t, svc, parent.ID, "示例长钱")
	haiwai := newChildAccount(t, svc, parent.ID, "示例海外长钱")
	submitChangeSnapshot(t, svc, bank.ID, "2026-11-01", int64pRecurring(10_000_000), nil)
	submitChangeSnapshot(t, svc, wenqian.ID, "2026-11-01", nil, []domain.Item{
		{Name: "虚构稳钱甲", Code: "000101", MarketValueCents: 6_000_000},
		{Name: "虚构稳钱乙", Code: "000102", MarketValueCents: 4_000_000},
	})
	submitChangeSnapshot(t, svc, changqian.ID, "2026-11-01", nil, []domain.Item{
		{Name: "虚构长钱甲", Code: "000201", MarketValueCents: 8_000_000},
		{Name: "虚构长钱乙", Code: "000202", MarketValueCents: 2_000_000},
	})
	submitChangeSnapshot(t, svc, haiwai.ID, "2026-11-01", nil, []domain.Item{
		{Name: "虚构海外甲", Code: "000301", MarketValueCents: 5_000_000},
		{Name: "虚构海外乙", Code: "000302", MarketValueCents: 5_000_000},
	})
	plans := []*domain.RecurringPlan{
		requirePlan(t, svc, domain.CreateRecurringPlanInput{Name: "稳钱", Kind: domain.PlanKindTransfer, FromAccountID: bank.ID, ToAccountID: wenqian.ID, AmountCents: 200_000, DayOfMonth: 20, StartMonth: "2026-12"}),
		requirePlan(t, svc, domain.CreateRecurringPlanInput{Name: "长钱", Kind: domain.PlanKindTransfer, FromAccountID: bank.ID, ToAccountID: changqian.ID, AmountCents: 200_000, DayOfMonth: 20, StartMonth: "2026-12"}),
		requirePlan(t, svc, domain.CreateRecurringPlanInput{Name: "海外长钱", Kind: domain.PlanKindTransfer, FromAccountID: bank.ID, ToAccountID: haiwai.ID, AmountCents: 100_000, DayOfMonth: 20, StartMonth: "2026-12"}),
	}

	result := requireSync(t, svc, "2026-12-20")
	if result.Generated != 3 || result.Confirmed != 3 || result.Pending != 0 || result.Skipped != 0 || result.Failed != 0 || len(result.Items) != 3 {
		t.Fatalf("sync = %+v", result)
	}
	for _, item := range result.Items {
		if item.Status != domain.RunConfirmed || item.AsOf != "2026-12-20" || item.TransferID == "" || item.RunID == "" {
			t.Fatalf("item = %+v", item)
		}
	}

	transfers, err := svc.ListTransfers(ctx, 20)
	if err != nil || len(transfers) != 3 {
		t.Fatalf("transfers = %+v, %v", transfers, err)
	}
	for _, transfer := range transfers {
		if transfer.Status != domain.TransferConfirmed || transfer.AsOf != "2026-12-20" ||
			!strings.HasPrefix(transfer.Note, "周期计划：") {
			t.Fatalf("transfer = %+v", transfer)
		}
	}
	// 招行同一账户同日三笔级联：最后一笔快照只记本笔 -1000，当天合计 -5000。
	bankHistory, err := svc.History(ctx, bank.ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	bankDay := historyPoint(t, bankHistory, "2026-12-20")
	if bankDay.ValueCents != 9_500_000 || bankDay.TransferCents != -500_000 ||
		bankDay.ComparableChangeCents == nil || *bankDay.ComparableChangeCents != -500_000 ||
		bankDay.MarketChangeCents == nil || *bankDay.MarketChangeCents != 0 {
		t.Fatalf("bank day = %+v", bankDay)
	}
	lastBank := latestSnapshot(t, st, bank.ID)
	if lastBank.TransferCents != -100_000 || lastBank.CashCents == nil || *lastBank.CashCents != 9_500_000 {
		t.Fatalf("last bank snapshot = %+v", lastBank)
	}
	expected := []struct {
		account *domain.Account
		amount  int64
		items   []int64
	}{
		{wenqian, 200_000, []int64{6_120_000, 4_080_000}},
		{changqian, 200_000, []int64{8_160_000, 2_040_000}},
		{haiwai, 100_000, []int64{5_050_000, 5_050_000}},
	}
	for _, want := range expected {
		history, err := svc.History(ctx, want.account.ID, "", "")
		if err != nil {
			t.Fatal(err)
		}
		day := historyPoint(t, history, "2026-12-20")
		if day.TransferCents != want.amount || day.MarketChangeCents == nil || *day.MarketChangeCents != 0 {
			t.Fatalf("%s day = %+v", want.account.Name, day)
		}
		snapshot := latestSnapshot(t, st, want.account.ID)
		if snapshot.TransferCents != want.amount || len(snapshot.Items) != len(want.items) {
			t.Fatalf("%s snapshot = %+v", want.account.Name, snapshot)
		}
		var sum int64
		for i, item := range snapshot.Items {
			sum += item.MarketValueCents
			if item.MarketValueCents != want.items[i] {
				t.Fatalf("%s item %d = %d, want %d", want.account.Name, i, item.MarketValueCents, want.items[i])
			}
		}
		if sum != day.ValueCents {
			t.Fatalf("%s items sum %d != value %d", want.account.Name, sum, day.ValueCents)
		}
	}
	explanation, err := svc.ExplainChange(ctx, "2026-11-01", "2026-12-20", false)
	if err != nil {
		t.Fatal(err)
	}
	if explanation.ChangeCents != 0 || explanation.TransferCents != 0 || explanation.MarketChangeCents != 0 {
		t.Fatalf("explanation = %+v", explanation)
	}
	runs, err := svc.ListRecurringRuns(ctx, "", 10)
	if err != nil || len(runs) != 3 {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
	planAmounts := map[string]int64{}
	for _, plan := range plans {
		planAmounts[plan.ID] = plan.AmountCents
	}
	for _, run := range runs {
		if run.Status != domain.RunConfirmed || run.Month != "2026-12" || run.AsOf != "2026-12-20" ||
			run.TransferID == "" || run.SnapshotID != "" || run.Kind != domain.PlanKindTransfer || run.AmountCents != planAmounts[run.PlanID] {
			t.Fatalf("run = %+v", run)
		}
	}

	again := requireSync(t, svc, "2026-12-20")
	if again.Generated != 0 || again.Skipped != 0 || again.Failed != 0 || len(again.Items) != 0 {
		t.Fatalf("second sync = %+v", again)
	}
	if transfers, err := svc.ListTransfers(ctx, 20); err != nil || len(transfers) != 3 {
		t.Fatalf("transfers after second sync = %+v, %v", transfers, err)
	}
	if runs, err := svc.ListRecurringRuns(ctx, "", 10); err != nil || len(runs) != 3 {
		t.Fatalf("runs after second sync = %+v, %v", runs, err)
	}
}

// 防止公积金缴存写成普通涨跌或把现金加到错的地方。
func TestRecurringDepositCashRecordsTransferCents(t *testing.T) {
	svc, st := newRecurringService(t)
	ctx := context.Background()
	fund := newChangeAccount(t, svc, "示例公积金", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, fund.ID, "2026-11-01", int64pRecurring(100_000), nil)
	plan := requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "公积金缴存", Kind: domain.PlanKindDeposit, ToAccountID: fund.ID,
		AmountCents: 425_000, DayOfMonth: 22, StartMonth: "2026-12", Note: "每月缴存",
	})
	result := requireSync(t, svc, "2026-12-22")
	if result.Generated != 1 || result.Confirmed != 1 || len(result.Items) != 1 || result.Items[0].SnapshotID == "" {
		t.Fatalf("sync = %+v", result)
	}
	snapshot := latestSnapshot(t, st, fund.ID)
	if snapshot.AsOf != "2026-12-22" || snapshot.Status != domain.StatusConfirmed ||
		snapshot.CashCents == nil || *snapshot.CashCents != 525_000 || snapshot.TransferCents != 425_000 ||
		snapshot.Source != domain.SourceManual || !strings.Contains(snapshot.SourceNote, "周期计划：公积金缴存") ||
		!strings.Contains(snapshot.SourceNote, "每月缴存") {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	explanation, err := svc.ExplainChange(ctx, "2026-11-01", "2026-12-22", false)
	if err != nil {
		t.Fatal(err)
	}
	if explanation.ChangeCents != 425_000 || explanation.TransferCents != 425_000 || explanation.MarketChangeCents != 0 {
		t.Fatalf("explanation = %+v", explanation)
	}
	history, err := svc.History(ctx, fund.ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	day := historyPoint(t, history, "2026-12-22")
	if day.TransferCents != 425_000 || day.MarketChangeCents == nil || *day.MarketChangeCents != 0 {
		t.Fatalf("day = %+v", day)
	}
	runs, err := svc.ListRecurringRuns(ctx, plan.ID, 10)
	if err != nil || len(runs) != 1 || runs[0].Status != domain.RunConfirmed || runs[0].SnapshotID != snapshot.ID ||
		runs[0].TransferID != "" || runs[0].Kind != domain.PlanKindDeposit || runs[0].AmountCents != 425_000 {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
	again := requireSync(t, svc, "2026-12-22")
	if again.Generated != 0 || len(again.Items) != 0 {
		t.Fatalf("second sync = %+v", again)
	}
}

// 防止比例持仓缴存丢分、尾差不对或合计不等于新总额。
func TestRecurringDepositProportionalItemsKeepsExactTotal(t *testing.T) {
	svc, st := newRecurringService(t)
	parent := newChangeAccount(t, svc, "示例投顾组合", domain.AccountFund, "")
	child := newChildAccount(t, svc, parent.ID, "示例稳钱")
	submitChangeSnapshot(t, svc, child.ID, "2026-11-01", nil, []domain.Item{
		{Name: "虚构甲", Code: "000401", MarketValueCents: 1},
		{Name: "虚构乙", Code: "000402", MarketValueCents: 1},
		{Name: "虚构丙", Code: "000403", MarketValueCents: 1},
	})
	requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "稳钱定投", Kind: domain.PlanKindDeposit, ToAccountID: child.ID,
		AmountCents: 2, DayOfMonth: 20, StartMonth: "2026-12",
	})
	result := requireSync(t, svc, "2026-12-20")
	if result.Generated != 1 || result.Confirmed != 1 {
		t.Fatalf("sync = %+v", result)
	}
	snapshot := latestSnapshot(t, st, child.ID)
	if snapshot.CashCents != nil || snapshot.TransferCents != 2 || len(snapshot.Items) != 3 {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	var total int64
	for _, item := range snapshot.Items {
		total += item.MarketValueCents
	}
	if total != 5 || snapshot.Items[0].MarketValueCents != 2 || snapshot.Items[1].MarketValueCents != 2 ||
		snapshot.Items[2].MarketValueCents != 1 {
		t.Fatalf("items = %+v (total %d)", snapshot.Items, total)
	}
}

// 防止带份额且没有现金的缴存反复重试或写出错误快照。
func TestRecurringDepositQuantityWithoutCashRecordsFailedRun(t *testing.T) {
	svc, st := newRecurringService(t)
	ctx := context.Background()
	account := newChangeAccount(t, svc, "示例股票账户", domain.AccountStock, "")
	submitChangeSnapshot(t, svc, account.ID, "2026-11-01", nil, []domain.Item{
		{Name: "虚构股票", Code: "600001", Quantity: "100", MarketValueCents: 100_000},
	})
	plan := requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "股票定投", Kind: domain.PlanKindDeposit, ToAccountID: account.ID,
		AmountCents: 10_000, DayOfMonth: 10, StartMonth: "2026-12",
	})
	result := requireSync(t, svc, "2026-12-10")
	if result.Failed != 1 || result.Generated != 0 || len(result.Items) != 1 ||
		result.Items[0].Status != domain.RunFailed || result.Items[0].Reason == "" || result.Items[0].SnapshotID != "" {
		t.Fatalf("sync = %+v", result)
	}
	snapshot := latestSnapshot(t, st, account.ID)
	if snapshot.AsOf != "2026-11-01" {
		t.Fatalf("failed plan must not write a snapshot: %+v", snapshot)
	}
	runs, err := svc.ListRecurringRuns(ctx, plan.ID, 10)
	if err != nil || len(runs) != 1 || runs[0].Status != domain.RunFailed || runs[0].Reason == "" {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
	again := requireSync(t, svc, "2026-12-10")
	if again.Failed != 0 || again.Generated != 0 || len(again.Items) != 0 {
		t.Fatalf("second sync = %+v", again)
	}
}

// 防止在 due date 之后已有更新快照时强行补写旧日期快照，也验证不影响其他计划和月份。
func TestRecurringConflictSkipsAndLeavesOtherPlansAlone(t *testing.T) {
	svc, st := newRecurringService(t)
	ctx := context.Background()
	bank := newChangeAccount(t, svc, "示例招行", domain.AccountCash, "")
	other := newChangeAccount(t, svc, "示例公积金", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, bank.ID, "2026-11-01", int64pRecurring(500_000), nil)
	submitChangeSnapshot(t, svc, other.ID, "2026-11-01", int64pRecurring(10_000), nil)
	// 主人 21 号才报招行余额：12 月 20 日周期日之后已有 12 月 21 日的已确认快照。
	submitChangeSnapshot(t, svc, bank.ID, "2026-12-21", int64pRecurring(480_000), nil)
	plan := requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "招行转账", Kind: domain.PlanKindTransfer, FromAccountID: bank.ID, ToAccountID: other.ID,
		AmountCents: 20_000, DayOfMonth: 20, StartMonth: "2026-12",
	})
	deposit := requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "公积金", Kind: domain.PlanKindDeposit, ToAccountID: other.ID,
		AmountCents: 5_000, DayOfMonth: 22, StartMonth: "2026-12",
	})
	result := requireSync(t, svc, "2026-12-25")
	if result.Skipped != 1 || result.Generated != 1 || result.Confirmed != 1 || len(result.Items) != 2 {
		t.Fatalf("sync = %+v", result)
	}
	var skipped, generated domain.RecurringSyncItem
	for _, item := range result.Items {
		if item.PlanID == plan.ID {
			skipped = item
		} else if item.PlanID == deposit.ID {
			generated = item
		}
	}
	if skipped.Status != domain.RunSkipped || !strings.Contains(skipped.Reason, "更晚的已确认快照") ||
		!strings.Contains(skipped.Reason, "2026-12-21") || skipped.TransferID != "" {
		t.Fatalf("skipped item = %+v", skipped)
	}
	if generated.Status != domain.RunConfirmed || generated.SnapshotID == "" || generated.AsOf != "2026-12-22" {
		t.Fatalf("generated item = %+v", generated)
	}
	bankSnapshots, err := st.ListConfirmed(ctx, bank.ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(bankSnapshots) != 2 {
		t.Fatalf("conflict must not write a bank snapshot: %+v", bankSnapshots)
	}
	if transfers, err := svc.ListTransfers(ctx, 10); err != nil || len(transfers) != 0 {
		t.Fatalf("conflict must not write a transfer: %+v, %v", transfers, err)
	}
	runs, err := svc.ListRecurringRuns(ctx, plan.ID, 10)
	if err != nil || len(runs) != 1 || runs[0].Status != domain.RunSkipped || runs[0].Reason == "" {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
	// 冲突月份已记 skipped，重跑不再生成。
	again := requireSync(t, svc, "2026-12-25")
	if again.Generated != 0 || again.Skipped != 0 || len(again.Items) != 0 {
		t.Fatalf("second sync = %+v", again)
	}
}

// 防止 due date 及之前没有基础快照时写出无依据快照。
func TestRecurringSkipsWhenNoBaseSnapshot(t *testing.T) {
	svc, _ := newRecurringService(t)
	account := newChangeAccount(t, svc, "示例新账户", domain.AccountCash, "")
	plan := requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "新账户缴存", Kind: domain.PlanKindDeposit, ToAccountID: account.ID,
		AmountCents: 1_000, DayOfMonth: 10, StartMonth: "2026-12",
	})
	result := requireSync(t, svc, "2026-12-15")
	if result.Skipped != 1 || result.Generated != 0 || len(result.Items) != 1 ||
		result.Items[0].Status != domain.RunSkipped || !strings.Contains(result.Items[0].Reason, "没有已确认快照") {
		t.Fatalf("sync = %+v", result)
	}
	runs, err := svc.ListRecurringRuns(context.Background(), plan.ID, 10)
	if err != nil || len(runs) != 1 || runs[0].Status != domain.RunSkipped {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
}

// 防止从 start_month 到本月漏补、顺序错乱或重复生成已执行月份。
func TestRecurringBackfillsMonthsInOrder(t *testing.T) {
	svc, _ := newRecurringService(t)
	ctx := context.Background()
	account := newChangeAccount(t, svc, "示例公积金", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, account.ID, "2026-09-25", int64pRecurring(100_000), nil)
	plan := requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "公积金缴存", Kind: domain.PlanKindDeposit, ToAccountID: account.ID,
		AmountCents: 10_000, DayOfMonth: 10, StartMonth: "2026-10",
	})
	result := requireSync(t, svc, "2026-12-15")
	if result.Generated != 3 || result.Confirmed != 3 || len(result.Items) != 3 {
		t.Fatalf("sync = %+v", result)
	}
	wantMonths := []string{"2026-10", "2026-11", "2026-12"}
	for i, item := range result.Items {
		if item.Month != wantMonths[i] || item.AsOf != wantMonths[i]+"-10" || item.Status != domain.RunConfirmed {
			t.Fatalf("item %d = %+v", i, item)
		}
	}
	history, err := svc.History(ctx, account.ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(history.Points) != 4 {
		t.Fatalf("history = %+v", history.Points)
	}
	wantValues := []int64{100_000, 110_000, 120_000, 130_000}
	for i, point := range history.Points {
		if point.ValueCents != wantValues[i] {
			t.Fatalf("point %d = %+v, want %d", i, point, wantValues[i])
		}
	}
	runs, err := svc.ListRecurringRuns(ctx, plan.ID, 10)
	if err != nil || len(runs) != 3 {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
	// 列表按月份倒序。
	if runs[0].Month != "2026-12" || runs[1].Month != "2026-11" || runs[2].Month != "2026-10" {
		t.Fatalf("run order = %+v", runs)
	}
	// 提前在 12 月 5 日跑：12 月 10 日未到，只补 10、11 月。
	svc2, _ := newRecurringService(t)
	account2 := newChangeAccount(t, svc2, "示例账户二", domain.AccountCash, "")
	submitChangeSnapshot(t, svc2, account2.ID, "2026-09-25", int64pRecurring(100_000), nil)
	requirePlan(t, svc2, domain.CreateRecurringPlanInput{
		Name: "示例缴存", Kind: domain.PlanKindDeposit, ToAccountID: account2.ID,
		AmountCents: 10_000, DayOfMonth: 10, StartMonth: "2026-10",
	})
	early := requireSync(t, svc2, "2026-12-05")
	if early.Generated != 2 || len(early.Items) != 2 || early.Items[1].Month != "2026-11" {
		t.Fatalf("early sync = %+v", early)
	}
}

// 确认开关打开时生成 pending，确认后 run 状态跟随快照变为 confirmed。
func TestRecurringConfirmationModePendingThenConfirmed(t *testing.T) {
	svc, st := newTestServiceAndStore(t)
	if err := st.SetConfirmLargeChanges(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	account := newChangeAccount(t, svc, "示例公积金", domain.AccountCash, "")
	bank := newChangeAccount(t, svc, "示例招行", domain.AccountCash, "")
	submit := func(accountID string, cash int64) *domain.Snapshot {
		t.Helper()
		result, err := svc.Submit(ctx, domain.SubmitInput{
			AccountID: accountID, AsOf: "2026-11-01", Source: domain.SourceManual, CashCents: &cash,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Confirm(ctx, result.SnapshotID); err != nil {
			t.Fatal(err)
		}
		snapshot, err := st.GetSnapshot(ctx, result.SnapshotID)
		if err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	submit(account.ID, 1_000_000)
	submit(bank.ID, 1_000_000)
	deposit := requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "公积金缴存", Kind: domain.PlanKindDeposit, ToAccountID: account.ID,
		AmountCents: 100_000, DayOfMonth: 22, StartMonth: "2026-12",
	})
	transfer := requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "定投", Kind: domain.PlanKindTransfer, FromAccountID: bank.ID, ToAccountID: account.ID,
		AmountCents: 100_000, DayOfMonth: 22, StartMonth: "2026-12",
	})
	result := requireSync(t, svc, "2026-12-22")
	if result.Generated != 2 || result.Pending != 2 || result.Confirmed != 0 {
		t.Fatalf("sync = %+v", result)
	}
	runs, err := svc.ListRecurringRuns(ctx, "", 10)
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
	for _, run := range runs {
		if run.Status != domain.RunPending {
			t.Fatalf("pending run = %+v", run)
		}
	}
	// 待确认时重跑不重复生成。
	again := requireSync(t, svc, "2026-12-22")
	if again.Generated != 0 || again.Pending != 0 || len(again.Items) != 0 {
		t.Fatalf("second sync = %+v", again)
	}
	var depositRun, transferRun domain.RecurringRun
	for _, run := range runs {
		if run.PlanID == deposit.ID {
			depositRun = run
		} else if run.PlanID == transfer.ID {
			transferRun = run
		}
	}
	// 确认缴存快照后 run 变 confirmed。
	if _, err := svc.Confirm(ctx, depositRun.SnapshotID); err != nil {
		t.Fatal(err)
	}
	got, err := svc.ListRecurringRuns(ctx, deposit.ID, 10)
	if err != nil || len(got) != 1 || got[0].Status != domain.RunConfirmed {
		t.Fatalf("deposit run after confirm = %+v, %v", got, err)
	}
	// 确认转账两侧快照后 run 变 confirmed。
	transferRow, err := st.GetTransfer(ctx, transferRun.TransferID)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{transferRow.FromSnapshotID, transferRow.ToSnapshotID} {
		if _, err := svc.Confirm(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	got, err = svc.ListRecurringRuns(ctx, transfer.ID, 10)
	if err != nil || len(got) != 1 || got[0].Status != domain.RunConfirmed {
		t.Fatalf("transfer run after confirm = %+v, %v", got, err)
	}
}

// 暂停不生成；恢复后只补从没 run 过的到期月份，已跳过/已撤销月份不重生成。
func TestRecurringPauseResumeAndNoRegeneration(t *testing.T) {
	svc, _ := newRecurringService(t)
	ctx := context.Background()
	account := newChangeAccount(t, svc, "示例公积金", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, account.ID, "2026-09-25", int64pRecurring(100_000), nil)
	plan := requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "公积金缴存", Kind: domain.PlanKindDeposit, ToAccountID: account.ID,
		AmountCents: 10_000, DayOfMonth: 10, StartMonth: "2026-10",
	})
	setPlanActive(t, svc, plan.ID, false)
	paused := requireSync(t, svc, "2026-10-15")
	if paused.Generated != 0 || len(paused.Items) != 0 {
		t.Fatalf("paused sync = %+v", paused)
	}
	setPlanActive(t, svc, plan.ID, true)
	resumed := requireSync(t, svc, "2026-10-15")
	if resumed.Generated != 1 || resumed.Items[0].Month != "2026-10" {
		t.Fatalf("resumed sync = %+v", resumed)
	}
	setPlanActive(t, svc, plan.ID, false)
	if quiet := requireSync(t, svc, "2026-11-15"); quiet.Generated != 0 {
		t.Fatalf("paused November sync = %+v", quiet)
	}
	setPlanActive(t, svc, plan.ID, true)
	catchup := requireSync(t, svc, "2026-11-15")
	if catchup.Generated != 1 || catchup.Items[0].Month != "2026-11" {
		t.Fatalf("catch-up sync = %+v", catchup)
	}
	runs, err := svc.ListRecurringRuns(ctx, plan.ID, 10)
	if err != nil || len(runs) != 2 || runs[0].Month != "2026-11" || runs[1].Month != "2026-10" {
		t.Fatalf("runs = %+v, %v", runs, err)
	}

	// 已撤销月份不重生成：新计划 10 月生成后立刻撤销，11 月只补 11 月。
	undoAccount := newChangeAccount(t, svc, "示例公积金撤销", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, undoAccount.ID, "2026-09-25", int64pRecurring(100_000), nil)
	undoPlan := requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "可撤销缴存", Kind: domain.PlanKindDeposit, ToAccountID: undoAccount.ID,
		AmountCents: 10_000, DayOfMonth: 10, StartMonth: "2026-10",
	})
	oct := requireSync(t, svc, "2026-10-15")
	if oct.Generated != 1 || oct.Items[0].PlanID != undoPlan.ID {
		t.Fatalf("october undo plan sync = %+v", oct)
	}
	if _, err := svc.UndoRecurringRun(ctx, oct.Items[0].RunID); err != nil {
		t.Fatalf("undo October: %v", err)
	}
	afterUndo := requireSync(t, svc, "2026-11-20")
	if afterUndo.Generated != 1 || len(afterUndo.Items) != 1 || afterUndo.Items[0].Month != "2026-11" ||
		afterUndo.Items[0].PlanID != undoPlan.ID {
		t.Fatalf("sync after undo = %+v", afterUndo)
	}
	undoRuns, err := svc.ListRecurringRuns(ctx, undoPlan.ID, 10)
	if err != nil || len(undoRuns) != 2 || undoRuns[1].Month != "2026-10" || undoRuns[1].Status != domain.RunUndone {
		t.Fatalf("runs after undo = %+v, %v", undoRuns, err)
	}

	// 已跳过月份不重生成。
	skippedPlan := requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "另一份缴存", Kind: domain.PlanKindDeposit, ToAccountID: account.ID,
		AmountCents: 5_000, DayOfMonth: 5, StartMonth: "2026-11",
	})
	if _, err := svc.SkipRecurringMonth(ctx, skippedPlan.ID, "2026-11"); err != nil {
		t.Fatalf("skip November: %v", err)
	}
	if result := requireSync(t, svc, "2026-11-20"); result.Generated != 0 || len(result.Items) != 0 {
		t.Fatalf("sync after skip = %+v", result)
	}
	skippedRuns, err := svc.ListRecurringRuns(ctx, skippedPlan.ID, 10)
	if err != nil || len(skippedRuns) != 1 || skippedRuns[0].Status != domain.RunSkipped ||
		skippedRuns[0].Reason != "手动跳过本月" {
		t.Fatalf("skipped runs = %+v, %v", skippedRuns, err)
	}
	if _, err := svc.SkipRecurringMonth(ctx, skippedPlan.ID, "2026-11"); !errors.Is(err, domain.ErrRecurringRunExists) {
		t.Fatalf("second skip error = %v", err)
	}
}

// 撤销 transfer 周期执行：成功时两侧快照与 run 都 undone 且不重生成；有更新快照时拒绝。
func TestUndoRecurringTransferRun(t *testing.T) {
	svc, st := newRecurringService(t)
	ctx := context.Background()
	bank := newChangeAccount(t, svc, "示例招行", domain.AccountCash, "")
	target := newChangeAccount(t, svc, "示例稳钱", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, bank.ID, "2026-11-01", int64pRecurring(500_000), nil)
	submitChangeSnapshot(t, svc, target.ID, "2026-11-01", int64pRecurring(10_000), nil)
	plan := requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "稳钱定投", Kind: domain.PlanKindTransfer, FromAccountID: bank.ID, ToAccountID: target.ID,
		AmountCents: 20_000, DayOfMonth: 20, StartMonth: "2026-12",
	})
	result := requireSync(t, svc, "2026-12-20")
	if result.Generated != 1 {
		t.Fatalf("sync = %+v", result)
	}
	runID := result.Items[0].RunID
	undone, err := svc.UndoRecurringRun(ctx, runID)
	if err != nil || undone.Status != domain.RunUndone {
		t.Fatalf("undo run = %+v, %v", undone, err)
	}
	transfers, err := svc.ListTransfers(ctx, 10)
	if err != nil || len(transfers) != 1 || transfers[0].Status != domain.TransferUndone || transfers[0].UndoneAt == nil {
		t.Fatalf("transfers after undo = %+v, %v", transfers, err)
	}
	bankSnap := latestSnapshot(t, st, bank.ID)
	targetSnap := latestSnapshot(t, st, target.ID)
	if bankSnap.AsOf != "2026-11-01" || targetSnap.AsOf != "2026-11-01" {
		t.Fatalf("balances not restored: %+v / %+v", bankSnap, targetSnap)
	}
	if _, err := svc.UndoRecurringRun(ctx, runID); err == nil || !strings.Contains(err.Error(), "已撤销") {
		t.Fatalf("second undo error = %v", err)
	}
	if again := requireSync(t, svc, "2026-12-20"); again.Generated != 0 || len(again.Items) != 0 {
		t.Fatalf("sync after undo = %+v", again)
	}

	// 另建一个计划，生成后主人写入更新的已确认快照，撤销被拒绝。
	bank2 := newChangeAccount(t, svc, "示例招行二", domain.AccountCash, "")
	target2 := newChangeAccount(t, svc, "示例长钱", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, bank2.ID, "2026-11-01", int64pRecurring(500_000), nil)
	submitChangeSnapshot(t, svc, target2.ID, "2026-11-01", int64pRecurring(10_000), nil)
	requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "长钱定投", Kind: domain.PlanKindTransfer, FromAccountID: bank2.ID, ToAccountID: target2.ID,
		AmountCents: 20_000, DayOfMonth: 20, StartMonth: "2026-12",
	})
	second := requireSync(t, svc, "2026-12-20")
	if second.Generated != 1 {
		t.Fatalf("second sync = %+v", second)
	}
	secondRunID := second.Items[0].RunID
	submitChangeSnapshot(t, svc, bank2.ID, "2026-12-21", int64pRecurring(470_000), nil)
	if _, err := svc.UndoRecurringRun(ctx, secondRunID); err == nil || !strings.Contains(err.Error(), "更新的已确认快照") {
		t.Fatalf("undo with newer snapshot error = %v", err)
	}
	runs, err := svc.ListRecurringRuns(ctx, "", 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range runs {
		if run.ID == secondRunID && run.Status != domain.RunConfirmed {
			t.Fatalf("rejected undo changed run = %+v", run)
		}
	}
	_ = plan
}

// 撤销 deposit 周期执行：成功、已撤销、有更新快照、待确认和跳过的拒绝规则。
func TestUndoRecurringDepositRun(t *testing.T) {
	svc, st := newRecurringService(t)
	ctx := context.Background()
	account := newChangeAccount(t, svc, "示例公积金", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, account.ID, "2026-11-01", int64pRecurring(100_000), nil)
	requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "公积金缴存", Kind: domain.PlanKindDeposit, ToAccountID: account.ID,
		AmountCents: 20_000, DayOfMonth: 22, StartMonth: "2026-12",
	})
	result := requireSync(t, svc, "2026-12-22")
	if result.Generated != 1 {
		t.Fatalf("sync = %+v", result)
	}
	runID := result.Items[0].RunID
	undone, err := svc.UndoRecurringRun(ctx, runID)
	if err != nil || undone.Status != domain.RunUndone {
		t.Fatalf("undo deposit run = %+v, %v", undone, err)
	}
	snapshot := latestSnapshot(t, st, account.ID)
	if snapshot.AsOf != "2026-11-01" || snapshot.Status != domain.StatusConfirmed {
		t.Fatalf("deposit snapshot not undone: %+v", snapshot)
	}
	if _, err := svc.UndoRecurringRun(ctx, runID); err == nil || !strings.Contains(err.Error(), "已撤销") {
		t.Fatalf("second undo error = %v", err)
	}
	if again := requireSync(t, svc, "2026-12-22"); again.Generated != 0 || len(again.Items) != 0 {
		t.Fatalf("sync after undo = %+v", again)
	}

	// 有更新已确认快照时拒绝。
	account2 := newChangeAccount(t, svc, "示例公积金二", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, account2.ID, "2026-11-01", int64pRecurring(100_000), nil)
	requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "公积金缴存二", Kind: domain.PlanKindDeposit, ToAccountID: account2.ID,
		AmountCents: 20_000, DayOfMonth: 22, StartMonth: "2026-12",
	})
	second := requireSync(t, svc, "2026-12-22")
	if second.Generated != 1 {
		t.Fatalf("second sync = %+v", second)
	}
	submitChangeSnapshot(t, svc, account2.ID, "2026-12-23", int64pRecurring(125_000), nil)
	if _, err := svc.UndoRecurringRun(ctx, second.Items[0].RunID); err == nil || !strings.Contains(err.Error(), "最新") {
		t.Fatalf("undo with newer snapshot error = %v", err)
	}

	// 跳过的月份没有可撤销对象。
	account3 := newChangeAccount(t, svc, "示例新账户", domain.AccountCash, "")
	skipped := requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "新账户缴存", Kind: domain.PlanKindDeposit, ToAccountID: account3.ID,
		AmountCents: 1_000, DayOfMonth: 10, StartMonth: "2026-12",
	})
	skipResult := requireSync(t, svc, "2026-12-15")
	if skipResult.Skipped != 1 {
		t.Fatalf("skip sync = %+v", skipResult)
	}
	if _, err := svc.UndoRecurringRun(ctx, skipResult.Items[0].RunID); err == nil || !strings.Contains(err.Error(), "没有可撤销") {
		t.Fatalf("undo skipped error = %v", err)
	}
	_ = skipped

	// 待确认的缴存不能撤销。
	pendingSvc, pendingStore := newTestServiceAndStore(t)
	if err := pendingStore.SetConfirmLargeChanges(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	pendingAccount := newChangeAccount(t, pendingSvc, "示例公积金三", domain.AccountCash, "")
	submitRes, err := pendingSvc.Submit(ctx, domain.SubmitInput{
		AccountID: pendingAccount.ID, AsOf: "2026-11-01", Source: domain.SourceManual, CashCents: int64pRecurring(1_000_000),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pendingSvc.Confirm(ctx, submitRes.SnapshotID); err != nil {
		t.Fatal(err)
	}
	requirePlan(t, pendingSvc, domain.CreateRecurringPlanInput{
		Name: "待确认缴存", Kind: domain.PlanKindDeposit, ToAccountID: pendingAccount.ID,
		AmountCents: 10_000, DayOfMonth: 22, StartMonth: "2026-12",
	})
	pendingResult := requireSync(t, pendingSvc, "2026-12-22")
	if pendingResult.Pending != 1 {
		t.Fatalf("pending sync = %+v", pendingResult)
	}
	if _, err := pendingSvc.UndoRecurringRun(ctx, pendingResult.Items[0].RunID); err == nil || !strings.Contains(err.Error(), "待确认") {
		t.Fatalf("undo pending error = %v", err)
	}
}

// 编辑和删除计划不改历史快照/转账/runs；后续未执行月份用新值。
func TestRecurringEditAndDeleteKeepHistory(t *testing.T) {
	svc, st := newRecurringService(t)
	ctx := context.Background()
	account := newChangeAccount(t, svc, "示例公积金", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, account.ID, "2026-09-25", int64pRecurring(100_000), nil)
	plan := requirePlan(t, svc, domain.CreateRecurringPlanInput{
		Name: "公积金缴存", Kind: domain.PlanKindDeposit, ToAccountID: account.ID,
		AmountCents: 10_000, DayOfMonth: 10, StartMonth: "2026-10", Note: "旧备注",
	})
	oct := requireSync(t, svc, "2026-10-15")
	if oct.Generated != 1 {
		t.Fatalf("october sync = %+v", oct)
	}
	newName := "公积金缴存新版"
	newAmount := int64(25_000)
	newDay := 15
	newStart := "2026-10"
	newNote := "新备注"
	updated, err := svc.UpdateRecurringPlan(ctx, domain.UpdateRecurringPlanInput{
		PlanID: plan.ID, Name: &newName, AmountCents: &newAmount, DayOfMonth: &newDay,
		StartMonth: &newStart, Note: &newNote,
	})
	if err != nil || updated.Name != newName || updated.AmountCents != newAmount || updated.DayOfMonth != newDay ||
		updated.Note != newNote {
		t.Fatalf("updated = %+v, %v", updated, err)
	}
	// 10 月已执行，不重算；11 月 15 日按新金额生成。
	nov := requireSync(t, svc, "2026-11-15")
	if nov.Generated != 1 || nov.Items[0].Month != "2026-11" || nov.Items[0].AsOf != "2026-11-15" ||
		nov.Items[0].AmountCents != newAmount || nov.Items[0].PlanName != newName {
		t.Fatalf("november sync = %+v", nov)
	}
	history, err := svc.History(ctx, account.ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(history.Points) != 3 || history.Points[1].ValueCents != 110_000 || history.Points[2].ValueCents != 135_000 {
		t.Fatalf("history = %+v", history.Points)
	}
	runs, err := svc.ListRecurringRuns(ctx, plan.ID, 10)
	if err != nil || len(runs) != 2 || runs[1].AmountCents != 10_000 || runs[1].PlanName != "公积金缴存" ||
		runs[0].AmountCents != newAmount || runs[0].PlanName != newName {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
	if err := svc.DeleteRecurringPlan(ctx, plan.ID); err != nil {
		t.Fatal(err)
	}
	if plans, err := svc.ListRecurringPlans(ctx); err != nil || len(plans) != 0 {
		t.Fatalf("plans after delete = %+v, %v", plans, err)
	}
	if runs, err := svc.ListRecurringRuns(ctx, "", 10); err != nil || len(runs) != 2 || runs[0].PlanID != plan.ID {
		t.Fatalf("runs after delete = %+v, %v", runs, err)
	}
	if snapshot := latestSnapshot(t, st, account.ID); snapshot.AsOf != "2026-11-15" {
		t.Fatalf("snapshot after delete = %+v", snapshot)
	}
	if dec := requireSync(t, svc, "2026-12-20"); dec.Generated != 0 || len(dec.Items) != 0 {
		t.Fatalf("sync after delete = %+v", dec)
	}
	if err := svc.DeleteRecurringPlan(ctx, plan.ID); !errors.Is(err, domain.ErrRecurringPlanNotFound) {
		t.Fatalf("delete missing plan error = %v", err)
	}
}

// 计划创建和更新在边界上校验金额、日期、月份和账户规则。
func TestRecurringPlanValidation(t *testing.T) {
	svc, _ := newRecurringService(t)
	ctx := context.Background()
	cash := newChangeAccount(t, svc, "示例现金", domain.AccountCash, "")
	parent := newChangeAccount(t, svc, "示例组合上级", domain.AccountFund, "")
	child := newChildAccount(t, svc, parent.ID, "示例组合子级")
	usd, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例美元", Type: domain.AccountCash, Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	base := domain.CreateRecurringPlanInput{
		Name: "示例计划", Kind: domain.PlanKindDeposit, ToAccountID: cash.ID,
		AmountCents: 1_000, DayOfMonth: 10, StartMonth: "2026-12",
	}
	cases := []struct {
		name string
		edit func(*domain.CreateRecurringPlanInput)
		want string
	}{
		{"empty name", func(in *domain.CreateRecurringPlanInput) { in.Name = " " }, "name"},
		{"bad kind", func(in *domain.CreateRecurringPlanInput) { in.Kind = "other" }, "kind"},
		{"zero amount", func(in *domain.CreateRecurringPlanInput) { in.AmountCents = 0 }, "金额"},
		{"too large amount", func(in *domain.CreateRecurringPlanInput) { in.AmountCents = domain.MaxTransferCents + 1 }, "金额"},
		{"day zero", func(in *domain.CreateRecurringPlanInput) { in.DayOfMonth = 0 }, "每月日"},
		{"day 29", func(in *domain.CreateRecurringPlanInput) { in.DayOfMonth = 29 }, "每月日"},
		{"bad month", func(in *domain.CreateRecurringPlanInput) { in.StartMonth = "2026-13" }, "start_month"},
		{"too old month", func(in *domain.CreateRecurringPlanInput) { in.StartMonth = "1999-12" }, "start_month"},
		{"deposit with from", func(in *domain.CreateRecurringPlanInput) { in.FromAccountID = cash.ID }, "from_account_id"},
		{"transfer missing from", func(in *domain.CreateRecurringPlanInput) { in.Kind = domain.PlanKindTransfer }, "from_account_id"},
		{"transfer same account", func(in *domain.CreateRecurringPlanInput) {
			in.Kind = domain.PlanKindTransfer
			in.FromAccountID = cash.ID
			in.ToAccountID = cash.ID
		}, "不能相同"},
		{"transfer from parent", func(in *domain.CreateRecurringPlanInput) {
			in.Kind = domain.PlanKindTransfer
			in.FromAccountID = parent.ID
			in.ToAccountID = cash.ID
		}, "下有组合"},
		{"deposit to usd", func(in *domain.CreateRecurringPlanInput) { in.ToAccountID = usd.ID }, "CNY"},
		{"deposit to parent", func(in *domain.CreateRecurringPlanInput) { in.ToAccountID = parent.ID }, "下有组合"},
	}
	for _, tc := range cases {
		in := base
		tc.edit(&in)
		if _, err := svc.CreateRecurringPlan(ctx, in); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: error = %v, want contains %q", tc.name, err, tc.want)
		}
	}
	plan := requirePlan(t, svc, base)
	if plan.Active != true || plan.StartMonth != "2026-12" || plan.FromAccountID != "" {
		t.Fatalf("plan = %+v", plan)
	}
	if _, err := svc.CreateRecurringPlan(ctx, domain.CreateRecurringPlanInput{
		Name: "默认起始月", Kind: domain.PlanKindDeposit, ToAccountID: child.ID,
		AmountCents: 1_000, DayOfMonth: 10,
	}); err != nil {
		t.Fatalf("default start month: %v", err)
	}
	badName := " "
	badAmount := int64(-1)
	badDay := 29
	badMonth := "2026-00"
	if _, err := svc.UpdateRecurringPlan(ctx, domain.UpdateRecurringPlanInput{PlanID: plan.ID, Name: &badName}); err == nil {
		t.Fatal("empty update name must fail")
	}
	if _, err := svc.UpdateRecurringPlan(ctx, domain.UpdateRecurringPlanInput{PlanID: plan.ID, AmountCents: &badAmount}); err == nil {
		t.Fatal("negative update amount must fail")
	}
	if _, err := svc.UpdateRecurringPlan(ctx, domain.UpdateRecurringPlanInput{PlanID: plan.ID, DayOfMonth: &badDay}); err == nil {
		t.Fatal("day 29 update must fail")
	}
	if _, err := svc.UpdateRecurringPlan(ctx, domain.UpdateRecurringPlanInput{PlanID: plan.ID, StartMonth: &badMonth}); err == nil {
		t.Fatal("bad update month must fail")
	}
	if _, err := svc.UpdateRecurringPlan(ctx, domain.UpdateRecurringPlanInput{PlanID: "rpl_missing"}); !errors.Is(err, domain.ErrRecurringPlanNotFound) {
		t.Fatalf("missing plan update error = %v", err)
	}
}
