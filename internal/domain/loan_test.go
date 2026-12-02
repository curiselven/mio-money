package domain_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
)

func testLoanTerms() domain.LoanTerms {
	return domain.LoanTerms{
		AccountID:            "acc_loan",
		AnchorDate:           "2026-01-01",
		AnchorPrincipalCents: 100_000_000,
		AnnualRate:           "3.10",
		Method:               domain.LoanEqualInstallment,
		PaymentDay:           20,
		RemainingPeriods:     240,
	}
}

// 防止等额还款误用先息后本的日计数基准。
func TestEqualInstallmentSchedule(t *testing.T) {
	terms := testLoanTerms()
	terms.DayCount = domain.Act365
	periods, err := domain.LoanSchedule(terms)
	if err != nil {
		t.Fatal(err)
	}
	if len(periods) != 240 {
		t.Fatalf("periods = %d", len(periods))
	}
	first := periods[0]
	if first.Number != 1 || first.Date != "2026-01-20" {
		t.Fatalf("first = %+v", first)
	}
	if first.PaymentCents != 559_617 || first.PrincipalCents != 301_284 || first.InterestCents != 258_333 {
		t.Fatalf("first = %+v", first)
	}
	if first.BalanceCents != 99_698_716 {
		t.Fatalf("first balance = %d", first.BalanceCents)
	}

	var principal int64
	balance := terms.AnchorPrincipalCents
	for i, p := range periods {
		if p.PaymentCents != p.PrincipalCents+p.InterestCents {
			t.Fatalf("period %d payment mismatch: %+v", i+1, p)
		}
		if p.PrincipalCents <= 0 || p.BalanceCents < 0 {
			t.Fatalf("period %d principal/balance: %+v", i+1, p)
		}
		if p.BalanceCents != balance-p.PrincipalCents {
			t.Fatalf("period %d balance: %+v", i+1, p)
		}
		principal += p.PrincipalCents
		balance = p.BalanceCents
	}
	if principal != terms.AnchorPrincipalCents {
		t.Fatalf("principal sum = %d", principal)
	}
	last := periods[len(periods)-1]
	if last.Date != "2045-12-20" || last.BalanceCents != 0 {
		t.Fatalf("last = %+v", last)
	}
	if last.PaymentCents != last.PrincipalCents+last.InterestCents {
		t.Fatalf("last = %+v", last)
	}
	// The last payment clears the balance, so it usually differs from the rest.
	if last.PaymentCents == first.PaymentCents {
		t.Fatalf("last payment should absorb the rounding remainder: %+v", last)
	}
}

// 防止等额还款误用先息后本的日计数基准。
func TestEqualPrincipalSchedule(t *testing.T) {
	terms := testLoanTerms()
	terms.DayCount = domain.Act365
	terms.Method = domain.LoanEqualPrincipal
	periods, err := domain.LoanSchedule(terms)
	if err != nil {
		t.Fatal(err)
	}
	first := periods[0]
	if first.PrincipalCents != 416_666 || first.InterestCents != 258_333 {
		t.Fatalf("first = %+v", first)
	}
	last := periods[len(periods)-1]
	if last.PrincipalCents != 416_826 || last.BalanceCents != 0 {
		t.Fatalf("last = %+v", last)
	}
	var sum int64
	for _, p := range periods {
		sum += p.PrincipalCents
		if p.InterestCents >= first.InterestCents && p.Number != 1 {
			t.Fatalf("interest should fall every period: %+v", p)
		}
	}
	if sum != terms.AnchorPrincipalCents {
		t.Fatalf("principal sum = %d", sum)
	}
}

