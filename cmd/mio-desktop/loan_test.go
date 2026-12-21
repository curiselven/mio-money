package main

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

func newLoanTest(t *testing.T) (*LoanService, *domain.Service, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "mio.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	svc := domain.NewService(st, 0.2)
	return NewLoanService(svc), svc, st
}

func loanForm(accountID string) LoanFormInput {
	return LoanFormInput{
		AccountID:            accountID,
		AnchorDate:           "2026-01-01",
		AnchorPrincipalCents: 100_000_000,
		AnnualRate:           "3.10",
		Method:               "equal_installment",
		PaymentDay:           20,
		RemainingPeriods:     240,
	}
}

// 防止锚点预览写库或接受无效的扣款日期。
func TestLoanPreviewDoesNotWrite(t *testing.T) {
	ctx := context.Background()
	loans, svc, st := newLoanTest(t)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "测试房贷", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := loans.Preview(loanForm(account.ID))
	if err != nil {
		t.Fatal(err)
	}
	if preview.PaymentCents != 559_617 || preview.LastPaymentCents != 559_577 {
		t.Fatalf("preview = %+v", preview)
	}
	if preview.NextDate != "2026-01-20" || preview.LastDate != "2045-12-20" {
		t.Fatalf("preview = %+v", preview)
	}
	if preview.RemainingInterestCents != 34_308_040 {
		t.Fatalf("remaining interest = %d", preview.RemainingInterestCents)
	}
	if stored, err := st.GetLoan(ctx, account.ID); err != nil || stored != nil {
		t.Fatalf("preview must not store terms: %+v, err = %v", stored, err)
	}
	if confirmed, err := st.ListConfirmed(ctx, account.ID, "", ""); err != nil || len(confirmed) != 0 {
		t.Fatalf("preview must not write snapshots: %d, err = %v", len(confirmed), err)
	}

	invalid := loanForm(account.ID)
	invalid.PaymentDay = 32
	if _, err := loans.Preview(invalid); err == nil {
		t.Fatal("payment day 32 must fail")
	}
}

func TestLoanSaveWritesTermsAuditAndSync(t *testing.T) {
	ctx := context.Background()
	loans, svc, st := newLoanTest(t)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "测试房贷", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := loans.Save(loanForm(account.ID))
	if err != nil {
		t.Fatal(err)
	}
	if saved.AccountID != account.ID || saved.RemainingPeriods != 240 {
		t.Fatalf("saved = %+v", saved)
	}
	stored, err := st.GetLoan(ctx, account.ID)
	if err != nil || stored == nil || stored.AnnualRate != "3.10" {
		t.Fatalf("stored = %+v, err = %v", stored, err)
	}
	confirmed, err := st.ListConfirmed(ctx, account.ID, "", "")
	if err != nil || len(confirmed) < 2 {
		t.Fatalf("sync created %d snapshots, err = %v", len(confirmed), err)
	}
	audit, err := st.ListAudit(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range audit {
		if entry.Action == "loan_terms" && strings.Contains(entry.Detail, "来源 desktop") {
			found = true
		}
	}
	if !found {
		t.Fatalf("desktop audit entry missing: %+v", audit)
	}
}

func historyFormInput(accountID string) LoanHistoryFormInput {
	return LoanHistoryFormInput{
		AccountID:              accountID,
		OriginalPrincipalCents: 100_000_000,
		FirstPaymentDate:       "2026-01-20",
		TotalPeriods:           12,
		Method:                 "equal_installment",
		InitialAnnualRate:      "4.90",
		RateChanges:            []domain.LoanRateChange{{Date: "2026-06-25", AnnualRate: "5.00"}},
	}
}

func TestLoanHistoryPreviewDoesNotWrite(t *testing.T) {
	ctx := context.Background()
	loans, svc, st := newLoanTest(t)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "测试房贷", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	form := historyFormInput(account.ID)
	// 首期从三个月前开始、共 12 期，保证无论哪天运行都有已还期数和下一期。
	first := time.Now().AddDate(0, -3, 0)
	form.FirstPaymentDate = first.Format("2006-01-02")
	form.RateChanges = []domain.LoanRateChange{
		{Date: first.AddDate(0, 5, 5).Format("2006-01-02"), AnnualRate: "5.00"},
	}
	view, err := loans.PreviewHistory(form)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Periods) != 12 || view.PaidPeriods == 0 || view.Next == nil {
		t.Fatalf("view = %+v", view.LoanCalculation)
	}
	if view.Periods[0].PaymentCents != 8_556_166 {
		t.Fatalf("first payment = %d", view.Periods[0].PaymentCents)
	}
	if stored, err := st.GetLoanHistory(ctx, account.ID); err != nil || stored != nil {
		t.Fatalf("preview must not store history: %+v, err = %v", stored, err)
	}
	if confirmed, err := st.ListConfirmed(ctx, account.ID, "", ""); err != nil || len(confirmed) != 0 {
		t.Fatalf("preview must not write snapshots: %d, err = %v", len(confirmed), err)
	}

	invalid := form
	invalid.TotalPeriods = 0
	if _, err := loans.PreviewHistory(invalid); err == nil {
		t.Fatal("zero periods must fail")
	}
}

