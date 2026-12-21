package domain_test

import (
	"context"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
)

func testHistory() domain.LoanHistory {
	return domain.LoanHistory{
		AccountID:              "acc_loan",
		OriginalPrincipalCents: 100_000_000,
		FirstPaymentDate:       "2026-01-20",
		TotalPeriods:           12,
		Method:                 domain.LoanEqualInstallment,
		InitialAnnualRate:      "4.90",
		RateChanges:            []domain.LoanRateChange{},
		Prepayments:            []domain.LoanPrepayment{},
	}
}

func TestHistoryKnownMonthlyPayment(t *testing.T) {
	h := testHistory()
	h.TotalPeriods = 360
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	if periods[0].PaymentCents != 530_727 {
		t.Fatalf("first payment = %d, want 530727", periods[0].PaymentCents)
	}
	var principal int64
	for _, p := range periods {
		principal += p.PrincipalCents
		if p.BalanceCents < 0 {
			t.Fatalf("negative balance: %+v", p)
		}
	}
	if principal != h.OriginalPrincipalCents || periods[len(periods)-1].BalanceCents != 0 {
		t.Fatalf("principal = %d, last = %+v", principal, periods[len(periods)-1])
	}
}

func TestHistoryRateChangeRecomputesPayment(t *testing.T) {
	h := testHistory()
	h.RateChanges = []domain.LoanRateChange{{Date: "2026-06-25", AnnualRate: "5.00"}}
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	if periods[5].Date != "2026-06-20" || periods[5].AnnualRate != "4.90" {
		t.Fatalf("period 6 = %+v", periods[5])
	}
	if periods[6].Date != "2026-07-20" || periods[6].AnnualRate != "5.00" {
		t.Fatalf("period 7 = %+v", periods[6])
	}
	if periods[5].PaymentCents == periods[6].PaymentCents {
		t.Fatalf("payment should be recomputed: %+v / %+v", periods[5], periods[6])
	}
	if periods[6].PrincipalRule != domain.PrincipalNewSchedule {
		t.Fatalf("transition rule = %+v", periods[6])
	}
	for i := 7; i < 11; i++ {
		if periods[i].PaymentCents != periods[7].PaymentCents {
			t.Fatalf("payment should stay fixed after the change: %+v", periods[i])
		}
	}
	if periods[len(periods)-1].BalanceCents != 0 {
		t.Fatalf("last = %+v", periods[len(periods)-1])
	}
}

func TestHistoryRateChangeOnPaymentDateStartsNextPeriod(t *testing.T) {
	h := testHistory()
	h.RateChanges = []domain.LoanRateChange{{Date: "2026-06-20", AnnualRate: "5.00"}}
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	if periods[5].AnnualRate != "4.90" || periods[6].AnnualRate != "5.00" {
		t.Fatalf("periods = %+v / %+v", periods[5], periods[6])
	}
	if periods[5].RateSplit || periods[6].RateSplit {
		t.Fatalf("payment-date change must not split: %+v / %+v", periods[5], periods[6])
	}
}

func TestHistoryRateChangeBetweenPaymentsStartsAtNextPayment(t *testing.T) {
	h := testHistory()
	h.RateChanges = []domain.LoanRateChange{{Date: "2026-06-05", AnnualRate: "5.00"}}
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	if periods[4].Date != "2026-05-20" || periods[4].AnnualRate != "4.90" {
		t.Fatalf("period 5 = %+v", periods[4])
	}
	if periods[5].Date != "2026-06-20" || periods[5].AnnualRate != "5.00" {
		t.Fatalf("period 6 = %+v", periods[5])
	}
}

func TestHistoryMultipleRateChanges(t *testing.T) {
	h := testHistory()
	h.RateChanges = []domain.LoanRateChange{
		{Date: "2026-04-01", AnnualRate: "5.00"},
		{Date: "2026-08-15", AnnualRate: "5.50"},
	}
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	if periods[2].AnnualRate != "4.90" || periods[3].AnnualRate != "5.00" || periods[7].AnnualRate != "5.50" {
		t.Fatalf("rates = %+v / %+v / %+v", periods[2], periods[3], periods[7])
	}
	for i := 4; i < 7; i++ {
		if periods[i].PaymentCents != periods[4].PaymentCents {
			t.Fatalf("payment should stay fixed between changes: %+v", periods[i])
		}
	}
	if periods[7].PaymentCents == periods[6].PaymentCents {
		t.Fatalf("payment should change at the second adjustment: %+v / %+v", periods[6], periods[7])
	}
	if periods[len(periods)-1].BalanceCents != 0 {
		t.Fatalf("last = %+v", periods[len(periods)-1])
	}
}

