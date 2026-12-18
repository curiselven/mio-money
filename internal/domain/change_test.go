package domain_test

import (
	"context"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
)

func newChangeTestService(t *testing.T) *domain.Service {
	t.Helper()
	svc, st := newTestServiceAndStore(t)
	if err := st.SetConfirmLargeChanges(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	return svc
}

func newChangeAccount(t *testing.T, svc *domain.Service, name string, typ domain.AccountType, classification string) *domain.Account {
	t.Helper()
	in := domain.UpsertAccountInput{Name: name, Type: typ}
	if classification != "" {
		in.Classification = &classification
	}
	account, err := svc.UpsertAccount(context.Background(), in)
	if err != nil {
		t.Fatalf("create account %s: %v", name, err)
	}
	return account
}

func submitChangeSnapshot(t *testing.T, svc *domain.Service, accountID, asOf string, cash *int64, items []domain.Item) {
	t.Helper()
	result, err := svc.Submit(context.Background(), domain.SubmitInput{
		AccountID: accountID,
		AsOf:      asOf,
		Source:    domain.SourceManual,
		CashCents: cash,
		Items:     items,
	})
	if err != nil {
		t.Fatalf("submit %s %s: %v", accountID, asOf, err)
	}
	if result.Status != domain.StatusConfirmed {
		t.Fatalf("submit %s %s status = %s", accountID, asOf, result.Status)
	}
}

// 防止把现金和持仓的变动算错，或把买入份额算成价格收益。
func TestExplainChangeCashAndHoldings(t *testing.T) {
	svc := newChangeTestService(t)
	account := newChangeAccount(t, svc, "示例现金", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, account.ID, "2026-01-01", int64p(100_000), []domain.Item{
		{Name: "虚构宽基ETF", Code: "510001", Quantity: "100", MarketValueCents: 200_000},
		{Name: "虚构稳健债券", Code: "000003", Quantity: "50", MarketValueCents: 100_000},
	})
	submitChangeSnapshot(t, svc, account.ID, "2026-02-01", int64p(120_000), []domain.Item{
		{Name: "虚构宽基ETF", Code: "510001", Quantity: "110", MarketValueCents: 220_000},
		{Name: "虚构稳健债券", Code: "000003", Quantity: "50", MarketValueCents: 90_000},
	})

	explanation, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-02-01", false)
	if err != nil {
		t.Fatal(err)
	}
	if explanation.FromNetCents != 400_000 || explanation.ToNetCents != 430_000 || explanation.ChangeCents != 30_000 {
		t.Fatalf("totals = %+v", explanation)
	}
	if len(explanation.Accounts) != 1 {
		t.Fatalf("accounts = %+v", explanation.Accounts)
	}
	got := explanation.Accounts[0]
	if got.ChangeCents != 30_000 || got.CashChangeCents != 20_000 || got.HoldingsChangeCents != 10_000 {
		t.Fatalf("account change = %+v", got)
	}
	if len(got.Items) != 2 || got.Items[0].Code != "510001" || got.Items[1].Code != "000003" {
		t.Fatalf("items = %+v", got.Items)
	}
	bought := got.Items[0]
	if bought.Status != domain.ChangePriced || bought.ChangeCents != 20_000 || bought.EstimatedFlowCents == nil || *bought.EstimatedFlowCents != 20_000 || bought.EstimatedPriceEffectCents == nil || *bought.EstimatedPriceEffectCents != 0 {
		t.Fatalf("bought item = %+v", bought)
	}
	lost := got.Items[1]
	if lost.Status != domain.ChangePriced || lost.ChangeCents != -10_000 || lost.EstimatedFlowCents == nil || *lost.EstimatedFlowCents != 0 || lost.EstimatedPriceEffectCents == nil || *lost.EstimatedPriceEffectCents != -10_000 {
		t.Fatalf("loss item = %+v", lost)
	}

	for _, date := range []string{"2026-01-01", "2026-02-01"} {
		netWorth, err := svc.NetWorthIncludingRealEstate(context.Background(), date, true)
		if err != nil {
			t.Fatal(err)
		}
		want := explanation.FromNetCents
		if date == "2026-02-01" {
			want = explanation.ToNetCents
		}
		if netWorth.NetCents != want {
			t.Fatalf("net worth at %s = %d, explanation = %d", date, netWorth.NetCents, want)
		}
	}
}

// 防止新增和清仓的持仓只显示差额、不显示估算流向。
func TestExplainChangeNewAndCleared(t *testing.T) {
	svc := newChangeTestService(t)
	account := newChangeAccount(t, svc, "示例基金账户", domain.AccountFund, "")
	submitChangeSnapshot(t, svc, account.ID, "2026-01-01", nil, []domain.Item{
		{Name: "虚构成长混合", Code: "000001", Quantity: "10", MarketValueCents: 10_000},
		{Name: "虚构旧债券", Code: "000009", Quantity: "5", MarketValueCents: 5_000},
	})
	submitChangeSnapshot(t, svc, account.ID, "2026-02-01", nil, []domain.Item{
		{Name: "虚构成长混合", Code: "000001", Quantity: "10", MarketValueCents: 10_000},
		{Name: "虚构价值混合", Code: "000002", Quantity: "2", MarketValueCents: 6_000},
	})

	explanation, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-02-01", false)
	if err != nil {
		t.Fatal(err)
	}
	if explanation.ChangeCents != 1_000 || len(explanation.Accounts) != 1 {
		t.Fatalf("explanation = %+v", explanation)
	}
	items := explanation.Accounts[0].Items
	if len(items) != 2 {
		t.Fatalf("unchanged holding should be omitted: %+v", items)
	}
	added, cleared := items[0], items[1]
	if added.Status != domain.ChangeNew || added.ChangeCents != 6_000 || added.EstimatedFlowCents == nil || *added.EstimatedFlowCents != 6_000 || *added.EstimatedPriceEffectCents != 0 {
		t.Fatalf("new item = %+v", added)
	}
	if cleared.Status != domain.ChangeCleared || cleared.ChangeCents != -5_000 || cleared.EstimatedFlowCents == nil || *cleared.EstimatedFlowCents != -5_000 || *cleared.EstimatedPriceEffectCents != 0 {
		t.Fatalf("cleared item = %+v", cleared)
	}
}

// 防止把显式清零的持仓当成缺少份额；流向应等于市值差额。
func TestExplainChangeExplicitZeroCleared(t *testing.T) {
	svc := newChangeTestService(t)
	account := newChangeAccount(t, svc, "示例基金账户", domain.AccountFund, "")
	submitChangeSnapshot(t, svc, account.ID, "2026-01-01", nil, []domain.Item{
		{Name: "虚构标的", Code: "ZERO01", Quantity: "10", MarketValueCents: 10_000},
	})
	submitChangeSnapshot(t, svc, account.ID, "2026-02-01", nil, []domain.Item{
		{Name: "虚构标的", Code: "ZERO01", Quantity: "0", MarketValueCents: 0},
	})

	explanation, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-02-01", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(explanation.Accounts) != 1 || len(explanation.Accounts[0].Items) != 1 {
		t.Fatalf("explanation = %+v", explanation)
	}
	item := explanation.Accounts[0].Items[0]
	if item.Status != domain.ChangeCleared || item.ChangeCents != -10_000 ||
		item.EstimatedFlowCents == nil || *item.EstimatedFlowCents != -10_000 ||
		item.EstimatedPriceEffectCents == nil || *item.EstimatedPriceEffectCents != 0 {
		t.Fatalf("cleared item = %+v", item)
	}
	if item.FromQuantity != "10" || item.ToQuantity != "0" {
		t.Fatalf("quantities = %+v", item)
	}
}