// 防止只比较今天以后的利息，或把减少月供误算成缩短期限。
func TestLoanHistoryPreviewPrepaymentSavings(t *testing.T) {
	form := LoanHistoryFormInput{
		OriginalPrincipalCents: 40_000,
		FirstPaymentDate:       "2020-01-31",
		TotalPeriods:           4,
		Method:                 "equal_principal",
		InitialAnnualRate:      "6",
		RateChanges:            []domain.LoanRateChange{{Date: "2019-12-01", AnnualRate: "12"}},
	}
	// 无提前还款时各期利息为 400、300、200、100 分；首期还款后再提前还 150 元。
	for _, tc := range []struct {
		mode          domain.PrepaymentMode
		interestSaved int64
		periodsSaved  int
	}{
		{"", 0, 0},
		{domain.PrepayShortenPeriods, 400, 1},
		{domain.PrepayReducePayment, 300, 0},
	} {
		if tc.mode != "" {
			form.Prepayments = []domain.LoanPrepayment{{Date: form.FirstPaymentDate, AmountCents: 15_000, Mode: tc.mode}}
		}
		view, err := new(LoanService).PreviewHistory(form)
		if err != nil {
			t.Fatal(err)
		}
		if view.InterestSavedCents != tc.interestSaved || view.PeriodsSaved != tc.periodsSaved {
			t.Errorf("%q: savings = (%d, %d), want (%d, %d)", tc.mode, view.InterestSavedCents, view.PeriodsSaved, tc.interestSaved, tc.periodsSaved)
		}
	}
}

// 防止试算接受首期前或末期当天的提前还款，尤其在末期遇到短月时。
func TestLoanHistoryPreviewPrepaymentDates(t *testing.T) {
	form := historyFormInput("acc_demo")
	form.FirstPaymentDate = "2024-01-31"
	form.TotalPeriods = 2
	for _, tc := range []struct {
		date string
		ok   bool
	}{{"2024-01-30", false}, {"2024-01-31", true}, {"2024-02-28", true}, {"2024-02-29", false}} {
		form.Prepayments = []domain.LoanPrepayment{{Date: tc.date, AmountCents: 1, Mode: domain.PrepayReducePayment}}
		_, err := new(LoanService).PreviewHistory(form)
		if (err == nil) != tc.ok {
			t.Errorf("date %s: valid = %t, err = %v", tc.date, tc.ok, err)
		}
	}
}

