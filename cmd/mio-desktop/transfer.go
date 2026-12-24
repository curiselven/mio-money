package main

import (
	"context"

	"github.com/curiselven/mio-money/internal/domain"
)

// TransferService exposes internal transfers to the desktop UI. One call
// writes both sides as snapshots; net worth cancels out.
type TransferService struct {
	svc *domain.Service
}

func NewTransferService(svc *domain.Service) *TransferService {
	return &TransferService{svc: svc}
}

func (s *TransferService) Create(fromAccountID, toAccountID string, amountCents int64, asOf, note string) (*domain.Transfer, error) {
	return s.svc.CreateTransfer(context.Background(), domain.CreateTransferInput{
		FromAccountID: fromAccountID,
		ToAccountID:   toAccountID,
		AmountCents:   amountCents,
		AsOf:          asOf,
		Note:          note,
	})
}

func (s *TransferService) List(limit int) ([]domain.Transfer, error) {
	return s.svc.ListTransfers(context.Background(), limit)
}

func (s *TransferService) Undo(transferID string) (*domain.Transfer, error) {
	return s.svc.UndoTransfer(context.Background(), transferID)
}
