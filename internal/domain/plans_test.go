package domain_test

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
)

func newPlan(t *testing.T, svc *domain.Service, name string) *domain.PlanProgress {
	t.Helper()
	progress, err := svc.CreatePlan(context.Background(), domain.PlanInput{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return progress
}

func newPlanItem(t *testing.T, svc *domain.Service, planID, code, name, target string) *domain.PlanItemProgress {
	t.Helper()
	progress, err := svc.SavePlanItem(context.Background(), planID, "", code, name, target)
	if err != nil {
		t.Fatal(err)
	}
	for i := range progress.Items {
		if progress.Items[i].Code == code {
			return &progress.Items[i]
		}
	}
	t.Fatalf("item %s missing from %+v", code, progress.Items)
	return nil
}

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

// 防止手填份数与外部关联混在一起重复计算，或差额排序看反。
func TestPlanProgressCountsEachSourceSeparately(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	plan := newPlan(t, svc, "虚构长赢-150份")
	if plan.BaseUnits != "150" || plan.UnitCents != 100_000 {
		t.Fatalf("defaults = %+v", plan)
	}
	medical := newPlanItem(t, svc, plan.ID, "000001", "虚构医疗", "20")
	newPlanItem(t, svc, plan.ID, "000002", "虚构消费", "12")

	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "虚构雪球账户", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}
	cost := int64(120_000)
	submitHolding(t, svc, account.ID, "2026-11-01", []domain.Item{{
		Name: "虚构医疗", Code: "000001", MarketValueCents: 150_000, CostCents: &cost,
	}})

	// 外部份数默认采用成本（投入本金）折算，而不是会随涨跌漂移的市值。
	progress, err := svc.LinkPlanHolding(ctx, medical.ID, account.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanUnits(ctx, medical.ID, "8.5", "虚构对账"); err != nil {
		t.Fatal(err)
	}
	progress, err = svc.PlanProgress(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}

	got := progressItem(t, progress, "000001")
	if got.MyUnits == nil || *got.MyUnits != "8.5" || got.ExternalUnits != "1.2" ||
		got.TotalUnits != "9.7" || got.GapUnits != "10.3" {
		t.Fatalf("medical = %+v", got)
	}
	if got.Percent == nil || math.Abs(*got.Percent-48.5) > 1e-9 {
		t.Fatalf("percent = %v", got.Percent)
	}
	if len(got.External) != 1 || got.External[0].Units != "1.2" || got.External[0].SuggestedUnits != "1.2" ||
		got.External[0].SuggestedBasis != "cost" {
		t.Fatalf("external = %+v", got.External)
	}
	if progress.MyUnits != "8.5" || progress.ExternalUnits != "1.2" || progress.TotalUnits != "9.7" ||
		progress.TargetUnits != "32" || progress.GapUnits != "22.3" {
		t.Fatalf("plan totals = %+v", progress)
	}
	// 缺得最多的品种排在最前。
	if len(progress.Items) != 2 || progress.Items[0].Code != "000002" || progress.Items[1].Code != "000001" {
		t.Fatalf("items = %+v", progress.Items)
	}
}

// 防止外部份数被市值估算覆盖：主人确认的份数才是合计口径。
func TestPlanExternalUnitsAreOwnerDeclared(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	plan := newPlan(t, svc, "虚构长赢-S定投")
	item := newPlanItem(t, svc, plan.ID, "000003", "虚构医疗C", "10")
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "虚构支付宝账户", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}
	submitHolding(t, svc, account.ID, "2026-11-01", []domain.Item{{
		Name: "虚构医疗C", Code: "000003", MarketValueCents: 150_000,
	}})
	progress, err := svc.LinkPlanHolding(ctx, item.ID, account.ID, "1")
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
	if _, err := svc.SetPlanHoldingUnits(ctx, item.ID, account.ID, "1.75"); err != nil {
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

// 防止手填份数只保留最后一次而丢掉修改历史与时间。
func TestPlanManualUnitsKeepHistory(t *testing.T) {
	svc, st := newTestServiceAndStore(t)
	ctx := context.Background()
	plan := newPlan(t, svc, "虚构历史计划")
	item := newPlanItem(t, svc, plan.ID, "000001", "虚构医疗", "20")
	if _, err := svc.SetPlanUnits(ctx, item.ID, "8.50", "第一次"); err != nil {
		t.Fatal(err)
	}
	progress, err := svc.SetPlanUnits(ctx, item.ID, "9.25", "第二次")
	if err != nil {
		t.Fatal(err)
	}
	got := progressItem(t, progress, "000001")
	if got.MyUnits == nil || *got.MyUnits != "9.25" || got.MyUnitsNote != "第二次" || got.MyUnitsRecordedAt == nil {
		t.Fatalf("item = %+v", got)
	}
	entries, err := st.ListPlanUnitEntries(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Units != "8.5" || entries[1].Units != "9.25" {
		t.Fatalf("entries = %+v", entries)
	}
}

// 防止持仓从最新快照消失后仍被算进外部份数。
func TestPlanMissingExternalHoldingIsExcluded(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	plan := newPlan(t, svc, "虚构消失计划")
	item := newPlanItem(t, svc, plan.ID, "000001", "虚构医疗", "20")
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "虚构雪球账户", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}
	submitHolding(t, svc, account.ID, "2026-11-01", []domain.Item{{
		Name: "虚构医疗", Code: "000001", MarketValueCents: 150_000,
	}})
	if _, err := svc.LinkPlanHolding(ctx, item.ID, account.ID, "1.5"); err != nil {
		t.Fatal(err)
	}
	submitHolding(t, svc, account.ID, "2026-11-02", []domain.Item{})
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

// 防止同一外部持仓被关联到多个品种，重复计入合计。
func TestPlanLinkBelongsToOnlyOneItem(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	plan := newPlan(t, svc, "虚构唯一关联")
	first := newPlanItem(t, svc, plan.ID, "000001", "虚构医疗", "20")
	// A different plan may list the same fund code; the external holding still
	// belongs to exactly one item.
	otherPlan := newPlan(t, svc, "虚构另一计划")
	other := newPlanItem(t, svc, otherPlan.ID, "000001", "虚构医疗", "5")
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "虚构雪球账户", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}
	submitHolding(t, svc, account.ID, "2026-11-01", []domain.Item{
		{Name: "虚构医疗", Code: "000001", MarketValueCents: 150_000},
	})
	if _, err := svc.LinkPlanHolding(ctx, first.ID, account.ID, "1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LinkPlanHolding(ctx, other.ID, account.ID, "1"); err == nil {
		t.Fatal("same holding was linked to a second item in another plan")
	}
	candidates, err := svc.PlanHoldingCandidates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var linked string
	for _, candidate := range candidates {
		if candidate.AccountID == account.ID && candidate.Code == "000001" {
			linked = candidate.LinkedItemID
		}
	}
	if linked != first.ID {
		t.Fatalf("candidate link = %q", linked)
	}
}

// 防止 set_plan_targets 创建计划或删除未提交的品种。
func TestSetPlanTargetsUpsertsWithoutDeleting(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	plan := newPlan(t, svc, "虚构长赢-150份")
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{
		PlanName: plan.Name,
		Items:    []domain.PlanTarget{{Code: "000001", Name: "虚构医疗", TargetUnits: "20"}},
	}); err != nil {
		t.Fatal(err)
	}
	unit := int64(200_000)
	progress, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{
		PlanID:    plan.ID,
		BaseUnits: "150",
		UnitCents: &unit,
		Items:     []domain.PlanTarget{{Code: "000002", Name: "虚构消费", TargetUnits: "12"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if progress.UnitCents != 200_000 || progress.BaseUnits != "150" || len(progress.Items) != 2 {
		t.Fatalf("progress = %+v", progress)
	}
	if got := progressItem(t, progress, "000001"); got.TargetUnits != "20" {
		t.Fatalf("unlisted item changed = %+v", got)
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{
		PlanName: "不存在的计划",
		Items:    []domain.PlanTarget{{Code: "000001", Name: "虚构医疗", TargetUnits: "1"}},
	}); err == nil {
		t.Fatal("unknown plan was accepted")
	}
}

func TestPlanValidation(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	if _, err := svc.CreatePlan(ctx, domain.PlanInput{Name: " "}); err == nil {
		t.Fatal("empty plan name accepted")
	}
	if _, err := svc.CreatePlan(ctx, domain.PlanInput{Name: "虚构计划", BaseUnits: "0"}); err == nil {
		t.Fatal("zero base units accepted")
	}
	plan := newPlan(t, svc, "虚构校验计划")
	if _, err := svc.SavePlanItem(ctx, plan.ID, "", "000001", "虚构医疗", "-1"); err == nil {
		t.Fatal("negative target accepted")
	}
	if _, err := svc.SavePlanItem(ctx, plan.ID, "", "bad code!", "虚构医疗", "1"); err == nil {
		t.Fatal("invalid fund code accepted")
	}
	item := newPlanItem(t, svc, plan.ID, "000001", "虚构医疗", "20")
	if _, err := svc.SetPlanUnits(ctx, item.ID, "-1", ""); err == nil {
		t.Fatal("negative units accepted")
	}
	if _, err := svc.SetPlanUnits(ctx, item.ID, "1.234", ""); err == nil {
		t.Fatal("three decimals accepted")
	}
	if _, err := svc.SavePlanItem(ctx, plan.ID, item.ID, "000009", "虚构医疗", "20"); err == nil ||
		!strings.Contains(err.Error(), "代码不能修改") {
		t.Fatalf("code change error = %v", err)
	}
	if _, err := svc.SavePlanItem(ctx, plan.ID, "", "000001", "重复代码", "1"); err == nil {
		t.Fatal("duplicate fund code accepted")
	}
	if _, err := svc.CreatePlan(ctx, domain.PlanInput{Name: "虚构校验计划"}); err == nil {
		t.Fatal("duplicate plan name accepted")
	}
}
