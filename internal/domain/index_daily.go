package domain

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const (
	// IndexHistoryYears is the rolling window used for drawdown, range
	// position and the low-point zone, measured from each index's latest
	// stored trade date.
	IndexHistoryYears = 5
	// IndexNearLowThresholdPct marks the current point as in the low-point
	// zone when it sits at most this percent above the window low.
	IndexNearLowThresholdPct = 10.0
	// DefaultIndexHistoryLimit and MaxIndexHistoryLimit bound get_index_history.
	DefaultIndexHistoryLimit = 500
	MaxIndexHistoryLimit     = 2000
)

// IndexDaily is one index's closing point for one trade date. Daily history is
// global by index name, like IndexQuote, and has no foreign key to
// plan_fund_indexes.
type IndexDaily struct {
	IndexName string    `json:"index_name"`
	TradeDate string    `json:"trade_date"`
	Close     float64   `json:"close"`
	Source    string    `json:"source"`
	FetchedAt time.Time `json:"fetched_at"`
}

// IndexDailyInput is one submitted daily close. Source and fetched_at are set
// by the service, not the caller.
type IndexDailyInput struct {
	IndexName string   `json:"index_name"`
	TradeDate string   `json:"trade_date"`
	Close     *float64 `json:"close"`
}

// SubmitIndexHistoryInput writes a batch of daily closes from one data source.
// Every item is validated before the first write.
type SubmitIndexHistoryInput struct {
	Source string            `json:"source"`
	Items  []IndexDailyInput `json:"items"`
}

// IndexHistoryQuery filters one index's stored daily history. From and To are
// optional YYYY-MM-DD bounds; Limit caps the newest returned rows.
type IndexHistoryQuery struct {
	IndexName string
	From      string
	To        string
	Limit     int
}

// IndexDailySeries groups one index's stored daily closes inside the rolling
// window. FirstDate is the earliest stored trade date across all history, so
// callers can tell whether the window covers the full five years.
type IndexDailySeries struct {
	IndexName string
	FirstDate string
	Rows      []IndexDaily
}

// IndexHistoryStats describes where an index's latest daily close sits inside
// its rolling five-year window of daily closes. Percentages are rounded to two
// decimals. When the window has only one distinct close (high == low),
// RangePositionPct is 50 by convention.
type IndexHistoryStats struct {
	HistoryFrom      string   `json:"history_from"`
	HistoryTo        string   `json:"history_to"`
	Points           int      `json:"points"`
	Full5Y           bool     `json:"full_5y"`
	CoverageYears    float64  `json:"coverage_years"`
	Current          float64  `json:"current"`
	High5Y           float64  `json:"high_5y"`
	Low5Y            float64  `json:"low_5y"`
	DrawdownPct      float64  `json:"drawdown_pct"`
	RangePositionPct float64  `json:"range_position_pct"`
	FromLowPct       *float64 `json:"from_low_pct"`
	NearLow          bool     `json:"near_low"`
}

// SubmitIndexHistory validates the whole batch, then upserts every row. A
// repeated (index_name, trade_date) replaces the stored close, so re-running a
// collector is idempotent.
func (s *Service) SubmitIndexHistory(ctx context.Context, in SubmitIndexHistoryInput) (int, error) {
	source, err := validateIndexSource(in.Source)
	if err != nil {
		return 0, err
	}
	if len(in.Items) == 0 {
		return 0, errors.New("items 不能为空")
	}
	now := s.now().UTC()
	rows := make([]IndexDaily, len(in.Items))
	seen := make(map[string]bool, len(in.Items))
	for i, item := range in.Items {
		name, err := validateIndexName(item.IndexName)
		if err != nil {
			return 0, fmt.Errorf("items[%d]: %w", i, err)
		}
		if name == "" {
			return 0, fmt.Errorf("items[%d]: 指数名称不能为空", i)
		}
		tradeDate := strings.TrimSpace(item.TradeDate)
		if err := validDate(tradeDate); err != nil {
			return 0, fmt.Errorf("items[%d]: %w", i, err)
		}
		if item.Close == nil {
			return 0, fmt.Errorf("items[%d]: close 不能为空", i)
		}
		if err := validateQuoteNumber("close", item.Close); err != nil {
			return 0, fmt.Errorf("items[%d]: %w", i, err)
		}
		if *item.Close < 0 {
			return 0, fmt.Errorf("items[%d]: close 须为非负数字", i)
		}
		key := name + "\x00" + tradeDate
		if seen[key] {
			return 0, fmt.Errorf("items[%d]: %s 在 %s 的历史重复", i, name, tradeDate)
		}
		seen[key] = true
		rows[i] = IndexDaily{
			IndexName: name, TradeDate: tradeDate, Close: *item.Close,
			Source: source, FetchedAt: now,
		}
	}
	if err := s.repo.UpsertIndexDaily(ctx, rows); err != nil {
		return 0, err
	}
	return len(rows), nil
}