func TestHistoryEqualPrincipal(t *testing.T) {
	h := testHistory()
	h.Method = domain.LoanEqualPrincipal
	h.RateChanges = []domain.LoanRateChange{{Date: "2026-07-01", AnnualRate: "3.20"}}
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	if periods[0].PrincipalCents != 8_333_333 {
		t.Fatalf("first principal = %d", periods[0].PrincipalCents)
	}
	var principal int64
	for _, p := range periods {
		principal += p.PrincipalCents
		if p.PaymentCents != p.PrincipalCents+p.InterestCents {
			t.Fatalf("payment mismatch: %+v", p)
		}
	}
	if principal != h.OriginalPrincipalCents || periods[len(periods)-1].BalanceCents != 0 {
		t.Fatalf("principal = %d, last = %+v", principal, periods[len(periods)-1])
	}
}

func TestHistoryPrepaymentShortenPeriods(t *testing.T) {
	h := testHistory()
	h.Prepayments = []domain.LoanPrepayment{
		{Date: "2026-06-25", AmountCents: 30_000_000, Mode: domain.PrepayShortenPeriods},
	}
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	if len(periods) >= h.TotalPeriods {
		t.Fatalf("periods = %d, want fewer than %d", len(periods), h.TotalPeriods)
	}
	var principal, prepaid int64
	for _, p := range periods {
		principal += p.PrincipalCents
	}
	prepaid = 30_000_000
	if principal+prepaid != h.OriginalPrincipalCents {
		t.Fatalf("principal = %d + prepaid = %d", principal, prepaid)
	}
	if periods[len(periods)-1].BalanceCents != 0 {
		t.Fatalf("last = %+v", periods[len(periods)-1])
	}
}

func TestHistoryPrepaymentReducePayment(t *testing.T) {
	h := testHistory()
	h.Prepayments = []domain.LoanPrepayment{
		{Date: "2026-06-25", AmountCents: 30_000_000, Mode: domain.PrepayReducePayment},
	}
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	if len(periods) != h.TotalPeriods {
		t.Fatalf("periods = %d", len(periods))
	}
	if periods[6].PaymentCents >= periods[5].PaymentCents {
		t.Fatalf("payment should fall after prepayment: %+v / %+v", periods[5], periods[6])
	}
	var principal int64
	for _, p := range periods {
		principal += p.PrincipalCents
	}
	if principal+30_000_000 != h.OriginalPrincipalCents {
		t.Fatalf("principal = %d", principal)
	}
}

func TestHistoryAt(t *testing.T) {
	h := testHistory()
	view, err := domain.LoanHistoryAt(h, "2026-06-20")
	if err != nil {
		t.Fatal(err)
	}
	if view.PaidPeriods != 6 || view.RemainingPeriods != 6 {
		t.Fatalf("state = %+v", view.LoanCalculation)
	}
	if view.BalanceCents != view.Periods[5].BalanceCents {
		t.Fatalf("balance = %d", view.BalanceCents)
	}
	if view.Next == nil || view.Next.Date != "2026-07-20" {
		t.Fatalf("next = %+v", view.Next)
	}
	if view.RemainingInterestCents <= 0 {
		t.Fatalf("remaining interest = %d", view.RemainingInterestCents)
	}

	done, err := domain.LoanHistoryAt(h, "2027-01-20")
	if err != nil {
		t.Fatal(err)
	}
	if done.BalanceCents != 0 || done.Next != nil || done.RemainingPeriods != 0 || done.RemainingInterestCents != 0 {
		t.Fatalf("done = %+v", done.LoanCalculation)
	}
}

