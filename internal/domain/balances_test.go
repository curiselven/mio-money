package domain

import "testing"

// 防止按名称误筛、漏掉房产下的组合，或排除房贷时把负债符号算反。
func TestNetWorthRealEstateScope(t *testing.T) {
	accounts := []Account{
		{ID: "home", Type: AccountOther, Classification: ClassificationRealEstate},
		{ID: "unit", ParentID: "home", Type: AccountOther},
		{ID: "mortgage", Type: AccountLiability, Classification: ClassificationRealEstate},
		{ID: "cash", Name: "房产", Type: AccountCash}, {ID: "loan", Type: AccountLiability},
	}
	var snaps []*Snapshot
	for id, amount := range map[string]int64{"unit": 20000, "mortgage": -8000, "cash": 4000, "loan": -1000} {
		snaps = append(snaps, &Snapshot{AccountID: id, CashCents: &amount})
	}
	all := calculateNetWorth("", accounts, snaps, true, MemberScope{})
	liquid := calculateNetWorth("", accounts, snaps, false, MemberScope{})
	if all.AssetsCents != 24000 || all.LiabilitiesCents != 9000 || all.NetCents != 15000 || liquid.AssetsCents != 4000 || liquid.LiabilitiesCents != 1000 || liquid.NetCents != 3000 || len(liquid.ByAccount) != 2 || len(liquid.ByType) != 2 {
		t.Fatalf("含 %+v，不含 %+v", all, liquid)
	}
}