// IndexHistory returns one index's stored daily closes, optionally bounded by
// date, ordered by trade_date ascending. When more rows exist than limit, the
// newest limit rows are returned.
func (s *Service) IndexHistory(ctx context.Context, in IndexHistoryQuery) ([]IndexDaily, error) {
	name, err := validateIndexName(in.IndexName)
	if err != nil {
		return nil, err
	}
	if name == "" {
		return nil, errors.New("指数名称不能为空")
	}
	from := strings.TrimSpace(in.From)
	to := strings.TrimSpace(in.To)
	if from != "" {
		if err := validDate(from); err != nil {
			return nil, fmt.Errorf("from: %w", err)
		}
	}
	if to != "" {
		if err := validDate(to); err != nil {
			return nil, fmt.Errorf("to: %w", err)
		}
	}
	if from != "" && to != "" && from > to {
		return nil, errors.New("from 不能晚于 to")
	}
	limit := in.Limit
	if limit < 0 {
		return nil, errors.New("limit 不能为负数")
	}
	if limit == 0 {
		limit = DefaultIndexHistoryLimit
	}
	if limit > MaxIndexHistoryLimit {
		limit = MaxIndexHistoryLimit
	}
	return s.repo.ListIndexDaily(ctx, name, from, to, limit)
}

// ComputeIndexHistoryStats derives drawdown, range position and low-point zone
// from daily closes inside the rolling five-year window ending at the latest
// stored trade date. It returns nil when there are no rows.
func ComputeIndexHistoryStats(series IndexDailySeries) *IndexHistoryStats {
	if len(series.Rows) == 0 {
		return nil
	}
	rows := append([]IndexDaily(nil), series.Rows...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].TradeDate < rows[j].TradeDate })
	latest := rows[len(rows)-1]
	latestTime, err := time.Parse("2006-01-02", latest.TradeDate)
	if err != nil {
		return nil
	}
	cutoff := latestTime.AddDate(-IndexHistoryYears, 0, 0).Format("2006-01-02")
	window := make([]IndexDaily, 0, len(rows))
	for _, row := range rows {
		if row.TradeDate >= cutoff && row.TradeDate <= latest.TradeDate {
			window = append(window, row)
		}
	}
	if len(window) == 0 {
		return nil
	}
	first := window[0]
	firstDate := series.FirstDate
	if firstDate == "" {
		firstDate = rows[0].TradeDate
	}
	current := latest.Close
	high, low := window[0].Close, window[0].Close
	for _, row := range window[1:] {
		if row.Close > high {
			high = row.Close
		}
		if row.Close < low {
			low = row.Close
		}
	}
	drawdown := 0.0
	if high > 0 {
		drawdown = round2((current - high) / high * 100)
		if drawdown > 0 {
			drawdown = 0
		}
	}
	position := 50.0
	if high > low {
		position = round2((current - low) / (high - low) * 100)
		if position < 0 {
			position = 0
		}
		if position > 100 {
			position = 100
		}
	}
	var fromLow *float64
	if low > 0 {
		value := round2((current - low) / low * 100)
		fromLow = &value
	} else if current == 0 {
		value := 0.0
		fromLow = &value
	}
	nearLow := false
	if low > 0 {
		nearLow = current-low <= low*(IndexNearLowThresholdPct/100)
	} else {
		nearLow = current <= 0
	}
	firstTime, err := time.Parse("2006-01-02", first.TradeDate)
	if err != nil {
		return nil
	}
	coverage := round2(latestTime.Sub(firstTime).Hours() / 24 / 365.25)
	return &IndexHistoryStats{
		HistoryFrom: first.TradeDate, HistoryTo: latest.TradeDate,
		Points: len(window), Full5Y: firstDate <= cutoff, CoverageYears: coverage,
		Current: current, High5Y: high, Low5Y: low,
		DrawdownPct: drawdown, RangePositionPct: position,
		FromLowPct: fromLow, NearLow: nearLow,
	}
}

func round2(value float64) float64 {
	rounded := math.Round(value*100) / 100
	if rounded == 0 {
		return 0
	}
	return rounded
}
