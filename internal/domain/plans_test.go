package domain_test

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
)

func newFundAccount(t *testing.T, svc *domain.Service, name string) *domain.Account {
	t.Helper()
	account, err := svc.UpsertAccount(context.Background(), domain.UpsertAccountInput{
		Name: name, Type: domain.AccountFund,
	})
	if err != nil {
		t.Fatal(err)
	}
	return account
}

func stringp(value string) *string { return &value }

func progressItem(t *testing.T, progress *domain.PlanProgress, code string) domain.PlanItemProgress {
	t.Helper()
	for _, item := range progress.Items {
		if item.Code == code {
			return item
		}
	}
	t.Fatalf("item %s missing from %+v", code, progress.Items)
	return domain.PlanItemProgress{}
}

func submitHolding(t *testing.T, svc *domain.Service, accountID, asOf string, items []domain.Item) {
	t.Helper()
	result, err := svc.Submit(context.Background(), domain.SubmitInput{
		AccountID: accountID, AsOf: asOf, Source: domain.SourceMCP, Items: items,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status == domain.StatusPending {
		// These fixtures deliberately close a position, which trips the large
		// change rule; the plan code only needs the snapshot to be live.
		if _, err := svc.ApproveAnomalous(context.Background(), result.SnapshotID); err != nil {
			t.Fatal(err)
		}
	} else if result.Status != domain.StatusConfirmed {
		t.Fatalf("snapshot status = %s", result.Status)
	}
}

// 核心需求：份数按 (账户, 基金代码) 存在快照之外，每晚新快照不能覆盖或丢失。
func TestPlanSharesSurviveNewSnapshots(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	account := newFundAccount(t, svc, "虚构长赢-150")
	submitHolding(t, svc, account.ID, "2026-11-01", []domain.Item{{
		Name: "虚构医疗", Code: "000001", MarketValueCents: 200_000,
	}})
	progress, err := svc.SetPlanAccount(ctx, account.ID, true, stringp("150"), int64p(100_000))
	if err != nil {
		t.Fatal(err)
	}
	if progress.BaseUnits == nil || *progress.BaseUnits != "150" || progress.UnitCents != 100_000 || progress.Name != "虚构长赢-150" {
		t.Fatalf("plan account = %+v", progress)
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{
		PlanID: account.ID,
		Items:  []domain.PlanTarget{{Code: "000001", Name: "虚构医疗", TargetUnits: "20"}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanUnits(ctx, account.ID, "000001", "8.5", "第一次对账"); err != nil {
		t.Fatal(err)
	}

	// 第二个夜晚的新快照只改市值；份数和目标都不能被快照覆盖。
	submitHolding(t, svc, account.ID, "2026-11-02", []domain.Item{{
		Name: "虚构医疗", Code: "000001", MarketValueCents: 210_000,
	}})
	progress, err = svc.PlanProgress(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := progressItem(t, progress, "000001")
	if got.MyUnits == nil || *got.MyUnits != "8.5" || got.MyUnitsNote != "第一次对账" || got.MyUnitsUpdatedAt == nil {
		t.Fatalf("manual units lost after snapshot: %+v", got)
	}
	if got.TargetUnits != "20" || got.TotalUnits != "8.5" || got.GapUnits != "11.5" {
		t.Fatalf("item = %+v", got)
	}
	if !got.InSnapshot || got.MarketValueCents != 210_000 {
		t.Fatalf("snapshot fields = %+v", got)
	}
}

// 防止手填份数与外部关联混在一起重复计算。
func TestPlanProgressCountsEachSourceSeparately(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	plan := newFundAccount(t, svc, "虚构长赢-150")
	submitHolding(t, svc, plan.ID, "2026-11-01", []domain.Item{
		{Name: "虚构医疗", Code: "000001", MarketValueCents: 200_000},
		{Name: "虚构消费", Code: "000002", MarketValueCents: 120_000},
	})
	if _, err := svc.SetPlanAccount(ctx, plan.ID, true, stringp("150"), int64p(100_000)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: plan.ID, Items: []domain.PlanTarget{
		{Code: "000001", Name: "虚构医疗", TargetUnits: "20"},
		{Code: "000002", Name: "虚构消费", TargetUnits: "12"},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanUnits(ctx, plan.ID, "000001", "8.5", "虚构对账"); err != nil {
		t.Fatal(err)
	}

	xueqiu := newFundAccount(t, svc, "虚构雪球")
	cost := int64(120_000)
	submitHolding(t, svc, xueqiu.ID, "2026-11-01", []domain.Item{{
		Name: "虚构医疗", Code: "000001", MarketValueCents: 150_000, CostCents: &cost,
	}})
	alipay := newFundAccount(t, svc, "虚构支付宝")
	submitHolding(t, svc, alipay.ID, "2026-11-01", []domain.Item{{
		Name: "虚构医疗", Code: "000001", MarketValueCents: 75_000,
	}})

	// 外部份数默认采用成本（投入本金）折算，而不是会随涨跌漂移的市值。
	if _, err := svc.LinkPlanHolding(ctx, xueqiu.ID, "000001", plan.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	progress, err := svc.LinkPlanHolding(ctx, alipay.ID, "000001", plan.ID, "", "0.8")
	if err != nil {
		t.Fatal(err)
	}

	got := progressItem(t, progress, "000001")
	if got.MyUnits == nil || *got.MyUnits != "8.5" || got.ExternalUnits != "2" ||
		got.TotalUnits != "10.5" || got.GapUnits != "9.5" {
		t.Fatalf("medical = %+v", got)
	}
	if got.Percent == nil || math.Abs(*got.Percent-52.5) > 1e-9 {
		t.Fatalf("percent = %v", got.Percent)
	}
	if len(got.External) != 2 {
		t.Fatalf("external breakdown = %+v", got.External)
	}
	byAccount := map[string]domain.PlanExternalHolding{}
	for _, holding := range got.External {
		byAccount[holding.AccountID] = holding
	}
	if holding := byAccount[xueqiu.ID]; holding.Units != "1.2" || holding.SuggestedUnits != "1.2" ||
		holding.SuggestedBasis != "cost" || holding.AccountName != "虚构雪球" {
		t.Fatalf("xueqiu = %+v", holding)
	}
	if holding := byAccount[alipay.ID]; holding.Units != "0.8" {
		t.Fatalf("alipay = %+v", holding)
	}
	if progress.MyUnits != "8.5" || progress.ExternalUnits != "2" || progress.TotalUnits != "10.5" ||
		progress.TargetUnits != "32" || progress.GapUnits != "21.5" {
		t.Fatalf("plan totals = %+v", progress)
	}
	// 未分类时按目标份数倒序：000001 目标 20，排在目标 12 的 000002 前面。
	if len(progress.Items) != 2 || progress.Items[0].Code != "000001" || progress.Items[1].Code != "000002" {
		t.Fatalf("items = %+v", progress.Items)
	}
}

// 品种对比按类别 1→8 分组，未分类最后；组内目标份数倒序，相同再按合计份数、
// 再按基金代码。
func TestPlanProgressGroupsByCategory(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	plan := newFundAccount(t, svc, "虚构长赢排序")
	if _, err := svc.SetPlanAccount(ctx, plan.ID, true, nil, nil); err != nil {
		t.Fatal(err)
	}
	targets := []domain.PlanTarget{
		{Code: "000010", TargetUnits: "99"},
		{Code: "000005", TargetUnits: "10"},
		{Code: "000002", TargetUnits: "20"},
		{Code: "000001", TargetUnits: "20"},
		{Code: "000003", TargetUnits: "5"},
		{Code: "000004", TargetUnits: "20"},
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: plan.ID, Items: targets}); err != nil {
		t.Fatal(err)
	}
	units := map[string]string{
		"000010": "99", "000005": "20", "000002": "5",
		"000001": "8", "000003": "50", "000004": "8",
	}
	for code, value := range units {
		if _, err := svc.SetPlanUnits(ctx, plan.ID, code, value, ""); err != nil {
			t.Fatal(err)
		}
	}
	categories := map[string]int{
		"000010": 0, "000005": 3, "000002": 2, "000001": 2, "000003": 2, "000004": 2,
	}
	for code, category := range categories {
		if _, err := svc.SetFundCategory(ctx, code, category); err != nil {
			t.Fatal(err)
		}
	}
	progress, err := svc.PlanProgress(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"000001", "000004", "000002", "000003", "000005", "000010"}
	if len(progress.Items) != len(want) {
		t.Fatalf("items = %+v", progress.Items)
	}
	for i, code := range want {
		if progress.Items[i].Code != code {
			t.Fatalf("items[%d] = %s, want %s (%+v)", i, progress.Items[i].Code, code, progress.Items)
		}
	}
	if got := progress.Items[0]; got.Category != 2 || got.CategoryName != "A 股" {
		t.Fatalf("category fields = %+v", got)
	}
	if got := progress.Items[4]; got.Category != 3 || got.CategoryName != "境内债券" {
		t.Fatalf("category fields = %+v", got)
	}
	if got := progress.Items[5]; got.Category != 0 || got.CategoryName != "未分类" {
		t.Fatalf("unclassified fields = %+v", got)
	}
}

// 类别按基金代码全局保存：另一个计划账户看到同一类别；传 0 清除分类。
func TestFundCategoryIsGlobalAndClearable(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	first := newFundAccount(t, svc, "虚构长赢-150")
	second := newFundAccount(t, svc, "虚构长赢-S")
	for _, account := range []*domain.Account{first, second} {
		if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: account.ID, Items: []domain.PlanTarget{{
			Code: "000001", Name: "虚构医疗", TargetUnits: "10",
		}}}); err != nil {
			t.Fatal(err)
		}
	}
	saved, err := svc.SetFundCategory(ctx, "000001", 4)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Category != 4 || saved.Code != "000001" {
		t.Fatalf("saved category = %+v", saved)
	}
	for _, account := range []*domain.Account{first, second} {
		progress, err := svc.PlanProgress(ctx, account.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got := progressItem(t, progress, "000001"); got.Category != 4 || got.CategoryName != "海外新兴市场股票" {
			t.Fatalf("plan category = %+v", got)
		}
	}
	if _, err := svc.SetFundCategory(ctx, "000001", 0); err != nil {
		t.Fatal(err)
	}
	progress, err := svc.PlanProgress(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := progressItem(t, progress, "000001"); got.Category != 0 || got.CategoryName != "未分类" {
		t.Fatalf("cleared category = %+v", got)
	}
	if _, err := svc.SetFundCategory(ctx, "000001", 9); err == nil {
		t.Fatal("category 9 was accepted")
	}
	if _, err := svc.SetFundCategory(ctx, "bad code!", 1); err == nil {
		t.Fatal("invalid fund code was accepted")
	}
}

// 防止外部份数被市值估算覆盖：主人确认的份数才是合计口径。
func TestPlanExternalUnitsAreOwnerDeclared(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	plan := newFundAccount(t, svc, "虚构长赢-S")
	submitHolding(t, svc, plan.ID, "2026-11-01", []domain.Item{{
		Name: "虚构医疗C", Code: "000003", MarketValueCents: 100_000,
	}})
	if _, err := svc.SetPlanAccount(ctx, plan.ID, true, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: plan.ID, Items: []domain.PlanTarget{{
		Code: "000003", Name: "虚构医疗C", TargetUnits: "10",
	}}}); err != nil {
		t.Fatal(err)
	}
	external := newFundAccount(t, svc, "虚构支付宝")
	submitHolding(t, svc, external.ID, "2026-11-01", []domain.Item{{
		Name: "虚构医疗C", Code: "000003", MarketValueCents: 150_000,
	}})
	progress, err := svc.LinkPlanHolding(ctx, external.ID, "000003", plan.ID, "", "1")
	if err != nil {
		t.Fatal(err)
	}
	got := progressItem(t, progress, "000003")
	// 市值 1500 元 ÷ 每份 1000 元 = 建议 1.5 份，但只把主人填的 1 份计入合计。
	if got.ExternalUnits != "1" || got.TotalUnits != "1" || got.GapUnits != "9" {
		t.Fatalf("item = %+v", got)
	}
	if len(got.External) != 1 || got.External[0].SuggestedUnits != "1.5" || got.External[0].SuggestedBasis != "market_value" {
		t.Fatalf("external = %+v", got.External)
	}
	if _, err := svc.SetPlanHoldingUnits(ctx, external.ID, "000003", plan.ID, "000003", "1.75"); err != nil {
		t.Fatal(err)
	}
	progress, err = svc.PlanProgress(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := progressItem(t, progress, "000003"); got.ExternalUnits != "1.75" || got.TotalUnits != "1.75" {
		t.Fatalf("updated item = %+v", got)
	}
}

// 防止持仓从最新快照消失后仍被算进外部份数。
func TestPlanMissingExternalHoldingIsExcluded(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	plan := newFundAccount(t, svc, "虚构消失计划")
	if _, err := svc.SetPlanAccount(ctx, plan.ID, true, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: plan.ID, Items: []domain.PlanTarget{{
		Code: "000001", Name: "虚构医疗", TargetUnits: "20",
	}}}); err != nil {
		t.Fatal(err)
	}
	external := newFundAccount(t, svc, "虚构雪球")
	submitHolding(t, svc, external.ID, "2026-11-01", []domain.Item{{
		Name: "虚构医疗", Code: "000001", MarketValueCents: 150_000,
	}})
	if _, err := svc.LinkPlanHolding(ctx, external.ID, "000001", plan.ID, "", "1.5"); err != nil {
		t.Fatal(err)
	}
	submitHolding(t, svc, external.ID, "2026-11-02", []domain.Item{})
	progress, err := svc.PlanProgress(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := progressItem(t, progress, "000001")
	if got.ExternalUnits != "0" || got.TotalUnits != "0" || got.GapUnits != "20" {
		t.Fatalf("item = %+v", got)
	}
	if len(got.External) != 1 || !got.External[0].Missing {
		t.Fatalf("external = %+v", got.External)
	}
}

// 同一外部持仓可以拆份挂到多个计划的品种；重复挂同一品种被拒，解除一条不影响另一条。
func TestPlanHoldingSplitsAcrossPlans(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	first := newFundAccount(t, svc, "虚构长赢-150")
	second := newFundAccount(t, svc, "虚构长赢-S")
	for _, plan := range []*domain.Account{first, second} {
		if _, err := svc.SetPlanAccount(ctx, plan.ID, true, nil, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: plan.ID, Items: []domain.PlanTarget{{
			Code: "000001", Name: "虚构医疗", TargetUnits: "5",
		}}}); err != nil {
			t.Fatal(err)
		}
	}
	external := newFundAccount(t, svc, "虚构雪球")
	submitHolding(t, svc, external.ID, "2026-11-01", []domain.Item{
		{Name: "虚构医疗", Code: "000001", MarketValueCents: 150_000},
	})
	progress, err := svc.LinkPlanHolding(ctx, external.ID, "000001", first.ID, "", "1.2")
	if err != nil {
		t.Fatal(err)
	}
	firstItem := progressItem(t, progress, "000001")
	if firstItem.ExternalUnits != "1.2" || len(firstItem.External) != 1 ||
		firstItem.External[0].PlanCode != "000001" || firstItem.External[0].LinkedTotalUnits != "1.2" {
		t.Fatalf("first link = %+v", firstItem)
	}
	// 已经挂过别处时，不能再悄悄按整个市值给建议值。
	if _, err := svc.LinkPlanHolding(ctx, external.ID, "000001", second.ID, "", ""); err == nil {
		t.Fatal("second link without units was accepted")
	}
	progress, err = svc.LinkPlanHolding(ctx, external.ID, "000001", second.ID, "", "0.8")
	if err != nil {
		t.Fatal(err)
	}
	if secondItem := progressItem(t, progress, "000001"); secondItem.ExternalUnits != "0.8" ||
		len(secondItem.External) != 1 || secondItem.External[0].LinkedTotalUnits != "2" {
		t.Fatalf("second link = %+v", secondItem)
	}
	progress, err = svc.PlanProgress(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	firstItem = progressItem(t, progress, "000001")
	if firstItem.ExternalUnits != "1.2" || firstItem.External[0].LinkedTotalUnits != "2" {
		t.Fatalf("first plan after split = %+v", firstItem)
	}
	if _, err := svc.LinkPlanHolding(ctx, external.ID, "000001", first.ID, "", "0.5"); err == nil {
		t.Fatal("duplicate link to the same plan fund was accepted")
	}

	candidates, err := svc.PlanHoldingCandidates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var candidate *domain.PlanHoldingCandidate
	for i := range candidates {
		if candidates[i].AccountID == external.ID && candidates[i].Code == "000001" {
			candidate = &candidates[i]
		}
	}
	if candidate == nil || candidate.LinkedUnits != "2" || len(candidate.Links) != 2 {
		t.Fatalf("candidate = %+v", candidate)
	}
	links := map[string]string{}
	for _, link := range candidate.Links {
		links[link.PlanAccountID] = link.Units
		if link.PlanName == "" || link.PlanCode != "000001" {
			t.Fatalf("candidate link = %+v", link)
		}
	}
	if links[first.ID] != "1.2" || links[second.ID] != "0.8" {
		t.Fatalf("candidate links = %+v", candidate.Links)
	}

	if _, err := svc.SetPlanHoldingUnits(ctx, external.ID, "000001", first.ID, "000001", "1.5"); err != nil {
		t.Fatal(err)
	}
	candidates, err = svc.PlanHoldingCandidates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range candidates {
		if entry.AccountID == external.ID && entry.Code == "000001" && entry.LinkedUnits != "2.3" {
			t.Fatalf("linked total after editing units = %+v", entry)
		}
	}

	if _, err := svc.UnlinkPlanHolding(ctx, external.ID, "000001", first.ID, "000001"); err != nil {
		t.Fatal(err)
	}
	if progress, err = svc.PlanProgress(ctx, first.ID); err != nil {
		t.Fatal(err)
	} else if item := progressItem(t, progress, "000001"); item.ExternalUnits != "0" || len(item.External) != 0 {
		t.Fatalf("first plan after unlink = %+v", item)
	}
	if progress, err = svc.PlanProgress(ctx, second.ID); err != nil {
		t.Fatal(err)
	} else if item := progressItem(t, progress, "000001"); item.ExternalUnits != "0.8" ||
		item.External[0].LinkedTotalUnits != "0.8" {
		t.Fatalf("second plan after other unlink = %+v", item)
	}
	// 外部账户不能同时被标记为长赢计划账户。
	if _, err := svc.SetPlanAccount(ctx, external.ID, true, nil, nil); err == nil {
		t.Fatal("linked external account was accepted as a plan account")
	}
}

// 防止 set_plan_targets 删除未提交的品种，或找不到账户时静默新建。
func TestSetPlanTargetsUpsertsWithoutDeleting(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	plan := newFundAccount(t, svc, "虚构长赢-150")
	if _, err := svc.SetPlanAccount(ctx, plan.ID, true, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{
		PlanName: plan.Name,
		Items:    []domain.PlanTarget{{Code: "000001", Name: "虚构医疗", TargetUnits: "20"}},
	}); err != nil {
		t.Fatal(err)
	}
	unit := int64(200_000)
	progress, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{
		PlanID:    plan.ID,
		BaseUnits: stringp("160"),
		UnitCents: &unit,
		Items:     []domain.PlanTarget{{Code: "000002", Name: "虚构消费", TargetUnits: "12"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if progress.UnitCents != 200_000 || progress.BaseUnits == nil || *progress.BaseUnits != "160" || len(progress.Items) != 2 {
		t.Fatalf("progress = %+v", progress)
	}
	if got := progressItem(t, progress, "000001"); got.TargetUnits != "20" {
		t.Fatalf("unlisted item changed = %+v", got)
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{
		PlanName: "不存在的账户",
		Items:    []domain.PlanTarget{{Code: "000001", Name: "虚构医疗", TargetUnits: "1"}},
	}); err == nil {
		t.Fatal("unknown account was accepted")
	}
}

func TestPlanAccountEligibility(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	liability, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "虚构负债", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanAccount(ctx, liability.ID, true, nil, nil); err == nil {
		t.Fatal("liability account was accepted as a plan account")
	}
	parent, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "虚构父账户", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{
		Name: "虚构组合", Type: domain.AccountFund, ParentID: parent.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanAccount(ctx, parent.ID, true, nil, nil); err == nil {
		t.Fatal("account with children was accepted as a plan account")
	}
}

func TestPlanValidation(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	plan := newFundAccount(t, svc, "虚构校验计划")
	if _, err := svc.SetPlanAccount(ctx, plan.ID, true, stringp("0"), nil); err == nil {
		t.Fatal("zero base units accepted")
	}
	if _, err := svc.SetPlanAccount(ctx, plan.ID, true, stringp("150"), int64p(0)); err == nil {
		t.Fatal("zero unit cents accepted")
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: plan.ID, Items: []domain.PlanTarget{{
		Code: "000001", Name: "虚构医疗", TargetUnits: "-1",
	}}}); err == nil {
		t.Fatal("negative target accepted")
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: plan.ID, Items: []domain.PlanTarget{{
		Code: "bad code!", Name: "虚构医疗", TargetUnits: "1",
	}}}); err == nil {
		t.Fatal("invalid fund code accepted")
	}
	if _, err := svc.SetPlanUnits(ctx, plan.ID, "000001", "-1", ""); err == nil {
		t.Fatal("negative units accepted")
	}
	if _, err := svc.SetPlanUnits(ctx, plan.ID, "000001", "1.234", ""); err == nil {
		t.Fatal("three decimals accepted")
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: plan.ID, Items: []domain.PlanTarget{
		{Code: "000001", Name: "", TargetUnits: "1"},
		{Code: "000001", Name: "", TargetUnits: "2"},
	}}); err == nil || !strings.Contains(err.Error(), "重复") {
		t.Fatalf("duplicate fund code error = %v", err)
	}
}

// 取消计划标记会连同目标、手填和外部关联一起清理，避免留下孤儿数据。
func TestUnmarkPlanAccountClearsPlanData(t *testing.T) {
	svc, st := newTestServiceAndStore(t)
	ctx := context.Background()
	plan := newFundAccount(t, svc, "虚构待取消")
	submitHolding(t, svc, plan.ID, "2026-11-01", []domain.Item{{
		Name: "虚构医疗", Code: "000001", MarketValueCents: 100_000,
	}})
	if _, err := svc.SetPlanAccount(ctx, plan.ID, true, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: plan.ID, Items: []domain.PlanTarget{{
		Code: "000001", Name: "虚构医疗", TargetUnits: "10",
	}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanUnits(ctx, plan.ID, "000001", "3", ""); err != nil {
		t.Fatal(err)
	}
	external := newFundAccount(t, svc, "虚构雪球")
	submitHolding(t, svc, external.ID, "2026-11-01", []domain.Item{{
		Name: "虚构医疗", Code: "000001", MarketValueCents: 100_000,
	}})
	if _, err := svc.LinkPlanHolding(ctx, external.ID, "000001", plan.ID, "", "1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanAccount(ctx, plan.ID, false, nil, nil); err != nil {
		t.Fatal(err)
	}
	targets, err := st.ListPlanTargets(ctx, plan.ID)
	if err != nil || len(targets) != 0 {
		t.Fatalf("targets after unmark = %+v, err = %v", targets, err)
	}
	units, err := st.ListPlanUnits(ctx, plan.ID)
	if err != nil || len(units) != 0 {
		t.Fatalf("units after unmark = %+v, err = %v", units, err)
	}
	links, err := st.ListPlanLinks(ctx, plan.ID)
	if err != nil || len(links) != 0 {
		t.Fatalf("links after unmark = %+v, err = %v", links, err)
	}
}

// 回归：长赢-150 和长赢-S 都挂在且慢下，必须能先后标记为两个计划账户，
// 各自的份数互不覆盖。
func TestMultiplePlanAccountsCanBeMarked(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	first := newFundAccount(t, svc, "虚构长赢-150")
	second := newFundAccount(t, svc, "虚构长赢-S")
	for _, account := range []*domain.Account{first, second} {
		submitHolding(t, svc, account.ID, "2026-11-01", []domain.Item{{
			Name: "虚构医疗", Code: "000001", MarketValueCents: 100_000,
		}})
	}
	if _, err := svc.SetPlanAccount(ctx, first.ID, true, stringp("150"), int64p(100_000)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanAccount(ctx, second.ID, true, stringp("150"), int64p(100_000)); err != nil {
		t.Fatalf("mark second plan account: %v", err)
	}
	plans, err := svc.Plans(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 2 {
		t.Fatalf("plans = %+v", plans)
	}
	names := map[string]bool{}
	for _, plan := range plans {
		names[plan.Name] = true
	}
	if !names["虚构长赢-150"] || !names["虚构长赢-S"] {
		t.Fatalf("plan names = %v", names)
	}
	if _, err := svc.SetPlanUnits(ctx, first.ID, "000001", "3", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanUnits(ctx, second.ID, "000001", "5.5", ""); err != nil {
		t.Fatal(err)
	}
	firstProgress, err := svc.PlanProgress(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	secondProgress, err := svc.PlanProgress(ctx, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := progressItem(t, firstProgress, "000001"); got.MyUnits == nil || *got.MyUnits != "3" {
		t.Fatalf("first plan units = %+v", got)
	}
	if got := progressItem(t, secondProgress, "000001"); got.MyUnits == nil || *got.MyUnits != "5.5" {
		t.Fatalf("second plan units = %+v", got)
	}
}

// 回归：长赢-S 可以不设基准份数。没有基准时仍算目标差额，但不返回完成度。
func TestPlanBaseUnitsOptional(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	withBase := newFundAccount(t, svc, "虚构长赢-150")
	withoutBase := newFundAccount(t, svc, "虚构长赢-S")
	for _, account := range []*domain.Account{withBase, withoutBase} {
		submitHolding(t, svc, account.ID, "2026-11-01", []domain.Item{{
			Name: "虚构医疗", Code: "000001", Quantity: "100", MarketValueCents: 100_000,
		}})
	}
	if _, err := svc.SetPlanAccount(ctx, withBase.ID, true, stringp("150"), int64p(100_000)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanAccount(ctx, withoutBase.ID, true, nil, int64p(100_000)); err != nil {
		t.Fatal(err)
	}
	for _, account := range []*domain.Account{withBase, withoutBase} {
		if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: account.ID, Items: []domain.PlanTarget{{
			Code: "000001", Name: "虚构医疗", TargetUnits: "10",
		}}}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SetPlanUnits(ctx, account.ID, "000001", "5", ""); err != nil {
			t.Fatal(err)
		}
	}

	based, err := svc.PlanProgress(ctx, withBase.ID)
	if err != nil {
		t.Fatal(err)
	}
	if based.BaseUnits == nil || *based.BaseUnits != "150" || based.Percent == nil {
		t.Fatalf("plan with base = %+v", based)
	}
	if got := progressItem(t, based, "000001"); got.Percent == nil {
		t.Fatalf("item with base = %+v", got)
	}

	unbased, err := svc.PlanProgress(ctx, withoutBase.ID)
	if err != nil {
		t.Fatal(err)
	}
	if unbased.BaseUnits != nil || unbased.Percent != nil {
		t.Fatalf("plan without base = %+v", unbased)
	}
	got := progressItem(t, unbased, "000001")
	if got.Percent != nil || got.GapUnits != "5" || got.TotalUnits != "5" {
		t.Fatalf("item without base = %+v", got)
	}

	// MCP set_plan_targets 传空字符串可以清掉已有基准。
	cleared, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: withBase.ID, BaseUnits: stringp("")})
	if err != nil {
		t.Fatal(err)
	}
	if cleared.BaseUnits != nil || cleared.Percent != nil {
		t.Fatalf("cleared plan = %+v", cleared)
	}
}

// 品种对比表从最新已确认快照读当前持仓份额和金额，快照里没有时留空。
func TestPlanItemQuantityFromSnapshot(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	plan := newFundAccount(t, svc, "虚构长赢持仓")
	submitHolding(t, svc, plan.ID, "2026-11-01", []domain.Item{{
		Name: "虚构医疗", Code: "000001", Quantity: "123.45", MarketValueCents: 100_000,
	}})
	if _, err := svc.SetPlanAccount(ctx, plan.ID, true, nil, int64p(100_000)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanUnits(ctx, plan.ID, "000001", "2", ""); err != nil {
		t.Fatal(err)
	}
	progress, err := svc.PlanProgress(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := progressItem(t, progress, "000001")
	if !got.InSnapshot || got.Quantity != "123.45" || got.MarketValueCents != 100_000 {
		t.Fatalf("snapshot item = %+v", got)
	}

	// 卖光后新快照没有这只基金，份数登记仍在，但持仓份额和金额为空。
	submitHolding(t, svc, plan.ID, "2026-11-02", []domain.Item{})
	progress, err = svc.PlanProgress(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	got = progressItem(t, progress, "000001")
	if got.InSnapshot || got.Quantity != "" || got.MarketValueCents != 0 {
		t.Fatalf("missing snapshot item = %+v", got)
	}
	if got.MyUnits == nil || *got.MyUnits != "2" {
		t.Fatalf("manual units lost = %+v", got)
	}
}
