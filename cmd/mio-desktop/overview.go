package main

import (
	"context"
	"sort"

	"github.com/curiselven/mio-money/internal/domain"
)

// OverviewService exposes a read-only snapshot of the whole portfolio to the
// desktop UI. Every confirmation change is visible on the next Get call.
type OverviewService struct {
	svc *domain.Service
}

func NewOverviewService(svc *domain.Service) *OverviewService {
	return &OverviewService{svc: svc}
}

type OverviewAccount struct {
	CreatedAtMicros int64                    `json:"created_at_micros"`
	Classification  string                   `json:"classification,omitempty"`
	Excluded        bool                     `json:"excluded,omitempty"`
	AccountID       string                   `json:"account_id"`
	Name            string                   `json:"name"`
	Type            domain.AccountType       `json:"type"`
	AsOf            string                   `json:"as_of,omitempty"`
	ValueCents      int64                    `json:"value_cents"`
	SharePercent    float64                  `json:"share_percent"`
	CashCents       *int64                   `json:"cash_cents,omitempty"`
	Items           []domain.Item            `json:"items"`
	Plan            *domain.PlanAccountBrief `json:"plan,omitempty"`
	Loan            *domain.LoanBriefing     `json:"loan,omitempty"`
	ParentID        string                   `json:"parent_id,omitempty"`
	Depth           int                      `json:"depth"`
	HasChildren     bool                     `json:"has_children"`
}

type Overview struct {
	IncludeRealEstate bool                        `json:"include_real_estate"`
	AsOf              string                      `json:"as_of,omitempty"`
	NetCents          int64                       `json:"net_cents"`
	AssetsCents       int64                       `json:"assets_cents"`
	LiabilitiesCents  int64                       `json:"liabilities_cents"`
	ChangeCents       *int64                      `json:"change_cents,omitempty"`
	ChangePercent     *float64                    `json:"change_percent,omitempty"`
	Accounts          []OverviewAccount           `json:"accounts"`
	AssetClasses      *domain.AssetClassBreakdown `json:"asset_classes,omitempty"`
	History           []domain.HistoryPoint       `json:"history"`
	PendingCount      int                         `json:"pending_count"`
	StaleAfterDays    int                         `json:"stale_after_days"`
	Empty             bool                        `json:"empty"`
}

func (s *OverviewService) Get() (*Overview, error) {
	ctx := context.Background()
	accounts, err := s.svc.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	prefs, err := s.svc.Preferences(ctx)
	if err != nil {
		return nil, err
	}
	netWorth, err := s.svc.NetWorthIncludingRealEstate(ctx, "", prefs.IncludeRealEstate)
	if err != nil {
		return nil, err
	}
	history, err := s.svc.HistoryIncludingRealEstate(ctx, "", "", "", prefs.IncludeRealEstate)
	if err != nil {
		return nil, err
	}
	holdings, err := s.svc.Holdings(ctx, "")
	if err != nil {
		return nil, err
	}
	pending, err := s.svc.PendingReview(ctx)
	if err != nil {
		return nil, err
	}
	purposeChanges, err := s.svc.PendingPurposeChanges(ctx)
	if err != nil {
		return nil, err
	}
	loans, err := s.svc.LoanBriefings(ctx)
	if err != nil {
		return nil, err
	}
	planBriefs, err := s.svc.PlanAccountBriefs(ctx)
	if err != nil {
		return nil, err
	}
	assetClasses, err := s.svc.AssetClassBreakdown(ctx)
	if err != nil {
		return nil, err
	}

	byAccount := map[string]domain.Holdings{}
	for _, h := range holdings {
		byAccount[h.AccountID] = h
	}
	active := make([]domain.AccountSummary, 0, len(accounts))
	for _, account := range accounts {
		if !account.Archived {
			active = append(active, account)
		}
	}

	out := &Overview{
		IncludeRealEstate: prefs.IncludeRealEstate,
		NetCents:          netWorth.NetCents,
		AssetsCents:       netWorth.AssetsCents,
		LiabilitiesCents:  netWorth.LiabilitiesCents,
		Accounts:          make([]OverviewAccount, 0, len(active)),
		AssetClasses:      assetClasses,
		History:           history.Points,
		PendingCount:      len(pending) + len(purposeChanges),
		StaleAfterDays:    domain.DefaultStaleAfterDays,
		Empty:             len(active) == 0 && len(history.Points) == 0,
	}
	if len(history.Points) > 0 {
		out.AsOf = history.Points[len(history.Points)-1].AsOf
	}
	if len(history.Points) >= 2 {
		current := history.Points[len(history.Points)-1].ValueCents
		previous := history.Points[len(history.Points)-2].ValueCents
		change := current - previous
		out.ChangeCents = &change
		if previous != 0 {
			percent := float64(change) / float64(previous) * 100
			out.ChangePercent = &percent
		}
	}

	for _, account := range active {
		h := byAccount[account.ID]
		value := h.TotalCents
		share := 0.0
		// Gross assets keep leveraged asset accounts at or below 100%.
		excluded := !prefs.IncludeRealEstate && account.Classification == domain.ClassificationRealEstate
		if !excluded && out.AssetsCents != 0 {
			share = float64(value) / float64(out.AssetsCents) * 100
		}
		items := h.Items
		if items == nil {
			items = []domain.Item{}
		}
		var plan *domain.PlanAccountBrief
		if brief, ok := planBriefs[account.ID]; ok {
			plan = &brief
		}
		out.Accounts = append(out.Accounts, OverviewAccount{
			CreatedAtMicros: account.CreatedAt.UnixMicro(),
			AccountID:       account.ID,
			Name:            account.Name,
			Type:            account.Type,
			AsOf:            h.AsOf,
			Classification:  account.Classification, Excluded: excluded,
			ValueCents:   value,
			SharePercent: share,
			CashCents:    h.CashCents,
			Items:        items,
			Plan:         plan,
			ParentID:     account.ParentID,
		})
		if briefing, ok := loans[account.ID]; ok {
			out.Accounts[len(out.Accounts)-1].Loan = &briefing
		}
	}
	byID := map[string]int{}
	for i, account := range out.Accounts {
		byID[account.AccountID] = i
	}
	children := map[string][]OverviewAccount{}
	tops := []OverviewAccount{}
	for _, account := range out.Accounts {
		if account.ParentID != "" {
			if _, ok := byID[account.ParentID]; ok {
				children[account.ParentID] = append(children[account.ParentID], account)
				continue
			}
		}
		tops = append(tops, account)
	}
	for parent := range children {
		list := children[parent]
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].ValueCents == list[j].ValueCents {
				return list[i].Name < list[j].Name
			}
			return list[i].ValueCents > list[j].ValueCents
		})
		children[parent] = list
	}
	sort.SliceStable(tops, func(i, j int) bool {
		left := tops[i].ValueCents + sumOverviewChildren(children[tops[i].AccountID])
		right := tops[j].ValueCents + sumOverviewChildren(children[tops[j].AccountID])
		if left == right {
			return tops[i].Name < tops[j].Name
		}
		return left > right
	})
	ordered := make([]OverviewAccount, 0, len(out.Accounts))
	for _, top := range tops {
		top.Depth = 0
		top.HasChildren = len(children[top.AccountID]) > 0
		ordered = append(ordered, top)
		for _, child := range children[top.AccountID] {
			child.Depth = 1
			ordered = append(ordered, child)
		}
	}
	out.Accounts = ordered
	return out, nil
}

func sumOverviewChildren(accounts []OverviewAccount) int64 {
	var total int64
	for _, account := range accounts {
		total += account.ValueCents
	}
	return total
}
