package domain

import (
	"context"
	"sort"
	"time"
)

// A plan contributes balances on its start date, payment dates and prepayment dates.
// They are read-time values and never become pending or undoable snapshots.
type planBalances struct {
	start  string
	points []HistoryPoint
}

func scheduledBalances(start string, principal int64, periods []LoanPeriod, prepays []LoanPrepayment, through string) planBalances {
	changes := map[string]int64{start: 0}
	for _, p := range periods {
		if p.Date <= through {
			changes[p.Date] += p.PrincipalCents
		}
	}
	for _, p := range prepays {
		if p.Date <= through {
			changes[p.Date] += min(p.AmountCents, principal-changes[p.Date])
		}
	}
	dates := make([]string, 0, len(changes))
	for date := range changes {
		if date <= through {
			dates = append(dates, date)
		}
	}
	sort.Strings(dates)
	out := planBalances{start: start}
	for _, date := range dates {
		principal = max(0, principal-changes[date])
		out.points = append(out.points, HistoryPoint{AsOf: date, ValueCents: -principal})
	}
	return out
}

func (s *Service) loanBalances(ctx context.Context, accountID, through string) (map[string]planBalances, error) {
	terms, err := s.repo.ListLoans(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]planBalances{}
	for _, t := range terms {
		if accountID != "" && accountID != t.AccountID {
			continue
		}
		periods, err := LoanSchedule(t)
		if err != nil {
			return nil, err
		}
		out[t.AccountID] = scheduledBalances(t.AnchorDate, t.AnchorPrincipalCents, periods, nil, through)
	}
	histories, err := s.repo.ListLoanHistories(ctx)
	if err != nil {
		return nil, err
	}
	for _, h := range histories {
		if accountID != "" && accountID != h.AccountID {
			continue
		}
		periods, err := LoanHistorySchedule(h)
		if err != nil {
			return nil, err
		}
		start := h.DisbursementDate
		if start == "" {
			start = min(h.CreatedAt.In(time.Local).Format("2006-01-02"), h.FirstPaymentDate)
		}
		out[h.AccountID] = scheduledBalances(start, h.OriginalPrincipalCents, periods, h.Prepayments, through)
	}
	return out, nil
}

func plannedSnapshot(id string, p HistoryPoint) *Snapshot {
	return &Snapshot{AccountID: id, AsOf: p.AsOf, CashCents: &p.ValueCents, Source: SourceLoan, Items: []Item{}}
}

func (s *Service) balanceHistory(ctx context.Context, accountID, asOf string) ([]*Snapshot, error) {
	through := asOf
	if through == "" {
		through = s.today()
	}
	plans, err := s.loanBalances(ctx, accountID, through)
	if err != nil {
		return nil, err
	}
	raw, err := s.repo.ListConfirmed(ctx, accountID, "", asOf)
	if err != nil {
		return nil, err
	}
	var out []*Snapshot
	for id, plan := range plans {
		for _, p := range plan.points {
			out = append(out, plannedSnapshot(id, p))
		}
	}
	for _, sn := range raw {
		if plan, ok := plans[sn.AccountID]; ok && (sn.AsOf > through || sn.Source == SourceLoan && sn.AsOf >= plan.start) {
			continue
		}
		out = append(out, sn)
	}
	// Manual observations follow plan events on the same date.
	sort.SliceStable(out, func(i, j int) bool { return out[i].AsOf < out[j].AsOf })
	return out, nil
}

// A confirmed observation on or after the latest plan event wins until the next event.
func (s *Service) currentBalances(ctx context.Context, accountID, asOf string) ([]*Snapshot, error) {
	through := asOf
	if through == "" {
		through = s.today()
	}
	plans, err := s.loanBalances(ctx, accountID, through)
	if err != nil {
		return nil, err
	}

	var raw []*Snapshot
	if accountID == "" {
		raw, err = s.repo.LatestConfirmedPerAccount(ctx, asOf)
	} else {
		var sn *Snapshot
		sn, err = s.repo.LastConfirmedBefore(ctx, accountID, asOf)
		if sn != nil {
			raw = append(raw, sn)
		}
	}
	if err != nil {
		return nil, err
	}
	latest := map[string]*Snapshot{}
	for _, sn := range raw {
		latest[sn.AccountID] = sn
	}
	for id, plan := range plans {
		sn := latest[id]
		if sn != nil && sn.AsOf > through {
			sn, err = s.repo.LastConfirmedBefore(ctx, id, through)
			if err != nil {
				return nil, err
			}
			latest[id] = sn
		}
		if len(plan.points) == 0 {
			continue
		}
		point := plan.points[len(plan.points)-1]
		effective := plannedSnapshot(id, point)
		if sn != nil && sn.AsOf >= point.AsOf {
			if sn.Source != SourceLoan {
				continue
			}
			// An obsolete generated snapshot can hide a later manual observation after a plan edit.
			observations, err := s.repo.ListConfirmed(ctx, id, point.AsOf, through)
			if err != nil {
				return nil, err
			}
			for _, observation := range observations {
				if observation.Source != SourceLoan {
					effective = observation
				}
			}
		}
		latest[id] = effective
	}
	out := make([]*Snapshot, 0, len(latest))
	for _, sn := range latest {
		if sn != nil {
			out = append(out, sn)
		}
	}
	return out, nil
}