// 防止把从零开始建仓的持仓当成缺少份额；流向应等于市值差额。
func TestExplainChangeExplicitZeroNew(t *testing.T) {
	svc := newChangeTestService(t)
	account := newChangeAccount(t, svc, "示例基金账户", domain.AccountFund, "")
	submitChangeSnapshot(t, svc, account.ID, "2026-01-01", nil, []domain.Item{
		{Name: "虚构标的", Code: "ZERO02", Quantity: "0", MarketValueCents: 0},
	})
	submitChangeSnapshot(t, svc, account.ID, "2026-02-01", nil, []domain.Item{
		{Name: "虚构标的", Code: "ZERO02", Quantity: "5", MarketValueCents: 5_000},
	})

	explanation, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-02-01", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(explanation.Accounts) != 1 || len(explanation.Accounts[0].Items) != 1 {
		t.Fatalf("explanation = %+v", explanation)
	}
	item := explanation.Accounts[0].Items[0]
	if item.Status != domain.ChangeNew || item.ChangeCents != 5_000 ||
		item.EstimatedFlowCents == nil || *item.EstimatedFlowCents != 5_000 ||
		item.EstimatedPriceEffectCents == nil || *item.EstimatedPriceEffectCents != 0 {
		t.Fatalf("new item = %+v", item)
	}
	if item.FromQuantity != "0" || item.ToQuantity != "5" {
		t.Fatalf("quantities = %+v", item)
	}
}

