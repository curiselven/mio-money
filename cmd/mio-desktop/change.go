package main

import (
	"context"

	"github.com/curiselven/mio-money/internal/domain"
)

// ChangeService explains why net worth moved between two dates for the
// desktop dialog. It is read-only and follows the same scope as the overview.
type ChangeService struct {
	svc *domain.Service
}

func NewChangeService(svc *domain.Service) *ChangeService {
	return &ChangeService{svc: svc}
}

func (s *ChangeService) Explain(from, to string, includeRealEstate bool) (*domain.ChangeExplanation, error) {
	return s.svc.ExplainChange(context.Background(), from, to, !includeRealEstate)
}
