package domain_test

import (
	"context"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
)

func approx(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.005 {
		t.Fatalf("got %.4f, want %.4f", got, want)
	}
}

// 防止历史日线接受非法日期、缺失或负数点位，且整批校验通过后才落库。
func TestSubmitIndexHistoryValidatesWholeBatch(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	valid := domain.IndexDailyInput{IndexName: " 沪深300 ", TradeDate: "2026-12-15", Close: float64p(4012.34)}
	for _, tc := range []struct {
		name  string
		input domain.SubmitIndexHistoryInput
		want  string
	}{
		{"empty source", domain.SubmitIndexHistoryInput{Items: []domain.IndexDailyInput{valid}}, "source"},
		{"no items", domain.SubmitIndexHistoryInput{Source: "虚构行情源"}, "items"},
		{"empty index name", domain.SubmitIndexHistoryInput{Source: "虚构行情源",
			Items: []domain.IndexDailyInput{{TradeDate: "2026-12-15", Close: float64p(1)}}}, "指数名称"},
		{"bad date", domain.SubmitIndexHistoryInput{Source: "虚构行情源",
			Items: []domain.IndexDailyInput{{IndexName: "沪深300", TradeDate: "2026/12/15", Close: float64p(1)}}}, "date"},
		{"missing close", domain.SubmitIndexHistoryInput{Source: "虚构行情源",
			Items: []domain.IndexDailyInput{{IndexName: "沪深300", TradeDate: "2026-12-15"}}}, "close"},
		{"negative close", domain.SubmitIndexHistoryInput{Source: "虚构行情源",
			Items: []domain.IndexDailyInput{{IndexName: "沪深300", TradeDate: "2026-12-15", Close: float64p(-1)}}}, "close"},
		{"NaN close", domain.SubmitIndexHistoryInput{Source: "虚构行情源",
			Items: []domain.IndexDailyInput{{IndexName: "沪深300", TradeDate: "2026-12-15", Close: float64p(math.NaN())}}}, "close"},
		{"duplicate pair", domain.SubmitIndexHistoryInput{Source: "虚构行情源",
			Items: []domain.IndexDailyInput{valid, valid}}, "重复"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.SubmitIndexHistory(ctx, tc.input); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
	if rows, err := svc.IndexHistory(ctx, domain.IndexHistoryQuery{IndexName: "沪深300"}); err != nil || len(rows) != 0 {
		t.Fatalf("failed batches wrote rows: %+v, %v", rows, err)
	}
}

func TestIndexHistoryQueryValidatesAndLimits(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	if _, err := svc.SubmitIndexHistory(ctx, domain.SubmitIndexHistoryInput{
		Source: "虚构行情源",
		Items: []domain.IndexDailyInput{
			{IndexName: "沪深300", TradeDate: "2026-12-13", Close: float64p(4000)},
			{IndexName: "沪深300", TradeDate: "2026-12-14", Close: float64p(4010)},
			{IndexName: "沪深300", TradeDate: "2026-12-15", Close: float64p(4020)},
			{IndexName: "中证医疗", TradeDate: "2026-12-15", Close: float64p(8000)},
		},
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := svc.IndexHistory(ctx, domain.IndexHistoryQuery{IndexName: "沪深300", From: "2026-12-14", To: "2026-12-15"})
	if err != nil || len(rows) != 2 || rows[0].TradeDate != "2026-12-14" || rows[1].TradeDate != "2026-12-15" {
		t.Fatalf("filtered history = %+v, %v", rows, err)
	}
	rows, err = svc.IndexHistory(ctx, domain.IndexHistoryQuery{IndexName: "沪深300", Limit: 2})
	if err != nil || len(rows) != 2 || rows[0].TradeDate != "2026-12-14" || rows[1].TradeDate != "2026-12-15" {
		t.Fatalf("limited history = %+v, %v", rows, err)
	}
	for _, tc := range []struct {
		query domain.IndexHistoryQuery
		want  string
	}{
		{domain.IndexHistoryQuery{}, "指数名称"},
		{domain.IndexHistoryQuery{IndexName: "沪深300", From: "2026/12/14"}, "from"},
		{domain.IndexHistoryQuery{IndexName: "沪深300", To: "bad"}, "to"},
		{domain.IndexHistoryQuery{IndexName: "沪深300", From: "2026-12-15", To: "2026-12-14"}, "from"},
		{domain.IndexHistoryQuery{IndexName: "沪深300", Limit: -1}, "limit"},
	} {
		if _, err := svc.IndexHistory(ctx, tc.query); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("query %+v error = %v, want %q", tc.query, err, tc.want)
		}
	}
}

func series(firstDate string, points ...[2]string) domain.IndexDailySeries {
	rows := make([]domain.IndexDaily, len(points))
	for i, point := range points {
		rows[i] = domain.IndexDaily{TradeDate: point[0], Close: parseFloat(point[1])}
	}
	return domain.IndexDailySeries{IndexName: "沪深300", FirstDate: firstDate, Rows: rows}
}

func parseFloat(value string) float64 {
	out, err := strconv.ParseFloat(value, 64)
	if err != nil {
		panic(err)
	}
	return out
}

// 正常五年窗口：回撤相对窗口高点，区间位置在低点和高点之间，低点区域按 10% 阈值。
func TestIndexHistoryStatsNormal(t *testing.T) {
	stats := domain.ComputeIndexHistoryStats(series("2021-12-15",
		[2]string{"2021-12-15", "100"},
		[2]string{"2024-06-01", "80"},
		[2]string{"2025-01-01", "120"},
		[2]string{"2026-12-15", "96"},
	))
	if stats == nil {
		t.Fatal("stats = nil")
	}
	if stats.HistoryFrom != "2021-12-15" || stats.HistoryTo != "2026-12-15" || stats.Points != 4 || !stats.Full5Y {
		t.Fatalf("coverage = %+v", stats)
	}
	approx(t, stats.Current, 96)
	approx(t, stats.High5Y, 120)
	approx(t, stats.Low5Y, 80)
	approx(t, stats.DrawdownPct, -20)
	approx(t, stats.RangePositionPct, 40)
	if stats.FromLowPct == nil {
		t.Fatal("from_low_pct = nil")
	}
	approx(t, *stats.FromLowPct, 20)
	if stats.NearLow {
		t.Fatalf("near_low = true at 20%% above low: %+v", stats)
	}
}

func TestIndexHistoryStatsAtNewHigh(t *testing.T) {
	stats := domain.ComputeIndexHistoryStats(series("2026-01-01",
		[2]string{"2026-01-01", "100"},
		[2]string{"2026-06-01", "120"},
		[2]string{"2026-12-15", "150"},
	))
	if stats.DrawdownPct != 0 || stats.RangePositionPct != 100 || stats.NearLow || stats.Full5Y {
		t.Fatalf("stats = %+v", stats)
	}
	if stats.FromLowPct == nil {
		t.Fatal("from_low_pct = nil")
	}
	approx(t, *stats.FromLowPct, 50)
	if stats.CoverageYears < 0.9 || stats.CoverageYears > 1.0 {
		t.Fatalf("coverage years = %v", stats.CoverageYears)
	}
}

// 只有一个点位或最高等于最低时，区间位置约定为 50%，回撤为 0。
func TestIndexHistoryStatsSinglePointAndFlat(t *testing.T) {
	single := domain.ComputeIndexHistoryStats(series("2026-12-15", [2]string{"2026-12-15", "100"}))
	if single == nil {
		t.Fatal("single = nil")
	}
	if single.Points != 1 || single.DrawdownPct != 0 || single.RangePositionPct != 50 || !single.NearLow {
		t.Fatalf("single = %+v", single)
	}
	if single.FromLowPct == nil || *single.FromLowPct != 0 {
		t.Fatalf("single from_low = %+v", single.FromLowPct)
	}
	flat := domain.ComputeIndexHistoryStats(series("2026-01-01",
		[2]string{"2026-01-01", "100"},
		[2]string{"2026-12-15", "100"},
	))
	if flat.DrawdownPct != 0 || flat.RangePositionPct != 50 || !flat.NearLow {
		t.Fatalf("flat = %+v", flat)
	}
}

// 近 5 年窗口只使用最新交易日往前 5 年的点位，更早的历史不参与高低点。
func TestIndexHistoryStatsUsesRollingFiveYearWindow(t *testing.T) {
	stats := domain.ComputeIndexHistoryStats(series("2018-01-01",
		[2]string{"2018-01-01", "1000"},
		[2]string{"2021-12-14", "900"},
		[2]string{"2021-12-15", "100"},
		[2]string{"2025-01-01", "200"},
		[2]string{"2026-12-15", "150"},
	))
	if stats == nil {
		t.Fatal("stats = nil")
	}
	if stats.Points != 3 || stats.HistoryFrom != "2021-12-15" || !stats.Full5Y {
		t.Fatalf("coverage = %+v", stats)
	}
	approx(t, stats.High5Y, 200)
	approx(t, stats.Low5Y, 100)
	approx(t, stats.DrawdownPct, -25)
	approx(t, stats.RangePositionPct, 50)
}

// 历史不足 5 年时用全部历史，并标明未覆盖满 5 年。
func TestIndexHistoryStatsShortHistory(t *testing.T) {
	stats := domain.ComputeIndexHistoryStats(series("2024-12-15",
		[2]string{"2024-12-15", "200"},
		[2]string{"2025-06-01", "150"},
		[2]string{"2026-12-15", "165"},
	))
	if stats == nil {
		t.Fatal("stats = nil")
	}
	if stats.Full5Y || stats.Points != 3 || stats.HistoryFrom != "2024-12-15" {
		t.Fatalf("coverage = %+v", stats)
	}
	if stats.CoverageYears < 1.9 || stats.CoverageYears > 2.1 {
		t.Fatalf("coverage years = %v", stats.CoverageYears)
	}
	approx(t, stats.DrawdownPct, -17.5)
	approx(t, stats.RangePositionPct, 30)
	if stats.FromLowPct == nil {
		t.Fatal("from_low_pct = nil")
	}
	approx(t, *stats.FromLowPct, 10)
	if !stats.NearLow {
		t.Fatalf("exactly 10%% above low must be near_low: %+v", stats)
	}
	above := domain.ComputeIndexHistoryStats(series("2026-01-01",
		[2]string{"2026-01-01", "100"},
		[2]string{"2026-12-15", "110.01"},
	))
	if above.NearLow {
		t.Fatalf("10.01%% above low must not be near_low: %+v", above)
	}
}

func TestIndexHistoryStatsNoHistoryAndZeroLow(t *testing.T) {
	if stats := domain.ComputeIndexHistoryStats(domain.IndexDailySeries{}); stats != nil {
		t.Fatalf("empty stats = %+v", stats)
	}
	zero := domain.ComputeIndexHistoryStats(series("2026-01-01",
		[2]string{"2026-01-01", "0"},
		[2]string{"2026-12-15", "0"},
	))
	if zero == nil || zero.DrawdownPct != 0 || zero.RangePositionPct != 50 || !zero.NearLow {
		t.Fatalf("zero stats = %+v", zero)
	}
	if zero.FromLowPct == nil || *zero.FromLowPct != 0 {
		t.Fatalf("zero from_low = %+v", zero.FromLowPct)
	}
	risingFromZero := domain.ComputeIndexHistoryStats(series("2026-01-01",
		[2]string{"2026-01-01", "0"},
		[2]string{"2026-12-15", "100"},
	))
	if risingFromZero == nil || risingFromZero.FromLowPct != nil || risingFromZero.NearLow {
		t.Fatalf("rising from zero stats = %+v", risingFromZero)
	}
	approx(t, risingFromZero.DrawdownPct, 0)
	approx(t, risingFromZero.RangePositionPct, 100)
}

// 指数页把日线统计挂到对应行上；没有历史的指数保留空字段，不影响其他列。
func TestIndexBoardAttachesHistoryStats(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	plan := newFundAccount(t, svc, "虚构长赢-150")
	submitHolding(t, svc, plan.ID, "2026-12-01", []domain.Item{
		{Name: "虚构沪深300", Code: "000051", MarketValueCents: 100_000},
		{Name: "虚构医疗", Code: "012323", MarketValueCents: 100_000},
	})
	if _, err := svc.SetPlanAccount(ctx, plan.ID, true, stringp("150"), int64p(100_000)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: plan.ID, Items: []domain.PlanTarget{
		{Code: "000051", Name: "虚构沪深300", TargetUnits: "20"},
		{Code: "012323", Name: "虚构医疗", TargetUnits: "10"},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetFundIndex(ctx, "000051", "沪深300"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetFundIndex(ctx, "012323", "中证医疗"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SubmitIndexQuotes(ctx, domain.SubmitIndexQuotesInput{
		Source: "虚构行情源",
		Items: []domain.IndexQuoteInput{
			{IndexName: "沪深300", AsOf: "2026-12-15", Close: float64p(96), PEPercentile3Y: float64p(40)},
			{IndexName: "中证医疗", AsOf: "2026-12-15", Close: float64p(8000), PEPercentile3Y: float64p(10)},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SubmitIndexHistory(ctx, domain.SubmitIndexHistoryInput{
		Source: "虚构行情源",
		Items: []domain.IndexDailyInput{
			{IndexName: "沪深300", TradeDate: "2025-01-01", Close: float64p(120)},
			{IndexName: "沪深300", TradeDate: "2026-12-15", Close: float64p(96)},
		},
	}); err != nil {
		t.Fatal(err)
	}
	board, err := svc.IndexBoard(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(board.Rows) != 2 {
		t.Fatalf("rows = %+v", board.Rows)
	}
	byName := map[string]domain.IndexBoardRow{}
	for _, row := range board.Rows {
		byName[row.IndexName] = row
	}
	csi := byName["沪深300"]
	if csi.HistoryStats == nil || csi.HistoryStats.Points != 2 || csi.HistoryStats.DrawdownPct != -20 {
		t.Fatalf("沪深300 history = %+v", csi.HistoryStats)
	}
	if csi.Quote == nil || csi.Quote.Close == nil || *csi.Quote.Close != 96 || csi.TotalUnits != "0" {
		t.Fatalf("沪深300 other fields = %+v", csi)
	}
	medical := byName["中证医疗"]
	if medical.HistoryStats != nil || medical.Quote == nil || medical.Quote.Close == nil || *medical.Quote.Close != 8000 {
		t.Fatalf("中证医疗 without history = %+v", medical)
	}
}
