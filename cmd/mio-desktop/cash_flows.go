package main

import (
	"context"

	"github.com/curiselven/mio-money/internal/domain"
)

// CashFlowService exposes family cash flow records to the desktop 收支 page.
// Reads return the summary and the detail list in one payload so the page
// never renders mismatched totals.
type CashFlowService struct {
	svc *domain.Service
}

func NewCashFlowService(svc *domain.Service) *CashFlowService {
	return &CashFlowService{svc: svc}
}

// CashFlowFilter is the page's filter state. Empty fields mean no filter.
type CashFlowFilter struct {
	FromMonth string `json:"from_month,omitempty"`
	ToMonth   string `json:"to_month,omitempty"`
	Member    string `json:"member,omitempty"`
	Direction string `json:"direction,omitempty"`
	Category  string `json:"category,omitempty"`
}

type CashFlowFormInput struct {
	ID          string `json:"id,omitempty"`
	Month       string `json:"month"`
	OccurredOn  string `json:"occurred_on,omitempty"`
	Member      string `json:"member"`
	Direction   string `json:"direction"`
	Category    string `json:"category"`
	AmountCents int64  `json:"amount_cents"`
	Note        string `json:"note,omitempty"`
	ExternalID  string `json:"external_id,omitempty"`
}

func (f CashFlowFormInput) domainInput() domain.CashFlowInput {
	return domain.CashFlowInput{
		Month: f.Month, OccurredOn: f.OccurredOn, Member: f.Member,
		Direction: f.Direction, Category: f.Category, AmountCents: f.AmountCents, Note: f.Note,
		ExternalID: f.ExternalID,
	}
}

// CashFlowImportInput is one bill-import batch from the desktop page. The
// browser chunks large files into batches of at most 500 rows.
type CashFlowImportInput struct {
	Source string              `json:"source"`
	Items  []CashFlowFormInput `json:"items"`
}

// CashFlowImportResult reports what an import batch wrote and skipped.
type CashFlowImportResult struct {
	Imported   int `json:"imported"`
	Duplicates int `json:"duplicates"`
}

type CashFlowPage struct {
	Members []domain.FamilyMember  `json:"members"`
	List    domain.CashFlowList    `json:"list"`
	Summary domain.CashFlowSummary `json:"summary"`
}

func (s *CashFlowService) query(filter CashFlowFilter) domain.CashFlowQuery {
	return domain.CashFlowQuery{
		FromMonth: filter.FromMonth, ToMonth: filter.ToMonth, Member: filter.Member,
		Direction: filter.Direction, Category: filter.Category,
	}
}

// Get returns the members for the filter, the detail list and the monthly
// summary for the current range in one call.
func (s *CashFlowService) Get(filter CashFlowFilter) (*CashFlowPage, error) {
	ctx := context.Background()
	members, err := s.svc.FamilyMembers(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.svc.ListCashFlows(ctx, s.query(filter))
	if err != nil {
		return nil, err
	}
	summary, err := s.svc.CashFlowSummary(ctx, s.query(filter), domain.CashFlowGroupMonth)
	if err != nil {
		return nil, err
	}
	return &CashFlowPage{Members: members, List: *list, Summary: *summary}, nil
}

// Save creates a record when ID is empty and updates it otherwise. The page
// reloads Get after a save so totals and the detail list stay in step.
func (s *CashFlowService) Save(in CashFlowFormInput) (*domain.CashFlow, error) {
	ctx := context.Background()
	if in.ID == "" {
		created, err := s.svc.SubmitCashFlows(ctx, domain.SubmitCashFlowsInput{
			Source: string(domain.SourceManual), Items: []domain.CashFlowInput{in.domainInput()},
		})
		if err != nil {
			return nil, err
		}
		return &created[0], nil
	}
	return s.svc.UpdateCashFlow(ctx, in.ID, in.domainInput())
}

func (s *CashFlowService) Delete(id string) error {
	return s.svc.DeleteCashFlow(context.Background(), id)
}

// Import writes one batch of parsed bill rows. Validation and duplicate
// skipping live in the domain service so the desktop and MCP rules stay
// identical; already imported rows are counted as duplicates instead of
// failing the batch.
func (s *CashFlowService) Import(in CashFlowImportInput) (*CashFlowImportResult, error) {
	items := make([]domain.CashFlowInput, len(in.Items))
	for i, item := range in.Items {
		items[i] = item.domainInput()
	}
	result, err := s.svc.ImportCashFlows(context.Background(), domain.SubmitCashFlowsInput{
		Source: in.Source, Items: items,
	})
	if err != nil {
		return nil, err
	}
	return &CashFlowImportResult{Imported: len(result.Imported), Duplicates: result.Duplicates}, nil
}