func TestLoanAt(t *testing.T) {
	terms := testLoanTerms()

	atAnchor, err := domain.LoanAt(terms, "2026-01-01")
	if err != nil {
		t.Fatal(err)
	}
	if atAnchor.BalanceCents != 100_000_000 || atAnchor.RemainingPeriods != 240 {
		t.Fatalf("at anchor = %+v", atAnchor)
	}
	if atAnchor.Next == nil || atAnchor.Next.Date != "2026-01-20" || atAnchor.Next.PaymentCents != 559_617 {
		t.Fatalf("next = %+v", atAnchor.Next)
	}

	afterFirst, err := domain.LoanAt(terms, "2026-01-20")
	if err != nil {
		t.Fatal(err)
	}
	if afterFirst.BalanceCents != 99_698_716 || afterFirst.RemainingPeriods != 239 {
		t.Fatalf("after first = %+v", afterFirst)
	}
	if afterFirst.Next == nil || afterFirst.Next.Date != "2026-02-20" {
		t.Fatalf("next = %+v", afterFirst.Next)
	}
	if afterFirst.RemainingInterestCents >= atAnchor.RemainingInterestCents {
		t.Fatalf("remaining interest should fall: %d -> %d", atAnchor.RemainingInterestCents, afterFirst.RemainingInterestCents)
	}

	paidOff, err := domain.LoanAt(terms, "2046-12-20")
	if err != nil {
		t.Fatal(err)
	}
	if paidOff.BalanceCents != 0 || paidOff.RemainingPeriods != 0 || paidOff.Next != nil || paidOff.RemainingInterestCents != 0 {
		t.Fatalf("paid off = %+v", paidOff)
	}
}

func TestLoanZeroRateClearsLastPeriod(t *testing.T) {
	terms := testLoanTerms()
	terms.AnnualRate = "0"
	periods, err := domain.LoanSchedule(terms)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range periods {
		if p.InterestCents != 0 {
			t.Fatalf("interest at 0%%: %+v", p)
		}
	}
	if last := periods[len(periods)-1]; last.BalanceCents != 0 {
		t.Fatalf("last = %+v", last)
	}
}

func TestPaymentDayOnAnchorMovesToNextMonth(t *testing.T) {
	terms := testLoanTerms()
	terms.AnchorDate = "2026-01-20"
	periods, err := domain.LoanSchedule(terms)
	if err != nil {
		t.Fatal(err)
	}
	if periods[0].Date != "2026-02-20" {
		t.Fatalf("first date = %s", periods[0].Date)
	}
}

// 防止锚点计划接受无效的扣款日或还款方式。
func TestLoanTermValidation(t *testing.T) {
	cases := []struct {
		name   string
		change func(*domain.LoanTerms)
	}{
		{"rate too high", func(t *domain.LoanTerms) { t.AnnualRate = "30.01" }},
		{"rate not a decimal", func(t *domain.LoanTerms) { t.AnnualRate = "3,1" }},
		{"rate negative", func(t *domain.LoanTerms) { t.AnnualRate = "-1" }},
		{"periods zero", func(t *domain.LoanTerms) { t.RemainingPeriods = 0 }},
		{"payment day zero", func(t *domain.LoanTerms) { t.PaymentDay = 0 }},
		{"payment day 32", func(t *domain.LoanTerms) { t.PaymentDay = 32 }},
		{"principal zero", func(t *domain.LoanTerms) { t.AnchorPrincipalCents = 0 }},
		{"bad date", func(t *domain.LoanTerms) { t.AnchorDate = "2026-13-01" }},
		{"bad method", func(t *domain.LoanTerms) { t.Method = "unknown" }},
	}
	for _, tc := range cases {
		terms := testLoanTerms()
		tc.change(&terms)
		if _, err := domain.LoanSchedule(terms); err == nil {
			t.Fatalf("%s: expected error", tc.name)
		}
	}
}

