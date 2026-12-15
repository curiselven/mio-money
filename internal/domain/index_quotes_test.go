package domain_test

import (
	"context"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
)

func float64p(value float64) *float64 { return &value }

// 防止行情写入接受非法日期、负数点位或超出 0–100 的百分位，且整批校验后才落库。
func TestSubmitIndexQuotesValidatesWholeBatch(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	valid := domain.IndexQuoteInput{IndexName: " 沪深300 ", AsOf: "2026-12-15", Close: float64p(4012.34)}
	for _, tc := range []struct {
		name  string
		input domain.SubmitIndexQuotesInput
		want  string
	}{
		{"empty source", domain.SubmitIndexQuotesInput{Items: []domain.IndexQuoteInput{valid}}, "source"},
		{"no items", domain.SubmitIndexQuotesInput{Source: "虚构行情源"}, "items"},
		{"empty index name", domain.SubmitIndexQuotesInput{Source: "虚构行情源",
			Items: []domain.IndexQuoteInput{{AsOf: "2026-12-15"}}}, "指数名称"},
		{"bad date", domain.SubmitIndexQuotesInput{Source: "虚构行情源",
			Items: []domain.IndexQuoteInput{{IndexName: "沪深300", AsOf: "2026/12/15"}}}, "date"},
		{"negative close", domain.SubmitIndexQuotesInput{Source: "虚构行情源",
			Items: []domain.IndexQuoteInput{{IndexName: "沪深300", AsOf: "2026-12-15", Close: float64p(-1)}}}, "close"},
		{"percentile over 100", domain.SubmitIndexQuotesInput{Source: "虚构行情源",
			Items: []domain.IndexQuoteInput{{IndexName: "沪深300", AsOf: "2026-12-15", PEPercentile3Y: float64p(101)}}}, "pe_percentile_3y"},
		{"duplicate pair", domain.SubmitIndexQuotesInput{Source: "虚构行情源",
			Items: []domain.IndexQuoteInput{valid, valid}}, "重复"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.SubmitIndexQuotes(ctx, tc.input); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
	if quotes, err := svc.IndexQuotes(ctx, ""); err != nil || len(quotes) != 0 {
		t.Fatalf("failed batches wrote rows: %+v, %v", quotes, err)
	}
}

// 核心需求：页面按 3 年 PE 百分位从低到高排列，没有百分位的指数排在最后，
// 行情缺失的指数仍然列出，并带上各计划的持有份数。
func TestIndexBoardJoinsQuotesAndHoldings(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	plan := newFundAccount(t, svc, "虚构长赢-150")
	external := newFundAccount(t, svc, "虚构雪球账户")
	submitHolding(t, svc, plan.ID, "2026-12-01", []domain.Item{
		{Name: "虚构沪深300", Code: "000051", MarketValueCents: 500_000},
		{Name: "虚构医疗", Code: "012323", MarketValueCents: 200_000},
		{Name: "虚构国开债", Code: "006484", MarketValueCents: 100_000},
		{Name: "虚构无指数", Code: "110022", MarketValueCents: 100_000},
	})
	submitHolding(t, svc, external.ID, "2026-12-01", []domain.Item{
		{Name: "虚构沪深300", Code: "000051", MarketValueCents: 100_000},
	})
	if _, err := svc.SetPlanAccount(ctx, plan.ID, true, stringp("150"), int64p(100_000)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: plan.ID, Items: []domain.PlanTarget{
		{Code: "000051", Name: "虚构沪深300", TargetUnits: "20"},
		{Code: "012323", Name: "虚构医疗", TargetUnits: "10"},
		{Code: "006484", Name: "虚构国开债", TargetUnits: "5"},
		{Code: "110022", Name: "虚构无指数", TargetUnits: "2"},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanUnits(ctx, plan.ID, "000051", "8.5", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanUnits(ctx, plan.ID, "012323", "4", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanUnits(ctx, plan.ID, "006484", "1", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LinkPlanHolding(ctx, external.ID, "000051", plan.ID, "", "1.5"); err != nil {
		t.Fatal(err)
	}
	for code, indexName := range map[string]string{
		"000051": "沪深300", "012323": "中证医疗", "006484": "中债1-3年国开债", "110022": "",
	} {
		if _, err := svc.SetFundIndex(ctx, code, indexName); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.SubmitIndexQuotes(ctx, domain.SubmitIndexQuotesInput{
		Source: "虚构行情源",
		Items: []domain.IndexQuoteInput{
			{IndexName: "沪深300", AsOf: "2026-12-15", Close: float64p(4012.34), ChangePct: float64p(-0.17),
				PETTM: float64p(12.6), PB: float64p(1.35), PEPercentile3Y: float64p(48.2)},
			{IndexName: "中证医疗", AsOf: "2026-12-15", Close: float64p(8123.4), PEPercentile3Y: float64p(11.7)},
			{IndexName: "中债1-3年国开债", AsOf: "2026-12-15", Close: float64p(101.2)},
		},
	}); err != nil {
		t.Fatal(err)
	}

	board, err := svc.IndexBoard(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if board.AsOf != "2026-12-15" || len(board.Sources) != 1 || board.Sources[0] != "虚构行情源" {
		t.Fatalf("board header = %+v", board)
	}
	names := make([]string, len(board.Rows))
	for i, row := range board.Rows {
		names[i] = row.IndexName
	}
	// Percentile ascending (11.7 → 48.2), the percentile-less bond last. 无指数
	// is not an index and never gets a row.
	if strings.Join(names, ",") != "中证医疗,沪深300,中债1-3年国开债" {
		t.Fatalf("row order = %v", names)
	}
	csi := board.Rows[1]
	if csi.Quote == nil || csi.Quote.Close == nil || *csi.Quote.Close != 4012.34 ||
		csi.Quote.PEPercentile3Y == nil || *csi.Quote.PEPercentile3Y != 48.2 {
		t.Fatalf("沪深300 quote = %+v", csi.Quote)
	}
	if csi.TotalUnits != "10" || csi.MyUnits != "8.5" || csi.ExternalUnits != "1.5" {
		t.Fatalf("沪深300 holdings = %+v", csi)
	}
	if len(csi.Holdings) != 1 || csi.Holdings[0].PlanName != "虚构长赢-150" ||
		csi.Holdings[0].TotalUnits != "10" || csi.Holdings[0].TargetUnits != "20" {
		t.Fatalf("沪深300 per-plan holdings = %+v", csi.Holdings)
	}
	bond := board.Rows[2]
	if bond.Quote == nil || bond.Quote.PETTM != nil || bond.Quote.PEPercentile3Y != nil {
		t.Fatalf("bond quote = %+v", bond.Quote)
	}
}

// 行情还没同步时，指数仍按计划映射列出，只是没有 quote；改名后旧名称不再出现。
func TestIndexBoardWithoutQuotesFollowsRenames(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	plan := newFundAccount(t, svc, "虚构长赢-S")
	submitHolding(t, svc, plan.ID, "2026-12-01", []domain.Item{
		{Name: "虚构基金", Code: "000051", MarketValueCents: 100_000},
	})
	if _, err := svc.SetPlanAccount(ctx, plan.ID, true, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: plan.ID, Items: []domain.PlanTarget{
		{Code: "000051", Name: "虚构基金", TargetUnits: "20"},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetFundIndex(ctx, "000051", "沪深300"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SubmitIndexQuotes(ctx, domain.SubmitIndexQuotesInput{
		Source: "虚构行情源",
		Items:  []domain.IndexQuoteInput{{IndexName: "沪深300", AsOf: "2026-12-15", Close: float64p(4012)}},
	}); err != nil {
		t.Fatal(err)
	}
	board, err := svc.IndexBoard(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(board.Rows) != 1 || board.Rows[0].IndexName != "沪深300" || board.Rows[0].Quote == nil {
		t.Fatalf("board = %+v", board.Rows)
	}
	if _, err := svc.SetFundIndex(ctx, "000051", "中证A500"); err != nil {
		t.Fatal(err)
	}
	board, err = svc.IndexBoard(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(board.Rows) != 1 || board.Rows[0].IndexName != "中证A500" || board.Rows[0].Quote != nil {
		t.Fatalf("board after rename = %+v", board.Rows)
	}
	if board.AsOf != "" {
		t.Fatalf("as_of without a matching quote = %q", board.AsOf)
	}
	// The stored 沪深300 quote is still readable for history.
	if quotes, err := svc.IndexQuotes(ctx, "沪深300"); err != nil || len(quotes) != 1 {
		t.Fatalf("history = %+v, %v", quotes, err)
	}
}
