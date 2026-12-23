package domain_test

import (
	"context"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
)

func submitTransferSnapshot(t *testing.T, svc *domain.Service, accountID, asOf string, cash int64, transfer int64, items []domain.Item) {
	t.Helper()
	result, err := svc.Submit(context.Background(), domain.SubmitInput{
		AccountID: accountID, AsOf: asOf, Source: domain.SourceManual,
		CashCents: &cash, TransferCents: transfer, Items: items,
	})
	if err != nil {
		t.Fatalf("submit %s %s: %v", accountID, asOf, err)
	}
	if result.Status != domain.StatusConfirmed {
		t.Fatalf("submit %s %s status = %s", accountID, asOf, result.Status)
	}
}

func changeByID(changes []domain.AccountChange) map[string]domain.AccountChange {
	out := make(map[string]domain.AccountChange, len(changes))
	for _, change := range changes {
		out[change.AccountID] = change
	}
	return out
}

// 防止把转入转出和另一账户的转出配对后仍显示成涨跌，或把转出重复从同一天扣两次。
func TestExplainChangePairedTransferKeepsMarketFlat(t *testing.T) {
	svc := newChangeTestService(t)
	out := newChangeAccount(t, svc, "示例银行现金", domain.AccountCash, "")
	in := newChangeAccount(t, svc, "示例投顾组合", domain.AccountCash, "")
	submitTransferSnapshot(t, svc, out.ID, "2026-12-15", 1_000_000, 0, nil)
	submitTransferSnapshot(t, svc, in.ID, "2026-12-15", 1_000_000, 0, nil)
	submitTransferSnapshot(t, svc, out.ID, "2026-12-23", 500_000, -500_000, nil)
	submitTransferSnapshot(t, svc, in.ID, "2026-12-23", 1_500_000, 500_000, nil)

	explanation, err := svc.ExplainChange(context.Background(), "2026-12-15", "2026-12-23", false)
	if err != nil {
		t.Fatal(err)
	}
	if explanation.ChangeCents != 0 || explanation.ComparableChangeCents != 0 {
		t.Fatalf("change = %+v", explanation)
	}
	if explanation.TransferCents != 0 || explanation.MarketChangeCents != 0 {
		t.Fatalf("transfer/market = %d/%d", explanation.TransferCents, explanation.MarketChangeCents)
	}
	byID := changeByID(explanation.Accounts)
	if byID[out.ID].TransferCents != -500_000 || byID[out.ID].MarketChangeCents != 0 {
		t.Fatalf("outgoing account = %+v", byID[out.ID])
	}
	if byID[in.ID].TransferCents != 500_000 || byID[in.ID].MarketChangeCents != 0 {
		t.Fatalf("incoming account = %+v", byID[in.ID])
	}
	var sum int64
	for _, account := range explanation.Accounts {
		sum += account.MarketChangeCents
	}
	if sum != explanation.MarketChangeCents {
		t.Fatalf("account market sum = %d, top level = %d", sum, explanation.MarketChangeCents)
	}
}

// 防止只更新转入方时那笔钱继续被算成当天涨跌。
func TestExplainChangeTransferOnlyOnReceiver(t *testing.T) {
	svc := newChangeTestService(t)
	bank := newChangeAccount(t, svc, "示例银行现金", domain.AccountCash, "")
	fund := newChangeAccount(t, svc, "示例投顾组合", domain.AccountCash, "")
	submitTransferSnapshot(t, svc, bank.ID, "2026-12-15", 1_000_000, 0, nil)
	submitTransferSnapshot(t, svc, fund.ID, "2026-12-15", 1_000_000, 0, nil)
	submitTransferSnapshot(t, svc, fund.ID, "2026-12-23", 1_500_000, 500_000, nil)

	explanation, err := svc.ExplainChange(context.Background(), "2026-12-15", "2026-12-23", false)
	if err != nil {
		t.Fatal(err)
	}
	if explanation.ChangeCents != 500_000 || explanation.ComparableChangeCents != 500_000 {
		t.Fatalf("change = %+v", explanation)
	}
	if explanation.TransferCents != 500_000 || explanation.MarketChangeCents != 0 {
		t.Fatalf("transfer/market = %d/%d", explanation.TransferCents, explanation.MarketChangeCents)
	}
	byID := changeByID(explanation.Accounts)
	if byID[fund.ID].MarketChangeCents != 0 {
		t.Fatalf("receiver market = %+v", byID[fund.ID])
	}
}

