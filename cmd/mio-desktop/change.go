package main

import (
	"context"
	"strings"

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

func (s *ChangeService) Explain(from, to string, includeRealEstate bool, member string) (*domain.ChangeExplanation, error) {
	member = strings.TrimSpace(member)
	scope := domain.MemberScope{Member: member}
	if member == domain.UnownedScope {
		scope = domain.MemberScope{Unowned: true}
	}
	return s.svc.ExplainChangeInScope(context.Background(), from, to, !includeRealEstate, scope)
}
