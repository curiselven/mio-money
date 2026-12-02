package main

import (
	"context"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
)

type LoanService struct {
	svc *domain.Service
}

func NewLoanService(svc *domain.Service) *LoanService {
	return &LoanService{svc: svc}
}

type LoanFormInput struct {
	AccountID            string          `json:"account_id"`
	AnchorDate           string          `json:"anchor_date"`
	AnchorPrincipalCents int64           `json:"anchor_principal_cents"`
	AnnualRate           string          `json:"annual_rate"`
	Method               string          `json:"method"`
	DayCount             domain.DayCount `json:"day_count,omitempty"`
	PaymentDay           int             `json:"payment_day"`
	RemainingPeriods     int             `json:"remaining_periods"`
}

func (in LoanFormInput) domainInput() domain.SetLoanTermsInput {
	return domain.SetLoanTermsInput{
		AccountID:            in.AccountID,
		AnchorDate:           in.AnchorDate,
		AnchorPrincipalCents: in.AnchorPrincipalCents,
		AnnualRate:           in.AnnualRate,
		Method:               domain.LoanMethod(in.Method),
		DayCount:             in.DayCount,
		PaymentDay:           in.PaymentDay,
		RemainingPeriods:     in.RemainingPeriods,
	}
}

// Preview validates the form and returns the numbers without touching storage.
func (s *LoanService) Preview(in LoanFormInput) (*domain.LoanPreview, error) {
	return domain.PreviewLoan(domain.LoanTerms{
		AnchorDate:           in.AnchorDate,
		AnchorPrincipalCents: in.AnchorPrincipalCents,
		AnnualRate:           in.AnnualRate,
		Method:               domain.LoanMethod(in.Method),
		DayCount:             in.DayCount,
		PaymentDay:           in.PaymentDay,
		RemainingPeriods:     in.RemainingPeriods,
	})
}

// Save uses the same domain path as MCP set_loan_terms, marks the audit entry
// as desktop, then syncs this account so the overview updates immediately.
func (s *LoanService) Save(in LoanFormInput) (*domain.LoanTerms, error) {
	ctx := context.Background()
	terms := in.domainInput()
	terms.Origin = "desktop"
	saved, err := s.svc.SetLoanTerms(ctx, terms)
	if err != nil {
		return nil, err
	}
	today := time.Now().Format("2006-01-02")
	if _, err := s.svc.SyncLoans(ctx, today, in.AccountID); err != nil {
		return nil, err
	}
	return saved, nil
}

type LoanHistoryFormInput struct {
	AccountID              string                  `json:"account_id"`
	OriginalPrincipalCents int64                   `json:"original_principal_cents"`
	DisbursementDate       string                  `json:"disbursement_date,omitempty"`
	FirstPaymentDate       string                  `json:"first_payment_date"`
	TotalPeriods           int                     `json:"total_periods"`
	Method                 string                  `json:"method"`
	DayCount               domain.DayCount         `json:"day_count,omitempty"`
	InitialAnnualRate      string                  `json:"initial_annual_rate"`
	RateChanges            []domain.LoanRateChange `json:"rate_changes"`
	Prepayments            []domain.LoanPrepayment `json:"prepayments"`
}

func (in LoanHistoryFormInput) history() domain.LoanHistory {
	return domain.LoanHistory{
		AccountID:              in.AccountID,
		OriginalPrincipalCents: in.OriginalPrincipalCents,
		DisbursementDate:       in.DisbursementDate,
		FirstPaymentDate:       in.FirstPaymentDate,
		TotalPeriods:           in.TotalPeriods,
		Method:                 domain.LoanMethod(in.Method),
		DayCount:               in.DayCount,
		InitialAnnualRate:      in.InitialAnnualRate,
		RateChanges:            in.RateChanges,
		Prepayments:            in.Prepayments,
	}
}

func (in LoanHistoryFormInput) domainInput(origin string) domain.SetLoanHistoryInput {
	history := in.history()
	return domain.SetLoanHistoryInput{
		AccountID:              history.AccountID,
		OriginalPrincipalCents: history.OriginalPrincipalCents,
		DisbursementDate:       history.DisbursementDate,
		FirstPaymentDate:       history.FirstPaymentDate,
		TotalPeriods:           history.TotalPeriods,
		Method:                 history.Method,
		DayCount:               history.DayCount,
		InitialAnnualRate:      history.InitialAnnualRate,
		RateChanges:            history.RateChanges,
		Prepayments:            history.Prepayments,
		Origin:                 origin,
	}
}

type LoanHistoryPreview struct {
	*domain.LoanHistoryView
	InterestSavedCents int64 `json:"interest_saved_cents"`
	PeriodsSaved       int   `json:"periods_saved"`
}

// PreviewHistory compares the full schedules so savings include interest already paid.
func (s *LoanService) PreviewHistory(in LoanHistoryFormInput) (*LoanHistoryPreview, error) {
	history := in.history()
	view, err := domain.LoanHistoryAt(history, time.Now().Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	preview := &LoanHistoryPreview{LoanHistoryView: view}
	if len(history.Prepayments) == 0 {
		return preview, nil
	}
	history.Prepayments = nil
	baseline, err := domain.LoanHistorySchedule(history)
	if err != nil {
		return nil, err
	}
	var baselineInterest int64
	for _, period := range baseline {
		baselineInterest += period.InterestCents
	}
	preview.InterestSavedCents = baselineInterest - (view.PaidInterestCents + view.RemainingInterestCents)
	preview.PeriodsSaved = len(baseline) - len(view.Periods)
	return preview, nil
}

// SaveHistory replaces the account's plan and syncs its snapshots.
func (s *LoanService) SaveHistory(in LoanHistoryFormInput) (*domain.LoanHistory, error) {
	ctx := context.Background()
	history, err := s.svc.SetLoanHistory(ctx, in.domainInput("desktop"))
	if err != nil {
		return nil, err
	}
	today := time.Now().Format("2006-01-02")
	if _, err := s.svc.SyncLoans(ctx, today, in.AccountID); err != nil {
		return nil, err
	}
	return history, nil
}

type LoanReconcileInput struct {
	Plan    LoanHistoryFormInput      `json:"plan"`
	Samples []domain.BankPeriodSample `json:"samples"`
}

// Reconcile runs the wizard on the form's current (possibly unsaved) plan.
func (s *LoanService) Reconcile(in LoanReconcileInput) (*domain.ReconcileResult, error) {
	history := in.Plan.history()
	if _, err := domain.LoanHistorySchedule(history); err != nil {
		return nil, err
	}
	result := domain.ReconcileLoanHistory(history, in.Samples)
	return &result, nil
}
