package domain

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/big"
	"sort"
	"strings"
	"time"
)

// IndexQuote is one index's market snapshot for one data date. Every metric is
// optional: bond, 原油 and 黄金 indices may carry only a point level or nothing
// at all. Quotes are global by index name and have no foreign key to
// plan_fund_indexes, because the tracked index of a fund can be renamed at any
// time.
type IndexQuote struct {
	IndexName      string    `json:"index_name"`
	AsOf           string    `json:"as_of"`
	Close          *float64  `json:"close,omitempty"`
	ChangePct      *float64  `json:"change_pct,omitempty"`
	PETTM          *float64  `json:"pe_ttm,omitempty"`
	PB             *float64  `json:"pb,omitempty"`
	PEPercentile3Y *float64  `json:"pe_percentile_3y,omitempty"`
	Source         string    `json:"source"`
	FetchedAt      time.Time `json:"fetched_at"`
}

// IndexQuoteInput is one submitted quote. The source and fetched_at are set by
// the service, not the caller.
type IndexQuoteInput struct {
	IndexName      string   `json:"index_name"`
	AsOf           string   `json:"as_of"`
	Close          *float64 `json:"close,omitempty"`
	ChangePct      *float64 `json:"change_pct,omitempty"`
	PETTM          *float64 `json:"pe_ttm,omitempty"`
	PB             *float64 `json:"pb,omitempty"`
	PEPercentile3Y *float64 `json:"pe_percentile_3y,omitempty"`
}

// SubmitIndexQuotesInput writes a batch of quotes from one data source, for
// example 妙想（东方财富）. Every item is validated before the first write.
type SubmitIndexQuotesInput struct {
	Source string            `json:"source"`
	Items  []IndexQuoteInput `json:"items"`
}

// IndexBoardHolding is the owner's 长赢 份 for one index inside one plan
// account. TotalUnits includes linked external 份, matching index_groups.
type IndexBoardHolding struct {
	PlanAccountID string `json:"plan_account_id"`
	PlanName      string `json:"plan_name"`
	TargetUnits   string `json:"target_units"`
	MyUnits       string `json:"my_units"`
	ExternalUnits string `json:"external_units"`
	TotalUnits    string `json:"total_units"`
}

// IndexBoardRow is one index used by the plan mappings, with its latest quote
// when one exists, its five-year daily-close position when history exists, and
// the owner's holdings across every plan account.
type IndexBoardRow struct {
	IndexName        string              `json:"index_name"`
	IndexCode        string              `json:"index_code,omitempty"`
	Quote            *IndexQuote         `json:"quote,omitempty"`
	HistoryStats     *IndexHistoryStats  `json:"history_stats,omitempty"`
	TargetUnits      string              `json:"target_units"`
	MyUnits          string              `json:"my_units"`
	ExternalUnits    string              `json:"external_units"`
	TotalUnits       string              `json:"total_units"`
	MarketValueCents int64               `json:"market_value_cents"`
	Holdings         []IndexBoardHolding `json:"holdings"`
}

// IndexBoardUnindexedPlan is one plan account's share of the funds with no
// tracked index, counted from that plan's 无指数 index group and items.
type IndexBoardUnindexedPlan struct {
	PlanAccountID    string `json:"plan_account_id"`
	PlanName         string `json:"plan_name"`
	ItemCount        int    `json:"item_count"`
	TargetUnits      string `json:"target_units"`
	MyUnits          string `json:"my_units"`
	ExternalUnits    string `json:"external_units"`
	TotalUnits       string `json:"total_units"`
	MarketValueCents int64  `json:"market_value_cents"`
}

