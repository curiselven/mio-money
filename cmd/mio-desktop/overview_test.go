package main

import (
	"context"
	"math"
	"path/filepath"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

func newOverviewWithStore(t *testing.T) (*OverviewService, *domain.Service, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "mio.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SetConfirmLargeChanges(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	svc := domain.NewService(st, 0.2)
	return NewOverviewService(svc), svc, st
}

func newOverview(t *testing.T) (*OverviewService, *domain.Service) {
	overview, svc, _ := newOverviewWithStore(t)
	return overview, svc
}

func submitConfirmed(t *testing.T, svc *domain.Service, accountID, asOf string, value int64) {
	t.Helper()
	result, err := svc.Submit(context.Background(), domain.SubmitInput{
		AccountID: accountID,
		AsOf:      asOf,
		Source:    domain.SourceMCP,
		Items:     []domain.Item{{Name: "测试持仓", Code: "000001", Quantity: "10", MarketValueCents: value}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status == domain.StatusPending {
		if _, err := svc.Confirm(context.Background(), result.SnapshotID); err != nil {
			t.Fatal(err)
		}
	}
}

func submitCashConfirmed(t *testing.T, svc *domain.Service, accountID, asOf string, cash int64) {
	t.Helper()
	result, err := svc.Submit(context.Background(), domain.SubmitInput{
		AccountID: accountID,
		AsOf:      asOf,
		Source:    domain.SourceMCP,
		CashCents: &cash,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status == domain.StatusPending {
		if _, err := svc.Confirm(context.Background(), result.SnapshotID); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOverviewEmpty(t *testing.T) {
	overview, _ := newOverview(t)
	got, err := overview.Get("")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Empty || got.NetCents != 0 || len(got.Accounts) != 0 || len(got.History) != 0 {
		t.Fatalf("overview = %+v", got)
	}
	if got.ChangeCents != nil || got.ChangePercent != nil || got.PendingCount != 0 {
		t.Fatalf("overview = %+v", got)
	}
	if got.StaleAfterDays != 14 {
		t.Fatalf("stale_after_days = %d, want 14", got.StaleAfterDays)
	}
}

func TestOverviewIgnoresUnconfirmedSnapshots(t *testing.T) {
	ctx := context.Background()
	overview, svc := newOverview(t)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "测试账户", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}
	submitConfirmed(t, svc, account.ID, "2020-01-01", 100_000)
	submitConfirmed(t, svc, account.ID, "2020-01-02", 110_000)

	pending, err := svc.Submit(ctx, domain.SubmitInput{
		AccountID: account.ID, AsOf: "2020-01-03", Source: domain.SourceMCP,
		Items: []domain.Item{{Name: "测试持仓", MarketValueCents: 500_000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	rejected, err := svc.Submit(ctx, domain.SubmitInput{
		AccountID: account.ID, AsOf: "2020-01-04", Source: domain.SourceMCP,
		Items: []domain.Item{{Name: "测试持仓", MarketValueCents: 700_000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Reject(ctx, rejected.SnapshotID, "测试丢弃"); err != nil {
		t.Fatal(err)
	}

	got, err := overview.Get("")
	if err != nil {
		t.Fatal(err)
	}
	if got.NetCents != 110_000 || got.AssetsCents != 110_000 || got.LiabilitiesCents != 0 {
		t.Fatalf("overview = %+v", got)
	}
	if len(got.History) != 2 || got.History[0].ValueCents != 100_000 || got.History[1].ValueCents != 110_000 {
		t.Fatalf("history = %+v", got.History)
	}
	if got.AsOf != "2020-01-02" || len(got.Accounts) != 1 || got.Accounts[0].AsOf != "2020-01-02" {
		t.Fatalf("overview = %+v", got)
	}
	if got.ChangeCents == nil || *got.ChangeCents != 10_000 ||
		got.ChangePercent == nil || math.Abs(*got.ChangePercent-10) > 0.0001 {
		t.Fatalf("change = %v / %v", got.ChangeCents, got.ChangePercent)
	}
	if got.PendingCount != 1 {
		t.Fatalf("pending count = %d, want 1", got.PendingCount)
	}
	if pending.Status != domain.StatusPending {
		t.Fatalf("pending = %+v", pending)
	}
}

func TestOverviewAccountShares(t *testing.T) {
	ctx := context.Background()
	overview, svc := newOverview(t)
	stock, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "股票账户", Type: domain.AccountStock})
	if err != nil {
		t.Fatal(err)
	}
	fund, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "基金账户", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}
	liability, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "信用卡", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	submitConfirmed(t, svc, stock.ID, "2020-02-01", 300_000)
	submitConfirmed(t, svc, fund.ID, "2020-02-01", 700_000)
	submitCashConfirmed(t, svc, liability.ID, "2020-02-01", -200_000)

	got, err := overview.Get("")
	if err != nil {
		t.Fatal(err)
	}
	if got.AssetsCents != 1_000_000 || got.LiabilitiesCents != 200_000 || got.NetCents != 800_000 {
		t.Fatalf("overview = %+v", got)
	}
	if len(got.Accounts) != 3 || got.Accounts[0].Name != "基金账户" {
		t.Fatalf("accounts = %+v", got.Accounts)
	}
	var assetShareSum float64
	for _, account := range got.Accounts {
		if account.Type != domain.AccountLiability {
			assetShareSum += account.SharePercent
		}
	}
	if math.Abs(assetShareSum-100) > 0.01 {
		t.Fatalf("asset share sum = %v, accounts = %+v", assetShareSum, got.Accounts)
	}
	shares := map[string]float64{}
	for _, account := range got.Accounts {
		shares[account.Name] = account.SharePercent
	}
	if math.Abs(shares["股票账户"]-30) > 0.01 ||
		math.Abs(shares["基金账户"]-70) > 0.01 ||
		math.Abs(shares["信用卡"]+20) > 0.01 {
		t.Fatalf("shares = %+v", shares)
	}
	if got.ChangeCents != nil {
		t.Fatalf("single history point must not show a change: %+v", got)
	}
}

func TestOverviewPortfolioSharesUseAssetsOnce(t *testing.T) {
	ctx := context.Background()
	overview, svc := newOverview(t)
	top, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例账户", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}
	first, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例组合一", ParentID: top.ID})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例组合二", ParentID: top.ID})
	if err != nil {
		t.Fatal(err)
	}
	submitConfirmed(t, svc, first.ID, "2026-02-01", 300_000)
	submitConfirmed(t, svc, second.ID, "2026-03-01", 700_000)

	got, err := overview.Get("")
	if err != nil {
		t.Fatal(err)
	}
	if got.AssetsCents != 1_000_000 || got.NetCents != 1_000_000 || len(got.Accounts) != 3 {
		t.Fatalf("overview = %+v", got)
	}
	byID := map[string]OverviewAccount{}
	for _, account := range got.Accounts {
		byID[account.AccountID] = account
	}
	if byID[top.ID].ValueCents != 0 || byID[top.ID].SharePercent != 0 || !byID[top.ID].HasChildren {
		t.Fatalf("parent must aggregate on the client, not in net worth: %+v", byID[top.ID])
	}
	if math.Abs(byID[first.ID].SharePercent-30) > 0.01 ||
		math.Abs(byID[second.ID].SharePercent-70) > 0.01 {
		t.Fatalf("portfolio shares = %+v", byID)
	}
}

func TestOverviewSkipsArchivedAccounts(t *testing.T) {
	ctx := context.Background()
	overview, svc, st := newOverviewWithStore(t)
	active, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "在用账户", Type: domain.AccountCash})
	if err != nil {
		t.Fatal(err)
	}
	archived, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "归档账户", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}
	submitCashConfirmed(t, svc, active.ID, "2026-10-01", 100_000)
	submitConfirmed(t, svc, archived.ID, "2026-10-01", 900_000)
	stored, err := st.GetAccount(ctx, archived.ID)
	if err != nil {
		t.Fatal(err)
	}
	stored.Archived = true
	if err := st.UpsertAccount(ctx, stored); err != nil {
		t.Fatal(err)
	}

	got, err := overview.Get("")
	if err != nil {
		t.Fatal(err)
	}
	if got.AssetsCents != 100_000 || got.NetCents != 100_000 {
		t.Fatalf("archived account counted in net worth: %+v", got)
	}
	if len(got.Accounts) != 1 || got.Accounts[0].AccountID != active.ID {
		t.Fatalf("archived account listed on home: %+v", got.Accounts)
	}
}

// 防止首页负债与计划本金不同步。
func TestOverviewShowsLoanBriefing(t *testing.T) {
	ctx := context.Background()
	overview, svc := newOverview(t)
	loanAccount, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "测试房贷", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetLoanTerms(ctx, domain.SetLoanTermsInput{
		AccountID: loanAccount.ID, AnchorDate: "2026-01-01", AnchorPrincipalCents: 100_000_000,
		AnnualRate: "3.10", Method: domain.LoanEqualInstallment, PaymentDay: 20, RemainingPeriods: 240,
	}); err != nil {
		t.Fatal(err)
	}

	got, err := overview.Get("")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Accounts) != 1 {
		t.Fatalf("accounts = %+v", got.Accounts)
	}
	loan := got.Accounts[0].Loan
	if loan == nil {
		t.Fatal("loan briefing is missing")
	}
	expected, err := svc.Loan(ctx, loanAccount.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Accounts[0].ValueCents != -expected.BalanceCents || got.LiabilitiesCents != expected.BalanceCents || loan.RemainingPeriods != expected.RemainingPeriods ||
		loan.RemainingInterestCents != expected.RemainingInterestCents ||
		loan.BalanceCents != expected.BalanceCents {
		t.Fatalf("loan = %+v, expected = %+v", loan, expected)
	}
	if loan.Terms.AnchorDate != "2026-01-01" || loan.Terms.AnnualRate != "3.10" || loan.Terms.PaymentDay != 20 {
		t.Fatalf("terms for prefilling = %+v", loan.Terms)
	}
	if expected.Next != nil && (loan.NextDate != expected.Next.Date || loan.NextPaymentCents != expected.Next.PaymentCents) {
		t.Fatalf("loan = %+v, expected = %+v", loan, expected)
	}
}

func TestOverviewLiabilityWithoutLoanHasNoBriefing(t *testing.T) {
	ctx := context.Background()
	overview, svc := newOverview(t)
	card, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "信用卡", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	submitCashConfirmed(t, svc, card.ID, "2026-01-01", -200_000)

	got, err := overview.Get("")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Accounts) != 1 || got.Accounts[0].Loan != nil {
		t.Fatalf("liability without loan terms must have no briefing: %+v", got.Accounts)
	}
}

func TestOverviewNestsPortfoliosUnderAccounts(t *testing.T) {
	ctx := context.Background()
	overview, svc := newOverview(t)
	top, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例账户", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}
	portfolio, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例组合", ParentID: top.ID})
	if err != nil {
		t.Fatal(err)
	}
	submitConfirmed(t, svc, portfolio.ID, "2026-11-17", 100_000)

	got, err := overview.Get("")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Accounts) != 2 {
		t.Fatalf("accounts = %+v", got.Accounts)
	}
	if got.Accounts[0].AccountID != top.ID || got.Accounts[0].Depth != 0 ||
		got.Accounts[1].AccountID != portfolio.ID || got.Accounts[1].Depth != 1 ||
		got.Accounts[1].ParentID != top.ID {
		t.Fatalf("accounts = %+v", got.Accounts)
	}
}

func TestOverviewMemberScopeAndSummary(t *testing.T) {
	ctx := context.Background()
	overview, svc, st := newOverviewWithStore(t)
	if _, err := st.AddFamilyMember(ctx, "示例成员A"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddFamilyMember(ctx, "示例成员B"); err != nil {
		t.Fatal(err)
	}

	aTop, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例成员A账户", Type: domain.AccountFund, Owner: ownerp("示例成员A")})
	if err != nil {
		t.Fatal(err)
	}
	aChild, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例成员A组合", ParentID: aTop.ID})
	if err != nil {
		t.Fatal(err)
	}
	bCash, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例成员B现金", Type: domain.AccountCash, Owner: ownerp("示例成员B")})
	if err != nil {
		t.Fatal(err)
	}
	bCard, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例成员B信用卡", Type: domain.AccountLiability, Owner: ownerp("示例成员B")})
	if err != nil {
		t.Fatal(err)
	}
	uCash, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例未归属现金", Type: domain.AccountCash})
	if err != nil {
		t.Fatal(err)
	}
	submitCashConfirmed(t, svc, aChild.ID, "2026-01-01", 100_000)
	submitCashConfirmed(t, svc, aChild.ID, "2026-02-01", 110_000)
	submitCashConfirmed(t, svc, bCash.ID, "2026-01-01", 50_000)
	submitCashConfirmed(t, svc, bCash.ID, "2026-02-01", 55_000)
	submitCashConfirmed(t, svc, bCard.ID, "2026-01-01", -20_000)
	submitCashConfirmed(t, svc, bCard.ID, "2026-02-01", -22_000)
	submitCashConfirmed(t, svc, uCash.ID, "2026-01-01", 5_000)
	submitCashConfirmed(t, svc, uCash.ID, "2026-02-01", 5_500)

	whole, err := overview.Get("")
	if err != nil {
		t.Fatal(err)
	}
	if whole.Scope != "" || whole.NetCents != 148_500 || whole.AssetsCents != 170_500 || whole.LiabilitiesCents != 22_000 {
		t.Fatalf("whole overview = %+v", whole)
	}
	if len(whole.Accounts) != 5 || len(whole.Members) != 4 {
		t.Fatalf("whole accounts/members = %d/%d", len(whole.Accounts), len(whole.Members))
	}
	names := make([]string, len(whole.Members))
	var netSum, assetSum, liabilitySum int64
	var countSum int
	for i, member := range whole.Members {
		names[i] = member.Name
		netSum += member.NetCents
		assetSum += member.AssetsCents
		liabilitySum += member.LiabilitiesCents
		countSum += member.AccountCount
	}
	if names[0] != "我" || names[1] != "示例成员A" || names[2] != "示例成员B" || names[3] != "未归属" || !whole.Members[3].Unowned {
		t.Fatalf("member order = %+v", whole.Members)
	}
	if netSum != whole.NetCents || assetSum != whole.AssetsCents || liabilitySum != whole.LiabilitiesCents || countSum != len(whole.Accounts) {
		t.Fatalf("member summary sums = %d/%d/%d/%d, whole = %+v", netSum, assetSum, liabilitySum, countSum, whole)
	}
	if whole.Members[1].NetCents != 110_000 || whole.Members[1].AccountCount != 2 ||
		whole.Members[2].NetCents != 33_000 || whole.Members[2].AssetsCents != 55_000 ||
		whole.Members[2].LiabilitiesCents != 22_000 || whole.Members[2].AccountCount != 2 ||
		whole.Members[3].NetCents != 5_500 || whole.Members[3].AccountCount != 1 {
		t.Fatalf("member summaries = %+v", whole.Members)
	}

	memberView, err := overview.Get("示例成员A")
	if err != nil {
		t.Fatal(err)
	}
	if memberView.Scope != "示例成员A" || memberView.NetCents != 110_000 || memberView.AssetsCents != 110_000 || memberView.LiabilitiesCents != 0 {
		t.Fatalf("member A overview = %+v", memberView)
	}
	if len(memberView.Accounts) != 2 || memberView.Accounts[0].AccountID != aTop.ID || memberView.Accounts[1].AccountID != aChild.ID {
		t.Fatalf("member A accounts = %+v", memberView.Accounts)
	}
	if len(memberView.History) != 2 || memberView.History[0].ValueCents != 100_000 || memberView.History[1].ValueCents != 110_000 {
		t.Fatalf("member A history = %+v", memberView.History)
	}
	if memberView.ChangeCents == nil || *memberView.ChangeCents != 10_000 {
		t.Fatalf("member A change = %v", memberView.ChangeCents)
	}
	if memberView.AssetClasses == nil || memberView.AssetClasses.TotalCents != 110_000 {
		t.Fatalf("member A asset classes = %+v", memberView.AssetClasses)
	}

	bView, err := overview.Get("示例成员B")
	if err != nil {
		t.Fatal(err)
	}
	if bView.NetCents != 33_000 || bView.AssetsCents != 55_000 || bView.LiabilitiesCents != 22_000 || len(bView.Accounts) != 2 {
		t.Fatalf("member B overview = %+v", bView)
	}
	if len(bView.History) != 2 || bView.History[0].ValueCents != 30_000 || bView.History[1].ValueCents != 33_000 {
		t.Fatalf("member B history = %+v", bView.History)
	}
	if bView.AssetClasses == nil || bView.AssetClasses.TotalCents != 55_000 {
		t.Fatalf("member B asset classes = %+v", bView.AssetClasses)
	}

	unownedView, err := overview.Get(domain.UnownedScope)
	if err != nil {
		t.Fatal(err)
	}
	if unownedView.Scope != domain.UnownedScope || unownedView.NetCents != 5_500 || len(unownedView.Accounts) != 1 || unownedView.Accounts[0].AccountID != uCash.ID {
		t.Fatalf("unowned overview = %+v", unownedView)
	}
	if _, err := overview.Get("不存在的成员"); err == nil {
		t.Fatal("unknown member scope accepted")
	}

	change, err := NewChangeService(svc).Explain("2026-01-01", "2026-02-01", true, "示例成员A")
	if err != nil {
		t.Fatal(err)
	}
	if change.ChangeCents != 10_000 || len(change.Accounts) != 1 || change.Accounts[0].AccountID != aChild.ID {
		t.Fatalf("member A change = %+v", change)
	}
}

func TestOverviewOmitsUnownedBucketWhenNoUnownedAccounts(t *testing.T) {
	ctx := context.Background()
	overview, svc, st := newOverviewWithStore(t)
	if _, err := st.AddFamilyMember(ctx, "示例成员A"); err != nil {
		t.Fatal(err)
	}
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例成员A账户", Type: domain.AccountCash, Owner: ownerp("示例成员A")})
	if err != nil {
		t.Fatal(err)
	}
	submitCashConfirmed(t, svc, account.ID, "2026-01-01", 10_000)
	got, err := overview.Get("")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Members) != 2 || got.Members[0].Name != "我" || got.Members[1].Name != "示例成员A" {
		t.Fatalf("members = %+v", got.Members)
	}
	for _, member := range got.Members {
		if member.Unowned {
			t.Fatalf("unexpected unowned bucket: %+v", got.Members)
		}
	}
}

// 防止补录新账户让总览顶部看起来像净资产暴涨。
func TestOverviewSeparatesOnboardingFromComparableChange(t *testing.T) {
	ctx := context.Background()
	overview, svc := newOverview(t)
	existing, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例现金", Type: domain.AccountCash})
	if err != nil {
		t.Fatal(err)
	}
	added, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例补录账户", Type: domain.AccountOther})
	if err != nil {
		t.Fatal(err)
	}
	submitCashConfirmed(t, svc, existing.ID, "2026-12-01", 100_000)
	submitCashConfirmed(t, svc, existing.ID, "2026-12-15", 110_000)
	submitCashConfirmed(t, svc, added.ID, "2026-12-15", 500_000)

	got, err := overview.Get("")
	if err != nil {
		t.Fatal(err)
	}
	if got.ChangeCents == nil || *got.ChangeCents != 510_000 {
		t.Fatalf("raw change = %v", got.ChangeCents)
	}
	if got.OnboardingCents != 500_000 {
		t.Fatalf("onboarding = %d", got.OnboardingCents)
	}
	if got.ComparableChangeCents == nil || *got.ComparableChangeCents != 10_000 {
		t.Fatalf("comparable change = %v", got.ComparableChangeCents)
	}
	if got.ComparableChangePercent == nil || math.Abs(*got.ComparableChangePercent-10) > 0.0001 {
		t.Fatalf("comparable percent = %v", got.ComparableChangePercent)
	}
	if len(got.History) != 2 || got.History[1].OnboardingCents != 500_000 ||
		got.History[1].ComparableChangeCents == nil || *got.History[1].ComparableChangeCents != 10_000 {
		t.Fatalf("history = %+v", got.History)
	}
}
