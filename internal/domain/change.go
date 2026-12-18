package domain

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"sort"
)

// Change statuses describe how a holding moved between the two snapshots.
const (
	ChangePriced   = "priced"
	ChangeNew      = "new"
	ChangeCleared  = "cleared"
	ChangeUnpriced = "unpriced"
)

const changeEstimateNote = "按前后两次已确认快照估算；份额变化按期末价格视为净买入/卖出，价格影响为差额。"

// ChangeLine explains one holding between two snapshots. A priced line splits
// the value change into an estimated flow and an estimated price effect.
type ChangeLine struct {
	Name                      string `json:"name"`
	Code                      string `json:"code,omitempty"`
	FromQuantity              string `json:"from_quantity,omitempty"`
	ToQuantity                string `json:"to_quantity,omitempty"`
	FromValueCents            int64  `json:"from_value_cents"`
	ToValueCents              int64  `json:"to_value_cents"`
	ChangeCents               int64  `json:"change_cents"`
	EstimatedFlowCents        *int64 `json:"estimated_flow_cents,omitempty"`
	EstimatedPriceEffectCents *int64 `json:"estimated_price_effect_cents,omitempty"`
	Status                    string `json:"status"`
}

// AccountChange explains one account between two snapshots.
type AccountChange struct {
	AccountID           string       `json:"account_id"`
	Name                string       `json:"name"`
	Type                AccountType  `json:"type"`
	FromTotalCents      int64        `json:"from_total_cents"`
	ToTotalCents        int64        `json:"to_total_cents"`
	ChangeCents         int64        `json:"change_cents"`
	CashChangeCents     int64        `json:"cash_change_cents"`
	HoldingsChangeCents int64        `json:"holdings_change_cents"`
	Onboarded           bool         `json:"onboarded,omitempty"`
	Items               []ChangeLine `json:"items"`
}

// ChangeExplanation explains why net worth differs between two dates.
type ChangeExplanation struct {
	From         string `json:"from"`
	To           string `json:"to"`
	FromNetCents int64  `json:"from_net_cents"`
	ToNetCents   int64  `json:"to_net_cents"`
	ChangeCents  int64  `json:"change_cents"`
	// OnboardingCents is the value of accounts with no balance on From that
	// first appear on To, excluding scheduled loan balances.
	OnboardingCents int64 `json:"onboarding_cents,omitempty"`
	// ComparableChangeCents is ChangeCents without OnboardingCents.
	ComparableChangeCents int64           `json:"comparable_change_cents"`
	Accounts              []AccountChange `json:"accounts"`
	Note                  string          `json:"note"`
}

// ExplainChange compares the effective balances on two dates, using the same
// confirmed snapshots and scheduled loan balances as get_net_worth.
func (s *Service) ExplainChange(ctx context.Context, from, to string, excludeRealEstate bool) (*ChangeExplanation, error) {
	return s.ExplainChangeInScope(ctx, from, to, excludeRealEstate, MemberScope{})
}

func (s *Service) ExplainChangeInScope(ctx context.Context, from, to string, excludeRealEstate bool, scope MemberScope) (*ChangeExplanation, error) {
	if from == "" {
		return nil, errors.New("from is required (YYYY-MM-DD)")
	}
	if err := validDate(from); err != nil {
		return nil, fmt.Errorf("from: %w", err)
	}
	if to == "" {
		to = s.today()
	}
	if err := validDate(to); err != nil {
		return nil, fmt.Errorf("to: %w", err)
	}
	if from > to {
		return nil, errors.New("from must not be after to")
	}

	accounts, err := s.repo.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	included := includedAccounts(accounts, !excludeRealEstate, scope)
	fromSnaps, err := s.currentBalances(ctx, "", from)
	if err != nil {
		return nil, err
	}
	toSnaps, err := s.currentBalances(ctx, "", to)
	if err != nil {
		return nil, err
	}

	fromByID := includedSnapshots(fromSnaps, included)
	toByID := includedSnapshots(toSnaps, included)
	out := &ChangeExplanation{From: from, To: to, Accounts: []AccountChange{}, Note: changeEstimateNote}
	for _, sn := range fromByID {
		out.FromNetCents += sn.TotalCents()
	}
	for _, sn := range toByID {
		out.ToNetCents += sn.TotalCents()
	}
	out.ChangeCents = out.ToNetCents - out.FromNetCents

	ids := make([]string, 0, len(fromByID)+len(toByID))
	for id := range fromByID {
		ids = append(ids, id)
	}
	for id := range toByID {
		if _, ok := fromByID[id]; !ok {
			ids = append(ids, id)
		}
	}
	onboarded := map[string]bool{}
	for _, id := range ids {
		if _, ok := fromByID[id]; ok {
			continue
		}
		if to := toByID[id]; to != nil && to.Source != SourceLoan {
			onboarded[id] = true
			out.OnboardingCents += to.TotalCents()
		}
	}
	out.ComparableChangeCents = out.ChangeCents - out.OnboardingCents
	for _, id := range ids {
		change := changeForAccount(included[id], fromByID[id], toByID[id])
		change.Onboarded = onboarded[id]
		// An account with no movement and no detail carries no explanation.
		if change.ChangeCents == 0 && change.CashChangeCents == 0 && len(change.Items) == 0 {
			continue
		}
		out.Accounts = append(out.Accounts, change)
	}
	sort.Slice(out.Accounts, func(i, j int) bool {
		left, right := absCents(out.Accounts[i].ChangeCents), absCents(out.Accounts[j].ChangeCents)
		if left != right {
			return left > right
		}
		if out.Accounts[i].Name != out.Accounts[j].Name {
			return out.Accounts[i].Name < out.Accounts[j].Name
		}
		return out.Accounts[i].AccountID < out.Accounts[j].AccountID
	})
	return out, nil
}