// IndexBoardUnindexed reconciles the 指数 page with 长赢份数: funds with an
// empty tracked index still count toward each plan's target and holdings but
// have no index row. Totals use the same index_groups basis, so TotalUnits is
// MyUnits plus linked ExternalUnits.
type IndexBoardUnindexed struct {
	ItemCount        int                       `json:"item_count"`
	TargetUnits      string                    `json:"target_units"`
	MyUnits          string                    `json:"my_units"`
	ExternalUnits    string                    `json:"external_units"`
	TotalUnits       string                    `json:"total_units"`
	MarketValueCents int64                     `json:"market_value_cents"`
	Plans            []IndexBoardUnindexedPlan `json:"plans"`
}

// IndexBoard is the read model behind the desktop 指数 page. AsOf and Source
// describe the newest stored quote across every row. Unindexed is omitted when
// no plan item lacks a tracked index.
type IndexBoard struct {
	AsOf      string               `json:"as_of,omitempty"`
	Sources   []string             `json:"sources"`
	Rows      []IndexBoardRow      `json:"rows"`
	Unindexed *IndexBoardUnindexed `json:"unindexed,omitempty"`
}

const maxIndexSourceRunes = 60

// validateIndexSource trims the data source name; it is required so a quote
// always says where it came from.
func validateIndexSource(value string) (string, error) {
	source := strings.TrimSpace(value)
	if source == "" {
		return "", errors.New("source 不能为空")
	}
	if strings.ContainsRune(source, '\x00') || len([]rune(source)) > maxIndexSourceRunes {
		return "", fmt.Errorf("source 最多 %d 个字且不含无效字符", maxIndexSourceRunes)
	}
	return source, nil
}

// validateQuoteNumber rejects NaN and infinity, which SQLite and JSON cannot
// represent meaningfully.
func validateQuoteNumber(field string, value *float64) error {
	if value == nil {
		return nil
	}
	if math.IsNaN(*value) || math.IsInf(*value, 0) {
		return fmt.Errorf("%s 须为有限数字", field)
	}
	return nil
}

func validateIndexQuoteItem(item IndexQuoteInput) (IndexQuote, error) {
	name, err := validateIndexName(item.IndexName)
	if err != nil {
		return IndexQuote{}, err
	}
	if name == "" {
		return IndexQuote{}, errors.New("指数名称不能为空")
	}
	asOf := strings.TrimSpace(item.AsOf)
	if err := validDate(asOf); err != nil {
		return IndexQuote{}, err
	}
	for field, value := range map[string]*float64{
		"close": item.Close, "change_pct": item.ChangePct, "pe_ttm": item.PETTM,
		"pb": item.PB, "pe_percentile_3y": item.PEPercentile3Y,
	} {
		if err := validateQuoteNumber(field, value); err != nil {
			return IndexQuote{}, err
		}
	}
	if item.Close != nil && *item.Close < 0 {
		return IndexQuote{}, errors.New("close 须为非负数字")
	}
	if item.PEPercentile3Y != nil && (*item.PEPercentile3Y < 0 || *item.PEPercentile3Y > 100) {
		return IndexQuote{}, errors.New("pe_percentile_3y 须在 0 到 100 之间")
	}
	return IndexQuote{
		IndexName: name, AsOf: asOf, Close: item.Close, ChangePct: item.ChangePct,
		PETTM: item.PETTM, PB: item.PB, PEPercentile3Y: item.PEPercentile3Y,
	}, nil
}

// SubmitIndexQuotes validates the whole batch, then upserts every row. A
// repeated (index_name, as_of) updates the stored values, so re-running the
// daily collector is idempotent.
func (s *Service) SubmitIndexQuotes(ctx context.Context, in SubmitIndexQuotesInput) ([]IndexQuote, error) {
	source, err := validateIndexSource(in.Source)
	if err != nil {
		return nil, err
	}
	if len(in.Items) == 0 {
		return nil, errors.New("items 不能为空")
	}
	now := s.now().UTC()
	quotes := make([]IndexQuote, len(in.Items))
	seen := make(map[string]bool, len(in.Items))
	for i, item := range in.Items {
		quote, err := validateIndexQuoteItem(item)
		if err != nil {
			return nil, fmt.Errorf("items[%d]: %w", i, err)
		}
		key := quote.IndexName + "\x00" + quote.AsOf
		if seen[key] {
			return nil, fmt.Errorf("items[%d]: %s 在 %s 的行情重复", i, quote.IndexName, quote.AsOf)
		}
		seen[key] = true
		quote.Source = source
		quote.FetchedAt = now
		quotes[i] = quote
	}
	if err := s.repo.UpsertIndexQuotes(ctx, quotes); err != nil {
		return nil, err
	}
	return s.repo.LatestIndexQuotes(ctx)
}

