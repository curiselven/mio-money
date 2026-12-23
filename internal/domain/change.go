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

const changeEstimateNote = "按前后两次已确认快照估算；份额变化按期末价格视为净买入/卖出，价格影响为差额。显式记录的转入/转出已从涨跌中剔除。"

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
	// TransferCents is the account's explicit 转入/转出 spread over this line in
	// proportion to its change. It is absent when the snapshot recorded none.
	TransferCents int64 `json:"transfer_cents,omitempty"`
	// MarketChangeCents is ChangeCents without TransferCents: the part that is
	// price movement rather than money moved in or out.
	MarketChangeCents int64  `json:"market_change_cents"`
	Status            string `json:"status"`
}

// AccountChange explains one account between two snapshots.
type AccountChange struct {
	AccountID           string      `json:"account_id"`
	Name                string      `json:"name"`
	Type                AccountType `json:"type"`
	FromTotalCents      int64       `json:"from_total_cents"`
	ToTotalCents        int64       `json:"to_total_cents"`
	ChangeCents         int64       `json:"change_cents"`
	CashChangeCents     int64       `json:"cash_change_cents"`
	HoldingsChangeCents int64       `json:"holdings_change_cents"`
	// TransferCents is the 转入/转出 recorded by confirmed snapshots in
	// (from, to]. An onboarded account reports 0 because its whole value
	// already counts as onboarding.
	TransferCents int64 `json:"transfer_cents,omitempty"`
	// MarketChangeCents is ChangeCents without TransferCents.
	MarketChangeCents int64        `json:"market_change_cents"`
	Onboarded         bool         `json:"onboarded,omitempty"`
	Items             []ChangeLine `json:"items"`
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
	// ComparableChangeCents is ChangeCents without OnboardingCents. It still
	// includes any recorded 转入/转出.
	ComparableChangeCents int64 `json:"comparable_change_cents"`
	// TransferCents is the 转入/转出 recorded in the range, already included in
	// ComparableChangeCents. A negative value means money left the portfolio.
	TransferCents int64 `json:"transfer_cents"`
	// MarketChangeCents is ComparableChangeCents without TransferCents.
	MarketChangeCents int64           `json:"market_change_cents"`
	Accounts          []AccountChange `json:"accounts"`
	Note              string          `json:"note"`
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
		// An onboarded account's whole value already counts as onboarding, so
		// its transfer must not be subtracted a second time.
		transfer := int64(0)
		if !onboarded[id] {
			transfer, err = s.repo.TransferCentsSince(ctx, id, from, to)
			if err != nil {
				return nil, err
			}
		}
		change := changeForAccount(included[id], fromByID[id], toByID[id], transfer)
		change.Onboarded = onboarded[id]
		out.TransferCents += change.TransferCents
		// An account with no movement and no detail carries no explanation,
		// unless it only recorded a transfer in the range.
		if change.ChangeCents == 0 && change.CashChangeCents == 0 && change.TransferCents == 0 && len(change.Items) == 0 {
			continue
		}
		out.Accounts = append(out.Accounts, change)
	}
	out.MarketChangeCents = out.ComparableChangeCents - out.TransferCents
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

func changeForAccount(account Account, from, to *Snapshot, transfer int64) AccountChange {
	fromTotal, toTotal := totalCents(from), totalCents(to)
	fromCash, toCash := cashCents(from), cashCents(to)
	change := toTotal - fromTotal
	cashChange := toCash - fromCash
	items := changeLines(from, to)
	sort.Slice(items, func(i, j int) bool {
		left, right := absCents(items[i].ChangeCents), absCents(items[j].ChangeCents)
		if left != right {
			return left > right
		}
		if items[i].Name != items[j].Name {
			return items[i].Name < items[j].Name
		}
		return items[i].Code < items[j].Code
	})
	allocateTransfer(items, transfer)
	return AccountChange{
		AccountID:           account.ID,
		Name:                account.Name,
		Type:                account.Type,
		FromTotalCents:      fromTotal,
		ToTotalCents:        toTotal,
		ChangeCents:         change,
		CashChangeCents:     cashChange,
		HoldingsChangeCents: change - cashChange,
		TransferCents:       transfer,
		MarketChangeCents:   change - transfer,
		Items:               items,
	}
}

// allocateTransfer spreads the account's explicit 转入/转出 over its change
// lines in proportion to each line's change, then puts the rounding residual on
// the largest line so the line transfers add up to the account transfer exactly.
// With no lines there is nothing to spread: the account-level transfer still
// carries the amount and every line keeps its full change as market movement.
func allocateTransfer(lines []ChangeLine, transfer int64) {
	if transfer == 0 || len(lines) == 0 {
		for i := range lines {
			lines[i].MarketChangeCents = lines[i].ChangeCents
		}
		return
	}
	var total int64
	for _, line := range lines {
		total += line.ChangeCents
	}
	if total == 0 {
		// The lines cancel out, so there is no ratio to split by. Put the whole
		// transfer on the largest line (first on a tie, as the caller sorted
		// them) so line transfers still add up to the account transfer.
		lines[0].TransferCents = transfer
		for i := range lines {
			lines[i].MarketChangeCents = lines[i].ChangeCents - lines[i].TransferCents
		}
		return
	}
	var allocated int64
	largest := 0
	for i := range lines {
		share := new(big.Rat).SetFrac64(lines[i].ChangeCents, total)
		part := roundRatCents(new(big.Rat).Mul(new(big.Rat).SetInt64(transfer), share))
		lines[i].TransferCents = part
		allocated += part
		if absCents(lines[i].ChangeCents) > absCents(lines[largest].ChangeCents) {
			largest = i
		}
	}
	lines[largest].TransferCents += transfer - allocated
	for i := range lines {
		lines[i].MarketChangeCents = lines[i].ChangeCents - lines[i].TransferCents
	}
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
