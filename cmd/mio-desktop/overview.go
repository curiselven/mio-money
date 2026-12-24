package main

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/curiselven/mio-money/internal/domain"
)

// OverviewService exposes a read-only snapshot of the portfolio to the desktop
// UI. Every confirmation change is visible on the next Get call.
type OverviewService struct {
	svc *domain.Service
}

func NewOverviewService(svc *domain.Service) *OverviewService {
	return &OverviewService{svc: svc}
}

type OverviewAccount struct {
	CreatedAtMicros int64              `json:"created_at_micros"`
	Classification  string             `json:"classification,omitempty"`
	Excluded        bool               `json:"excluded,omitempty"`
	AccountID       string             `json:"account_id"`
	Name            string             `json:"name"`
	Type            domain.AccountType `json:"type"`
	AsOf            string             `json:"as_of,omitempty"`
	ValueCents      int64              `json:"value_cents"`
	SharePercent    float64            `json:"share_percent"`
	CashCents       *int64             `json:"cash_cents,omitempty"`
	Items           []domain.Item      `json:"items"`
	// TransferCents is the 转入/转出 recorded on the account's latest confirmed
	// snapshot, so the account list can mark it instead of reading as growth.
	TransferCents int64 `json:"transfer_cents,omitempty"`
	// SourceNote is the latest snapshot's source note, naming the counterpart
	// account for an internal transfer.
	SourceNote  string                   `json:"source_note,omitempty"`
	Plan        *domain.PlanAccountBrief `json:"plan,omitempty"`
	Loan        *domain.LoanBriefing     `json:"loan,omitempty"`
	ParentID    string                   `json:"parent_id,omitempty"`
	Depth       int                      `json:"depth"`
	HasChildren bool                     `json:"has_children"`
}

// OverviewMember is one row of the family switcher and the 全家 breakdown.
type OverviewMember struct {
	ID               string `json:"id,omitempty"`
	Name             string `json:"name"`
	Scope            string `json:"scope"`
	Unowned          bool   `json:"unowned,omitempty"`
	NetCents         int64  `json:"net_cents"`
	AssetsCents      int64  `json:"assets_cents"`
	LiabilitiesCents int64  `json:"liabilities_cents"`
	AccountCount     int    `json:"account_count"`
}

type Overview struct {
	IncludeRealEstate       bool             `json:"include_real_estate"`
	Scope                   string           `json:"scope"`
	Members                 []OverviewMember `json:"members"`
	AsOf                    string           `json:"as_of,omitempty"`
	NetCents                int64            `json:"net_cents"`
	AssetsCents             int64            `json:"assets_cents"`
	LiabilitiesCents        int64            `json:"liabilities_cents"`
	ChangeCents             *int64           `json:"change_cents,omitempty"`
	ChangePercent           *float64         `json:"change_percent,omitempty"`
	ComparableChangeCents   *int64           `json:"comparable_change_cents,omitempty"`
	ComparableChangePercent *float64         `json:"comparable_change_percent,omitempty"`
	OnboardingCents         int64            `json:"onboarding_cents,omitempty"`
	// TransferCents is the 转入/转出 recorded on the latest date.
	TransferCents int64 `json:"transfer_cents,omitempty"`
	// MarketChangeCents is ComparableChangeCents without TransferCents, i.e.
	// the day's move that is market movement rather than money in or out.
	MarketChangeCents   *int64                      `json:"market_change_cents,omitempty"`
	MarketChangePercent *float64                    `json:"market_change_percent,omitempty"`
	Accounts            []OverviewAccount           `json:"accounts"`
	AssetClasses        *domain.AssetClassBreakdown `json:"asset_classes,omitempty"`
	History             []domain.HistoryPoint       `json:"history"`
	PendingCount        int                         `json:"pending_count"`
	StaleAfterDays      int                         `json:"stale_after_days"`
	Empty               bool                        `json:"empty"`
}

func resolveOverviewScope(value string, members []domain.FamilyMember) (domain.MemberScope, string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return domain.MemberScope{}, "", nil
	}
	if value == domain.UnownedScope {
		return domain.MemberScope{Unowned: true}, domain.UnownedScope, nil
	}
	for _, member := range members {
		if strings.EqualFold(strings.TrimSpace(member.Name), value) {
			return domain.MemberScope{Member: member.Name}, member.Name, nil
		}
	}
	return domain.MemberScope{}, "", fmt.Errorf("成员不存在：%s", value)
}