// 防止期中提前还款后余额仍停在上次扣款日，或在下次扣款时重复扣减。
func TestHistoryAtBalanceAfterMidPeriodPrepayment(t *testing.T) {
	h := domain.LoanHistory{
		AccountID:              "acc_demo_prepay",
		OriginalPrincipalCents: 120_000,
		FirstPaymentDate:       "2032-04-10",
		TotalPeriods:           4,
		Method:                 domain.LoanEqualPrincipal,
		InitialAnnualRate:      "3.00",
		Prepayments: []domain.LoanPrepayment{
			{Date: "2032-04-17", AmountCents: 15_000, Mode: domain.PrepayReducePayment},
		},
	}
	for _, tc := range []struct {
		date string
		want int64
	}{
		{"2032-04-16", 90_000},
		{"2032-04-17", 75_000},
		{"2032-05-10", 50_000},
	} {
		view, err := domain.LoanHistoryAt(h, tc.date)
		if err != nil {
			t.Fatal(err)
		}
		if view.BalanceCents != tc.want {
			t.Errorf("balance on %s = %d, want %d", tc.date, view.BalanceCents, tc.want)
		}
	}
}

func TestHistoryPaymentDayClampsToMonthEnd(t *testing.T) {
	h := testHistory()
	h.FirstPaymentDate = "2026-01-31"
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"2026-01-31", "2026-02-28", "2026-03-31", "2026-04-30"}
	for i, date := range want {
		if periods[i].Date != date {
			t.Fatalf("period %d = %s, want %s", i+1, periods[i].Date, date)
		}
	}
}

func TestHistoryDisbursementFirstInterest(t *testing.T) {
	h := testHistory()
	h.DisbursementDate = "2026-01-01"
	h.FirstPaymentDate = "2026-02-19"
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	// 49 days at 4.9%: 100000000 * 49/12000 * 49/30 = 666944.44 -> 666944.
	if periods[0].InterestCents != 666_944 {
		t.Fatalf("first interest = %d", periods[0].InterestCents)
	}
	if periods[0].PrincipalCents != 8_147_833 {
		t.Fatalf("first principal = %d", periods[0].PrincipalCents)
	}
	if periods[0].PaymentCents != 8_147_833+666_944 {
		t.Fatalf("first payment = %d", periods[0].PaymentCents)
	}
	if periods[1].PaymentCents != 8_556_166 {
		t.Fatalf("second payment = %d", periods[1].PaymentCents)
	}
	if periods[1].BalanceCents == periods[0].BalanceCents {
		t.Fatalf("balance must keep falling: %+v", periods[1])
	}
}

func TestHistoryDisbursementShortFirstPeriod(t *testing.T) {
	h := testHistory()
	h.DisbursementDate = "2026-01-10"
	h.FirstPaymentDate = "2026-01-20"
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	// 10 days: 100000000 * 49/12000 * 10/30 = 136111.11 -> 136111.
	if periods[0].InterestCents != 136_111 {
		t.Fatalf("first interest = %d", periods[0].InterestCents)
	}
}

func TestHistoryDisbursementDoesNotChangeBalances(t *testing.T) {
	plain := testHistory()
	withDate := testHistory()
	withDate.DisbursementDate = "2026-01-01"
	plainPeriods, err := domain.LoanHistorySchedule(plain)
	if err != nil {
		t.Fatal(err)
	}
	datePeriods, err := domain.LoanHistorySchedule(withDate)
	if err != nil {
		t.Fatal(err)
	}
	for i := range plainPeriods {
		if plainPeriods[i].BalanceCents != datePeriods[i].BalanceCents ||
			plainPeriods[i].PrincipalCents != datePeriods[i].PrincipalCents {
			t.Fatalf("period %d differs: %+v / %+v", i+1, plainPeriods[i], datePeriods[i])
		}
		if i > 0 && plainPeriods[i].PaymentCents != datePeriods[i].PaymentCents {
			t.Fatalf("period %d payment differs: %+v / %+v", i+1, plainPeriods[i], datePeriods[i])
		}
	}
	if plainPeriods[0].PaymentCents == datePeriods[0].PaymentCents {
		t.Fatalf("first payment should use day-count interest")
	}
}

