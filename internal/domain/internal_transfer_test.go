package domain_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
)

func newChildAccount(t *testing.T, svc *domain.Service, parentID, name string) *domain.Account {
	t.Helper()
	account, err := svc.UpsertAccount(context.Background(), domain.UpsertAccountInput{Name: name, ParentID: parentID})
	if err != nil {
		t.Fatalf("create child %s: %v", name, err)
	}
	return account
}

func holdingsMap(t *testing.T, svc *domain.Service) map[string]domain.Holdings {
	t.Helper()
	holdings, err := svc.Holdings(context.Background(), "")
	if err != nil {
		t.Fatalf("holdings: %v", err)
	}
	out := make(map[string]domain.Holdings, len(holdings))
	for _, holding := range holdings {
		out[holding.AccountID] = holding
	}
	return out
}

func historyPoint(t *testing.T, history *domain.History, asOf string) domain.HistoryPoint {
	t.Helper()
	for _, point := range history.Points {
		if point.AsOf == asOf {
			return point
		}
	}
	t.Fatalf("history point %s missing from %+v", asOf, history.Points)
	return domain.HistoryPoint{}
}

func requireConfirmedTransfer(t *testing.T, svc *domain.Service, in domain.CreateTransferInput) *domain.Transfer {
	t.Helper()
	transfer, err := svc.CreateTransfer(context.Background(), in)
	if err != nil {
		t.Fatalf("create transfer: %v", err)
	}
	if transfer.Status != domain.TransferConfirmed {
		t.Fatalf("transfer status = %s, want confirmed", transfer.Status)
	}
	return transfer
}