func includedSnapshots(snaps []*Snapshot, included map[string]Account) map[string]*Snapshot {
	out := make(map[string]*Snapshot, len(snaps))
	for _, sn := range snaps {
		if _, ok := included[sn.AccountID]; ok {
			out[sn.AccountID] = sn
		}
	}
	return out
}

func changeForAccount(account Account, from, to *Snapshot) AccountChange {
	fromTotal, toTotal := totalCents(from), totalCents(to)
	fromCash, toCash := cashCents(from), cashCents(to)
	change := toTotal - fromTotal
	cashChange := toCash - fromCash
	out := AccountChange{
		AccountID:           account.ID,
		Name:                account.Name,
		Type:                account.Type,
		FromTotalCents:      fromTotal,
		ToTotalCents:        toTotal,
		ChangeCents:         change,
		CashChangeCents:     cashChange,
		HoldingsChangeCents: change - cashChange,
		Items:               changeLines(from, to),
	}
	sort.Slice(out.Items, func(i, j int) bool {
		left, right := absCents(out.Items[i].ChangeCents), absCents(out.Items[j].ChangeCents)
		if left != right {
			return left > right
		}
		if out.Items[i].Name != out.Items[j].Name {
			return out.Items[i].Name < out.Items[j].Name
		}
		return out.Items[i].Code < out.Items[j].Code
	})
	return out
}

// changeLines aligns the holdings like ComputeDiff does. Matched lines keep the
// new name and code; a holding that did not move is left out because it explains
// nothing. Every other line is priced, new, cleared or unpriced.
func changeLines(from, to *Snapshot) []ChangeLine {
	var oldItems, newItems []Item
	if from != nil {
		oldItems = from.Items
	}
	if to != nil {
		newItems = to.Items
	}
	match, used := align(oldItems, newItems)
	lines := make([]ChangeLine, 0, len(newItems)+len(oldItems))
	for i, n := range newItems {
		if match[i] < 0 {
			flow, price := n.MarketValueCents, int64(0)
			lines = append(lines, ChangeLine{
				Name: n.Name, Code: n.Code, ToQuantity: n.Quantity,
				ToValueCents: n.MarketValueCents, ChangeCents: n.MarketValueCents,
				EstimatedFlowCents: &flow, EstimatedPriceEffectCents: &price,
				Status: ChangeNew,
			})
			continue
		}
		o := oldItems[match[i]]
		change := n.MarketValueCents - o.MarketValueCents
		if change == 0 {
			continue
		}
		line := ChangeLine{
			Name: n.Name, Code: n.Code,
			FromQuantity: o.Quantity, ToQuantity: n.Quantity,
			FromValueCents: o.MarketValueCents, ToValueCents: n.MarketValueCents,
			ChangeCents: change,
			Status:      ChangeUnpriced,
		}
		fromQty, okFrom := new(big.Rat).SetString(o.Quantity)
		toQty, okTo := new(big.Rat).SetString(n.Quantity)
		fromPositive := okFrom && fromQty.Sign() > 0
		toPositive := okTo && toQty.Sign() > 0
		switch {
		case fromPositive && quantityIsZero(n.Quantity):
			// Matched by code or name, then explicitly closed at the end date.
			flow, effect := change, int64(0)
			line.EstimatedFlowCents = &flow
			line.EstimatedPriceEffectCents = &effect
			line.Status = ChangeCleared
		case toPositive && quantityIsZero(o.Quantity):
			// Matched by code or name from an explicit zero at the start date.
			flow, effect := change, int64(0)
			line.EstimatedFlowCents = &flow
			line.EstimatedPriceEffectCents = &effect
			line.Status = ChangeNew
		case fromPositive && toPositive:
			priceTo := new(big.Rat).Quo(new(big.Rat).SetInt64(n.MarketValueCents), toQty)
			flow := roundRatCents(new(big.Rat).Mul(new(big.Rat).Sub(toQty, fromQty), priceTo))
			effect := change - flow
			line.EstimatedFlowCents = &flow
			line.EstimatedPriceEffectCents = &effect
			line.Status = ChangePriced
		}
		lines = append(lines, line)
	}
	for j, o := range oldItems {
		if used[j] {
			continue
		}
		flow, price := -o.MarketValueCents, int64(0)
		lines = append(lines, ChangeLine{
			Name: o.Name, Code: o.Code, FromQuantity: o.Quantity,
			FromValueCents: o.MarketValueCents, ChangeCents: -o.MarketValueCents,
			EstimatedFlowCents: &flow, EstimatedPriceEffectCents: &price,
			Status: ChangeCleared,
		})
	}
	return lines
}

func totalCents(sn *Snapshot) int64 {
	if sn == nil {
		return 0
	}
	return sn.TotalCents()
}

// A missing cash balance means unknown and counts as zero, like TotalCents.
func cashCents(sn *Snapshot) int64 {
	if sn == nil || sn.CashCents == nil {
		return 0
	}
	return *sn.CashCents
}

func absCents(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
