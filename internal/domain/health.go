package domain

import (
	"context"
	"fmt"
	"time"
)

const DefaultStaleAfterDays = 30

const (
	DataHealthFresh   = "fresh"
	DataHealthStale   = "stale"
	DataHealthMissing = "missing"
)

type DataHealthAccount struct {
	AccountID        string `json:"account_id"`
	Name             string `json:"name"`
	LastSnapshotAsOf string `json:"last_snapshot_as_of,omitempty"`
	DaysSince        *int   `json:"days_since,omitempty"`
	Status           string `json:"status"`
}

type DataHealth struct {
	AsOf                  string              `json:"as_of"`
	StaleAfterDays        int                 `json:"stale_after_days"`
	Accounts              []DataHealthAccount `json:"accounts"`
	StaleCount            int                 `json:"stale_count"`
	MissingCount          int                 `json:"missing_count"`
	PendingSnapshots      int                 `json:"pending_snapshots"`
	PendingPurposeChanges int                 `json:"pending_purpose_changes"`
}

// DataHealth reports how old each active account's latest confirmed data is.
// An account's effective date is the latest date among itself and its
// children, because balances roll up the tree.
func (s *Service) DataHealth(ctx context.Context, staleAfterDays int, asOf string) (*DataHealth, error) {
	if staleAfterDays == 0 {
		staleAfterDays = DefaultStaleAfterDays
	}
	if staleAfterDays < 1 || staleAfterDays > 3650 {
		return nil, fmt.Errorf("stale_after_days 必须在 1 到 3650 之间")
	}
	if asOf == "" {
		asOf = s.today()
	} else if err := validDate(asOf); err != nil {
		return nil, fmt.Errorf("as_of: %w", err)
	}
	accounts, err := s.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}

	byID := make(map[string]AccountSummary, len(accounts))
	for _, account := range accounts {
		byID[account.ID] = account
	}
	included := make(map[string]bool, len(accounts))
	for _, account := range accounts {
		if account.Archived {
			continue
		}
		if parent, ok := byID[account.ParentID]; ok && parent.Archived {
			continue
		}
		included[account.ID] = true
	}
	children := make(map[string][]string, len(accounts))
	for _, account := range accounts {
		if account.ParentID != "" && included[account.ID] {
			children[account.ParentID] = append(children[account.ParentID], account.ID)
		}
	}

	out := &DataHealth{AsOf: asOf, StaleAfterDays: staleAfterDays, Accounts: []DataHealthAccount{}}
	for _, account := range accounts {
		if !included[account.ID] {
			continue
		}
		last := account.LastSnapshotAsOf
		for _, childID := range children[account.ID] {
			if byID[childID].LastSnapshotAsOf > last {
				last = byID[childID].LastSnapshotAsOf
			}
		}
		row := DataHealthAccount{AccountID: account.ID, Name: account.Name, LastSnapshotAsOf: last}
		if last == "" {
			row.Status = DataHealthMissing
			out.MissingCount++
		} else {
			from, err := time.Parse("2006-01-02", last)
			if err != nil {
				return nil, fmt.Errorf("account %s has invalid snapshot date %q", account.ID, last)
			}
			to, err := time.Parse("2006-01-02", asOf)
			if err != nil {
				return nil, err
			}
			days := int(to.Sub(from) / (24 * time.Hour))
			row.DaysSince = &days
			row.Status = DataHealthFresh
			if days > staleAfterDays {
				row.Status = DataHealthStale
				out.StaleCount++
			}
		}
		out.Accounts = append(out.Accounts, row)
	}

	pending, err := s.repo.ListPending(ctx)
	if err != nil {
		return nil, err
	}
	changes, err := s.repo.PendingPurposeChanges(ctx)
	if err != nil {
		return nil, err
	}
	out.PendingSnapshots = len(pending)
	out.PendingPurposeChanges = len(changes)
	return out, nil
}