// 防止现金到现金的转账只记一边、净资产跳动，或两侧 transfer_cents 方向写反。
func TestCreateTransferCashToCash(t *testing.T) {
	svc := newChangeTestService(t)
	ctx := context.Background()
	bank := newChangeAccount(t, svc, "示例银行现金", domain.AccountCash, "")
	fund := newChangeAccount(t, svc, "示例投顾现金", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, bank.ID, "2026-12-22", int64p(100_000), nil)
	submitChangeSnapshot(t, svc, fund.ID, "2026-12-22", int64p(50_000), nil)

	transfer := requireConfirmedTransfer(t, svc, domain.CreateTransferInput{
		FromAccountID: bank.ID, ToAccountID: fund.ID,
		AmountCents: 20_000, AsOf: "2026-12-23", Note: "虚构调拨",
	})
	if !strings.HasPrefix(transfer.ID, "trf_") || transfer.FromAccountName != bank.Name ||
		transfer.ToAccountName != fund.Name || transfer.AmountCents != 20_000 || transfer.Note != "虚构调拨" {
		t.Fatalf("transfer = %+v", transfer)
	}
	if transfer.FromSnapshot == nil || transfer.ToSnapshot == nil ||
		transfer.FromSnapshot.ID != transfer.FromSnapshotID || transfer.ToSnapshot.ID != transfer.ToSnapshotID {
		t.Fatalf("snapshots not attached: %+v", transfer)
	}
	from := transfer.FromSnapshot
	if from.AsOf != "2026-12-23" || from.Status != domain.StatusConfirmed || from.Source != domain.SourceManual ||
		from.TransferCents != -20_000 || from.CashCents == nil || *from.CashCents != 80_000 ||
		!strings.Contains(from.SourceNote, "内部转账") || !strings.Contains(from.SourceNote, fund.Name) ||
		!strings.Contains(from.SourceNote, "虚构调拨") {
		t.Fatalf("from snapshot = %+v", from)
	}
	to := transfer.ToSnapshot
	if to.AsOf != "2026-12-23" || to.Status != domain.StatusConfirmed || to.Source != domain.SourceManual ||
		to.TransferCents != 20_000 || to.CashCents == nil || *to.CashCents != 70_000 ||
		!strings.Contains(to.SourceNote, "内部转账") || !strings.Contains(to.SourceNote, bank.Name) ||
		!strings.Contains(to.SourceNote, "虚构调拨") {
		t.Fatalf("to snapshot = %+v", to)
	}

	before, err := svc.NetWorth(ctx, "2026-12-22")
	if err != nil {
		t.Fatal(err)
	}
	after, err := svc.NetWorth(ctx, "2026-12-23")
	if err != nil {
		t.Fatal(err)
	}
	if before.NetCents != 150_000 || after.NetCents != 150_000 {
		t.Fatalf("net worth before/after = %d/%d", before.NetCents, after.NetCents)
	}

	history, err := svc.History(ctx, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	day := historyPoint(t, history, "2026-12-23")
	if day.ValueCents != 150_000 || day.TransferCents != 0 || day.ComparableChangeCents == nil ||
		*day.ComparableChangeCents != 0 || day.MarketChangeCents == nil || *day.MarketChangeCents != 0 {
		t.Fatalf("net worth day point = %+v", day)
	}
	bankHistory, err := svc.History(ctx, bank.ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	bankDay := historyPoint(t, bankHistory, "2026-12-23")
	if bankDay.ValueCents != 80_000 || bankDay.TransferCents != -20_000 ||
		bankDay.ComparableChangeCents == nil || *bankDay.ComparableChangeCents != -20_000 ||
		bankDay.MarketChangeCents == nil || *bankDay.MarketChangeCents != 0 {
		t.Fatalf("bank day point = %+v", bankDay)
	}

	explanation, err := svc.ExplainChange(ctx, "2026-12-22", "2026-12-23", false)
	if err != nil {
		t.Fatal(err)
	}
	if explanation.ChangeCents != 0 || explanation.ComparableChangeCents != 0 ||
		explanation.TransferCents != 0 || explanation.MarketChangeCents != 0 {
		t.Fatalf("explanation = %+v", explanation)
	}
	byID := changeByID(explanation.Accounts)
	if byID[bank.ID].TransferCents != -20_000 || byID[bank.ID].MarketChangeCents != 0 ||
		byID[fund.ID].TransferCents != 20_000 || byID[fund.ID].MarketChangeCents != 0 {
		t.Fatalf("account changes = %+v", byID)
	}

	transfers, err := svc.ListTransfers(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(transfers) != 1 || transfers[0].ID != transfer.ID || transfers[0].Status != domain.TransferConfirmed ||
		transfers[0].FromSnapshotID != from.ID || transfers[0].ToSnapshotID != to.ID || transfers[0].FromSnapshot != nil {
		t.Fatalf("list transfers = %+v", transfers)
	}
}

// 防止转出到比例拆分子账户时只改总额、比例失衡，或现金侧少扣。
func TestCreateTransferCashToProportionalItems(t *testing.T) {
	svc := newChangeTestService(t)
	ctx := context.Background()
	bank := newChangeAccount(t, svc, "示例银行现金", domain.AccountCash, "")
	parent := newChangeAccount(t, svc, "示例有知有行", domain.AccountFund, "")
	child := newChildAccount(t, svc, parent.ID, "示例稳钱")
	submitChangeSnapshot(t, svc, bank.ID, "2026-12-22", int64p(3_612_748), nil)
	submitChangeSnapshot(t, svc, child.ID, "2026-12-22", nil, []domain.Item{
		{Name: "虚构稳钱甲", Code: "000101", MarketValueCents: 6_000_000},
		{Name: "虚构稳钱乙", Code: "000102", MarketValueCents: 4_000_000},
	})

	transfer := requireConfirmedTransfer(t, svc, domain.CreateTransferInput{
		FromAccountID: bank.ID, ToAccountID: child.ID, AmountCents: 200_000, AsOf: "2026-12-23", Note: "稳钱",
	})
	if transfer.FromSnapshot.CashCents == nil || *transfer.FromSnapshot.CashCents != 3_412_748 ||
		transfer.FromSnapshot.TransferCents != -200_000 {
		t.Fatalf("from snapshot = %+v", transfer.FromSnapshot)
	}
	to := transfer.ToSnapshot
	if to.CashCents != nil || to.TransferCents != 200_000 || len(to.Items) != 2 ||
		to.Items[0].MarketValueCents != 6_120_000 || to.Items[1].MarketValueCents != 4_080_000 ||
		to.Items[0].Quantity != "" || to.Items[1].Quantity != "" {
		t.Fatalf("to snapshot = %+v", to)
	}
	if !strings.Contains(to.SourceNote, bank.Name) || !strings.Contains(to.SourceNote, "稳钱") {
		t.Fatalf("source note = %q", to.SourceNote)
	}
	before, err := svc.NetWorth(ctx, "2026-12-22")
	if err != nil {
		t.Fatal(err)
	}
	after, err := svc.NetWorth(ctx, "2026-12-23")
	if err != nil {
		t.Fatal(err)
	}
	if before.NetCents != after.NetCents || before.NetCents != 13_612_748 {
		t.Fatalf("net worth before/after = %d/%d", before.NetCents, after.NetCents)
	}
	explanation, err := svc.ExplainChange(ctx, "2026-12-22", "2026-12-23", false)
	if err != nil {
		t.Fatal(err)
	}
	if explanation.ChangeCents != 0 || explanation.TransferCents != 0 || explanation.MarketChangeCents != 0 {
		t.Fatalf("explanation = %+v", explanation)
	}
}

// 防止比例分摊的尾差让 items 合计对不上金额，或把某项扣成负数。
func TestCreateTransferProportionalTailStaysExact(t *testing.T) {
	svc := newChangeTestService(t)
	cash := newChangeAccount(t, svc, "示例现金", domain.AccountCash, "")
	pool := newChangeAccount(t, svc, "示例比例组合", domain.AccountMixed, "")
	submitChangeSnapshot(t, svc, cash.ID, "2026-12-22", int64p(100_000), nil)
	submitChangeSnapshot(t, svc, pool.ID, "2026-12-22", nil, []domain.Item{
		{Name: "虚构甲", Code: "AAA", MarketValueCents: 100},
		{Name: "虚构乙", Code: "BBB", MarketValueCents: 100},
		{Name: "虚构丙", Code: "CCC", MarketValueCents: 100},
	})

	in := requireConfirmedTransfer(t, svc, domain.CreateTransferInput{
		FromAccountID: cash.ID, ToAccountID: pool.ID, AmountCents: 100, AsOf: "2026-12-23",
	})
	if in.ToSnapshot.Items[0].MarketValueCents != 134 || in.ToSnapshot.Items[1].MarketValueCents != 133 ||
		in.ToSnapshot.Items[2].MarketValueCents != 133 {
		t.Fatalf("incoming items = %+v", in.ToSnapshot.Items)
	}

	out := requireConfirmedTransfer(t, svc, domain.CreateTransferInput{
		FromAccountID: pool.ID, ToAccountID: cash.ID, AmountCents: 200, AsOf: "2026-12-23",
	})
	if out.FromSnapshot.TransferCents != -200 || len(out.FromSnapshot.Items) != 3 {
		t.Fatalf("outgoing snapshot = %+v", out.FromSnapshot)
	}
	var total int64
	for _, item := range out.FromSnapshot.Items {
		if item.MarketValueCents < 0 {
			t.Fatalf("negative item = %+v", item)
		}
		total += item.MarketValueCents
	}
	if total != 200 {
		t.Fatalf("remaining items total = %d, want 200", total)
	}

	// 4 个 1 分钱项目转出 2 分：四舍五入后合计不能为 4，也不能扣成负数。
	four := newChangeAccount(t, svc, "示例四分组合", domain.AccountMixed, "")
	submitChangeSnapshot(t, svc, four.ID, "2026-12-22", nil, []domain.Item{
		{Name: "虚构一", Code: "ONE", MarketValueCents: 1},
		{Name: "虚构二", Code: "TWO", MarketValueCents: 1},
		{Name: "虚构三", Code: "THREE", MarketValueCents: 1},
		{Name: "虚构四", Code: "FOUR", MarketValueCents: 1},
	})
	tiny := requireConfirmedTransfer(t, svc, domain.CreateTransferInput{
		FromAccountID: four.ID, ToAccountID: cash.ID, AmountCents: 2, AsOf: "2026-12-23",
	})
	var tinyTotal int64
	for _, item := range tiny.FromSnapshot.Items {
		if item.MarketValueCents < 0 {
			t.Fatalf("tiny negative item = %+v", item)
		}
		tinyTotal += item.MarketValueCents
	}
	if tinyTotal != 2 {
		t.Fatalf("tiny items total = %d, want 2: %+v", tinyTotal, tiny.FromSnapshot.Items)
	}
}

// 防止转入无份额持仓时把同一快照里的现金余额弄丢。
func TestCreateTransferIncomingItemsKeepsCash(t *testing.T) {
	svc := newChangeTestService(t)
	ctx := context.Background()
	bank := newChangeAccount(t, svc, "示例银行现金", domain.AccountCash, "")
	mixed := newChangeAccount(t, svc, "示例混合账户", domain.AccountMixed, "")
	submitChangeSnapshot(t, svc, bank.ID, "2026-12-22", int64p(100_000), nil)
	submitChangeSnapshot(t, svc, mixed.ID, "2026-12-22", int64p(50_000), []domain.Item{
		{Name: "虚构甲", Code: "AAA", MarketValueCents: 60_000},
		{Name: "虚构乙", Code: "BBB", MarketValueCents: 40_000},
	})

	transfer := requireConfirmedTransfer(t, svc, domain.CreateTransferInput{
		FromAccountID: bank.ID, ToAccountID: mixed.ID, AmountCents: 20_000, AsOf: "2026-12-23",
	})
	to := transfer.ToSnapshot
	if to.CashCents == nil || *to.CashCents != 50_000 || to.TransferCents != 20_000 || len(to.Items) != 2 ||
		to.Items[0].MarketValueCents != 72_000 || to.Items[1].MarketValueCents != 48_000 {
		t.Fatalf("to snapshot = %+v", to)
	}
	before, err := svc.NetWorth(ctx, "2026-12-22")
	if err != nil {
		t.Fatal(err)
	}
	after, err := svc.NetWorth(ctx, "2026-12-23")
	if err != nil {
		t.Fatal(err)
	}
	if before.NetCents != 250_000 || after.NetCents != before.NetCents {
		t.Fatalf("net worth before/after = %d/%d", before.NetCents, after.NetCents)
	}
}

// 防止同一天从同一账户转三笔时只算最后一份 transfer_cents、余额没累计扣减，
// 或三笔转入让净资产凭空增加。
func TestCreateTransferSameDayThreeTransfers(t *testing.T) {
	svc := newChangeTestService(t)
	ctx := context.Background()
	bank := newChangeAccount(t, svc, "示例银行现金", domain.AccountCash, "")
	parent := newChangeAccount(t, svc, "示例有知有行", domain.AccountFund, "")
	steady := newChildAccount(t, svc, parent.ID, "示例稳钱")
	long := newChildAccount(t, svc, parent.ID, "示例长钱")
	overseas := newChildAccount(t, svc, parent.ID, "示例海外长钱")

	submitChangeSnapshot(t, svc, bank.ID, "2026-12-20", int64p(3_500_000), nil)
	submitChangeSnapshot(t, svc, steady.ID, "2026-12-20", nil, []domain.Item{{Name: "虚构稳钱", Code: "000101", MarketValueCents: 1_000_000}})
	submitChangeSnapshot(t, svc, long.ID, "2026-12-20", nil, []domain.Item{{Name: "虚构长钱", Code: "000102", MarketValueCents: 2_000_000}})
	submitChangeSnapshot(t, svc, overseas.ID, "2026-12-20", nil, []domain.Item{{Name: "虚构海外", Code: "000103", MarketValueCents: 3_000_000}})
	submitChangeSnapshot(t, svc, bank.ID, "2026-12-22", int64p(3_612_748), nil)
	submitChangeSnapshot(t, svc, steady.ID, "2026-12-22", nil, []domain.Item{{Name: "虚构稳钱", Code: "000101", MarketValueCents: 1_000_000}})
	submitChangeSnapshot(t, svc, long.ID, "2026-12-22", nil, []domain.Item{{Name: "虚构长钱", Code: "000102", MarketValueCents: 2_000_000}})
	submitChangeSnapshot(t, svc, overseas.ID, "2026-12-22", nil, []domain.Item{{Name: "虚构海外", Code: "000103", MarketValueCents: 3_000_000}})

	first := requireConfirmedTransfer(t, svc, domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: steady.ID, AmountCents: 200_000, AsOf: "2026-12-23"})
	second := requireConfirmedTransfer(t, svc, domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: long.ID, AmountCents: 200_000, AsOf: "2026-12-23"})
	third := requireConfirmedTransfer(t, svc, domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: overseas.ID, AmountCents: 100_000, AsOf: "2026-12-23"})
	if first.FromSnapshot.CashCents == nil || *first.FromSnapshot.CashCents != 3_412_748 ||
		second.FromSnapshot.CashCents == nil || *second.FromSnapshot.CashCents != 3_212_748 ||
		third.FromSnapshot.CashCents == nil || *third.FromSnapshot.CashCents != 3_112_748 {
		t.Fatalf("cascade cash = %v/%v/%v", first.FromSnapshot.CashCents, second.FromSnapshot.CashCents, third.FromSnapshot.CashCents)
	}

	holdings := holdingsMap(t, svc)
	if holdings[bank.ID].TotalCents != 3_112_748 || holdings[bank.ID].TransferCents != -100_000 {
		t.Fatalf("bank holding = %+v", holdings[bank.ID])
	}

	bankHistory, err := svc.History(ctx, bank.ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	bankDay := historyPoint(t, bankHistory, "2026-12-23")
	if bankDay.ValueCents != 3_112_748 || bankDay.TransferCents != -500_000 ||
		bankDay.ComparableChangeCents == nil || *bankDay.ComparableChangeCents != -500_000 ||
		bankDay.MarketChangeCents == nil || *bankDay.MarketChangeCents != 0 {
		t.Fatalf("bank day point = %+v", bankDay)
	}
	for accountID, want := range map[string]int64{steady.ID: 200_000, long.ID: 200_000, overseas.ID: 100_000} {
		history, err := svc.History(ctx, accountID, "", "")
		if err != nil {
			t.Fatal(err)
		}
		day := historyPoint(t, history, "2026-12-23")
		if day.TransferCents != want || day.MarketChangeCents == nil || *day.MarketChangeCents != 0 {
			t.Fatalf("child %s day point = %+v", accountID, day)
		}
	}

	netHistory, err := svc.History(ctx, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	netDay := historyPoint(t, netHistory, "2026-12-23")
	if netDay.ValueCents != 9_612_748 || netDay.TransferCents != 0 ||
		netDay.ComparableChangeCents == nil || *netDay.ComparableChangeCents != 0 ||
		netDay.MarketChangeCents == nil || *netDay.MarketChangeCents != 0 {
		t.Fatalf("net day point = %+v", netDay)
	}

	explanation, err := svc.ExplainChange(ctx, "2026-12-22", "2026-12-23", false)
	if err != nil {
		t.Fatal(err)
	}
	if explanation.ChangeCents != 0 || explanation.ComparableChangeCents != 0 ||
		explanation.TransferCents != 0 || explanation.MarketChangeCents != 0 {
		t.Fatalf("explanation = %+v", explanation)
	}
	byID := changeByID(explanation.Accounts)
	if byID[bank.ID].TransferCents != -500_000 || byID[bank.ID].MarketChangeCents != 0 ||
		byID[steady.ID].TransferCents != 200_000 || byID[long.ID].TransferCents != 200_000 ||
		byID[overseas.ID].TransferCents != 100_000 {
		t.Fatalf("account changes = %+v", byID)
	}
	for _, account := range explanation.Accounts {
		if account.MarketChangeCents != 0 {
			t.Fatalf("market change leaked: %+v", account)
		}
	}

	earlier, err := svc.ExplainChange(ctx, "2026-12-20", "2026-12-23", false)
	if err != nil {
		t.Fatal(err)
	}
	if earlier.ChangeCents != 112_748 || earlier.TransferCents != 0 || earlier.MarketChangeCents != 112_748 {
		t.Fatalf("earlier explanation = %+v", earlier)
	}
	if earlierByID := changeByID(earlier.Accounts); earlierByID[bank.ID].TransferCents != -500_000 ||
		earlierByID[bank.ID].MarketChangeCents != 112_748 {
		t.Fatalf("earlier bank change = %+v", earlierByID[bank.ID])
	}

	transfers, err := svc.ListTransfers(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(transfers) != 3 || transfers[0].ID != third.ID || transfers[1].ID != second.ID || transfers[2].ID != first.ID {
		t.Fatalf("list order = %+v", transfers)
	}

	// 同日多笔必须从最新一笔往回撤；中间那笔在转出侧不是最新，拒绝撤销。
	if _, err := svc.UndoTransfer(ctx, first.ID); err == nil || !strings.Contains(err.Error(), "更新的已确认快照") {
		t.Fatalf("undo oldest error = %v", err)
	}
	if _, err := svc.UndoTransfer(ctx, third.ID); err != nil {
		t.Fatalf("undo newest: %v", err)
	}
	if _, err := svc.UndoTransfer(ctx, second.ID); err != nil {
		t.Fatalf("undo second: %v", err)
	}
	if _, err := svc.UndoTransfer(ctx, first.ID); err != nil {
		t.Fatalf("undo first: %v", err)
	}
	afterUndo, err := svc.History(ctx, bank.ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	last := afterUndo.Points[len(afterUndo.Points)-1]
	if last.AsOf != "2026-12-22" || last.ValueCents != 3_612_748 || last.TransferCents != 0 {
		t.Fatalf("bank after undo = %+v", last)
	}
	if _, err := svc.UndoTransfer(ctx, third.ID); err == nil || !strings.Contains(err.Error(), "已撤销") {
		t.Fatalf("repeat undo error = %v", err)
	}
}

// 防止一侧失败时另一侧留下快照或转账记录，或把不支持的账户/金额放进去。
func TestCreateTransferRejectsAndStaysAtomic(t *testing.T) {
	svc := newChangeTestService(t)
	ctx := context.Background()
	bank := newChangeAccount(t, svc, "示例银行现金", domain.AccountCash, "")
	fund := newChangeAccount(t, svc, "示例投顾现金", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, bank.ID, "2026-12-22", int64p(1_000), nil)
	submitChangeSnapshot(t, svc, fund.ID, "2026-12-22", int64p(1_000), nil)

	_, err := svc.CreateTransfer(ctx, domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: fund.ID, AmountCents: 1_001, AsOf: "2026-12-23"})
	if err == nil || !strings.Contains(err.Error(), "不足") {
		t.Fatalf("insufficient cash error = %v", err)
	}
	transfers, err := svc.ListTransfers(ctx, 10)
	if err != nil || len(transfers) != 0 {
		t.Fatalf("transfers after failure = %+v, %v", transfers, err)
	}
	holdings := holdingsMap(t, svc)
	if holdings[bank.ID].TotalCents != 1_000 || holdings[bank.ID].AsOf != "2026-12-22" ||
		holdings[fund.ID].TotalCents != 1_000 || holdings[fund.ID].AsOf != "2026-12-22" {
		t.Fatalf("holdings changed after failure = %+v", holdings)
	}

	shares := newChangeAccount(t, svc, "示例带份额组合", domain.AccountFund, "")
	submitChangeSnapshot(t, svc, shares.ID, "2026-12-22", nil, []domain.Item{
		{Name: "虚构基金", Code: "000201", Quantity: "10", MarketValueCents: 100_000},
	})
	_, err = svc.CreateTransfer(ctx, domain.CreateTransferInput{FromAccountID: shares.ID, ToAccountID: fund.ID, AmountCents: 1_000, AsOf: "2026-12-23"})
	if err == nil || !strings.Contains(err.Error(), "持仓带份额") {
		t.Fatalf("outgoing shares error = %v", err)
	}
	_, err = svc.CreateTransfer(ctx, domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: shares.ID, AmountCents: 1_000, AsOf: "2026-12-23"})
	if err == nil || !strings.Contains(err.Error(), "转入需先手动更新余额快照") {
		t.Fatalf("incoming shares error = %v", err)
	}
	if holdings := holdingsMap(t, svc); holdings[bank.ID].TotalCents != 1_000 || holdings[bank.ID].AsOf != "2026-12-22" {
		t.Fatalf("bank changed after incoming failure = %+v", holdings[bank.ID])
	}
	if list, err := svc.ListTransfers(ctx, 10); err != nil || len(list) != 0 {
		t.Fatalf("transfers after atomic failures = %+v, %v", list, err)
	}

	// 有现金的账户即使带份额，也按规则先扣现金或加到现金。
	withCash := newChangeAccount(t, svc, "示例混合账户", domain.AccountMixed, "")
	submitChangeSnapshot(t, svc, withCash.ID, "2026-12-22", int64p(5_000), []domain.Item{
		{Name: "虚构基金", Code: "000201", Quantity: "10", MarketValueCents: 100_000},
	})
	transfer := requireConfirmedTransfer(t, svc, domain.CreateTransferInput{
		FromAccountID: bank.ID, ToAccountID: withCash.ID, AmountCents: 1_000, AsOf: "2026-12-23",
	})
	if transfer.ToSnapshot.CashCents == nil || *transfer.ToSnapshot.CashCents != 6_000 ||
		len(transfer.ToSnapshot.Items) != 1 || transfer.ToSnapshot.Items[0].Quantity != "10" {
		t.Fatalf("incoming with cash = %+v", transfer.ToSnapshot)
	}
}

// 防止金额、账户、币种、日期、组合和贷款账户的校验漏掉。
func TestCreateTransferValidation(t *testing.T) {
	svc, st := newTestServiceAndStore(t)
	ctx := context.Background()
	if err := st.SetConfirmLargeChanges(ctx, false); err != nil {
		t.Fatal(err)
	}
	bank := newChangeAccount(t, svc, "示例银行现金", domain.AccountCash, "")
	fund := newChangeAccount(t, svc, "示例投顾现金", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, bank.ID, "2026-12-22", int64p(100_000), nil)
	submitChangeSnapshot(t, svc, fund.ID, "2026-12-22", int64p(100_000), nil)

	cases := []struct {
		name string
		in   domain.CreateTransferInput
		want string
	}{
		{"same account", domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: bank.ID, AmountCents: 100, AsOf: "2026-12-23"}, "不能相同"},
		{"zero amount", domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: fund.ID, AmountCents: 0, AsOf: "2026-12-23"}, "正数"},
		{"negative amount", domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: fund.ID, AmountCents: -1, AsOf: "2026-12-23"}, "正数"},
		{"too large", domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: fund.ID, AmountCents: domain.MaxTransferCents + 1, AsOf: "2026-12-23"}, "不能超过"},
		{"invalid date", domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: fund.ID, AmountCents: 100, AsOf: "2026-13-40"}, "as_of"},
		{"long note", domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: fund.ID, AmountCents: 100, AsOf: "2026-12-23", Note: strings.Repeat("字", 201)}, "备注最多"},
		{"backdated", domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: fund.ID, AmountCents: 100, AsOf: "2026-12-21"}, "不能早于"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.CreateTransfer(ctx, tc.in); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want contains %q", err, tc.want)
			}
		})
	}

	archived := true
	archivedAccount, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例归档账户", Type: domain.AccountCash, Archived: &archived})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateTransfer(ctx, domain.CreateTransferInput{FromAccountID: archivedAccount.ID, ToAccountID: fund.ID, AmountCents: 100, AsOf: "2026-12-23"}); err == nil || !strings.Contains(err.Error(), "已归档") {
		t.Fatalf("archived error = %v", err)
	}

	usd, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例美元账户", Type: domain.AccountCash, Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	submitChangeSnapshot(t, svc, usd.ID, "2026-12-22", int64p(100_000), nil)
	if _, err := svc.CreateTransfer(ctx, domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: usd.ID, AmountCents: 100, AsOf: "2026-12-23"}); err == nil || !strings.Contains(err.Error(), "只支持 CNY") {
		t.Fatalf("currency error = %v", err)
	}

	empty := newChangeAccount(t, svc, "示例空账户", domain.AccountCash, "")
	if _, err := svc.CreateTransfer(ctx, domain.CreateTransferInput{FromAccountID: empty.ID, ToAccountID: fund.ID, AmountCents: 100, AsOf: "2026-12-23"}); err == nil || !strings.Contains(err.Error(), "没有已确认快照") {
		t.Fatalf("missing base error = %v", err)
	}

	parent := newChangeAccount(t, svc, "示例有知有行", domain.AccountFund, "")
	child := newChildAccount(t, svc, parent.ID, "示例稳钱")
	submitChangeSnapshot(t, svc, child.ID, "2026-12-22", int64p(10_000), nil)
	if _, err := svc.CreateTransfer(ctx, domain.CreateTransferInput{FromAccountID: parent.ID, ToAccountID: fund.ID, AmountCents: 100, AsOf: "2026-12-23"}); err == nil || !strings.Contains(err.Error(), "下有组合") {
		t.Fatalf("parent error = %v", err)
	}

	loan, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例房贷", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetLoanTerms(ctx, domain.SetLoanTermsInput{
		AccountID: loan.ID, AnchorDate: "2026-12-01", AnchorPrincipalCents: 100_000,
		AnnualRate: "3.10", Method: domain.LoanEqualInstallment, PaymentDay: 10, RemainingPeriods: 12,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateTransfer(ctx, domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: loan.ID, AmountCents: 100, AsOf: "2026-12-23"}); err == nil || !strings.Contains(err.Error(), "贷款计划") {
		t.Fatalf("loan plan error = %v", err)
	}
}