func (s *OverviewService) Get(member string) (*Overview, error) {
	ctx := context.Background()
	members, err := s.svc.FamilyMembers(ctx)
	if err != nil {
		return nil, err
	}
	scope, scopeValue, err := resolveOverviewScope(member, members)
	if err != nil {
		return nil, err
	}
	accounts, err := s.svc.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	prefs, err := s.svc.Preferences(ctx)
	if err != nil {
		return nil, err
	}
	netWorth, err := s.svc.NetWorthInScope(ctx, "", prefs.IncludeRealEstate, scope)
	if err != nil {
		return nil, err
	}
	history, err := s.svc.HistoryInScope(ctx, "", "", "", prefs.IncludeRealEstate, scope)
	if err != nil {
		return nil, err
	}
	holdings, err := s.svc.HoldingsInScope(ctx, "", scope)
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
	assetClasses, err := s.svc.AssetClassBreakdownInScope(ctx, scope)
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
	scopedActive := make([]domain.AccountSummary, 0, len(active))
	for _, account := range active {
		if scope.Matches(account.Owner) {
			scopedActive = append(scopedActive, account)
		}
	}
	memberRows, err := s.overviewMembers(ctx, members, active, prefs.IncludeRealEstate)
	if err != nil {
		return nil, err
	}

	out := &Overview{
		IncludeRealEstate: prefs.IncludeRealEstate,
		Scope:             scopeValue,
		Members:           memberRows,
		NetCents:          netWorth.NetCents,
		AssetsCents:       netWorth.AssetsCents,
		LiabilitiesCents:  netWorth.LiabilitiesCents,
		Accounts:          make([]OverviewAccount, 0, len(scopedActive)),
		AssetClasses:      assetClasses,
		History:           history.Points,
		PendingCount:      len(pending) + len(purposeChanges),
		StaleAfterDays:    domain.DefaultStaleAfterDays,
		Empty:             len(scopedActive) == 0 && len(history.Points) == 0,
	}
	if len(history.Points) > 0 {
		out.AsOf = history.Points[len(history.Points)-1].AsOf
	}
	if len(history.Points) >= 2 {
		last := history.Points[len(history.Points)-1]
		current := last.ValueCents
		previous := history.Points[len(history.Points)-2].ValueCents
		change := current - previous
		out.ChangeCents = &change
		if previous != 0 {
			percent := float64(change) / float64(previous) * 100
			out.ChangePercent = &percent
		}
		comparable := last.ComparableChangeCents
		if comparable != nil {
			out.ComparableChangeCents = comparable
			if previous != 0 {
				percent := float64(*comparable) / float64(previous) * 100
				out.ComparableChangePercent = &percent
			}
		}
		out.OnboardingCents = last.OnboardingCents
		out.TransferCents = last.TransferCents
		if market := last.MarketChangeCents; market != nil {
			out.MarketChangeCents = market
			if previous != 0 {
				percent := float64(*market) / float64(previous) * 100
				out.MarketChangePercent = &percent
			}
		}
	}

	for _, account := range scopedActive {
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
			ValueCents:    value,
			SharePercent:  share,
			CashCents:     h.CashCents,
			Items:         items,
			TransferCents: h.TransferCents,
			SourceNote:    h.SourceNote,
			Plan:          plan,
			ParentID:      account.ParentID,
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

func (s *OverviewService) overviewMembers(ctx context.Context, members []domain.FamilyMember, active []domain.AccountSummary, includeRealEstate bool) ([]OverviewMember, error) {
	out := make([]OverviewMember, 0, len(members)+1)
	for _, member := range members {
		scope := domain.MemberScope{Member: member.Name}
		nw, err := s.svc.NetWorthInScope(ctx, "", includeRealEstate, scope)
		if err != nil {
			return nil, err
		}
		count := 0
		for _, account := range active {
			if scope.Matches(account.Owner) {
				count++
			}
		}
		out = append(out, OverviewMember{
			ID: member.ID, Name: member.Name, Scope: member.Name,
			NetCents: nw.NetCents, AssetsCents: nw.AssetsCents, LiabilitiesCents: nw.LiabilitiesCents,
			AccountCount: count,
		})
	}
	unowned := domain.MemberScope{Unowned: true}
	unownedCount := 0
	for _, account := range active {
		if unowned.Matches(account.Owner) {
			unownedCount++
		}
	}
	if unownedCount > 0 {
		nw, err := s.svc.NetWorthInScope(ctx, "", includeRealEstate, unowned)
		if err != nil {
			return nil, err
		}
		out = append(out, OverviewMember{
			Name: "未归属", Scope: domain.UnownedScope, Unowned: true,
			NetCents: nw.NetCents, AssetsCents: nw.AssetsCents, LiabilitiesCents: nw.LiabilitiesCents,
			AccountCount: unownedCount,
		})
	}
	return out, nil
}

func sumOverviewChildren(accounts []OverviewAccount) int64 {
	var total int64
	for _, account := range accounts {
		total += account.ValueCents
	}
	return total
}
