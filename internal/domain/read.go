package domain

import (
	"context"
	"sort"
)

type AccountSummary struct {
	Account
	LastSnapshotAsOf string `json:"last_snapshot_as_of,omitempty"`
}

func (s *Service) ListAccounts(ctx context.Context) ([]AccountSummary, error) {
	accounts, err := s.repo.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]Account, len(accounts))
	for _, account := range accounts {
		byID[account.ID] = account
	}
	for i := range accounts {
		if accounts[i].ParentID == "" {
			continue
		}
		accounts[i].Owner = byID[accounts[i].ParentID].Owner
		accounts[i].Classification = byID[accounts[i].ParentID].Classification
	}
	dates, err := s.repo.LastConfirmedDates(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AccountSummary, len(accounts))
	for i, a := range accounts {
		out[i] = AccountSummary{Account: a, LastSnapshotAsOf: dates[a.ID]}
	}
	return out, nil
}

type Holdings struct {
	AccountID  string `json:"account_id"`
	Name       string `json:"name"`
	AsOf       string `json:"as_of"`
	CashCents  *int64 `json:"cash_cents"`
	TotalCents int64  `json:"total_cents"`
	Items      []Item `json:"items"`
	// TransferCents is the explicit 转入/转出 recorded on the latest snapshot,
	// so lists can mark an account whose balance moved because of a transfer.
	TransferCents int64 `json:"transfer_cents,omitempty"`
	// SourceNote is the latest snapshot's source note, which names the
	// counterpart account for an internal transfer.
	SourceNote string `json:"source_note,omitempty"`
}

func (s *Service) Holdings(ctx context.Context, accountID string) ([]Holdings, error) {
	return s.HoldingsInScope(ctx, accountID, MemberScope{})
}