// 防止确认模式下绕过待确认和异常规则，或只确认一侧就当成整笔生效。
func TestCreateTransferConfirmModeAndAnomalies(t *testing.T) {
	svc, st := newTestServiceAndStore(t)
	ctx := context.Background()
	bank := newChangeAccount(t, svc, "示例银行现金", domain.AccountCash, "")
	fund := newChangeAccount(t, svc, "示例投顾现金", domain.AccountCash, "")
	confirm := func(accountID, asOf string, cents int64) {
		t.Helper()
		result, err := svc.Submit(ctx, domain.SubmitInput{AccountID: accountID, AsOf: asOf, Source: domain.SourceManual, CashCents: int64p(cents)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Confirm(ctx, result.SnapshotID); err != nil {
			t.Fatalf("confirm base: %v", err)
		}
	}
	confirm(bank.ID, "2026-12-22", 1_000_000)
	confirm(fund.ID, "2026-12-22", 100_000)

	transfer, err := svc.CreateTransfer(ctx, domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: fund.ID, AmountCents: 50_000, AsOf: "2026-12-23"})
	if err != nil {
		t.Fatal(err)
	}
	if transfer.Status != domain.TransferPending || transfer.FromSnapshot.Status != domain.StatusPending ||
		transfer.ToSnapshot.Status != domain.StatusPending || transfer.FromSnapshot.ConfirmedAt != nil {
		t.Fatalf("pending transfer = %+v", transfer)
	}
	before, err := svc.NetWorth(ctx, "2026-12-23")
	if err != nil || before.NetCents != 1_100_000 {
		t.Fatalf("net worth while pending = %+v, %v", before, err)
	}
	if _, err := svc.UndoTransfer(ctx, transfer.ID); err == nil || !strings.Contains(err.Error(), "已确认状态") {
		t.Fatalf("undo pending error = %v", err)
	}
	if _, err := svc.Confirm(ctx, transfer.FromSnapshot.ID); err != nil {
		t.Fatalf("confirm outgoing: %v", err)
	}
	if list, err := svc.ListTransfers(ctx, 1); err != nil || list[0].Status != domain.TransferPartial {
		t.Fatalf("partial status = %+v, %v", list, err)
	}
	if _, err := svc.UndoTransfer(ctx, transfer.ID); err == nil || !strings.Contains(err.Error(), "已确认状态") {
		t.Fatalf("undo partial error = %v", err)
	}
	if _, err := svc.Confirm(ctx, transfer.ToSnapshot.ID); !errors.Is(err, domain.ErrAnomaly) {
		t.Fatalf("anomalous incoming confirm error = %v, want ErrAnomaly", err)
	}
	if _, err := svc.ApproveAnomalous(ctx, transfer.ToSnapshot.ID); err != nil {
		t.Fatalf("approve anomalous incoming: %v", err)
	}
	if list, err := svc.ListTransfers(ctx, 1); err != nil || list[0].Status != domain.TransferConfirmed {
		t.Fatalf("confirmed status = %+v, %v", list, err)
	}
	after, err := svc.NetWorth(ctx, "2026-12-23")
	if err != nil || after.NetCents != 1_100_000 {
		t.Fatalf("net worth after confirm = %+v, %v", after, err)
	}
	if _, err := svc.UndoTransfer(ctx, transfer.ID); err != nil {
		t.Fatalf("undo confirmed transfer: %v", err)
	}
	if err := st.SetConfirmLargeChanges(ctx, false); err != nil {
		t.Fatal(err)
	}
}

// 防止撤销后余额、走势和变化解释没回到转账前，或任一侧有更新快照时仍放行。
func TestUndoTransferRestoresHistoryAndRefusesNewerSnapshot(t *testing.T) {
	svc := newChangeTestService(t)
	ctx := context.Background()
	bank := newChangeAccount(t, svc, "示例银行现金", domain.AccountCash, "")
	fund := newChangeAccount(t, svc, "示例投顾现金", domain.AccountCash, "")
	submitChangeSnapshot(t, svc, bank.ID, "2026-12-22", int64p(100_000), nil)
	submitChangeSnapshot(t, svc, fund.ID, "2026-12-22", int64p(50_000), nil)
	transfer := requireConfirmedTransfer(t, svc, domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: fund.ID, AmountCents: 20_000, AsOf: "2026-12-23"})

	submitChangeSnapshot(t, svc, fund.ID, "2026-12-23", int64p(70_000), nil)
	if _, err := svc.UndoTransfer(ctx, transfer.ID); err == nil || !strings.Contains(err.Error(), "更新的已确认快照") {
		t.Fatalf("undo with newer snapshot error = %v", err)
	}
	if list, err := svc.ListTransfers(ctx, 1); err != nil || list[0].Status != domain.TransferConfirmed {
		t.Fatalf("transfer after refused undo = %+v, %v", list, err)
	}
	if _, err := svc.Undo(ctx, fund.ID); err != nil {
		t.Fatalf("undo newer manual snapshot: %v", err)
	}

	undone, err := svc.UndoTransfer(ctx, transfer.ID)
	if err != nil {
		t.Fatalf("undo transfer: %v", err)
	}
	if undone.Status != domain.TransferUndone || undone.UndoneAt == nil ||
		undone.FromSnapshot.Status != domain.StatusUndone || undone.ToSnapshot.Status != domain.StatusUndone {
		t.Fatalf("undone transfer = %+v", undone)
	}
	holdings := holdingsMap(t, svc)
	if holdings[bank.ID].TotalCents != 100_000 || holdings[bank.ID].AsOf != "2026-12-22" ||
		holdings[fund.ID].TotalCents != 50_000 || holdings[fund.ID].AsOf != "2026-12-22" ||
		holdings[bank.ID].TransferCents != 0 || holdings[fund.ID].TransferCents != 0 {
		t.Fatalf("holdings after undo = %+v", holdings)
	}
	history, err := svc.History(ctx, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(history.Points) != 1 || history.Points[0].AsOf != "2026-12-22" || history.Points[0].ValueCents != 150_000 {
		t.Fatalf("history after undo = %+v", history.Points)
	}
	explanation, err := svc.ExplainChange(ctx, "2026-12-22", "2026-12-23", false)
	if err != nil {
		t.Fatal(err)
	}
	if explanation.ChangeCents != 0 || explanation.TransferCents != 0 || explanation.MarketChangeCents != 0 {
		t.Fatalf("explanation after undo = %+v", explanation)
	}
}

// 同一天先转账再手动提交快照（或反之）都不能丢掉或重复计算 transfer_cents。
func TestSameDayManualSnapshotAndTransfer(t *testing.T) {
	t.Run("transfer then manual snapshot", func(t *testing.T) {
		svc := newChangeTestService(t)
		ctx := context.Background()
		bank := newChangeAccount(t, svc, "示例银行现金", domain.AccountCash, "")
		fund := newChangeAccount(t, svc, "示例投顾现金", domain.AccountCash, "")
		submitChangeSnapshot(t, svc, bank.ID, "2026-12-22", int64p(100_000), nil)
		submitChangeSnapshot(t, svc, fund.ID, "2026-12-22", int64p(50_000), nil)
		transfer := requireConfirmedTransfer(t, svc, domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: fund.ID, AmountCents: 20_000, AsOf: "2026-12-23"})
		submitChangeSnapshot(t, svc, bank.ID, "2026-12-23", int64p(80_000), nil)

		history, err := svc.History(ctx, bank.ID, "", "")
		if err != nil {
			t.Fatal(err)
		}
		day := historyPoint(t, history, "2026-12-23")
		if day.ValueCents != 80_000 || day.TransferCents != -20_000 ||
			day.ComparableChangeCents == nil || *day.ComparableChangeCents != -20_000 ||
			day.MarketChangeCents == nil || *day.MarketChangeCents != 0 {
			t.Fatalf("bank day = %+v", day)
		}
		netHistory, err := svc.History(ctx, "", "", "")
		if err != nil {
			t.Fatal(err)
		}
		netDay := historyPoint(t, netHistory, "2026-12-23")
		if netDay.ValueCents != 150_000 || netDay.TransferCents != 0 || netDay.MarketChangeCents == nil || *netDay.MarketChangeCents != 0 {
			t.Fatalf("net day = %+v", netDay)
		}
		if _, err := svc.UndoTransfer(ctx, transfer.ID); err == nil || !strings.Contains(err.Error(), "更新的已确认快照") {
			t.Fatalf("undo after manual snapshot error = %v", err)
		}
	})

	t.Run("manual snapshot then transfer", func(t *testing.T) {
		svc := newChangeTestService(t)
		ctx := context.Background()
		bank := newChangeAccount(t, svc, "示例银行现金", domain.AccountCash, "")
		fund := newChangeAccount(t, svc, "示例投顾现金", domain.AccountCash, "")
		submitChangeSnapshot(t, svc, bank.ID, "2026-12-22", int64p(100_000), nil)
		submitChangeSnapshot(t, svc, fund.ID, "2026-12-22", int64p(50_000), nil)
		submitChangeSnapshot(t, svc, bank.ID, "2026-12-23", int64p(100_000), nil)
		transfer := requireConfirmedTransfer(t, svc, domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: fund.ID, AmountCents: 20_000, AsOf: "2026-12-23"})

		history, err := svc.History(ctx, bank.ID, "", "")
		if err != nil {
			t.Fatal(err)
		}
		day := historyPoint(t, history, "2026-12-23")
		if day.ValueCents != 80_000 || day.TransferCents != -20_000 ||
			day.MarketChangeCents == nil || *day.MarketChangeCents != 0 {
			t.Fatalf("bank day = %+v", day)
		}
		if _, err := svc.UndoTransfer(ctx, transfer.ID); err != nil {
			t.Fatalf("undo transfer after earlier manual snapshot: %v", err)
		}
		history, err = svc.History(ctx, bank.ID, "", "")
		if err != nil {
			t.Fatal(err)
		}
		day = historyPoint(t, history, "2026-12-23")
		if day.ValueCents != 100_000 || day.TransferCents != 0 || day.MarketChangeCents == nil || *day.MarketChangeCents != 0 {
			t.Fatalf("bank day after undo = %+v", day)
		}
	})

	t.Run("manual snapshot after transfer restates pre-transfer balance", func(t *testing.T) {
		svc := newChangeTestService(t)
		ctx := context.Background()
		bank := newChangeAccount(t, svc, "示例银行现金", domain.AccountCash, "")
		fund := newChangeAccount(t, svc, "示例投顾现金", domain.AccountCash, "")
		submitChangeSnapshot(t, svc, bank.ID, "2026-12-22", int64p(100_000), nil)
		submitChangeSnapshot(t, svc, fund.ID, "2026-12-22", int64p(50_000), nil)
		requireConfirmedTransfer(t, svc, domain.CreateTransferInput{FromAccountID: bank.ID, ToAccountID: fund.ID, AmountCents: 20_000, AsOf: "2026-12-23"})
		submitChangeSnapshot(t, svc, bank.ID, "2026-12-23", int64p(100_000), nil)

		history, err := svc.History(ctx, bank.ID, "", "")
		if err != nil {
			t.Fatal(err)
		}
		day := historyPoint(t, history, "2026-12-23")
		if day.ValueCents != 100_000 || day.TransferCents != -20_000 ||
			day.MarketChangeCents == nil || *day.MarketChangeCents != 20_000 {
			t.Fatalf("bank day = %+v", day)
		}
	})
}