// 防止切换到完整历史时丢失提前还款，导致再次打开表单无法回填。
func TestLoanHistorySaveReplacesAnchor(t *testing.T) {
	ctx := context.Background()
	loans, svc, st := newLoanTest(t)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "测试房贷", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loans.Save(loanForm(account.ID)); err != nil {
		t.Fatal(err)
	}
	form := historyFormInput(account.ID)
	form.Prepayments = []domain.LoanPrepayment{{Date: "2026-02-20", AmountCents: 12_345, Mode: domain.PrepayReducePayment}}
	if _, err := loans.SaveHistory(form); err != nil {
		t.Fatal(err)
	}
	if terms, err := st.GetLoan(ctx, account.ID); err != nil || terms != nil {
		t.Fatalf("anchor terms should be gone: %+v, err = %v", terms, err)
	}
	history, err := st.GetLoanHistory(ctx, account.ID)
	if err != nil || history == nil || history.TotalPeriods != 12 {
		t.Fatalf("history = %+v, err = %v", history, err)
	}
	if confirmed, err := st.ListConfirmed(ctx, account.ID, "", ""); err != nil || len(confirmed) < 2 {
		t.Fatalf("snapshots = %d, err = %v", len(confirmed), err)
	}
	audit, err := st.ListAudit(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range audit {
		if entry.Action == "loan_history" && strings.Contains(entry.Detail, "来源 desktop") {
			found = true
		}
	}
	if !found {
		t.Fatalf("desktop history audit missing: %+v", audit)
	}

	overview, err := NewOverviewService(svc).Get("")
	if err != nil {
		t.Fatal(err)
	}
	if len(overview.Accounts) != 1 || overview.Accounts[0].Loan == nil || overview.Accounts[0].Loan.History == nil {
		t.Fatalf("overview = %+v", overview.Accounts)
	}
	if got := overview.Accounts[0].Loan.History.Prepayments; !slices.Equal(got, form.Prepayments) {
		t.Fatalf("reopened prepayments = %+v, want %+v", got, form.Prepayments)
	}
}

func TestLoanHistoryDisbursementAndPaidTotals(t *testing.T) {
	ctx := context.Background()
	loans, svc, st := newLoanTest(t)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "测试房贷", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	form := historyFormInput(account.ID)
	form.DisbursementDate = "2026-01-01"
	view, err := loans.PreviewHistory(form)
	if err != nil {
		t.Fatal(err)
	}
	// 19 days: 100000000 * 49/12000 * 19/30 = 258611.11 -> 258611.
	if view.Periods[0].InterestCents != 258_611 {
		t.Fatalf("first interest = %d", view.Periods[0].InterestCents)
	}
	if view.PaidPeriods == 0 || view.PaidTotalCents != view.PaidPrincipalCents+view.PaidInterestCents {
		t.Fatalf("paid totals = %+v", view.LoanCalculation)
	}
	if _, err := loans.SaveHistory(form); err != nil {
		t.Fatal(err)
	}
	history, err := st.GetLoanHistory(ctx, account.ID)
	if err != nil || history == nil || history.DisbursementDate != "2026-01-01" {
		t.Fatalf("history = %+v, err = %v", history, err)
	}
	savedView, err := svc.LoanHistory(ctx, account.ID)
	if err != nil || savedView.PrepaidCents != 0 || savedView.PaidTotalCents != savedView.PaidPrincipalCents+savedView.PaidInterestCents {
		t.Fatalf("saved view = %+v, err = %v", savedView, err)
	}
}

func TestLoanReconcileUsesFormPlan(t *testing.T) {
	loans, _, _ := newLoanTest(t)
	form := historyFormInput("acc_demo")
	view, err := loans.PreviewHistory(form)
	if err != nil {
		t.Fatal(err)
	}
	period := view.Periods[6]
	balance := period.BalanceCents
	result, err := loans.Reconcile(LoanReconcileInput{
		Plan: form,
		Samples: []domain.BankPeriodSample{{
			Date:           period.Date,
			PaymentCents:   period.PaymentCents,
			PrincipalCents: period.PrincipalCents,
			InterestCents:  period.InterestCents,
			BalanceCents:   &balance,
		}},
	})
	if err != nil || result.Matched != 1 || len(result.Samples) != 1 || !result.Samples[0].Matched {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
}

// 防止表单预览或保存丢失计息基准，并确保短首期从实际起息日起算。
func TestLoanFormDayCount(t *testing.T) {
	loans, svc, _ := newLoanTest(t)
	account, err := svc.UpsertAccount(t.Context(), domain.UpsertAccountInput{Name: "示例借款", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	terms := LoanFormInput{
		AccountID: account.ID, AnchorDate: "2026-12-21", PaymentDay: 22, RemainingPeriods: 2,
		AnchorPrincipalCents: 20_000_000, AnnualRate: "3.10", Method: "interest_only", DayCount: domain.Act365,
	}
	history := LoanHistoryFormInput{
		AccountID: account.ID, DisbursementDate: terms.AnchorDate, FirstPaymentDate: "2026-12-22", TotalPeriods: 2,
		OriginalPrincipalCents: terms.AnchorPrincipalCents, InitialAnnualRate: terms.AnnualRate, Method: terms.Method, DayCount: terms.DayCount,
	}
	if p, err := loans.Preview(terms); err != nil || p.PaymentCents != 1699 {
		t.Fatalf("锚点首期 %+v, %v", p, err)
	}
	if p, err := loans.PreviewHistory(history); err != nil || p.Periods[0].InterestCents != 1699 {
		t.Fatalf("历史首期 %+v, %v", p, err)
	}
	if saved, err := loans.Save(terms); err != nil || saved.DayCount != domain.Act365 {
		t.Fatalf("保存锚点 %+v, %v", saved, err)
	}
	if saved, err := loans.SaveHistory(history); err != nil || saved.DayCount != domain.Act365 {
		t.Fatalf("保存历史 %+v, %v", saved, err)
	}
	terms.DayCount, history.DayCount = "unknown", "unknown"
	if _, err := loans.Preview(terms); err == nil || !strings.Contains(err.Error(), "计息基准") {
		t.Fatalf("锚点基准错误 %v", err)
	}
	if _, err := loans.PreviewHistory(history); err == nil || !strings.Contains(err.Error(), "计息基准") {
		t.Fatalf("历史基准错误 %v", err)
	}
}