// 防止新账户的首次快照既记 onboarding 又再扣一次转入。
func TestExplainChangeOnboardedTransferNotDoubleCounted(t *testing.T) {
	svc := newChangeTestService(t)
	existing := newChangeAccount(t, svc, "示例现金", domain.AccountCash, "")
	added := newChangeAccount(t, svc, "示例补录组合", domain.AccountCash, "")
	submitTransferSnapshot(t, svc, existing.ID, "2026-01-01", 1_000_000, 0, nil)
	submitTransferSnapshot(t, svc, existing.ID, "2026-02-01", 1_100_000, 0, nil)
	submitTransferSnapshot(t, svc, added.ID, "2026-02-01", 500_000, 500_000, nil)

	explanation, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-02-01", false)
	if err != nil {
		t.Fatal(err)
	}
	if explanation.OnboardingCents != 500_000 {
		t.Fatalf("onboarding = %+v", explanation)
	}
	if explanation.TransferCents != 0 {
		t.Fatalf("onboarded transfer counted again: %+v", explanation)
	}
	if explanation.ComparableChangeCents != 100_000 || explanation.MarketChangeCents != 100_000 {
		t.Fatalf("comparable/market = %d/%d", explanation.ComparableChangeCents, explanation.MarketChangeCents)
	}
	if byID := changeByID(explanation.Accounts); byID[added.ID].TransferCents != 0 {
		t.Fatalf("onboarded account transfer = %+v", byID[added.ID])
	}
}

// 防止区间里只算最后一份快照的转入。
func TestExplainChangeSumsTransfersAcrossSnapshots(t *testing.T) {
	svc := newChangeTestService(t)
	account := newChangeAccount(t, svc, "示例现金", domain.AccountCash, "")
	submitTransferSnapshot(t, svc, account.ID, "2026-01-01", 1_000_000, 0, nil)
	submitTransferSnapshot(t, svc, account.ID, "2026-01-03", 1_100_000, 100_000, nil)
	submitTransferSnapshot(t, svc, account.ID, "2026-01-07", 1_300_000, 200_000, nil)
	submitTransferSnapshot(t, svc, account.ID, "2026-01-10", 1_350_000, 0, nil)

	explanation, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-01-10", false)
	if err != nil {
		t.Fatal(err)
	}
	if explanation.ChangeCents != 350_000 || explanation.TransferCents != 300_000 || explanation.MarketChangeCents != 50_000 {
		t.Fatalf("explanation = %+v", explanation)
	}
	if byID := changeByID(explanation.Accounts); byID[account.ID].TransferCents != 300_000 {
		t.Fatalf("account transfer = %+v", byID[account.ID])
	}
}

// 防止持仓行的分摊合计和账户级转入对不上。
func TestExplainChangeTransferLineAllocationSumsToAccount(t *testing.T) {
	svc := newChangeTestService(t)
	account := newChangeAccount(t, svc, "示例投顾组合", domain.AccountMixed, "")
	submitTransferSnapshot(t, svc, account.ID, "2026-01-01", 0, 0, []domain.Item{
		{Name: "虚构宽基ETF", Code: "510001", Quantity: "100", MarketValueCents: 100_000},
		{Name: "虚构稳健债券", Code: "000003", Quantity: "50", MarketValueCents: 50_000},
	})
	submitTransferSnapshot(t, svc, account.ID, "2026-02-01", 0, 50_000, []domain.Item{
		{Name: "虚构宽基ETF", Code: "510001", Quantity: "160", MarketValueCents: 160_000},
		{Name: "虚构稳健债券", Code: "000003", Quantity: "90", MarketValueCents: 90_000},
	})

	explanation, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-02-01", false)
	if err != nil {
		t.Fatal(err)
	}
	got := changeByID(explanation.Accounts)[account.ID]
	if got.TransferCents != 50_000 || got.MarketChangeCents != 50_000 {
		t.Fatalf("account = %+v", got)
	}
	var lineTransfer, lineMarket int64
	for _, line := range got.Items {
		lineTransfer += line.TransferCents
		lineMarket += line.MarketChangeCents
		if line.MarketChangeCents != line.ChangeCents-line.TransferCents {
			t.Fatalf("line market mismatch: %+v", line)
		}
		// 现有估算口径保持不变。
		if line.EstimatedFlowCents == nil || line.EstimatedPriceEffectCents == nil {
			t.Fatalf("estimate removed: %+v", line)
		}
	}
	if lineTransfer != got.TransferCents || lineMarket != got.MarketChangeCents {
		t.Fatalf("lines = %d/%d, account = %d/%d", lineTransfer, lineMarket, got.TransferCents, got.MarketChangeCents)
	}
	if got.Items[0].TransferCents != 30_000 || got.Items[1].TransferCents != 20_000 {
		t.Fatalf("allocation = %+v", got.Items)
	}
}

