package domain_test

import (
	"context"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
)

func newAssetAccount(t *testing.T, svc *domain.Service, name string, accountType domain.AccountType, classification string) *domain.Account {
	t.Helper()
	input := domain.UpsertAccountInput{Name: name, Type: accountType}
	if classification != "" {
		input.Classification = stringp(classification)
	}
	account, err := svc.UpsertAccount(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	return account
}

func submitAssetSnapshot(t *testing.T, svc *domain.Service, accountID, asOf string, cash *int64, items []domain.Item) {
	t.Helper()
	result, err := svc.Submit(context.Background(), domain.SubmitInput{
		AccountID: accountID, AsOf: asOf, Source: domain.SourceMCP, CashCents: cash, Items: items,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status == domain.StatusPending {
		if _, err := svc.ApproveAnomalous(context.Background(), result.SnapshotID); err != nil {
			t.Fatal(err)
		}
	} else if result.Status != domain.StatusConfirmed {
		t.Fatalf("snapshot status = %s", result.Status)
	}
}

func assetClassByCategory(t *testing.T, breakdown *domain.AssetClassBreakdown, category int) domain.AssetClass {
	t.Helper()
	for _, class := range breakdown.Classes {
		if class.Category == category {
			return class
		}
	}
	t.Fatalf("category %d missing from %+v", category, breakdown.Classes)
	return domain.AssetClass{}
}

func assetClassItemByCode(t *testing.T, class domain.AssetClass, code string) domain.AssetClassItem {
	t.Helper()
	for _, item := range class.Items {
		if item.Code == code {
			return item
		}
	}
	t.Fatalf("code %s missing from %+v", code, class.Items)
	return domain.AssetClassItem{}
}

func TestAssetClassBreakdownGroupsAssets(t *testing.T) {
	svc, st := newTestServiceAndStore(t)
	ctx := context.Background()

	bank := newAssetAccount(t, svc, "虚构银行", domain.AccountCash, "")
	submitAssetSnapshot(t, svc, bank.ID, "2026-11-01", int64p(1_000_000), []domain.Item{})

	fundBean := newAssetAccount(t, svc, "虚构基金豆", domain.AccountFund, "")
	submitAssetSnapshot(t, svc, fundBean.ID, "2026-11-01", int64p(50_000), []domain.Item{
		{Name: "钱袋子", Code: "000509", MarketValueCents: 100_000},
		{Name: "虚构蓝筹", Code: "005827", MarketValueCents: 200_000},
		{Name: "虚构医疗", Code: "012323", MarketValueCents: 50_000},
	})

	broker := newAssetAccount(t, svc, "虚构华宝", domain.AccountStock, "")
	submitAssetSnapshot(t, svc, broker.ID, "2026-11-01", int64p(10_000), []domain.Item{
		{Name: "恒指科技", Code: "513180", MarketValueCents: 300_000},
		{Name: "医药ETF", Code: "159938", MarketValueCents: 250_000},
		{Name: "海康威视", Code: "002415", MarketValueCents: 400_000},
	})

	alipay := newAssetAccount(t, svc, "虚构支付宝", domain.AccountFund, "")
	submitAssetSnapshot(t, svc, alipay.ID, "2026-11-01", nil, []domain.Item{
		{Name: "纳指100", Code: "040046", MarketValueCents: 500_000},
		{Name: "全球成长", Code: "012920", MarketValueCents: 200_000},
		{Name: "虚构海外成熟", Code: "000369", MarketValueCents: 150_000},
	})

	xueqiu := newAssetAccount(t, svc, "虚构雪球", domain.AccountFund, "")
	submitAssetSnapshot(t, svc, xueqiu.ID, "2026-11-01", nil, []domain.Item{
		{Name: "货币A", Code: "100001", MarketValueCents: 100_000},
		{Name: "货币B", Code: "100002", MarketValueCents: 200_000},
		{Name: "货币C", Code: "100003", MarketValueCents: 50_000},
		{Name: "货币D", Code: "100004", MarketValueCents: 25_000},
	})

	wallet := newAssetAccount(t, svc, "虚构盈米宝", domain.AccountFund, "")
	submitAssetSnapshot(t, svc, wallet.ID, "2026-11-01", int64p(30_000), []domain.Item{})

	loaned := newAssetAccount(t, svc, "虚构借出", domain.AccountOther, "")
	submitAssetSnapshot(t, svc, loaned.ID, "2026-11-01", int64p(300_000), []domain.Item{})

	mixed := newAssetAccount(t, svc, "虚构混合", domain.AccountMixed, "")
	submitAssetSnapshot(t, svc, mixed.ID, "2026-11-01", int64p(500_000), []domain.Item{})

	home := newAssetAccount(t, svc, "虚构房产", domain.AccountCash, domain.ClassificationRealEstate)
	submitAssetSnapshot(t, svc, home.ID, "2026-11-01", int64p(20_000_000), []domain.Item{})

	mortgage := newAssetAccount(t, svc, "虚构房贷", domain.AccountLiability, domain.ClassificationRealEstate)
	submitAssetSnapshot(t, svc, mortgage.ID, "2026-11-01", int64p(-9_000_000), []domain.Item{})

	now := time.Now().UTC()
	archived := &domain.Account{
		ID: "acc_archived", Name: "虚构归档", Type: domain.AccountCash, Currency: "CNY",
		Archived: true, CreatedAt: now, UpdatedAt: now,
	}
	if err := st.UpsertAccount(ctx, archived); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertSnapshot(ctx, &domain.Snapshot{
		ID: "snp_archived", AccountID: archived.ID, AsOf: "2026-11-01", Status: domain.StatusConfirmed,
		Source: domain.SourceMCP, Currency: "CNY", CashCents: int64p(700_000),
		Items: []domain.Item{}, CreatedAt: now, ConfirmedAt: &now,
	}); err != nil {
		t.Fatal(err)
	}

	breakdown, err := svc.AssetClassBreakdown(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(breakdown.Classes) != 4 {
		t.Fatalf("classes = %+v", breakdown.Classes)
	}
	categories := []int{}
	for _, class := range breakdown.Classes {
		categories = append(categories, class.Category)
	}
	wantCategories := []int{1, 2, 4, 6}
	for i, want := range wantCategories {
		if categories[i] != want {
			t.Fatalf("categories = %v, want %v", categories, wantCategories)
		}
	}

	cash := assetClassByCategory(t, breakdown, 1)
	if cash.Name != "现金" || cash.AmountCents != 1_565_000 {
		t.Fatalf("cash = %+v", cash)
	}
	if item := assetClassItemByCode(t, cash, "000509"); item.AmountCents != 100_000 {
		t.Fatalf("000509 = %+v", item)
	}
	foundCashLine := false
	for _, item := range cash.Items {
		if item.AccountName == "虚构基金豆" && item.Name == "虚构基金豆" && item.AmountCents == 50_000 {
			foundCashLine = true
		}
	}
	if !foundCashLine {
		t.Fatalf("fund account cash line missing from %+v", cash.Items)
	}
	foundWallet := false
	for _, item := range cash.Items {
		if item.Name == "虚构盈米宝" && item.Code == "" && item.AmountCents == 30_000 {
			foundWallet = true
		}
	}
	if !foundWallet {
		t.Fatalf("wallet line missing from %+v", cash.Items)
	}

	domestic := assetClassByCategory(t, breakdown, 2)
	if domestic.Name != "A 股" || domestic.AmountCents != 900_000 {
		t.Fatalf("A 股 = %+v", domestic)
	}
	if item := assetClassItemByCode(t, domestic, "002415"); item.AmountCents != 400_000 {
		t.Fatalf("002415 = %+v", item)
	}
	if item := assetClassItemByCode(t, domestic, "159938"); item.AmountCents != 250_000 {
		t.Fatalf("159938 = %+v", item)
	}

	emerging := assetClassByCategory(t, breakdown, 4)
	if emerging.Name != "海外新兴市场股票" || emerging.AmountCents != 300_000 {
		t.Fatalf("新兴 = %+v", emerging)
	}
	if item := assetClassItemByCode(t, emerging, "513180"); item.AmountCents != 300_000 {
		t.Fatalf("513180 = %+v", item)
	}

	developed := assetClassByCategory(t, breakdown, 6)
	if developed.Name != "海外成熟市场股票" || developed.AmountCents != 850_000 {
		t.Fatalf("成熟 = %+v", developed)
	}
	for _, code := range []string{"040046", "012920", "000369"} {
		assetClassItemByCode(t, developed, code)
	}

	if breakdown.TotalCents != 3_615_000 {
		t.Fatalf("total = %d", breakdown.TotalCents)
	}
	for _, class := range breakdown.Classes {
		var sum int64
		for _, item := range class.Items {
			sum += item.AmountCents
		}
		if sum != class.AmountCents {
			t.Fatalf("class %d items sum %d != %d", class.Category, sum, class.AmountCents)
		}
		for _, item := range class.Items {
			switch item.AccountName {
			case "虚构借出", "虚构混合", "虚构房产", "虚构房贷", "虚构归档":
				t.Fatalf("excluded account leaked into %+v", item)
			}
		}
	}
}

func TestAssetClassBreakdownFundCategoryWinsOverName(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	account := newAssetAccount(t, svc, "虚构华宝", domain.AccountStock, "")
	submitAssetSnapshot(t, svc, account.ID, "2026-11-01", nil, []domain.Item{
		{Name: "恒指科技", Code: "513180", MarketValueCents: 300_000},
	})

	breakdown, err := svc.AssetClassBreakdown(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assetClassItemByCode(t, assetClassByCategory(t, breakdown, 4), "513180")

	if _, err := svc.SetFundCategory(ctx, "513180", 2); err != nil {
		t.Fatal(err)
	}
	breakdown, err = svc.AssetClassBreakdown(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if item := assetClassItemByCode(t, assetClassByCategory(t, breakdown, 2), "513180"); item.AmountCents != 300_000 {
		t.Fatalf("manual category = %+v", item)
	}

	if _, err := svc.SetFundCategory(ctx, "513180", 0); err != nil {
		t.Fatal(err)
	}
	breakdown, err = svc.AssetClassBreakdown(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assetClassItemByCode(t, assetClassByCategory(t, breakdown, 4), "513180")
}

func TestAssetClassNameRules(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	account := newAssetAccount(t, svc, "虚构基金豆", domain.AccountFund, "")
	cases := []struct {
		name string
		code string
		want int
	}{
		{"货币基金", "M1", 1},
		{"钱袋子", "M2", 1},
		{"现金增强", "M3", 1},
		{"活期理财", "M4", 1},
		{"信用债", "B1", 3},
		{"境内债券", "B2", 3},
		{"美元债", "B3", 5},
		{"QDII债", "B4", 5},
		{"全球债", "B5", 5},
		{"黄金ETF", "G1", 8},
		{"原油基金", "O1", 7},
		{"恒生指数", "E1", 4},
		{"恒生科技", "E2", 4},
		{"中证海外互联", "E3", 4},
		{"中国互联网", "E4", 4},
		{"新兴市场基金", "E5", 4},
		{"纳斯达克100", "D1", 6},
		{"纳指100", "D2", 6},
		{"标普500", "D3", 6},
		{"全球成长", "D4", 6},
		{"美国成长", "D5", 6},
		{"QDII股票", "D6", 6},
		{"沪深300", "A1", 2},
		{"医药ETF", "A2", 2},
		{"偏股混合", "A3", 2},
		{"海康威视", "002415", 2},
		{"宽基", "510001", 2},
	}
	items := make([]domain.Item, len(cases))
	for i, tc := range cases {
		items[i] = domain.Item{Name: tc.name, Code: tc.code, MarketValueCents: 10_000}
	}
	submitAssetSnapshot(t, svc, account.ID, "2026-11-01", nil, items)

	breakdown, err := svc.AssetClassBreakdown(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byCode := map[string]int{}
	for _, class := range breakdown.Classes {
		for _, item := range class.Items {
			byCode[item.Code] = class.Category
		}
	}
	for _, tc := range cases {
		if byCode[tc.code] != tc.want {
			t.Fatalf("%s (%s) = %d, want %d", tc.name, tc.code, byCode[tc.code], tc.want)
		}
	}
	if len(byCode) != len(cases) {
		t.Fatalf("classified %d items, want %d", len(byCode), len(cases))
	}
}