func TestSetLoanTermsAndSync(t *testing.T) {
	ctx := context.Background()
	_, st := newTestServiceAndStore(t)
	svc := domain.NewService(st, 0)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "测试房贷", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetLoanTerms(ctx, domain.SetLoanTermsInput{
		AccountID: account.ID, AnchorDate: "2026-01-01", AnchorPrincipalCents: 100_000_000,
		AnnualRate: "3.10", Method: domain.LoanEqualInstallment, PaymentDay: 20, RemainingPeriods: 240,
	}); err != nil {
		t.Fatal(err)
	}
	anchor, err := st.LastConfirmedBefore(ctx, account.ID, "2026-01-01")
	if err != nil || anchor == nil {
		t.Fatalf("anchor snapshot = %+v, err = %v", anchor, err)
	}
	if anchor.Source != domain.SourceLoan || anchor.CashCents == nil || *anchor.CashCents != -100_000_000 {
		t.Fatalf("anchor = %+v", anchor)
	}

	// Re-setting terms keeps a single anchor snapshot.
	if _, err := svc.SetLoanTerms(ctx, domain.SetLoanTermsInput{
		AccountID: account.ID, AnchorDate: "2026-01-01", AnchorPrincipalCents: 100_000_000,
		AnnualRate: "3.10", Method: domain.LoanEqualInstallment, PaymentDay: 20, RemainingPeriods: 240,
	}); err != nil {
		t.Fatal(err)
	}
	confirmed, err := st.ListConfirmed(ctx, account.ID, "", "")
	if err != nil || len(confirmed) != 1 {
		t.Fatalf("confirmed = %d, err = %v", len(confirmed), err)
	}

	// Sync to just after the third payment date. Threshold is 0, which must not
	// block loan snapshots.
	result, err := svc.SyncLoans(ctx, "2026-03-25", "")
	if err != nil {
		t.Fatal(err)
	}
	if result.Created != 3 {
		t.Fatalf("sync = %+v", result)
	}
	entry := result.Accounts[0]
	if entry.AccountID != account.ID || entry.CreatedSnapshots != 3 || entry.RemainingPeriods != 237 {
		t.Fatalf("entry = %+v", entry)
	}
	if entry.NextDate != "2026-04-20" || entry.NextPaymentCents != 559_617 {
		t.Fatalf("entry = %+v", entry)
	}
	latest, err := st.LastConfirmedBefore(ctx, account.ID, "")
	if err != nil || latest == nil {
		t.Fatalf("latest = %+v, err = %v", latest, err)
	}
	if latest.AsOf != "2026-03-20" || latest.Source != domain.SourceLoan || latest.CashCents == nil || *latest.CashCents != -entry.BalanceCents {
		t.Fatalf("latest = %+v", latest)
	}
	audit, err := st.ListAudit(ctx, latest.ID)
	if err != nil || len(audit) == 0 || audit[0].Action != "loan_sync" {
		t.Fatalf("audit = %+v, err = %v", audit, err)
	}

	again, err := svc.SyncLoans(ctx, "2026-03-25", "")
	if err != nil {
		t.Fatal(err)
	}
	if again.Created != 0 {
		t.Fatalf("second sync = %+v", again)
	}
	all, err := st.ListConfirmed(ctx, account.ID, "", "")
	if err != nil || len(all) != 4 {
		t.Fatalf("confirmed = %d, err = %v", len(all), err)
	}
}

func TestSetLoanTermsRejectsNonLiability(t *testing.T) {
	ctx := context.Background()
	_, st := newTestServiceAndStore(t)
	svc := domain.NewService(st, 0.2)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "测试基金", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.SetLoanTerms(ctx, domain.SetLoanTermsInput{
		AccountID: account.ID, AnchorDate: "2026-01-01", AnchorPrincipalCents: 1_000,
		AnnualRate: "3.10", Method: domain.LoanEqualInstallment, PaymentDay: 20, RemainingPeriods: 12,
	})
	if err == nil {
		t.Fatal("expected an error for a non-liability account")
	}
	if loan, err := st.GetLoan(ctx, account.ID); err != nil || loan != nil {
		t.Fatalf("loan = %+v, err = %v", loan, err)
	}
	if _, err := svc.Loan(ctx, account.ID, false); err == nil {
		t.Fatal("expected get_loan to fail without terms")
	}
}