func (s *Service) HoldingsInScope(ctx context.Context, accountID string, scope MemberScope) ([]Holdings, error) {
	accounts, err := s.repo.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	byID := map[string]Account{}
	for _, a := range accounts {
		byID[a.ID] = a
	}
	if accountID != "" {
		if _, err := s.repo.GetAccount(ctx, accountID); err != nil {
			return nil, err
		}
	}
	snaps, err := s.currentBalances(ctx, accountID, "")
	if err != nil {
		return nil, err
	}
	out := make([]Holdings, 0, len(snaps))
	for _, sn := range snaps {
		a := byID[sn.AccountID]
		if !accountMatchesScope(a, byID, scope) {
			continue
		}
		out = append(out, Holdings{
			AccountID:     sn.AccountID,
			Name:          a.Name,
			AsOf:          sn.AsOf,
			CashCents:     sn.CashCents,
			TotalCents:    sn.TotalCents(),
			Items:         sn.Items,
			TransferCents: sn.TransferCents,
			SourceNote:    sn.SourceNote,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

type AccountValue struct {
	AccountID  string      `json:"account_id"`
	Name       string      `json:"name"`
	Type       AccountType `json:"type"`
	ValueCents int64       `json:"value_cents"`
}

type TypeTotal struct {
	Type             AccountType `json:"type"`
	AssetsCents      int64       `json:"assets_cents"`
	LiabilitiesCents int64       `json:"liabilities_cents"`
	NetCents         int64       `json:"net_cents"`
}

type NetWorth struct {
	AsOf             string         `json:"as_of,omitempty"`
	AssetsCents      int64          `json:"assets_cents"`
	LiabilitiesCents int64          `json:"liabilities_cents"`
	NetCents         int64          `json:"net_cents"`
	ByType           []TypeTotal    `json:"by_type"`
	ByAccount        []AccountValue `json:"by_account"`
}

func (s *Service) NetWorth(ctx context.Context, asOf string) (*NetWorth, error) {
	return s.NetWorthIncludingRealEstate(ctx, asOf, true)
}

func (s *Service) NetWorthIncludingRealEstate(ctx context.Context, asOf string, include bool) (*NetWorth, error) {
	return s.NetWorthInScope(ctx, asOf, include, MemberScope{})
}

func (s *Service) NetWorthInScope(ctx context.Context, asOf string, include bool, scope MemberScope) (*NetWorth, error) {
	if asOf != "" {
		if err := validDate(asOf); err != nil {
			return nil, err
		}
	}
	accounts, err := s.repo.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	snaps, err := s.currentBalances(ctx, "", asOf)
	if err != nil {
		return nil, err
	}
	return calculateNetWorth(asOf, accounts, snaps, include, scope), nil
}

func includedAccounts(accounts []Account, includeRealEstate bool, scope MemberScope) map[string]Account {
	byID := make(map[string]Account, len(accounts))
	for _, a := range accounts {
		byID[a.ID] = a
	}
	included := make(map[string]Account, len(accounts))
	for _, a := range accounts {
		parent := byID[a.ParentID]
		if a.Archived || parent.Archived || !includeRealEstate && (a.Classification == ClassificationRealEstate || parent.Classification == ClassificationRealEstate) {
			continue
		}
		if !accountMatchesScope(a, byID, scope) {
			continue
		}
		included[a.ID] = a
	}
	return included
}

func calculateNetWorth(asOf string, accounts []Account, snaps []*Snapshot, includeRealEstate bool, scope MemberScope) *NetWorth {
	byID := includedAccounts(accounts, includeRealEstate, scope)
	out := &NetWorth{AsOf: asOf, ByType: []TypeTotal{}, ByAccount: []AccountValue{}}
	typeTotals := map[AccountType]*TypeTotal{}
	for _, sn := range snaps {
		a, ok := byID[sn.AccountID]
		if !ok {
			continue
		}
		value := sn.TotalCents()
		out.ByAccount = append(out.ByAccount, AccountValue{
			AccountID: a.ID, Name: a.Name, Type: a.Type, ValueCents: value,
		})
		total := typeTotals[a.Type]
		if total == nil {
			total = &TypeTotal{Type: a.Type}
			typeTotals[a.Type] = total
		}
		if a.Type == AccountLiability {
			out.LiabilitiesCents += -value
			total.LiabilitiesCents += -value
		} else {
			out.AssetsCents += value
			total.AssetsCents += value
		}
	}
	out.NetCents = out.AssetsCents - out.LiabilitiesCents
	order := []AccountType{AccountCash, AccountFund, AccountStock, AccountMixed, AccountLiability, AccountOther}
	for _, t := range order {
		if total := typeTotals[t]; total != nil {
			total.NetCents = total.AssetsCents - total.LiabilitiesCents
			out.ByType = append(out.ByType, *total)
		}
	}
	sort.Slice(out.ByAccount, func(i, j int) bool { return out.ByAccount[i].Name < out.ByAccount[j].Name })
	return out
}

type HistoryPoint struct {
	AsOf       string `json:"as_of"`
	ValueCents int64  `json:"value_cents"`
	// OnboardingCents is the value that accounts first observed on this date
	// brought in. Scheduled loan balances never count, because a plan exists
	// from its anchor date and did not enter the portfolio here.
	OnboardingCents int64 `json:"onboarding_cents,omitempty"`
	// ComparableChangeCents is ValueCents minus the previous dated point minus
	// OnboardingCents, so a newly added account no longer reads as growth. It
	// is absent on the first dated point, where there is no previous date.
	ComparableChangeCents *int64 `json:"comparable_change_cents,omitempty"`
	// TransferCents is the explicit 转入/转出 recorded by this date's snapshots:
	// positive for money moved into an account, negative for money moved out.
	// An account that first appears on this date contributes 0, because its
	// whole value already counts as onboarding.
	TransferCents int64 `json:"transfer_cents,omitempty"`
	// MarketChangeCents is ComparableChangeCents without TransferCents, i.e.
	// the part of the move that is market movement rather than money in or out.
	// It is absent on the first dated point for the same reason.
	MarketChangeCents *int64 `json:"market_change_cents,omitempty"`
}

type History struct {
	AccountID string         `json:"account_id,omitempty"`
	Points    []HistoryPoint `json:"points"`
}

func (s *Service) History(ctx context.Context, accountID, from, to string) (*History, error) {
	return s.HistoryIncludingRealEstate(ctx, accountID, from, to, true)
}

func (s *Service) HistoryIncludingRealEstate(ctx context.Context, accountID, from, to string, include bool) (*History, error) {
	return s.HistoryInScope(ctx, accountID, from, to, include, MemberScope{})
}

func (s *Service) HistoryInScope(ctx context.Context, accountID, from, to string, include bool, scope MemberScope) (*History, error) {
	if from != "" {
		if err := validDate(from); err != nil {
			return nil, err
		}
	}
	if to != "" {
		if err := validDate(to); err != nil {
			return nil, err
		}
	}
	snaps, err := s.balanceHistory(ctx, accountID, to)
	if err != nil {
		return nil, err
	}
	accounts, err := s.repo.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	included := includedAccounts(accounts, include, scope)
	out := &History{AccountID: accountID, Points: []HistoryPoint{}}
	last := map[string]int64{}
	seen := map[string]bool{}
	var total int64
	var current, previous *HistoryPoint
	flush := func() {
		if current == nil {
			return
		}
		// The earliest date in the whole stream has nothing to compare against;
		// a from filter keeps comparing with the date before it.
		if previous != nil {
			change := current.ValueCents - previous.ValueCents - current.OnboardingCents
			current.ComparableChangeCents = &change
			market := change - current.TransferCents
			current.MarketChangeCents = &market
		}
		previous = current
		if current.AsOf >= from {
			out.Points = append(out.Points, *current)
		}
		current = nil
	}
	for _, sn := range snaps {
		if accountID == "" || scope.restricted() {
			if _, ok := included[sn.AccountID]; !ok {
				continue
			}
		}
		value := sn.TotalCents()
		total += value - last[sn.AccountID]
		last[sn.AccountID] = value
		// An account counts as onboarded on the first date it appears in the
		// stream, even before from, so a filtered window never reports it twice.
		first := !seen[sn.AccountID]
		seen[sn.AccountID] = true
		if current == nil || current.AsOf != sn.AsOf {
			flush()
			current = &HistoryPoint{AsOf: sn.AsOf, ValueCents: total}
		} else {
			current.ValueCents = total
		}
		if first && sn.Source != SourceLoan {
			// A first-seen account's whole value is onboarding, so its transfer
			// must not be subtracted again from the same point.
			current.OnboardingCents += value
		} else if sn.Source != SourceLoan {
			current.TransferCents += sn.TransferCents
		}
	}
	flush()
	return out, nil
}

func (s *Service) Pending(ctx context.Context) ([]*Snapshot, error) {
	return s.repo.ListPending(ctx)
}

type PendingReview struct {
	SnapshotID  string `json:"snapshot_id"`
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
	AsOf        string `json:"as_of"`
	Source      Source `json:"source"`
	// TransferCents is the pending snapshot's explicit 转入/转出, so the
	// desktop review card can show it before it is confirmed.
	TransferCents int64     `json:"transfer_cents,omitempty"`
	SourceNote    string    `json:"source_note,omitempty"`
	Diff          Diff      `json:"diff"`
	Anomalies     []Anomaly `json:"anomalies"`
}

// With review enabled, ordinary pending snapshots are handled by the submitting agent.
// After disabling it, all outstanding submissions are accessible on the desktop.
func (s *Service) PendingReview(ctx context.Context) ([]PendingReview, error) {
	accounts, err := s.repo.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	byID := map[string]Account{}
	for _, account := range accounts {
		byID[account.ID] = account
	}
	pending, err := s.repo.ListPending(ctx)
	if err != nil {
		return nil, err
	}
	prefs, err := s.repo.Preferences(ctx)
	if err != nil {
		return nil, err
	}
	out := []PendingReview{}
	for _, snapshot := range pending {
		account := byID[snapshot.AccountID]
		prev, err := s.repo.LastConfirmedBefore(ctx, snapshot.AccountID, snapshot.AsOf)
		if err != nil {
			return nil, err
		}
		anomalies := StructuredAnomalies(prev, snapshot, &account, s.threshold)
		if prefs.ConfirmLargeChanges && len(anomalies) == 0 {
			continue
		}
		out = append(out, PendingReview{
			SnapshotID:    snapshot.ID,
			AccountID:     snapshot.AccountID,
			AccountName:   account.Name,
			AsOf:          snapshot.AsOf,
			Source:        snapshot.Source,
			TransferCents: snapshot.TransferCents,
			SourceNote:    snapshot.SourceNote,
			Diff:          ComputeDiff(prev, snapshot),
			Anomalies:     anomalies,
		})
	}
	return out, nil
}
