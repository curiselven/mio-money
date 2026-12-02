package main

import (
	"context"

	"github.com/curiselven/mio-money/internal/domain"
)

type PurposeService struct {
	svc *domain.Service
}

type PurposeView struct {
	Purposes []domain.PurposeProgress `json:"purposes"`
	Accounts []domain.AccountSummary  `json:"accounts"`
}

func (s *PurposeService) Get() (*PurposeView, error) {
	ctx := context.Background()
	purposes, err := s.svc.PurposeProgress(ctx, "")
	if err != nil {
		return nil, err
	}
	accounts, err := s.svc.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	return &PurposeView{Purposes: purposes, Accounts: accounts}, nil
}

func (s *PurposeService) Submit(in domain.PurposeChangeInput) (*domain.PurposeChange, error) {
	return s.svc.SubmitPurposeChange(context.Background(), in)
}

func (s *PurposeService) Pending() ([]domain.PurposeChange, error) {
	return s.svc.PendingPurposeChanges(context.Background())
}

func (s *PurposeService) Confirm(id string) error {
	_, err := s.svc.ConfirmPurposeChange(context.Background(), id)
	return err
}

func (s *PurposeService) Reject(id, reason string) error {
	_, err := s.svc.RejectPurposeChange(context.Background(), id, reason)
	return err
}
