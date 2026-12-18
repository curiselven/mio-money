package main

import (
	"context"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

// 桌面服务把成员、明细和汇总一次返回，保存后立即能在列表和汇总里看到。
func TestCashFlowServiceGetSaveAndDelete(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:desktop_cash_flows?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, name := range []string{"示例成员A", "示例成员B"} {
		if _, err := st.AddFamilyMember(ctx, name); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewCashFlowService(domain.NewService(st, 0))

	empty, err := svc.Get(CashFlowFilter{FromMonth: "2026-10", ToMonth: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	// 迁移 0022 会预置「我」，再加上测试里登记的两个虚构成员。
	if len(empty.Members) != 3 || len(empty.List.Items) != 0 || empty.Summary.Grand.Entries != 0 {
		t.Fatalf("empty page = %+v", empty)
	}

	saved, err := svc.Save(CashFlowFormInput{
		Month: "2026-10", Member: "示例成员A", Direction: "expense",
		Category: "生活", AmountCents: 128_050, Note: "虚构超市",
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" || saved.Source != string(domain.SourceManual) {
		t.Fatalf("saved = %+v", saved)
	}
	if _, err := svc.Save(CashFlowFormInput{
		Month: "2026-10", Member: "示例成员A", Direction: "income",
		Category: "工资", AmountCents: 2_000_000,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Save(CashFlowFormInput{
		Month: "2026-10", Member: "示例成员A", Direction: "transfer",
		Category: "内部转账", AmountCents: 500_000,
	}); err != nil {
		t.Fatal(err)
	}

	page, err := svc.Get(CashFlowFilter{FromMonth: "2026-10", ToMonth: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.List.Items) != 3 || page.List.Totals.IncomeCents != 2_000_000 ||
		page.List.Totals.ExpenseCents != 128_050 || page.List.Totals.NetCents != 1_871_950 ||
		page.List.Totals.TransferCents != 500_000 {
		t.Fatalf("page totals = %+v", page.List.Totals)
	}
	if len(page.Summary.Groups) != 1 || page.Summary.Groups[0].Key != "2026-10" ||
		page.Summary.Groups[0].TransferCents != 500_000 {
		t.Fatalf("summary = %+v", page.Summary)
	}

	updated, err := svc.Save(CashFlowFormInput{
		ID: saved.ID, Month: "2026-10", Member: "示例成员B", Direction: "expense",
		Category: "教育", AmountCents: 300_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Member != "示例成员B" || updated.Category != "教育" || updated.AmountCents != 300_000 {
		t.Fatalf("updated = %+v", updated)
	}

	filtered, err := svc.Get(CashFlowFilter{Member: "示例成员B"})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.List.Items) != 1 || filtered.List.Items[0].ID != saved.ID {
		t.Fatalf("member filter = %+v", filtered.List.Items)
	}

	if err := svc.Delete(saved.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(saved.ID); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("missing delete error = %v", err)
	}
}

// 桌面导入走 domain 校验并按单号去重，第二次导入同一批全部计入重复。
func TestCashFlowServiceImportSkipsDuplicates(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:desktop_cash_import?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.AddFamilyMember(ctx, "示例成员A"); err != nil {
		t.Fatal(err)
	}
	svc := NewCashFlowService(domain.NewService(st, 0))
	input := CashFlowImportInput{Source: "微信账单", Items: []CashFlowFormInput{{
		Month: "2026-11", OccurredOn: "2026-11-08", Member: "示例成员A", Direction: "expense",
		Category: "商户消费", AmountCents: 1_250, Note: "虚构超市 虚构商品", ExternalID: "wechat:42001",
	}}}
	first, err := svc.Import(input)
	if err != nil {
		t.Fatal(err)
	}
	if first.Imported != 1 || first.Duplicates != 0 {
		t.Fatalf("first import = %+v", first)
	}
	second, err := svc.Import(input)
	if err != nil {
		t.Fatal(err)
	}
	if second.Imported != 0 || second.Duplicates != 1 {
		t.Fatalf("second import = %+v", second)
	}
	page, err := svc.Get(CashFlowFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.List.Items) != 1 || page.List.Items[0].ExternalID != "wechat:42001" ||
		page.List.Items[0].Source != "微信账单" || page.List.Items[0].OccurredOn != "2026-11-08" {
		t.Fatalf("stored = %+v", page.List.Items)
	}
}