// 防止缺份额时用期末市值除以零或编造一个流向。
func TestExplainChangeMissingQuantityIsUnpriced(t *testing.T) {
	svc := newChangeTestService(t)
	account := newChangeAccount(t, svc, "示例混合账户", domain.AccountMixed, "")
	submitChangeSnapshot(t, svc, account.ID, "2026-01-01", nil, []domain.Item{
		{Name: "虚构标的", Code: "MIX001", Quantity: "10", MarketValueCents: 10_000},
	})
	submitChangeSnapshot(t, svc, account.ID, "2026-02-01", nil, []domain.Item{
		{Name: "虚构标的", Code: "MIX001", Quantity: "", MarketValueCents: 12_000},
	})

	explanation, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-02-01", false)
	if err != nil {
		t.Fatal(err)
	}
	items := explanation.Accounts[0].Items
	if len(items) != 1 || items[0].Status != domain.ChangeUnpriced || items[0].ChangeCents != 2_000 {
		t.Fatalf("items = %+v", items)
	}
	if items[0].EstimatedFlowCents != nil || items[0].EstimatedPriceEffectCents != nil {
		t.Fatalf("unpriced estimates = %+v", items[0])
	}
	if items[0].FromQuantity != "10" || items[0].ToQuantity != "" {
		t.Fatalf("quantities = %+v", items[0])
	}
}

// 防止贷款按计划还款被算成持仓变动，或把负债减少算成净资产减少。
func TestExplainChangeLoanPrincipalRepayment(t *testing.T) {
	svc := newChangeTestService(t)
	account := newChangeAccount(t, svc, "示例房贷", domain.AccountLiability, "")
	if _, err := svc.SetLoanTerms(context.Background(), domain.SetLoanTermsInput{
		AccountID:            account.ID,
		AnchorDate:           "2026-01-01",
		AnchorPrincipalCents: 1_000_000,
		AnnualRate:           "3.10",
		Method:               domain.LoanEqualPrincipal,
		PaymentDay:           20,
		RemainingPeriods:     12,
	}); err != nil {
		t.Fatal(err)
	}

	explanation, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-02-20", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(explanation.Accounts) != 1 {
		t.Fatalf("accounts = %+v", explanation.Accounts)
	}
	got := explanation.Accounts[0]
	if got.FromTotalCents != -1_000_000 || got.ToTotalCents <= got.FromTotalCents || got.ChangeCents <= 0 {
		t.Fatalf("loan totals = %+v", got)
	}
	if got.CashChangeCents != got.ChangeCents || got.HoldingsChangeCents != 0 || len(got.Items) != 0 {
		t.Fatalf("loan breakdown = %+v", got)
	}
	if explanation.ChangeCents != got.ChangeCents {
		t.Fatalf("net change = %d, account change = %d", explanation.ChangeCents, got.ChangeCents)
	}
	netWorth, err := svc.NetWorthIncludingRealEstate(context.Background(), "2026-02-20", true)
	if err != nil {
		t.Fatal(err)
	}
	if netWorth.NetCents != explanation.ToNetCents {
		t.Fatalf("net worth = %d, explanation = %d", netWorth.NetCents, explanation.ToNetCents)
	}
}

