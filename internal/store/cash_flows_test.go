package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
)

func insertCashFlowFixture(t *testing.T, st *Store, row domain.CashFlow) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	row.CreatedAt = now
	row.UpdatedAt = now
	if row.Source == "" {
		row.Source = "manual"
	}
	if err := st.InsertCashFlows(context.Background(), []domain.CashFlow{row}); err != nil {
		t.Fatalf("insert cash flow: %v", err)
	}
}

// 防止收支记录按月份、成员、方向、类别过滤出错，或丢字段、丢顺序。
func TestCashFlowsFilterAndOrder(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "cash.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	for _, row := range []domain.CashFlow{
		{ID: "cf_a", Month: "2026-09", Member: "示例成员A", Direction: domain.CashFlowIncome, Category: "工资", AmountCents: 900_000},
		{ID: "cf_b", Month: "2026-10", OccurredOn: "2026-10-05", Member: "示例成员A", Direction: domain.CashFlowExpense, Category: "生活", AmountCents: 120_000, Note: "虚构超市"},
		{ID: "cf_c", Month: "2026-10", Member: "示例成员B", Direction: domain.CashFlowTransfer, Category: "内部转账", AmountCents: 500_000},
	} {
		insertCashFlowFixture(t, st, row)
	}

	all, err := st.ListCashFlows(ctx, domain.CashFlowQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || all[0].ID != "cf_b" || all[1].ID != "cf_c" || all[2].ID != "cf_a" {
		t.Fatalf("all = %+v", all)
	}
	if all[0].Note != "虚构超市" || all[0].OccurredOn != "2026-10-05" || all[0].Direction != domain.CashFlowExpense {
		t.Fatalf("fields = %+v", all[0])
	}
	if all[1].OccurredOn != "" {
		t.Fatalf("missing occurred_on should stay empty: %+v", all[1])
	}

	for name, tc := range map[string]struct {
		query domain.CashFlowQuery
		want  []string
	}{
		"range":    {domain.CashFlowQuery{FromMonth: "2026-10", ToMonth: "2026-10"}, []string{"cf_b", "cf_c"}},
		"member":   {domain.CashFlowQuery{Member: "示例成员B"}, []string{"cf_c"}},
		"case":     {domain.CashFlowQuery{Member: "示例成员b"}, []string{"cf_c"}},
		"transfer": {domain.CashFlowQuery{Direction: "transfer"}, []string{"cf_c"}},
		"category": {domain.CashFlowQuery{Category: "生活"}, []string{"cf_b"}},
		"none":     {domain.CashFlowQuery{FromMonth: "2027-01"}, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			rows, err := st.ListCashFlows(ctx, tc.query)
			if err != nil {
				t.Fatal(err)
			}
			ids := make([]string, len(rows))
			for i, row := range rows {
				ids[i] = row.ID
			}
			if len(ids) != len(tc.want) {
				t.Fatalf("ids = %v, want %v", ids, tc.want)
			}
			for i := range ids {
				if ids[i] != tc.want[i] {
					t.Fatalf("ids = %v, want %v", ids, tc.want)
				}
			}
		})
	}
}

// 防止编辑或删除静默成功或丢失 updated_at。
func TestCashFlowUpdateAndDelete(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "cash_mutate.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	insertCashFlowFixture(t, st, domain.CashFlow{
		ID: "cf_x", Month: "2026-11", Member: "示例成员A",
		Direction: domain.CashFlowExpense, Category: "生活", AmountCents: 1_000,
	})

	current, err := st.GetCashFlow(ctx, "cf_x")
	if err != nil || current == nil || current.AmountCents != 1_000 {
		t.Fatalf("get = %+v, %v", current, err)
	}
	if missing, err := st.GetCashFlow(ctx, "cf_missing"); err != nil || missing != nil {
		t.Fatalf("missing = %+v, %v", missing, err)
	}

	current.Category = "交通"
	current.AmountCents = 2_500
	current.UpdatedAt = current.UpdatedAt.Add(time.Hour)
	if err := st.UpdateCashFlow(ctx, current); err != nil {
		t.Fatal(err)
	}
	updated, err := st.GetCashFlow(ctx, "cf_x")
	if err != nil || updated.Category != "交通" || updated.AmountCents != 2_500 {
		t.Fatalf("updated = %+v, %v", updated, err)
	}
	if !updated.UpdatedAt.After(updated.CreatedAt) {
		t.Fatalf("updated_at did not advance: %+v", updated)
	}

	removed, err := st.DeleteCashFlow(ctx, "cf_x")
	if err != nil || !removed {
		t.Fatalf("delete = %v, %v", removed, err)
	}
	if again, err := st.DeleteCashFlow(ctx, "cf_x"); err != nil || again {
		t.Fatalf("second delete = %v, %v", again, err)
	}
}

