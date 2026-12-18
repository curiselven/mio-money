package domain_test

import (
	"context"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
)

func submitHistoryCash(t *testing.T, svc *domain.Service, accountID, asOf string, cash int64) {
	t.Helper()
	if _, err := svc.Submit(context.Background(), domain.SubmitInput{
		AccountID: accountID, AsOf: asOf, Source: domain.SourceManual, CashCents: &cash,
	}); err != nil {
		t.Fatalf("submit %s %s: %v", accountID, asOf, err)
	}
}

// 防止补录的新账户被算成净资产上涨。
func TestHistorySeparatesOnboardingFromComparableChange(t *testing.T) {
	svc := newChangeTestService(t)
	old := newChangeAccount(t, svc, "示例现金", domain.AccountCash, "")
	added := newChangeAccount(t, svc, "示例补录账户", domain.AccountOther, "")
	submitHistoryCash(t, svc, old.ID, "2026-01-01", 100_000)
	submitHistoryCash(t, svc, old.ID, "2026-02-01", 110_000)
	submitHistoryCash(t, svc, added.ID, "2026-02-01", 500_000)
	submitHistoryCash(t, svc, old.ID, "2026-03-01", 120_000)

	history, err := svc.History(context.Background(), "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(history.Points) != 3 {
		t.Fatalf("points = %+v", history.Points)
	}
	first, second, third := history.Points[0], history.Points[1], history.Points[2]
	if first.AsOf != "2026-01-01" || first.ValueCents != 100_000 || first.OnboardingCents != 100_000 ||
		first.ComparableChangeCents != nil {
		t.Fatalf("first point = %+v", first)
	}
	if second.ValueCents != 610_000 || second.OnboardingCents != 500_000 ||
		second.ComparableChangeCents == nil || *second.ComparableChangeCents != 10_000 {
		t.Fatalf("second point = %+v", second)
	}
	if third.ValueCents != 620_000 || third.OnboardingCents != 0 ||
		third.ComparableChangeCents == nil || *third.ComparableChangeCents != 10_000 {
		t.Fatalf("third point = %+v", third)
	}

	// A from filter keeps the date before it as the comparison base and does
	// not report an account that appeared earlier as onboarding again.
	window, err := svc.History(context.Background(), "", "2026-02-01", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(window.Points) != 2 || window.Points[0].AsOf != "2026-02-01" ||
		window.Points[0].OnboardingCents != 500_000 ||
		window.Points[0].ComparableChangeCents == nil || *window.Points[0].ComparableChangeCents != 10_000 ||
		window.Points[1].ComparableChangeCents == nil || *window.Points[1].ComparableChangeCents != 10_000 {
		t.Fatalf("window = %+v", window.Points)
	}

	// A single-account history reports that account's own first snapshot.
	single, err := svc.History(context.Background(), added.ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(single.Points) != 1 || single.Points[0].OnboardingCents != 500_000 ||
		single.Points[0].ComparableChangeCents != nil {
		t.Fatalf("single account = %+v", single.Points)
	}
}

// 防止同一日期多个账户首次入账时后一个覆盖前一个的入账金额。
func TestHistoryAccumulatesOnboardingOnOneDate(t *testing.T) {
	svc := newChangeTestService(t)
	first := newChangeAccount(t, svc, "示例组合一", domain.AccountFund, "")
	second := newChangeAccount(t, svc, "示例组合二", domain.AccountFund, "")
	submitHistoryCash(t, svc, first.ID, "2026-01-01", 10_000)
	submitHistoryCash(t, svc, second.ID, "2026-01-01", 20_000)

	history, err := svc.History(context.Background(), "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(history.Points) != 1 || history.Points[0].ValueCents != 30_000 ||
		history.Points[0].OnboardingCents != 30_000 || history.Points[0].ComparableChangeCents != nil {
		t.Fatalf("points = %+v", history.Points)
	}
}

// 防止贷款计划从锚点日开始计算时被当成新账户入账。
func TestHistoryDoesNotTreatLoanPlanAsOnboarding(t *testing.T) {
	svc := newChangeTestService(t)
	ctx := context.Background()
	cash := newChangeAccount(t, svc, "示例现金", domain.AccountCash, "")
	loan := newChangeAccount(t, svc, "示例房贷", domain.AccountLiability, "")
	submitHistoryCash(t, svc, cash.ID, "2026-01-01", 100_000)
	if _, err := svc.SetLoanTerms(ctx, domain.SetLoanTermsInput{
		AccountID: loan.ID, AnchorDate: "2026-01-01", AnchorPrincipalCents: 60_000,
		AnnualRate: "3.10", Method: domain.LoanEqualInstallment, PaymentDay: 1, RemainingPeriods: 6,
	}); err != nil {
		t.Fatal(err)
	}

	history, err := svc.History(ctx, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(history.Points) == 0 {
		t.Fatal("empty history")
	}
	// Only the cash account's first snapshot counts as onboarding; the loan's
	// plan-generated balance on the same date must not be added to it.
	if history.Points[0].OnboardingCents != 100_000 {
		t.Fatalf("onboarding = %+v", history.Points[0])
	}
	for _, point := range history.Points[1:] {
		if point.OnboardingCents != 0 {
			t.Fatalf("loan plan counted as onboarding: %+v", history.Points)
		}
	}
}