// 防止分摊四舍五入后合计和账户级转入差一分。
func TestExplainChangeTransferAllocationRoundingBalances(t *testing.T) {
	svc := newChangeTestService(t)
	account := newChangeAccount(t, svc, "示例基金账户", domain.AccountFund, "")
	submitTransferSnapshot(t, svc, account.ID, "2026-01-01", 0, 0, []domain.Item{
		{Name: "虚构标的甲", Code: "AAA001", Quantity: "1", MarketValueCents: 100},
		{Name: "虚构标的乙", Code: "BBB002", Quantity: "1", MarketValueCents: 100},
	})
	submitTransferSnapshot(t, svc, account.ID, "2026-02-01", 0, 1, []domain.Item{
		{Name: "虚构标的甲", Code: "AAA001", Quantity: "1", MarketValueCents: 101},
		{Name: "虚构标的乙", Code: "BBB002", Quantity: "1", MarketValueCents: 101},
	})

	explanation, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-02-01", false)
	if err != nil {
		t.Fatal(err)
	}
	got := changeByID(explanation.Accounts)[account.ID]
	var sum int64
	for _, line := range got.Items {
		sum += line.TransferCents
	}
	if sum != got.TransferCents {
		t.Fatalf("line transfer sum = %d, account = %d", sum, got.TransferCents)
	}
}

// 防止同一天区间仍报出转入，或没有可分摊的持仓行时丢金额。
func TestExplainChangeSameDateAndCashOnlyTransfer(t *testing.T) {
	svc := newChangeTestService(t)
	cash := newChangeAccount(t, svc, "示例现金", domain.AccountCash, "")
	submitTransferSnapshot(t, svc, cash.ID, "2026-01-01", 1_000_000, 0, nil)
	submitTransferSnapshot(t, svc, cash.ID, "2026-02-01", 1_500_000, 500_000, nil)

	same, err := svc.ExplainChange(context.Background(), "2026-02-01", "2026-02-01", false)
	if err != nil {
		t.Fatal(err)
	}
	if same.ChangeCents != 0 || same.TransferCents != 0 || same.MarketChangeCents != 0 || len(same.Accounts) != 0 {
		t.Fatalf("same date = %+v", same)
	}

	explanation, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-02-01", false)
	if err != nil {
		t.Fatal(err)
	}
	got := changeByID(explanation.Accounts)[cash.ID]
	if got.TransferCents != 500_000 || got.MarketChangeCents != 0 || len(got.Items) != 0 {
		t.Fatalf("cash account = %+v", got)
	}
}

// 防止没有记录转入的老快照行为改变。
func TestExplainChangeWithoutTransferKeepsOldBehaviour(t *testing.T) {
	svc := newChangeTestService(t)
	account := newChangeAccount(t, svc, "示例现金", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, account.ID, "2026-01-01", int64p(100_000), nil)
	submitChangeSnapshot(t, svc, account.ID, "2026-02-01", int64p(110_000), nil)

	explanation, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-02-01", false)
	if err != nil {
		t.Fatal(err)
	}
	if explanation.TransferCents != 0 || explanation.MarketChangeCents != explanation.ComparableChangeCents {
		t.Fatalf("explanation = %+v", explanation)
	}
	got := changeByID(explanation.Accounts)[account.ID]
	if got.TransferCents != 0 || got.MarketChangeCents != got.ChangeCents {
		t.Fatalf("account = %+v", got)
	}
}