func TestHistoryDisbursementEqualPrincipal(t *testing.T) {
	h := testHistory()
	h.Method = domain.LoanEqualPrincipal
	h.DisbursementDate = "2026-01-01"
	h.FirstPaymentDate = "2026-02-19"
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	if periods[0].PrincipalCents != 8_333_333 || periods[0].InterestCents != 666_944 {
		t.Fatalf("first = %+v", periods[0])
	}
}

func TestHistoryDisbursementValidation(t *testing.T) {
	for _, date := range []string{"2026-01-20", "2026-01-21"} {
		h := testHistory()
		h.DisbursementDate = date
		if _, err := domain.LoanHistorySchedule(h); err == nil {
			t.Fatalf("disbursement %s should be rejected", date)
		}
	}
}

func TestHistorySplitInterestSingleChange(t *testing.T) {
	h := testHistory()
	h.OriginalPrincipalCents = 100_000_000
	h.InitialAnnualRate = "5.00"
	h.FirstPaymentDate = "2026-01-20"
	h.RateChanges = []domain.LoanRateChange{{Date: "2026-01-01", AnnualRate: "4.00"}}
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	// 19 days new + 11 days old: 100000000 * (5.00*11 + 4.00*19) / 36000.
	if periods[0].InterestCents != 363_889 {
		t.Fatalf("first interest = %d, want 363889", periods[0].InterestCents)
	}
	if !periods[0].RateSplit || periods[0].AnnualRate != "4.00" {
		t.Fatalf("first period = %+v", periods[0])
	}
}

func TestHistorySplitInterestEqualPrincipal(t *testing.T) {
	h := testHistory()
	h.OriginalPrincipalCents = 100_000_000
	h.InitialAnnualRate = "5.00"
	h.FirstPaymentDate = "2026-01-20"
	h.TotalPeriods = 12
	h.Method = domain.LoanEqualPrincipal
	h.RateChanges = []domain.LoanRateChange{{Date: "2026-01-01", AnnualRate: "4.00"}}
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	// 100000000 * (5.00*11 + 4.00*19) / 36000 = 363888.89 -> 363889.
	if periods[0].InterestCents != 363_889 || !periods[0].RateSplit {
		t.Fatalf("first period = %+v", periods[0])
	}
	if periods[0].PrincipalCents != 8_333_333 {
		t.Fatalf("first principal = %d", periods[0].PrincipalCents)
	}
}

func TestHistorySplitInterestMultipleChanges(t *testing.T) {
	h := testHistory()
	h.RateChanges = []domain.LoanRateChange{
		{Date: "2026-03-05", AnnualRate: "5.50"},
		{Date: "2026-03-12", AnnualRate: "5.20"},
	}
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	// Period 3 ends 2026-03-20; window 02-18..03-20 is 15 + 7 + 8 = 30 days.
	if !periods[2].RateSplit {
		t.Fatalf("period 3 = %+v", periods[2])
	}
	// Balance before period 3 is 83671064; 83671064 * (4.90*15 + 5.50*7 + 5.20*8) / 36000.
	if periods[2].InterestCents != 356_997 {
		t.Fatalf("period 3 interest = %d", periods[2].InterestCents)
	}
}

func TestHistoryRateChangeOnPreviousPaymentDateUsesFullNewRate(t *testing.T) {
	h := testHistory()
	h.FirstPaymentDate = "2026-02-20"
	h.RateChanges = []domain.LoanRateChange{{Date: "2026-02-20", AnnualRate: "5.00"}}
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	if periods[0].RateSplit || periods[0].AnnualRate != "4.90" {
		t.Fatalf("period 1 = %+v", periods[0])
	}
	// Period 2 is 2026-03-20; its previous payment date equals the change date,
	// so the whole period uses the new rate, not a 2-day/28-day split.
	if periods[1].RateSplit || periods[1].AnnualRate != "5.00" {
		t.Fatalf("period 2 = %+v", periods[1])
	}
	balance := periods[0].BalanceCents
	if periods[1].InterestCents != (balance*50+6000)/12000 {
		t.Fatalf("period 2 interest = %d, balance = %d", periods[1].InterestCents, balance)
	}
}

