package main

import (
	"context"
	"log"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
)

// recurringSyncInterval is how often the desktop app checks due plans while it
// stays open. Startup runs the same check once before the window opens.
const recurringSyncInterval = 30 * time.Minute

// RecurringService exposes monthly recurring plans to the desktop UI. It uses
// the same domain rules as the MCP recurring tools.
type RecurringService struct {
	svc *domain.Service
}

func NewRecurringService(svc *domain.Service) *RecurringService {
	return &RecurringService{svc: svc}
}

type RecurringPlanFormInput struct {
	ID            string `json:"id,omitempty"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	FromAccountID string `json:"from_account_id,omitempty"`
	ToAccountID   string `json:"to_account_id"`
	AmountCents   int64  `json:"amount_cents"`
	DayOfMonth    int    `json:"day_of_month"`
	StartMonth    string `json:"start_month"`
	Note          string `json:"note,omitempty"`
}

func (s *RecurringService) List() ([]domain.RecurringPlan, error) {
	return s.svc.ListRecurringPlans(context.Background())
}

func (s *RecurringService) Runs(planID string, limit int) ([]domain.RecurringRun, error) {
	return s.svc.ListRecurringRuns(context.Background(), planID, limit)
}

// Save creates a plan when ID is empty and updates its editable rule fields
// otherwise. Kind and accounts are fixed after creation.
func (s *RecurringService) Save(in RecurringPlanFormInput) (*domain.RecurringPlan, error) {
	ctx := context.Background()
	if in.ID == "" {
		return s.svc.CreateRecurringPlan(ctx, domain.CreateRecurringPlanInput{
			Name:          in.Name,
			Kind:          domain.RecurringPlanKind(in.Kind),
			FromAccountID: in.FromAccountID,
			ToAccountID:   in.ToAccountID,
			AmountCents:   in.AmountCents,
			DayOfMonth:    in.DayOfMonth,
			StartMonth:    in.StartMonth,
			Note:          in.Note,
		})
	}
	return s.svc.UpdateRecurringPlan(ctx, domain.UpdateRecurringPlanInput{
		PlanID:      in.ID,
		Name:        &in.Name,
		AmountCents: &in.AmountCents,
		DayOfMonth:  &in.DayOfMonth,
		StartMonth:  &in.StartMonth,
		Note:        &in.Note,
	})
}

func (s *RecurringService) SetActive(id string, active bool) (*domain.RecurringPlan, error) {
	return s.svc.UpdateRecurringPlan(context.Background(), domain.UpdateRecurringPlanInput{
		PlanID: id,
		Active: &active,
	})
}

func (s *RecurringService) Delete(id string) error {
	return s.svc.DeleteRecurringPlan(context.Background(), id)
}

func (s *RecurringService) SkipMonth(planID, month string) (*domain.RecurringRun, error) {
	return s.svc.SkipRecurringMonth(context.Background(), planID, month)
}

func (s *RecurringService) UndoRun(runID string) (*domain.RecurringRun, error) {
	return s.svc.UndoRecurringRun(context.Background(), runID)
}

func recurringSyncNow(svc *domain.Service) (*domain.RecurringSyncResult, error) {
	return svc.SyncRecurringPlans(context.Background(), time.Now().Format("2006-01-02"))
}

// startRecurringSyncLoop checks due plans every interval until ctx is
// cancelled. Each tick uses the current local date, so a plan due after
// midnight is picked up on the next tick.
func startRecurringSyncLoop(ctx context.Context, interval time.Duration, svc *domain.Service) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			result, err := recurringSyncNow(svc)
			if err != nil {
				log.Printf("recurring sync: %v", err)
				continue
			}
			if result.Generated > 0 {
				log.Printf("recurring sync: wrote %d runs (%d pending)", result.Generated, result.Pending)
			}
		}
	}
}
