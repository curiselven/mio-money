package domain_test

import (
	"context"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
)

func submitScopeSnapshot(t *testing.T, svc *domain.Service, accountID, asOf string, cash int64, items []domain.Item) {
	t.Helper()
	result, err := svc.Submit(context.Background(), domain.SubmitInput{
		AccountID: accountID, AsOf: asOf, Source: domain.SourceMCP, CashCents: &cash, Items: items,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status == domain.StatusPending {
		if _, err := svc.ApproveAnomalous(context.Background(), result.SnapshotID); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMemberScopeFiltersAndPartitionsTotals(t *testing.T) {
	svc, _ := newTestServiceAndStore(t)
	ctx := context.Background()
	realEstate := domain.ClassificationRealEstate

	aTop, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{
		Name: "示例成员A账户", Type: domain.AccountFund, Owner: stringp("示例成员A"),
	})
	if err != nil {
		t.Fatal(err)
	}
	aChild, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例成员A组合", ParentID: aTop.ID})
	if err != nil {
		t.Fatal(err)
	}
	bCash, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{
		Name: "示例成员B现金", Type: domain.AccountCash, Owner: stringp("示例成员B"),
	})
	if err != nil {
		t.Fatal(err)
	}
	bHome, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{
		Name: "示例房产", Type: domain.AccountOther, Owner: stringp("示例成员B"), Classification: &realEstate,
	})
	if err != nil {
		t.Fatal(err)
	}
	bMortgage, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{
		Name: "示例房贷", Type: domain.AccountLiability, Owner: stringp("示例成员B"), Classification: &realEstate,
	})
	if err != nil {
		t.Fatal(err)
	}
	unowned, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例未归属基金", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}

	submitScopeSnapshot(t, svc, aChild.ID, "2026-01-01", 10_000, []domain.Item{
		{Name: "虚构成长混合", Code: "000001", MarketValueCents: 20_000},
	})
	submitScopeSnapshot(t, svc, aChild.ID, "2026-02-01", 12_000, []domain.Item{
		{Name: "虚构成长混合", Code: "000001", MarketValueCents: 25_000},
	})
	submitScopeSnapshot(t, svc, bCash.ID, "2026-01-01", 30_000, nil)
	submitScopeSnapshot(t, svc, bCash.ID, "2026-02-01", 31_000, nil)
	submitScopeSnapshot(t, svc, bHome.ID, "2026-01-01", 800_000, nil)
	submitScopeSnapshot(t, svc, bHome.ID, "2026-02-01", 800_000, nil)
	submitScopeSnapshot(t, svc, bMortgage.ID, "2026-01-01", -500_000, nil)
	submitScopeSnapshot(t, svc, bMortgage.ID, "2026-02-01", -490_000, nil)
	submitScopeSnapshot(t, svc, unowned.ID, "2026-01-01", 5_000, nil)
	submitScopeSnapshot(t, svc, unowned.ID, "2026-02-01", 6_000, nil)

	scopes := []domain.MemberScope{
		{Member: "示例成员A"},
		{Member: "示例成员B"},
		{Unowned: true},
	}
	for _, include := range []bool{true, false} {
		whole, err := svc.NetWorthIncludingRealEstate(ctx, "", include)
		if err != nil {
			t.Fatal(err)
		}
		var assets, liabilities, net int64
		for _, scope := range scopes {
			part, err := svc.NetWorthInScope(ctx, "", include, scope)
			if err != nil {
				t.Fatal(err)
			}
			assets += part.AssetsCents
			liabilities += part.LiabilitiesCents
			net += part.NetCents
		}
		if assets != whole.AssetsCents || liabilities != whole.LiabilitiesCents || net != whole.NetCents {
			t.Fatalf("include=%v whole=%+v parts=%d/%d/%d", include, whole, assets, liabilities, net)
		}
	}
	aNet, err := svc.NetWorthInScope(ctx, "", true, domain.MemberScope{Member: "示例成员A"})
	if err != nil || aNet.AssetsCents != 37_000 || aNet.NetCents != 37_000 {
		t.Fatalf("A net worth = %+v, err = %v", aNet, err)
	}
	bLiquid, err := svc.NetWorthInScope(ctx, "", false, domain.MemberScope{Member: "示例成员B"})
	if err != nil || bLiquid.AssetsCents != 31_000 || bLiquid.LiabilitiesCents != 0 || bLiquid.NetCents != 31_000 {
		t.Fatalf("B liquid net worth = %+v, err = %v", bLiquid, err)
	}
	bAll, err := svc.NetWorthInScope(ctx, "", true, domain.MemberScope{Member: "示例成员B"})
	if err != nil || bAll.AssetsCents != 831_000 || bAll.LiabilitiesCents != 490_000 || bAll.NetCents != 341_000 {
		t.Fatalf("B net worth = %+v, err = %v", bAll, err)
	}

	holdings, err := svc.HoldingsInScope(ctx, "", domain.MemberScope{Member: "示例成员A"})
	if err != nil || len(holdings) != 1 || holdings[0].AccountID != aChild.ID {
		t.Fatalf("A holdings = %+v, err = %v", holdings, err)
	}

	for _, include := range []bool{true, false} {
		whole, err := svc.HistoryIncludingRealEstate(ctx, "", "", "", include)
		if err != nil {
			t.Fatal(err)
		}
		sums := make([]int64, len(whole.Points))
		for _, scope := range scopes {
			part, err := svc.HistoryInScope(ctx, "", "", "", include, scope)
			if err != nil {
				t.Fatal(err)
			}
			if len(part.Points) != len(whole.Points) {
				t.Fatalf("include=%v part points = %+v, whole = %+v", include, part.Points, whole.Points)
			}
			for i, point := range part.Points {
				if point.AsOf != whole.Points[i].AsOf {
					t.Fatalf("point %d as_of = %q, want %q", i, point.AsOf, whole.Points[i].AsOf)
				}
				sums[i] += point.ValueCents
			}
		}
		for i, point := range whole.Points {
			if sums[i] != point.ValueCents {
				t.Fatalf("include=%v point %s parts=%d whole=%d", include, point.AsOf, sums[i], point.ValueCents)
			}
		}
	}

	wholeClasses, err := svc.AssetClassBreakdown(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var classTotal int64
	categoryTotals := map[int]int64{}
	for _, scope := range scopes {
		part, err := svc.AssetClassBreakdownInScope(ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		classTotal += part.TotalCents
		for _, class := range part.Classes {
			categoryTotals[class.Category] += class.AmountCents
		}
	}
	if classTotal != wholeClasses.TotalCents {
		t.Fatalf("asset class parts = %d, whole = %d", classTotal, wholeClasses.TotalCents)
	}
	for _, class := range wholeClasses.Classes {
		if categoryTotals[class.Category] != class.AmountCents {
			t.Fatalf("category %d parts = %d, whole = %d", class.Category, categoryTotals[class.Category], class.AmountCents)
		}
	}

	wholeChange, err := svc.ExplainChange(ctx, "2026-01-01", "2026-02-01", false)
	if err != nil {
		t.Fatal(err)
	}
	var fromSum, toSum, changeSum int64
	for _, scope := range scopes {
		part, err := svc.ExplainChangeInScope(ctx, "2026-01-01", "2026-02-01", false, scope)
		if err != nil {
			t.Fatal(err)
		}
		fromSum += part.FromNetCents
		toSum += part.ToNetCents
		changeSum += part.ChangeCents
	}
	if fromSum != wholeChange.FromNetCents || toSum != wholeChange.ToNetCents || changeSum != wholeChange.ChangeCents {
		t.Fatalf("change parts = %d/%d/%d, whole = %+v", fromSum, toSum, changeSum, wholeChange)
	}
	aChange, err := svc.ExplainChangeInScope(ctx, "2026-01-01", "2026-02-01", false, domain.MemberScope{Member: "示例成员A"})
	if err != nil || len(aChange.Accounts) != 1 || aChange.Accounts[0].AccountID != aChild.ID {
		t.Fatalf("A change = %+v, err = %v", aChange, err)
	}
}