func TestHistoryDisbursementIgnoresSplit(t *testing.T) {
	h := testHistory()
	h.DisbursementDate = "2026-01-01"
	h.FirstPaymentDate = "2026-01-20"
	h.RateChanges = []domain.LoanRateChange{{Date: "2026-01-10", AnnualRate: "5.00"}}
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	// Actual 19 days at the period's new rate: 100000000 * 50/12000 * 19/30.
	if periods[0].InterestCents != 263_889 || periods[0].RateSplit {
		t.Fatalf("first period = %+v", periods[0])
	}
}

func TestHistoryPaidTotals(t *testing.T) {
	h := testHistory()
	view, err := domain.LoanHistoryAt(h, "2026-06-20")
	if err != nil {
		t.Fatal(err)
	}
	var principal, interest int64
	for _, p := range view.Periods[:6] {
		principal += p.PrincipalCents
		interest += p.InterestCents
	}
	if view.PaidPrincipalCents != principal || view.PaidInterestCents != interest {
		t.Fatalf("paid = %+v", view.LoanCalculation)
	}
	if view.PaidTotalCents != principal+interest || view.PrepaidCents != 0 {
		t.Fatalf("total = %+v", view.LoanCalculation)
	}
}

func TestHistoryPaidTotalsWithRateChangeAndPrepayment(t *testing.T) {
	h := testHistory()
	h.RateChanges = []domain.LoanRateChange{{Date: "2026-04-01", AnnualRate: "5.00"}}
	h.Prepayments = []domain.LoanPrepayment{
		{Date: "2026-06-25", AmountCents: 30_000_000, Mode: domain.PrepayShortenPeriods},
	}
	before, err := domain.LoanHistoryAt(h, "2026-06-20")
	if err != nil {
		t.Fatal(err)
	}
	if before.PrepaidCents != 0 || before.PaidTotalCents != before.PaidPrincipalCents+before.PaidInterestCents {
		t.Fatalf("before prepayment = %+v", before.LoanCalculation)
	}
	after, err := domain.LoanHistoryAt(h, "2026-06-25")
	if err != nil {
		t.Fatal(err)
	}
	if after.PrepaidCents != 30_000_000 || after.PaidPeriods != before.PaidPeriods {
		t.Fatalf("after prepayment = %+v", after.LoanCalculation)
	}
	if after.PaidTotalCents != after.PaidPrincipalCents+after.PaidInterestCents+after.PrepaidCents {
		t.Fatalf("total = %+v", after.LoanCalculation)
	}
}

// 防止无效条款进入完整还款计划。
func TestHistoryValidation(t *testing.T) {
	cases := []struct {
		name   string
		change func(*domain.LoanHistory)
	}{
		{"principal zero", func(h *domain.LoanHistory) { h.OriginalPrincipalCents = 0 }},
		{"periods zero", func(h *domain.LoanHistory) { h.TotalPeriods = 0 }},
		{"periods too many", func(h *domain.LoanHistory) { h.TotalPeriods = 2000 }},
		{"bad first date", func(h *domain.LoanHistory) { h.FirstPaymentDate = "2026-02-30" }},
		{"bad method", func(h *domain.LoanHistory) { h.Method = "unknown" }},
		{"rate too high", func(h *domain.LoanHistory) { h.InitialAnnualRate = "31" }},
		{"duplicate change date", func(h *domain.LoanHistory) {
			h.RateChanges = []domain.LoanRateChange{{Date: "2026-03-01", AnnualRate: "4.5"}, {Date: "2026-03-01", AnnualRate: "4.6"}}
		}},
		{"bad principal rule", func(h *domain.LoanHistory) {
			h.RateChanges = []domain.LoanRateChange{{Date: "2026-03-01", AnnualRate: "4.5", PrincipalRule: "magic"}}
		}},
		{"bad prepay mode", func(h *domain.LoanHistory) {
			h.Prepayments = []domain.LoanPrepayment{{Date: "2026-06-01", AmountCents: 100, Mode: "magic"}}
		}},
		{"prepay after last date", func(h *domain.LoanHistory) {
			h.Prepayments = []domain.LoanPrepayment{{Date: "2027-01-20", AmountCents: 100, Mode: domain.PrepayShortenPeriods}}
		}},
	}
	for _, tc := range cases {
		h := testHistory()
		tc.change(&h)
		if _, err := domain.LoanHistorySchedule(h); err == nil {
			t.Fatalf("%s: expected error", tc.name)
		}
	}
}