// IndexQuotes returns the latest quote per index, or the full history of one
// index ordered by data date when indexName is given.
func (s *Service) IndexQuotes(ctx context.Context, indexName string) ([]IndexQuote, error) {
	name := strings.TrimSpace(indexName)
	if name == "" {
		return s.repo.LatestIndexQuotes(ctx)
	}
	return s.repo.ListIndexQuotes(ctx, name)
}

// IndexBoard combines the indices currently used by the plan fund→index
// mappings with their latest quotes and the owner's 长赢 份 per index. Rows are
// ordered by 3-year PE percentile ascending, indices without a percentile
// last, then by name, so the cheapest valuation is read first.
func (s *Service) IndexBoard(ctx context.Context) (*IndexBoard, error) {
	plans, err := s.Plans(ctx)
	if err != nil {
		return nil, err
	}
	quotes, err := s.repo.LatestIndexQuotes(ctx)
	if err != nil {
		return nil, err
	}
	latest := make(map[string]IndexQuote, len(quotes))
	for _, quote := range quotes {
		latest[quote.IndexName] = quote
	}
	seriesList, err := s.repo.IndexDailyWindow(ctx)
	if err != nil {
		return nil, err
	}
	statsByIndex := make(map[string]*IndexHistoryStats, len(seriesList))
	for _, series := range seriesList {
		if stats := ComputeIndexHistoryStats(series); stats != nil {
			statsByIndex[series.IndexName] = stats
		}
	}
	indexCodes, err := s.repo.ListIndexCodes(ctx)
	if err != nil {
		return nil, err
	}
	codeByIndex := make(map[string]string, len(indexCodes))
	for _, code := range indexCodes {
		codeByIndex[code.IndexName] = code.Code
	}
	type bucket struct {
		target, my, external *big.Rat
		marketValueCents     int64
		holdings             []IndexBoardHolding
	}
	buckets := make(map[string]*bucket)
	order := []string{}
	ensure := func(name string) *bucket {
		if existing, ok := buckets[name]; ok {
			return existing
		}
		created := &bucket{target: new(big.Rat), my: new(big.Rat), external: new(big.Rat)}
		buckets[name] = created
		order = append(order, name)
		return created
	}
	unindexedTarget, unindexedMy, unindexedExternal := new(big.Rat), new(big.Rat), new(big.Rat)
	unindexedCount := 0
	unindexedMarketValue := int64(0)
	unindexedPlans := []IndexBoardUnindexedPlan{}
	for _, plan := range plans {
		itemCount := 0
		for _, item := range plan.Items {
			if item.IndexName == "" {
				itemCount++
			}
		}
		for _, group := range plan.IndexGroups {
			if group.IndexName == "" {
				if itemCount == 0 {
					continue
				}
				unindexedTarget.Add(unindexedTarget, storedUnits(group.TargetUnits))
				unindexedMy.Add(unindexedMy, storedUnits(group.MyUnits))
				unindexedExternal.Add(unindexedExternal, storedUnits(group.ExternalUnits))
				unindexedCount += itemCount
				unindexedMarketValue += group.MarketValueCents
				unindexedPlans = append(unindexedPlans, IndexBoardUnindexedPlan{
					PlanAccountID: plan.AccountID, PlanName: plan.Name, ItemCount: itemCount,
					TargetUnits: group.TargetUnits, MyUnits: group.MyUnits,
					ExternalUnits: group.ExternalUnits, TotalUnits: group.TotalUnits,
					MarketValueCents: group.MarketValueCents,
				})
				continue
			}
			entry := ensure(group.IndexName)
			entry.target.Add(entry.target, storedUnits(group.TargetUnits))
			entry.my.Add(entry.my, storedUnits(group.MyUnits))
			entry.external.Add(entry.external, storedUnits(group.ExternalUnits))
			entry.marketValueCents += group.MarketValueCents
			entry.holdings = append(entry.holdings, IndexBoardHolding{
				PlanAccountID: plan.AccountID, PlanName: plan.Name,
				TargetUnits: group.TargetUnits, MyUnits: group.MyUnits,
				ExternalUnits: group.ExternalUnits, TotalUnits: group.TotalUnits,
			})
		}
	}
	// An index can lose its last mapping while its quotes remain. Keeping it on
	// the board would show stale rows the owner can no longer act on, so only
	// mapped indices are listed; the quotes stay stored for history.
	rows := make([]IndexBoardRow, 0, len(order))
	board := &IndexBoard{AsOf: "", Sources: []string{}, Rows: rows}
	sourceSet := map[string]bool{}
	for _, name := range order {
		entry := buckets[name]
		row := IndexBoardRow{
			IndexName: name, IndexCode: codeByIndex[name], TargetUnits: formatUnits(entry.target),
			MyUnits: formatUnits(entry.my), ExternalUnits: formatUnits(entry.external),
			TotalUnits:       formatUnits(new(big.Rat).Add(entry.my, entry.external)),
			MarketValueCents: entry.marketValueCents,
			Holdings:         entry.holdings,
		}
		if quote, ok := latest[name]; ok {
			row.Quote = &quote
			sourceSet[quote.Source] = true
			if quote.AsOf > board.AsOf {
				board.AsOf = quote.AsOf
			}
		}
		row.HistoryStats = statsByIndex[name]
		sort.SliceStable(row.Holdings, func(i, j int) bool {
			if row.Holdings[i].PlanName != row.Holdings[j].PlanName {
				return row.Holdings[i].PlanName < row.Holdings[j].PlanName
			}
			return row.Holdings[i].PlanAccountID < row.Holdings[j].PlanAccountID
		})
		board.Rows = append(board.Rows, row)
	}
	for source := range sourceSet {
		board.Sources = append(board.Sources, source)
	}
	sort.Strings(board.Sources)
	sort.SliceStable(board.Rows, func(i, j int) bool {
		a, b := board.Rows[i], board.Rows[j]
		percentileA, hasA := indexPercentile(a)
		percentileB, hasB := indexPercentile(b)
		if hasA != hasB {
			return hasA
		}
		if hasA && percentileA != percentileB {
			return percentileA < percentileB
		}
		return a.IndexName < b.IndexName
	})
	if unindexedCount > 0 {
		sort.SliceStable(unindexedPlans, func(i, j int) bool {
			if unindexedPlans[i].PlanName != unindexedPlans[j].PlanName {
				return unindexedPlans[i].PlanName < unindexedPlans[j].PlanName
			}
			return unindexedPlans[i].PlanAccountID < unindexedPlans[j].PlanAccountID
		})
		board.Unindexed = &IndexBoardUnindexed{
			ItemCount:        unindexedCount,
			TargetUnits:      formatUnits(unindexedTarget),
			MyUnits:          formatUnits(unindexedMy),
			ExternalUnits:    formatUnits(unindexedExternal),
			TotalUnits:       formatUnits(new(big.Rat).Add(unindexedMy, unindexedExternal)),
			MarketValueCents: unindexedMarketValue,
			Plans:            unindexedPlans,
		}
	}
	return board, nil
}

func indexPercentile(row IndexBoardRow) (float64, bool) {
	if row.Quote == nil || row.Quote.PEPercentile3Y == nil {
		return 0, false
	}
	return *row.Quote.PEPercentile3Y, true
}
