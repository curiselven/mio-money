package main

import (
	"context"

	"github.com/curiselven/mio-money/internal/domain"
)

// PlanService exposes investment plans to the desktop page. Mutations return
// the affected plan's live progress so the page can re-render one payload.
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

func (s *PlanService) Create(name, baseUnits string, unitCents int64) (*domain.PlanProgress, error) {
	return s.svc.CreatePlan(context.Background(), domain.PlanInput{
		Name: name, BaseUnits: baseUnits, UnitCents: &unitCents,
	})
}

func (s *PlanService) Update(id, name, baseUnits string, unitCents int64) (*domain.PlanProgress, error) {
	return s.svc.UpdatePlan(context.Background(), id, domain.PlanInput{
		Name: name, BaseUnits: baseUnits, UnitCents: &unitCents,
	})
}

func (s *PlanService) Delete(id string) error {
	return s.svc.DeletePlan(context.Background(), id)
}

func (s *PlanService) SaveItem(planID, itemID, code, name, targetUnits string) (*domain.PlanProgress, error) {
	return s.svc.SavePlanItem(context.Background(), planID, itemID, code, name, targetUnits)
}

func (s *PlanService) DeleteItem(itemID string) error {
	return s.svc.DeletePlanItem(context.Background(), itemID)
}

func (s *PlanService) SetUnits(itemID, units, note string) (*domain.PlanProgress, error) {
	return s.svc.SetPlanUnits(context.Background(), itemID, units, note)
}

// Link adds or updates an external holding link. Empty units uses the
// market-value suggestion on the first link.
func (s *PlanService) Link(itemID, accountID, units string) (*domain.PlanProgress, error) {
	return s.svc.LinkPlanHolding(context.Background(), itemID, accountID, units)
}

func (s *PlanService) SetLinkUnits(itemID, accountID, units string) (*domain.PlanProgress, error) {
	return s.svc.SetPlanHoldingUnits(context.Background(), itemID, accountID, units)
}

func (s *PlanService) Unlink(itemID, accountID string) error {
	return s.svc.UnlinkPlanHolding(context.Background(), itemID, accountID)
}