func historyInput(accountID string) domain.SetLoanHistoryInput {
	return domain.SetLoanHistoryInput{
		AccountID:              accountID,
		OriginalPrincipalCents: 100_000_000,
		FirstPaymentDate:       "2026-01-20",
		TotalPeriods:           12,
		Method:                 domain.LoanEqualInstallment,
		InitialAnnualRate:      "4.90",
		RateChanges:            []domain.LoanRateChange{{Date: "2026-06-25", AnnualRate: "5.00"}},
		Prepayments:            []domain.LoanPrepayment{},
		Origin:                 "desktop",
	}
}

func TestSetLoanHistorySwitchesMode(t *testing.T) {
	ctx := context.Background()
	_, st := newTestServiceAndStore(t)
	svc := domain.NewService(st, 0.2)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "测试房贷", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetLoanTerms(ctx, domain.SetLoanTermsInput{
		AccountID: account.ID, AnchorDate: "2026-01-01", AnchorPrincipalCents: 100_000_000,
		AnnualRate: "4.90", Method: domain.LoanEqualInstallment, PaymentDay: 20, RemainingPeriods: 240,
	}); err != nil {
		t.Fatal(err)
	}
	plan := historyInput(account.ID)
	// 首期从三个月前开始、共 12 期，保证今天仍有下一期；同步日选在第三期之后、第四期之前。
	first := time.Now().AddDate(0, -3, 0)
	plan.FirstPaymentDate = first.Format("2006-01-02")
	plan.RateChanges = []domain.LoanRateChange{
		{Date: first.AddDate(0, 5, 5).Format("2006-01-02"), AnnualRate: "5.00"},
	}
	syncDate := first.AddDate(0, 2, 5).Format("2006-01-02")
	if _, err := svc.SetLoanHistory(ctx, plan); err != nil {
		t.Fatal(err)
	}
	if loan, err := st.GetLoan(ctx, account.ID); err != nil || loan != nil {
		t.Fatalf("anchor terms should be removed: %+v, err = %v", loan, err)
	}
	if history, err := st.GetLoanHistory(ctx, account.ID); err != nil || history == nil {
		t.Fatalf("history = %+v, err = %v", history, err)
	}
	if _, err := svc.Loan(ctx, account.ID, false); err == nil || !strings.Contains(err.Error(), "get_loan_history") {
		t.Fatalf("get_loan should point at the history tool: %v", err)
	}
	view, err := svc.LoanHistory(ctx, account.ID)
	if err != nil || view.History.TotalPeriods != 12 || view.Next == nil {
		t.Fatalf("view = %+v, err = %v", view, err)
	}
	briefings, err := svc.LoanBriefings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	briefing := briefings[account.ID]
	if briefing.History == nil || briefing.BalanceCents != view.BalanceCents || briefing.RemainingPeriods != view.RemainingPeriods {
		t.Fatalf("briefing = %+v, view = %+v", briefing, view.LoanCalculation)
	}

	result, err := svc.SyncLoans(ctx, syncDate, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Created != 3 || len(result.Accounts) != 1 || result.Accounts[0].RemainingPeriods != 9 {
		t.Fatalf("sync = %+v", result)
	}
	again, err := svc.SyncLoans(ctx, syncDate, account.ID)
	if err != nil || again.Created != 0 {
		t.Fatalf("second sync = %+v, err = %v", again, err)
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

	if _, err := svc.SetLoanTerms(ctx, domain.SetLoanTermsInput{
		AccountID: account.ID, AnchorDate: "2026-03-25", AnchorPrincipalCents: 90_000_000,
		AnnualRate: "5.00", Method: domain.LoanEqualInstallment, PaymentDay: 20, RemainingPeriods: 9,
	}); err != nil {
		t.Fatal(err)
	}
	if history, err := st.GetLoanHistory(ctx, account.ID); err != nil || history != nil {
		t.Fatalf("history should be removed when switching back: %+v, err = %v", history, err)
	}
}

// 防止完整计划依赖锚点，或同日提前还款后的快照与查询余额不一致。
func TestSyncHistoryWithoutAnchor(t *testing.T) {
	ctx := context.Background()
	_, st := newTestServiceAndStore(t)
	svc := domain.NewService(st, 0)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "测试房贷", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	plan := historyInput(account.ID)
	plan.Prepayments = []domain.LoanPrepayment{{Date: "2026-03-20", AmountCents: 10000, Mode: domain.PrepayReducePayment}}
	if _, err := svc.SetLoanHistory(ctx, plan); err != nil {
		t.Fatal(err)
	}
	result, err := svc.SyncLoans(ctx, "2026-03-25", account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Created != 3 {
		t.Fatalf("sync = %+v", result)
	}
	snapshots, err := st.ListConfirmed(ctx, account.ID, "", "")
	if err != nil || len(snapshots) != 3 {
		t.Fatalf("snapshots = %d, err = %v", len(snapshots), err)
	}
	latest := snapshots[len(snapshots)-1]
	if latest.AsOf != "2026-03-20" || latest.Source != domain.SourceLoan ||
		latest.CashCents == nil || *latest.CashCents != -result.Accounts[0].BalanceCents {
		t.Fatalf("latest = %+v, entry = %+v", latest, result.Accounts[0])
	}
	worth, err := svc.NetWorth(ctx, "2026-03-20")
	if err != nil || worth.LiabilitiesCents != result.Accounts[0].BalanceCents {
		t.Fatalf("提前还款日余额 %+v, %v", worth, err)
	}
}

func testRoundCents(r *big.Rat) int64 {
	num := new(big.Int).Abs(r.Num())
	den := r.Denom()
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	if rem.Mul(rem, big.NewInt(2)).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if r.Sign() < 0 {
		q.Neg(q)
	}
	return q.Int64()
}

func testMonthlyInterest(principal int64, annual string) int64 {
	rate, _ := new(big.Rat).SetString(annual)
	return testRoundCents(new(big.Rat).Mul(new(big.Rat).SetInt64(principal), rate.Quo(rate, big.NewRat(1200, 1))))
}

func testInstallmentPayment(principal int64, annual string, periods int) int64 {
	rate, _ := new(big.Rat).SetString(annual)
	monthly := rate.Quo(rate, big.NewRat(1200, 1))
	factor := new(big.Rat).Add(big.NewRat(1, 1), monthly)
	growth := new(big.Rat).SetInt64(1)
	for i := 0; i < periods; i++ {
		growth.Mul(growth, factor)
	}
	denom := new(big.Rat).Sub(growth, big.NewRat(1, 1))
	payment := new(big.Rat).SetInt64(principal)
	payment.Mul(payment, monthly)
	payment.Mul(payment, growth)
	return testRoundCents(payment.Quo(payment, denom))
}

// testTransitionRule checks the transition period against the three formulas
// computed independently with the spec's numbers.
func testTransitionRule(t *testing.T, rule domain.PrincipalRule) {
	t.Helper()
	h := testHistory()
	h.RateChanges = []domain.LoanRateChange{{Date: "2026-06-25", AnnualRate: "5.00", PrincipalRule: rule}}
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	bal := periods[5].BalanceCents
	splitInterest := periods[6].InterestCents
	oldPayment := periods[5].PaymentCents
	newPayment := testInstallmentPayment(bal, "5.00", 6)
	newInterest := testMonthlyInterest(bal, "5.00")
	oldInterest := testMonthlyInterest(bal, "4.90")

	var wantPrincipal, wantPayment int64
	switch rule {
	case domain.PrincipalNewSchedule:
		wantPrincipal = newPayment - newInterest
		wantPayment = wantPrincipal + splitInterest
	case domain.PrincipalFixedPayment:
		wantPayment = newPayment
		wantPrincipal = newPayment - splitInterest
	case domain.PrincipalOldSchedule:
		wantPrincipal = oldPayment - oldInterest
		wantPayment = wantPrincipal + splitInterest
	}
	period := periods[6]
	if period.PrincipalRule != rule || !period.RateSplit {
		t.Fatalf("period 7 = %+v", period)
	}
	if period.PrincipalCents != wantPrincipal || period.PaymentCents != wantPayment {
		t.Fatalf("period 7 = %+v, want principal %d payment %d", period, wantPrincipal, wantPayment)
	}
	if period.BalanceCents != bal-wantPrincipal {
		t.Fatalf("balance = %d, want %d", period.BalanceCents, bal-wantPrincipal)
	}
	if periods[7].PaymentCents != newPayment {
		t.Fatalf("next payment = %d, want %d", periods[7].PaymentCents, newPayment)
	}
	if periods[len(periods)-1].BalanceCents != 0 {
		t.Fatalf("last = %+v", periods[len(periods)-1])
	}
}

func TestTransitionPrincipalNewSchedule(t *testing.T) {
	testTransitionRule(t, domain.PrincipalNewSchedule)
}

func TestTransitionPrincipalFixedPayment(t *testing.T) {
	testTransitionRule(t, domain.PrincipalFixedPayment)
}

func TestTransitionPrincipalOldSchedule(t *testing.T) {
	testTransitionRule(t, domain.PrincipalOldSchedule)
}

// 防止先息后本在短月漂移、调息时误还本金，或到期日仍显示欠款。
func TestInterestOnlyMonthEndAndMaturity(t *testing.T) {
	const principal = 20_000_000
	terms := domain.LoanTerms{AnchorDate: "2024-01-31", PaymentDay: 31, RemainingPeriods: 2, AnchorPrincipalCents: principal, Method: domain.LoanInterestOnly, AnnualRate: "3.10"}
	preview, err := domain.PreviewLoan(terms)
	if err != nil || preview.NextDate != "2024-02-29" || preview.LastDate != "2024-03-31" || preview.PaymentCents != 49_944 || preview.LastPaymentCents != principal+53_389 {
		t.Fatalf("锚点预览 %+v, %v", preview, err)
	}
	h := domain.LoanHistory{DisbursementDate: "2024-01-01", FirstPaymentDate: "2024-01-31", TotalPeriods: 3, OriginalPrincipalCents: principal, Method: domain.LoanInterestOnly, InitialAnnualRate: "3.10",
		RateChanges: []domain.LoanRateChange{{Date: "2024-01-16", AnnualRate: "4.10"}, {Date: "2024-02-29", AnnualRate: "6.00"}}}
	before, err := domain.LoanHistoryAt(h, "2024-03-30")
	if err != nil {
		t.Fatal(err)
	}
	if before.BalanceCents != principal || before.PaidPrincipalCents != 0 || before.PaidInterestCents != 60_000+66_056 || before.Next == nil || before.Next.Date != "2024-03-31" || before.Next.PaymentCents != principal+103_333 {
		t.Fatalf("末期前 %+v", before)
	}
	at, err := domain.LoanHistoryAt(h, "2024-03-31")
	if err != nil || at.BalanceCents != 0 || at.Next != nil || at.PaidPrincipalCents != principal || at.PaidInterestCents != 60_000+66_056+103_333 {
		t.Fatalf("到期 %+v, %v", at, err)
	}
	h.Prepayments = []domain.LoanPrepayment{{Date: "2024-02-10", AmountCents: 10_000, Mode: domain.PrepayReducePayment}}
	if _, err = domain.LoanHistorySchedule(h); err == nil || !strings.Contains(err.Error(), "先息后本暂不支持提前还款") {
		t.Fatalf("提前还款错误 %v", err)
	}
}

// 防止期内调息漏算首尾天数，或每段先舍入导致一分钱偏差。
func TestInterestOnlySplitRoundsOnce(t *testing.T) {
	h := domain.LoanHistory{
		FirstPaymentDate: "2026-12-22", TotalPeriods: 2, OriginalPrincipalCents: 20_000_000,
		Method: domain.LoanInterestOnly, InitialAnnualRate: "3.10", DayCount: domain.Act365,
		RateChanges: []domain.LoanRateChange{{Date: "2026-12-26", AnnualRate: "4.10"}},
	}
	periods, err := domain.LoanHistorySchedule(h)
	if err != nil {
		t.Fatal(err)
	}
	// 4 天按 3.10%，27 天按 4.10%。分段先舍入会得到 674.53 元。
	if p := periods[1]; !p.RateSplit || p.InterestCents != 67_452 {
		t.Fatalf("调息期 %+v", p)
	}
}
