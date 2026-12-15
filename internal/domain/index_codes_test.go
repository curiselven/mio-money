package domain_test

import (
	"context"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
)

// 防止指数代码写入接受空指数名或带空白的代码，并确认清除后指数页不再带代码。
func TestSetIndexCodeValidatesAndClears(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	for _, tc := range []struct {
		name      string
		indexName string
		code      string
		want      string
	}{
		{"empty index name", "  ", "000300", "指数名称"},
		{"blank code inside", "沪深300", "000 300", "空白"},
		{"code too long", "沪深300", strings.Repeat("A", 33), "最多"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.SetIndexCode(ctx, tc.indexName, tc.code); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
	saved, err := svc.SetIndexCode(ctx, " 原油 ", " CL ")
	if err != nil || saved.IndexName != "原油" || saved.Code != "CL" {
		t.Fatalf("saved = %+v, err = %v", saved, err)
	}
	cleared, err := svc.SetIndexCode(ctx, "原油", "   ")
	if err != nil || cleared.IndexName != "原油" || cleared.Code != "" {
		t.Fatalf("cleared = %+v, err = %v", cleared, err)
	}
}

// 指数页每行带预置或登记的 index_code；没有映射的指数不返回该字段。
func TestIndexBoardCarriesIndexCode(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	plan := newFundAccount(t, svc, "虚构长赢-150")
	submitHolding(t, svc, plan.ID, "2026-12-01", []domain.Item{
		{Name: "虚构沪深300", Code: "000051", MarketValueCents: 100_000},
		{Name: "虚构国开债", Code: "006484", MarketValueCents: 100_000},
	})
	if _, err := svc.SetPlanAccount(ctx, plan.ID, true, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: plan.ID, Items: []domain.PlanTarget{
		{Code: "000051", Name: "虚构沪深300", TargetUnits: "20"},
		{Code: "006484", Name: "虚构国开债", TargetUnits: "10"},
	}}); err != nil {
		t.Fatal(err)
	}
	for code, indexName := range map[string]string{"000051": "沪深300", "006484": "中债1-3年国开债"} {
		if _, err := svc.SetFundIndex(ctx, code, indexName); err != nil {
			t.Fatal(err)
		}
	}
	board, err := svc.IndexBoard(ctx)
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string]string{}
	for _, row := range board.Rows {
		codes[row.IndexName] = row.IndexCode
	}
	if codes["沪深300"] != "000300" || codes["中债1-3年国开债"] != "" {
		t.Fatalf("codes = %v", codes)
	}
	if _, err := svc.SetIndexCode(ctx, "中债1-3年国开债", "CBA001"); err != nil {
		t.Fatal(err)
	}
	board, err = svc.IndexBoard(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range board.Rows {
		if row.IndexName == "中债1-3年国开债" && row.IndexCode != "CBA001" {
			t.Fatalf("registered code = %+v", row)
		}
	}
	if _, err := svc.SetIndexCode(ctx, "中债1-3年国开债", ""); err != nil {
		t.Fatal(err)
	}
	board, err = svc.IndexBoard(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range board.Rows {
		if row.IndexName == "中债1-3年国开债" && row.IndexCode != "" {
			t.Fatalf("cleared code = %+v", row)
		}
	}
}