// 防止批量写入在一条非法记录上留下半批数据。
func TestInsertCashFlowsIsAtomic(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "cash_batch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UTC()
	err = st.InsertCashFlows(ctx, []domain.CashFlow{
		{ID: "cf_ok", Month: "2026-11", Member: "示例成员A", Direction: domain.CashFlowIncome,
			Category: "工资", AmountCents: 100, Source: "manual", CreatedAt: now, UpdatedAt: now},
		{ID: "cf_bad", Month: "2026-13", Member: "示例成员A", Direction: domain.CashFlowIncome,
			Category: "工资", AmountCents: 100, Source: "manual", CreatedAt: now, UpdatedAt: now},
	})
	if err == nil {
		t.Fatal("bad month must be rejected by the schema check")
	}
	rows, err := st.ListCashFlows(ctx, domain.CashFlowQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("partial batch written: %+v", rows)
	}
}

// 重命名成员时收支记录跟着改，删除成员在仍有记录时被拒绝。
func TestFamilyMemberRenameAndDeleteCarryCashFlows(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "cash_member.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	member, err := st.AddFamilyMember(ctx, "示例成员A")
	if err != nil {
		t.Fatal(err)
	}
	insertCashFlowFixture(t, st, domain.CashFlow{
		ID: "cf_m", Month: "2026-11", Member: "示例成员A",
		Direction: domain.CashFlowIncome, Category: "工资", AmountCents: 100,
	})
	if _, err := st.RenameFamilyMember(ctx, member.ID, "示例成员C"); err != nil {
		t.Fatal(err)
	}
	flow, err := st.GetCashFlow(ctx, "cf_m")
	if err != nil || flow.Member != "示例成员C" {
		t.Fatalf("renamed cash flow = %+v, %v", flow, err)
	}
	if err := st.DeleteFamilyMember(ctx, member.ID); err == nil {
		t.Fatal("member with cash flow rows must not be deleted")
	}
}

// 外部单号随记录读写，非空单号唯一，空单号的手工记录不限条数。
func TestCashFlowExternalIDRoundTripAndUnique(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "cash_ext.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	insertCashFlowFixture(t, st, domain.CashFlow{
		ID: "cf_ext", Month: "2026-11", OccurredOn: "2026-11-08", Member: "示例成员A",
		Direction: domain.CashFlowExpense, Category: "生活", AmountCents: 1_250,
		Source: "微信账单", ExternalID: "wechat:42001",
	})
	got, err := st.GetCashFlow(ctx, "cf_ext")
	if err != nil || got == nil || got.ExternalID != "wechat:42001" {
		t.Fatalf("get = %+v, %v", got, err)
	}
	now := time.Now().UTC()
	if err := st.InsertCashFlows(ctx, []domain.CashFlow{{
		ID: "cf_dup", Month: "2026-11", Member: "示例成员A", Direction: domain.CashFlowExpense,
		Category: "生活", AmountCents: 1_250, Source: "微信账单", ExternalID: "wechat:42001",
		CreatedAt: now, UpdatedAt: now,
	}}); err == nil {
		t.Fatal("duplicate external_id was accepted")
	}
	for _, id := range []string{"cf_manual_1", "cf_manual_2"} {
		insertCashFlowFixture(t, st, domain.CashFlow{
			ID: id, Month: "2026-11", Member: "示例成员A",
			Direction: domain.CashFlowExpense, Category: "生活", AmountCents: 100,
		})
	}
	rows, err := st.ListCashFlows(ctx, domain.CashFlowQuery{})
	if err != nil || len(rows) != 3 {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
}