func TestLoanWritesRejectArchivedAccount(t *testing.T) {
	ctx := context.Background()
	_, st := newTestServiceAndStore(t)
	svc := domain.NewService(st, 0.2)
	archived, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{
		Name: "归档房贷", Type: domain.AccountLiability, Archived: boolp(true),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetLoanTerms(ctx, domain.SetLoanTermsInput{
		AccountID: archived.ID, AnchorDate: "2026-01-01", AnchorPrincipalCents: 1_000,
		AnnualRate: "3.10", Method: domain.LoanEqualInstallment, PaymentDay: 20, RemainingPeriods: 12,
	}); err == nil || !strings.Contains(err.Error(), "已归档") {
		t.Fatalf("set terms on archived account error = %v", err)
	}
	if _, err := svc.SetLoanHistory(ctx, historyInput(archived.ID)); err == nil ||
		!strings.Contains(err.Error(), "已归档") {
		t.Fatalf("set history on archived account error = %v", err)
	}
	if loan, err := st.GetLoan(ctx, archived.ID); err != nil || loan != nil {
		t.Fatalf("loan = %+v, err = %v", loan, err)
	}
	if history, err := st.GetLoanHistory(ctx, archived.ID); err != nil || history != nil {
		t.Fatalf("history = %+v, err = %v", history, err)
	}
}

func TestSyncLoansSkipsArchivedAccount(t *testing.T) {
	ctx := context.Background()
	_, st := newTestServiceAndStore(t)
	svc := domain.NewService(st, 0)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "测试房贷", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetLoanTerms(ctx, domain.SetLoanTermsInput{
		AccountID: account.ID, AnchorDate: "2026-01-01", AnchorPrincipalCents: 100_000_000,
		AnnualRate: "3.10", Method: domain.LoanEqualInstallment, PaymentDay: 20, RemainingPeriods: 240,
	}); err != nil {
		t.Fatal(err)
	}
	stored, err := st.GetAccount(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	stored.Archived = true
	if err := st.UpsertAccount(ctx, stored); err != nil {
		t.Fatal(err)
	}
	result, err := svc.SyncLoans(ctx, "2026-03-25", "")
	if err != nil {
		t.Fatal(err)
	}
	if result.Created != 0 || len(result.Accounts) != 0 {
		t.Fatalf("archived loan was synced: %+v", result)
	}
	snapshots, err := st.ListConfirmed(ctx, account.ID, "", "")
	if err != nil || len(snapshots) != 1 {
		t.Fatalf("snapshots = %d, err = %v", len(snapshots), err)
	}
}

// 防止未同步或重设计划时余额滞后，同时保留同日手工覆盖至下一扣款日。
func TestBalancesAfterPlanEditAndManualOverride(t *testing.T) {
	ctx := t.Context()
	svc, st := newTestServiceAndStore(t)
	acct, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "虚构贷款", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	input := domain.SetLoanTermsInput{AccountID: acct.ID, AnchorDate: "2024-01-01", PaymentDay: 20, RemainingPeriods: 3, AnchorPrincipalCents: 30000, AnnualRate: "0", Method: domain.LoanEqualPrincipal}
	if _, err = svc.SetLoanTerms(ctx, input); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.SyncLoans(ctx, "2024-02-20", acct.ID); err != nil {
		t.Fatal(err)
	}
	input.PaymentDay = 15
	input.AnchorPrincipalCents = 60000
	if _, err = svc.SetLoanTerms(ctx, input); err != nil {
		t.Fatal(err)
	}
	before, err := svc.NetWorth(ctx, "2024-02-21")
	if err != nil || before.LiabilitiesCents != 20000 {
		t.Fatalf("旧同步快照遮住新计划 %+v, %v", before, err)
	}
	if err = st.SetConfirmLargeChanges(ctx, false); err != nil {
		t.Fatal(err)
	}
	cash := int64(-25000)
	if _, err = svc.Submit(ctx, domain.SubmitInput{AccountID: acct.ID, AsOf: "2024-02-15", Source: domain.SourceManual, CashCents: &cash}); err != nil {
		t.Fatal(err)
	}
	before, err = svc.NetWorth(ctx, "2024-03-14")
	if err != nil || before.LiabilitiesCents != 25000 {
		t.Fatalf("手工余额被旧计划遮住 %+v, %v", before, err)
	}
	after, err := svc.Holdings(ctx, acct.ID)
	if err != nil || len(after) != 1 || after[0].TotalCents != 0 || after[0].AsOf != "2024-03-15" {
		t.Fatalf("贷款余额未自动结清 %+v, %v", after, err)
	}
	history, err := svc.History(ctx, acct.ID, "2024-02-01", "2024-03-15")
	if err != nil || len(history.Points) != 2 || history.Points[0].ValueCents != cash || history.Points[1].ValueCents != 0 {
		t.Fatalf("历史余额 %+v, %v", history, err)
	}
}

// 防止 30/31/28 天的期息与对账单不一致。
func TestInterestOnlyAct360Statement(t *testing.T) {
	for _, tc := range []struct {
		start, due string
		interest   int64
	}{
		{"2026-06-22", "2026-07-22", 51_667},
		{"2026-07-22", "2026-08-22", 53_389},
		{"2027-02-22", "2027-03-22", 48_222},
	} {
		periods, err := domain.LoanSchedule(domain.LoanTerms{
			AnchorDate: tc.start, AnchorPrincipalCents: 20_000_000, AnnualRate: "3.10",
			Method: domain.LoanInterestOnly, DayCount: domain.Act360, PaymentDay: 22, RemainingPeriods: 1,
		})
		if err != nil {
			t.Fatal(err)
		}
		if p := periods[0]; p.Date != tc.due || p.InterestCents != tc.interest {
			t.Errorf("%s 至 %s 应计 %d 分，实际扣款日 %s、利息 %d 分", tc.start, tc.due, tc.interest, p.Date, p.InterestCents)
		}
	}
}

// 防止跨年、平年二月或省略放款日时误用固定月息，并核对两种年度基准。
func TestInterestOnlyActualDays(t *testing.T) {
	dates := []string{"2026-12-22", "2027-01-22", "2027-02-22", "2027-03-22"}
	for _, tc := range []struct {
		basis    domain.DayCount
		interest []int64
	}{
		{"", []int64{51_667, 53_389, 53_389, 48_222}},
		{domain.Act365, []int64{50_959, 52_658, 52_658, 47_562}},
	} {
		terms := domain.LoanTerms{
			AnchorDate: "2026-11-22", PaymentDay: 22, RemainingPeriods: len(dates),
			AnchorPrincipalCents: 20_000_000, Method: domain.LoanInterestOnly, AnnualRate: "3.10", DayCount: tc.basis,
		}
		anchor, err := domain.LoanSchedule(terms)
		if err != nil {
			t.Fatal(err)
		}
		history, err := domain.LoanHistorySchedule(domain.LoanHistory{
			FirstPaymentDate: dates[0], TotalPeriods: len(dates), OriginalPrincipalCents: terms.AnchorPrincipalCents,
			Method: terms.Method, InitialAnnualRate: terms.AnnualRate, DayCount: tc.basis,
		})
		if err != nil || !slices.Equal(anchor, history) {
			t.Fatalf("%q 两种模式不一致：%+v / %+v, %v", tc.basis, anchor, history, err)
		}
		for i, due := range dates {
			if p := anchor[i]; p.Date != due || p.InterestCents != tc.interest[i] {
				t.Errorf("%q %s：期息应为 %d 分，得到 %+v", tc.basis, due, tc.interest[i], p)
			}
		}
	}
}