// 防止房产口径在解释里和 get_net_worth 不一致。
func TestExplainChangeExcludesRealEstate(t *testing.T) {
	svc := newChangeTestService(t)
	home := newChangeAccount(t, svc, "示例房产", domain.AccountOther, domain.ClassificationRealEstate)
	cash := newChangeAccount(t, svc, "示例现金", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, home.ID, "2026-01-01", int64p(500_000), nil)
	submitChangeSnapshot(t, svc, home.ID, "2026-02-01", int64p(520_000), nil)
	submitChangeSnapshot(t, svc, cash.ID, "2026-01-01", int64p(100_000), nil)
	submitChangeSnapshot(t, svc, cash.ID, "2026-02-01", int64p(110_000), nil)

	all, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-02-01", false)
	if err != nil {
		t.Fatal(err)
	}
	if all.ChangeCents != 30_000 || len(all.Accounts) != 2 {
		t.Fatalf("all = %+v", all)
	}
	liquid, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-02-01", true)
	if err != nil {
		t.Fatal(err)
	}
	if liquid.FromNetCents != 100_000 || liquid.ToNetCents != 110_000 || liquid.ChangeCents != 10_000 || len(liquid.Accounts) != 1 || liquid.Accounts[0].AccountID != cash.ID {
		t.Fatalf("liquid = %+v", liquid)
	}
	for include, want := range map[bool]int64{true: all.ChangeCents, false: liquid.ChangeCents} {
		fromNet, err := svc.NetWorthIncludingRealEstate(context.Background(), "2026-01-01", include)
		if err != nil {
			t.Fatal(err)
		}
		toNet, err := svc.NetWorthIncludingRealEstate(context.Background(), "2026-02-01", include)
		if err != nil {
			t.Fatal(err)
		}
		if toNet.NetCents-fromNet.NetCents != want {
			t.Fatalf("include=%v net worth change = %d, explanation = %d", include, toNet.NetCents-fromNet.NetCents, want)
		}
	}
}

// 防止相同日期仍报出变化，或把没有变化的账户列进结果。
func TestExplainChangeEqualDates(t *testing.T) {
	svc := newChangeTestService(t)
	account := newChangeAccount(t, svc, "示例现金", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, account.ID, "2026-01-01", int64p(100_000), nil)

	explanation, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-01-01", false)
	if err != nil {
		t.Fatal(err)
	}
	if explanation.ChangeCents != 0 || explanation.FromNetCents != explanation.ToNetCents || len(explanation.Accounts) != 0 {
		t.Fatalf("explanation = %+v", explanation)
	}
	if explanation.Note == "" {
		t.Fatal("estimate note is missing")
	}
}

func TestExplainChangeValidation(t *testing.T) {
	svc := newChangeTestService(t)
	for _, tc := range []struct {
		name string
		from string
		to   string
	}{
		{name: "missing from", from: "", to: "2026-02-01"},
		{name: "bad from", from: "2026-02-30", to: "2026-03-01"},
		{name: "bad to", from: "2026-01-01", to: "next month"},
		{name: "reversed", from: "2026-03-01", to: "2026-02-01"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.ExplainChange(context.Background(), tc.from, tc.to, false); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

// 防止补录新账户被当成区间内的净资产增长。
func TestExplainChangeSeparatesOnboarding(t *testing.T) {
	svc := newChangeTestService(t)
	existing := newChangeAccount(t, svc, "示例现金", domain.AccountCash, "")
	added := newChangeAccount(t, svc, "示例补录账户", domain.AccountOther, "")
	submitChangeSnapshot(t, svc, existing.ID, "2026-01-01", int64p(100_000), nil)
	submitChangeSnapshot(t, svc, existing.ID, "2026-02-01", int64p(110_000), nil)
	submitChangeSnapshot(t, svc, added.ID, "2026-02-01", int64p(500_000), nil)

	explanation, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-02-01", false)
	if err != nil {
		t.Fatal(err)
	}
	if explanation.ChangeCents != 510_000 || explanation.OnboardingCents != 500_000 ||
		explanation.ComparableChangeCents != 10_000 {
		t.Fatalf("totals = %+v", explanation)
	}
	byID := map[string]domain.AccountChange{}
	for _, account := range explanation.Accounts {
		byID[account.AccountID] = account
	}
	if !byID[added.ID].Onboarded || byID[added.ID].ChangeCents != 500_000 {
		t.Fatalf("added = %+v", byID[added.ID])
	}
	if byID[existing.ID].Onboarded || byID[existing.ID].ChangeCents != 10_000 {
		t.Fatalf("existing = %+v", byID[existing.ID])
	}
}