// 防止历史点漏掉当天转入，或把转入算进涨跌。
func TestHistorySeparatesTransferFromMarketChange(t *testing.T) {
	svc := newChangeTestService(t)
	account := newChangeAccount(t, svc, "示例现金", domain.AccountCash, "")
	submitTransferSnapshot(t, svc, account.ID, "2026-01-01", 1_000_000, 0, nil)
	submitTransferSnapshot(t, svc, account.ID, "2026-02-01", 1_500_000, 500_000, nil)
	submitTransferSnapshot(t, svc, account.ID, "2026-03-01", 1_520_000, 0, nil)

	history, err := svc.History(context.Background(), "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(history.Points) != 3 {
		t.Fatalf("points = %+v", history.Points)
	}
	second := history.Points[1]
	if second.TransferCents != 500_000 || second.ComparableChangeCents == nil || *second.ComparableChangeCents != 500_000 {
		t.Fatalf("second point = %+v", second)
	}
	if second.MarketChangeCents == nil || *second.MarketChangeCents != 0 {
		t.Fatalf("second market change = %+v", second)
	}
	third := history.Points[2]
	if third.TransferCents != 0 || third.MarketChangeCents == nil || *third.MarketChangeCents != 20_000 {
		t.Fatalf("third point = %+v", third)
	}
	if history.Points[0].TransferCents != 0 || history.Points[0].MarketChangeCents != nil {
		t.Fatalf("first point = %+v", history.Points[0])
	}
}

// 防止首次出现的账户把 onboarding 和转入各算一次。
func TestHistoryOnboardedTransferStaysInsideOnboarding(t *testing.T) {
	svc := newChangeTestService(t)
	existing := newChangeAccount(t, svc, "示例现金", domain.AccountCash, "")
	added := newChangeAccount(t, svc, "示例补录组合", domain.AccountCash, "")
	submitTransferSnapshot(t, svc, existing.ID, "2026-01-01", 1_000_000, 0, nil)
	submitTransferSnapshot(t, svc, existing.ID, "2026-02-01", 1_100_000, 0, nil)
	submitTransferSnapshot(t, svc, added.ID, "2026-02-01", 500_000, 500_000, nil)

	history, err := svc.History(context.Background(), "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	second := history.Points[1]
	if second.OnboardingCents != 500_000 || second.TransferCents != 0 {
		t.Fatalf("second point = %+v", second)
	}
	if second.MarketChangeCents == nil || *second.MarketChangeCents != 100_000 {
		t.Fatalf("market change = %+v", second)
	}
}

// 防止老快照（无转入）在历史里多出字段值。
func TestHistoryWithoutTransferKeepsOldBehaviour(t *testing.T) {
	svc := newChangeTestService(t)
	account := newChangeAccount(t, svc, "示例现金", domain.AccountCash, "")
	submitHistoryCash(t, svc, account.ID, "2026-01-01", 100_000)
	submitHistoryCash(t, svc, account.ID, "2026-02-01", 110_000)

	history, err := svc.History(context.Background(), "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	second := history.Points[1]
	if second.TransferCents != 0 || second.MarketChangeCents == nil ||
		*second.MarketChangeCents != *second.ComparableChangeCents {
		t.Fatalf("second point = %+v", second)
	}
}

// 防止持仓行互相抵消时转入分摊丢失，导致行合计和账户级转入对不上。
func TestExplainChangeTransferAllocationWhenLinesCancel(t *testing.T) {
	svc := newChangeTestService(t)
	account := newChangeAccount(t, svc, "示例调仓组合", domain.AccountMixed, "")
	submitTransferSnapshot(t, svc, account.ID, "2026-01-01", 0, 0, []domain.Item{
		{Name: "虚构标的甲", Code: "AAA001", Quantity: "1", MarketValueCents: 10_000},
		{Name: "虚构标的乙", Code: "BBB002", Quantity: "1", MarketValueCents: 10_000},
	})
	submitTransferSnapshot(t, svc, account.ID, "2026-02-01", 0, 5_000, []domain.Item{
		{Name: "虚构标的甲", Code: "AAA001", Quantity: "1", MarketValueCents: 20_000},
	})

	explanation, err := svc.ExplainChange(context.Background(), "2026-01-01", "2026-02-01", false)
	if err != nil {
		t.Fatal(err)
	}
	got := changeByID(explanation.Accounts)[account.ID]
	if got.ChangeCents != 0 || got.TransferCents != 5_000 {
		t.Fatalf("account = %+v", got)
	}
	var lineTransfer, lineMarket int64
	for _, line := range got.Items {
		lineTransfer += line.TransferCents
		lineMarket += line.MarketChangeCents
	}
	if lineTransfer != got.TransferCents || lineMarket != got.MarketChangeCents {
		t.Fatalf("lines = %d/%d, account = %d/%d", lineTransfer, lineMarket, got.TransferCents, got.MarketChangeCents)
	}
}
