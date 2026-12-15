package main

import (
	"context"

	"github.com/curiselven/mio-money/internal/domain"
)

// PlanService exposes 长赢 plan accounts to the desktop page. Mutations return
// the affected plan account's live progress so the page can re-render one
// payload.
type PlanService struct {
	svc *domain.Service
}

func NewPlanService(svc *domain.Service) *PlanService {
	return &PlanService{svc: svc}
}

func (s *PlanService) Plans() ([]domain.PlanProgress, error) {
	return s.svc.Plans(context.Background())
}

func (s *PlanService) Candidates() ([]domain.PlanHoldingCandidate, error) {
	return s.svc.PlanHoldingCandidates(context.Background())
}

// IndexBoard returns every index used by the plan mappings with its latest
// stored quote and the owner's 长赢 份, for the read-only 指数 page.
func (s *PlanService) IndexBoard() (*domain.IndexBoard, error) {
	return s.svc.IndexBoard(context.Background())
}

// SetAccount marks or unmarks an existing account as a 长赢 plan account.
// Unmarking removes its targets, manual 份 and external links.
func (s *PlanService) SetAccount(accountID string, enabled bool, baseUnits string, unitCents int64) (*domain.PlanProgress, error) {
	if !enabled {
		return s.svc.SetPlanAccount(context.Background(), accountID, false, nil, nil)
	}
	return s.svc.SetPlanAccount(context.Background(), accountID, true, &baseUnits, &unitCents)
}

// SetTarget upserts one fund's E-大 target inside a plan account.
func (s *PlanService) SetTarget(accountID, code, name, targetUnits string) (*domain.PlanProgress, error) {
	return s.svc.SetPlanTargets(context.Background(), domain.SetPlanTargetsInput{
		PlanID: accountID,
		Items:  []domain.PlanTarget{{Code: code, Name: name, TargetUnits: targetUnits}},
	})
}

func (s *PlanService) SetUnits(accountID, code, units, note string) (*domain.PlanProgress, error) {
	return s.svc.SetPlanUnits(context.Background(), accountID, code, units, note)
}

// SetCategory assigns the global category of one fund code. Category 0 clears
// it so the fund shows as 未分类.
func (s *PlanService) SetCategory(code string, category int) (*domain.FundCategory, error) {
	return s.svc.SetFundCategory(context.Background(), code, category)
}

// SetIndex assigns the global tracked index of one fund code. An empty name
// clears it so the fund shows as 无指数.
func (s *PlanService) SetIndex(code, indexName string) (*domain.FundIndex, error) {
	return s.svc.SetFundIndex(context.Background(), code, indexName)
}

// Link adds or updates an external holding link. Empty units uses the cost or
// market-value suggestion on the first link.
func (s *PlanService) Link(planAccountID, planCode, accountID, code, units string) (*domain.PlanProgress, error) {
	return s.svc.LinkPlanHolding(context.Background(), accountID, code, planAccountID, planCode, units)
}

func (s *PlanService) SetLinkUnits(planAccountID, planCode, accountID, code, units string) (*domain.PlanProgress, error) {
	return s.svc.SetPlanHoldingUnits(context.Background(), accountID, code, planAccountID, planCode, units)
}

func (s *PlanService) Unlink(planAccountID, planCode, accountID, code string) (*domain.PlanProgress, error) {
	return s.svc.UnlinkPlanHolding(context.Background(), accountID, code, planAccountID, planCode)
}
