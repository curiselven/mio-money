package domain

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var ErrAnomaly = errors.New("anomaly")

var quantityPattern = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

type Repo interface {
	Preferences(context.Context) (Preferences, error)
	InsertSubmittedSnapshot(context.Context, *Snapshot, AuditEntry) error
	ListPurposes(context.Context) ([]Purpose, error)
	PurposeBalances(context.Context, string) ([]PurposeProgress, error)
	InsertPurposeChange(context.Context, *PurposeChange) error
	PendingPurposeChanges(context.Context) ([]PurposeChange, error)
	ResolvePurposeChange(context.Context, string, SnapshotStatus, string) (*PurposeChange, error)

	ListPlanAccounts(context.Context) ([]PlanAccount, error)
	GetPlanAccount(context.Context, string) (*PlanAccount, error)
	UpsertPlanAccount(context.Context, *PlanAccount) error
	DeletePlanAccount(context.Context, string) error
	ListPlanTargets(context.Context, string) ([]PlanTarget, error)
	GetPlanTarget(context.Context, string, string) (*PlanTarget, error)
	UpsertPlanTarget(context.Context, *PlanTarget) error
	ListPlanUnits(context.Context, string) ([]PlanUnit, error)
	GetPlanUnit(context.Context, string, string) (*PlanUnit, error)
	UpsertPlanUnit(context.Context, *PlanUnit) error
	ListPlanLinks(context.Context, string) ([]PlanHoldingLink, error)
	GetPlanLink(context.Context, string, string, string, string) (*PlanHoldingLink, error)
	UpsertPlanLink(context.Context, *PlanHoldingLink) error
	DeletePlanLink(context.Context, string, string, string, string) (bool, error)
	ListFundCategories(context.Context) ([]FundCategory, error)
	GetFundCategory(context.Context, string) (*FundCategory, error)
	UpsertFundCategory(context.Context, *FundCategory) error
	DeleteFundCategory(context.Context, string) (bool, error)
	ListFundIndexes(context.Context) ([]FundIndex, error)
	GetFundIndex(context.Context, string) (*FundIndex, error)
	UpsertFundIndex(context.Context, *FundIndex) error
	DeleteFundIndex(context.Context, string) (bool, error)
	ListIndexCodes(context.Context) ([]IndexCode, error)
	GetIndexCode(context.Context, string) (*IndexCode, error)
	UpsertIndexCode(context.Context, *IndexCode) error
	DeleteIndexCode(context.Context, string) (bool, error)
	UpsertIndexQuotes(context.Context, []IndexQuote) error
	LatestIndexQuotes(context.Context) ([]IndexQuote, error)
	ListIndexQuotes(context.Context, string) ([]IndexQuote, error)
	UpsertIndexDaily(context.Context, []IndexDaily) error
	ListIndexDaily(context.Context, string, string, string, int) ([]IndexDaily, error)
	IndexDailyWindow(context.Context) ([]IndexDailySeries, error)
	InsertCashFlows(context.Context, []CashFlow) error
	ListCashFlows(context.Context, CashFlowQuery) ([]CashFlow, error)
	GetCashFlow(context.Context, string) (*CashFlow, error)
	UpdateCashFlow(context.Context, *CashFlow) error
	DeleteCashFlow(context.Context, string) (bool, error)

	GetAccount(ctx context.Context, id string) (*Account, error)
	UpsertAccount(ctx context.Context, a *Account) error
	ListAccounts(ctx context.Context) ([]Account, error)
	LastConfirmedDates(ctx context.Context) (map[string]string, error)
	ListFamilyMembers(ctx context.Context) ([]FamilyMember, error)

	InsertSnapshot(ctx context.Context, s *Snapshot) error
	GetSnapshot(ctx context.Context, id string) (*Snapshot, error)
	TransitionSnapshot(ctx context.Context, id string, from, to SnapshotStatus, confirmedAt *time.Time) (bool, error)
	UndoSnapshotIfCurrent(ctx context.Context, accountID, snapshotID string) (bool, error)
	LastConfirmedBefore(ctx context.Context, accountID, date string) (*Snapshot, error)
	LastConfirmed(ctx context.Context, accountID string) (*Snapshot, error)
	LatestConfirmedPerAccount(ctx context.Context, asOf string) ([]*Snapshot, error)
	ListConfirmed(ctx context.Context, accountID, from, to string) ([]*Snapshot, error)
	ListPending(ctx context.Context) ([]*Snapshot, error)
	// TransferCentsSince sums the explicit transfer_cents of confirmed
	// snapshots with as_of in (after, to].
	TransferCentsSince(ctx context.Context, accountID, after, to string) (int64, error)

	AddAudit(ctx context.Context, e AuditEntry) error

	InsertTransfer(ctx context.Context, t *Transfer, fromSnapshot, toSnapshot *Snapshot, fromBaseID, toBaseID string, entries []AuditEntry) error
	InsertTransferWithRun(ctx context.Context, t *Transfer, fromSnapshot, toSnapshot *Snapshot, fromBaseID, toBaseID string, entries []AuditEntry, run *RecurringRun) error
	GetTransfer(ctx context.Context, id string) (*Transfer, error)
	ListTransfers(ctx context.Context, limit int) ([]Transfer, error)
	UndoTransfer(ctx context.Context, transferID, fromAccountID, fromSnapshotID, toAccountID, toSnapshotID string, at time.Time, entries []AuditEntry) (bool, error)
	UndoTransferWithRun(ctx context.Context, transferID, fromAccountID, fromSnapshotID, toAccountID, toSnapshotID string, at time.Time, entries []AuditEntry, runID string) (bool, error)

	CreateRecurringPlan(ctx context.Context, plan *RecurringPlan) error
	UpdateRecurringPlan(ctx context.Context, plan *RecurringPlan) error
	DeleteRecurringPlan(ctx context.Context, id string) (bool, error)
	GetRecurringPlan(ctx context.Context, id string) (*RecurringPlan, error)
	ListRecurringPlans(ctx context.Context) ([]RecurringPlan, error)
	GetRecurringRun(ctx context.Context, id string) (*RecurringRun, error)
	GetRecurringRunForMonth(ctx context.Context, planID, month string) (*RecurringRun, error)
	ListRecurringRuns(ctx context.Context, planID string, limit int) ([]RecurringRun, error)
	InsertRecurringRun(ctx context.Context, run *RecurringRun) error
	InsertRecurringSnapshot(ctx context.Context, sn *Snapshot, baseID string, entry AuditEntry, run *RecurringRun) error
	UndoRecurringDeposit(ctx context.Context, accountID, snapshotID, runID string, at time.Time, entry AuditEntry) (bool, error)

	GetLoan(ctx context.Context, accountID string) (*LoanTerms, error)
	ListLoans(ctx context.Context) ([]LoanTerms, error)
	UpsertLoan(ctx context.Context, t *LoanTerms) error
	DeleteLoan(ctx context.Context, accountID string) error
	GetLoanHistory(ctx context.Context, accountID string) (*LoanHistory, error)
	ListLoanHistories(ctx context.Context) ([]LoanHistory, error)
	UpsertLoanHistory(ctx context.Context, h *LoanHistory) error
	DeleteLoanHistory(ctx context.Context, accountID string) error
	HasSnapshotAt(ctx context.Context, accountID, asOf string) (bool, error)
	HasChildren(ctx context.Context, accountID string) (bool, error)
	HasAnySnapshot(ctx context.Context, accountID string) (bool, error)
}

type Service struct {
	repo      Repo
	threshold float64 // fraction, e.g. 0.2
	now       func() time.Time
}

func NewService(repo Repo, threshold float64) *Service {
	return &Service{repo: repo, threshold: threshold, now: time.Now}
}

func (s *Service) Preferences(ctx context.Context) (Preferences, error) {
	return s.repo.Preferences(ctx)
}

func (s *Service) Threshold() float64 { return s.threshold }

func validDate(v string) error {
	if _, err := time.Parse("2006-01-02", v); err != nil {
		return fmt.Errorf("%q is not a valid date (YYYY-MM-DD)", v)
	}
	return nil
}

type SubmitInput struct {
	AccountID  string
	AsOf       string
	Source     Source
	SourceNote string
	Currency   string
	CashCents  *int64
	// TransferCents is the external net amount moved into the account since
	// its previous snapshot: positive for money in, negative for money out.
	TransferCents int64
	Items         []Item
	AuditDetail   string
}

type SubmitResult struct {
	Message    string         `json:"message"`
	SnapshotID string         `json:"snapshot_id"`
	Status     SnapshotStatus `json:"status"`
	Diff       Diff           `json:"diff"`
	Anomalies  []string       `json:"anomalies"`
}

// Submit records a snapshot using the confirmation policy of its database.
func (s *Service) Submit(ctx context.Context, in SubmitInput) (*SubmitResult, error) {
	if in.AsOf == "" {
		return nil, errors.New("as_of is required (YYYY-MM-DD)")
	}
	if err := validDate(in.AsOf); err != nil {
		return nil, fmt.Errorf("as_of: %w", err)
	}
	source := in.Source
	if source == "" {
		source = SourceMCP
	}
	if source == SourceLoan || !source.Valid() {
		return nil, fmt.Errorf("source %q must be one of screenshot, mcp, statement, manual, efund_import", source)
	}
	account, err := s.writableAccount(ctx, in.AccountID, "写入")
	if err != nil {
		return nil, err
	}
	if children, err := s.repo.HasChildren(ctx, account.ID); err != nil {
		return nil, err
	} else if children {
		return nil, errors.New("该账户下有组合，快照必须写在具体组合上")
	}
	currency := strings.ToUpper(in.Currency)
	if currency == "" {
		currency = account.Currency
	}
	items, err := validateSnapshotItems(in.Items)
	if err != nil {
		return nil, err
	}

	prev, err := s.repo.LastConfirmedBefore(ctx, account.ID, in.AsOf)
	if err != nil {
		return nil, err
	}
	snapshot := &Snapshot{
		ID:            newID("snp"),
		AccountID:     account.ID,
		AsOf:          in.AsOf,
		Status:        StatusPending,
		Source:        source,
		SourceNote:    in.SourceNote,
		Currency:      currency,
		CashCents:     in.CashCents,
		TransferCents: in.TransferCents,
		Items:         items,
		CreatedAt:     s.now().UTC(),
	}
	prefs, err := s.repo.Preferences(ctx)
	if err != nil {
		return nil, err
	}
	message, action := "快照待确认", "submit"
	if !prefs.ConfirmLargeChanges {
		snapshot.Status = StatusConfirmed
		snapshot.ConfirmedAt = &snapshot.CreatedAt
		message, action = "快照已直接生效", "confirm_direct"
	}
	entry := AuditEntry{Action: action, AccountID: account.ID, SnapshotID: snapshot.ID, Detail: in.AuditDetail, CreatedAt: snapshot.CreatedAt}
	if err := s.repo.InsertSubmittedSnapshot(ctx, snapshot, entry); err != nil {
		return nil, err
	}
	return &SubmitResult{
		SnapshotID: snapshot.ID,
		Status:     snapshot.Status,
		Message:    message,
		Diff:       ComputeDiff(prev, snapshot),
		Anomalies:  Anomalies(prev, snapshot, account, s.threshold),
	}, nil
}

func validateSnapshotItems(in []Item) ([]Item, error) {
	items := make([]Item, len(in))
	for i, it := range in {
		if strings.TrimSpace(it.Name) == "" {
			return nil, fmt.Errorf("items[%d].name is required", i)
		}
		if it.Quantity != "" && !quantityPattern.MatchString(it.Quantity) {
			return nil, fmt.Errorf("items[%d].quantity %q must be a plain decimal string", i, it.Quantity)
		}
		items[i] = it
	}
	return items, nil
}

// Confirm makes a pending snapshot live. Any anomaly blocks it. Confirming an
// already confirmed snapshot succeeds with OutcomeAlreadyConfirmed.
func (s *Service) Confirm(ctx context.Context, snapshotID string) (*SnapshotActionResult, error) {
	return s.confirm(ctx, snapshotID, false)
}

// ApproveAnomalous makes a pending snapshot live from the desktop UI, bypassing
// anomaly rules but keeping every other Confirm check.
func (s *Service) ApproveAnomalous(ctx context.Context, snapshotID string) (*SnapshotActionResult, error) {
	return s.confirm(ctx, snapshotID, true)
}

func (s *Service) confirm(ctx context.Context, snapshotID string, allowAnomalies bool) (*SnapshotActionResult, error) {
	snapshot, err := s.repo.GetSnapshot(ctx, snapshotID)
	if err != nil {
		return nil, err
	}
	if snapshot.Status == StatusConfirmed {
		return &SnapshotActionResult{Snapshot: *snapshot, Outcome: OutcomeAlreadyConfirmed}, nil
	}
	if snapshot.Status != StatusPending {
		return nil, snapshotStateError(snapshot, "confirm")
	}
	account, err := s.writableAccount(ctx, snapshot.AccountID, "确认")
	if err != nil {
		return nil, err
	}
	prev, err := s.repo.LastConfirmedBefore(ctx, snapshot.AccountID, snapshot.AsOf)
	if err != nil {
		return nil, err
	}
	anomalies := StructuredAnomalies(prev, snapshot, account, s.threshold)
	if len(anomalies) > 0 && !allowAnomalies {
		return nil, fmt.Errorf("%w: %s", ErrAnomaly, strings.Join(anomalyMessages(anomalies), "；"))
	}
	now := s.now().UTC()
	ok, err := s.repo.TransitionSnapshot(ctx, snapshot.ID, StatusPending, StatusConfirmed, &now)
	if err != nil {
		return nil, err
	}
	if !ok {
		return s.confirmAfterLostRace(ctx, snapshotID)
	}
	snapshot.Status = StatusConfirmed
	snapshot.ConfirmedAt = &now
	action := "confirm"
	detail := ""
	if allowAnomalies && len(anomalies) > 0 {
		action = "confirm_override"
		detail = "桌面端放行：" + strings.Join(anomalyMessages(anomalies), "；")
	}
	if err := s.audit(ctx, action, snapshot, detail); err != nil {
		return nil, err
	}
	return &SnapshotActionResult{Snapshot: *snapshot, Outcome: OutcomeConfirmed}, nil
}

// confirmAfterLostRace resolves a snapshot another caller confirmed between
// our read and our write. The other caller owns the audit entry.
func (s *Service) confirmAfterLostRace(ctx context.Context, snapshotID string) (*SnapshotActionResult, error) {
	latest, err := s.repo.GetSnapshot(ctx, snapshotID)
	if err != nil {
		return nil, err
	}
	if latest.Status == StatusConfirmed {
		return &SnapshotActionResult{Snapshot: *latest, Outcome: OutcomeAlreadyConfirmed}, nil
	}
	return nil, snapshotStateError(latest, "confirm")
}

// Reject discards a pending snapshot. Rejecting an already rejected snapshot
// succeeds with OutcomeAlreadyRejected.
func (s *Service) Reject(ctx context.Context, snapshotID, reason string) (*SnapshotActionResult, error) {
	snapshot, err := s.repo.GetSnapshot(ctx, snapshotID)
	if err != nil {
		return nil, err
	}
	if snapshot.Status == StatusRejected {
		return &SnapshotActionResult{Snapshot: *snapshot, Outcome: OutcomeAlreadyRejected}, nil
	}
	if snapshot.Status != StatusPending {
		return nil, snapshotStateError(snapshot, "reject")
	}
	ok, err := s.repo.TransitionSnapshot(ctx, snapshot.ID, StatusPending, StatusRejected, nil)
	if err != nil {
		return nil, err
	}
	if !ok {
		latest, err := s.repo.GetSnapshot(ctx, snapshot.ID)
		if err != nil {
			return nil, err
		}
		if latest.Status == StatusRejected {
			return &SnapshotActionResult{Snapshot: *latest, Outcome: OutcomeAlreadyRejected}, nil
		}
		return nil, snapshotStateError(latest, "reject")
	}
	snapshot.Status = StatusRejected
	if err := s.audit(ctx, "reject", snapshot, reason); err != nil {
		return nil, err
	}
	return &SnapshotActionResult{Snapshot: *snapshot, Outcome: OutcomeRejected}, nil
}

// snapshotStateError names the snapshot's current state and the action the
// caller can take instead of the requested one.
func snapshotStateError(snapshot *Snapshot, action string) error {
	status := string(snapshot.Status)
	switch action {
	case "confirm":
		switch snapshot.Status {
		case StatusPending:
			return fmt.Errorf("snapshot %s is still pending. The confirm did not apply. Retry the confirm.", snapshot.ID)
		case StatusRejected:
			return fmt.Errorf("snapshot %s is %s. A rejected snapshot cannot be confirmed. Submit a new snapshot instead.", snapshot.ID, status)
		case StatusUndone:
			return fmt.Errorf("snapshot %s is %s. An undone snapshot cannot be confirmed. Submit a new snapshot instead.", snapshot.ID, status)
		}
	case "reject":
		switch snapshot.Status {
		case StatusPending:
			return fmt.Errorf("snapshot %s is still pending. The reject did not apply. Retry the reject.", snapshot.ID)
		case StatusConfirmed:
			return fmt.Errorf("snapshot %s is %s. A confirmed snapshot cannot be rejected. Use undo_snapshot to revert it.", snapshot.ID, status)
		case StatusUndone:
			return fmt.Errorf("snapshot %s is %s. An undone snapshot cannot be rejected. Submit a new snapshot if you need to record it again.", snapshot.ID, status)
		}
	}
	return fmt.Errorf("snapshot %s is %s and cannot be %s in its current state.", snapshot.ID, status, action)
}

// Undo reverts the account's most recently confirmed snapshot.
func (s *Service) Undo(ctx context.Context, accountID string) (*Snapshot, error) {
	snapshot, err := s.repo.LastConfirmed(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		return nil, fmt.Errorf("account %s has no confirmed snapshot to undo", accountID)
	}
	ok, err := s.repo.UndoSnapshotIfCurrent(ctx, accountID, snapshot.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("该快照不是账户当前最新的已确认快照，不能撤销")
	}
	snapshot.Status = StatusUndone
	if err := s.audit(ctx, "undo", snapshot, ""); err != nil {
		return nil, err
	}
	return snapshot, nil
}

// UndoSnapshot undoes one confirmed efund_import snapshot only when it is the
// account's current confirmed snapshot.
func (s *Service) UndoSnapshot(ctx context.Context, snapshotID string) (*Snapshot, error) {
	snapshot, err := s.repo.GetSnapshot(ctx, snapshotID)
	if err != nil {
		return nil, err
	}
	if snapshot.Source != SourceEfundImport {
		return nil, errors.New("只能撤销基金E账户导入生成的快照")
	}
	if snapshot.Status != StatusConfirmed {
		return nil, fmt.Errorf("快照当前状态是 %s，不能撤销", snapshot.Status)
	}
	latest, err := s.repo.LastConfirmed(ctx, snapshot.AccountID)
	if err != nil {
		return nil, err
	}
	if latest == nil || latest.ID != snapshotID {
		return nil, errors.New("该快照不是账户当前最新的已确认快照，不能撤销")
	}
	ok, err := s.repo.UndoSnapshotIfCurrent(ctx, snapshot.AccountID, snapshot.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("该快照不是账户当前最新的已确认快照，不能撤销")
	}
	snapshot.Status = StatusUndone
	if err := s.audit(ctx, "undo", snapshot, "按快照撤销基金E账户导入"); err != nil {
		return nil, err
	}
	return snapshot, nil
}

type UpsertAccountInput struct {
	Classification *string     `json:"classification,omitempty" jsonschema:"top-level account classification: real_estate for property or mortgage, credit_card for a card liability, empty string to clear"`
	ID             string      `json:"id,omitempty"`
	Name           string      `json:"name,omitempty"`
	Platform       string      `json:"platform,omitempty"`
	Type           AccountType `json:"type,omitempty"`
	Currency       string      `json:"currency,omitempty"`
	Owner          *string     `json:"owner,omitempty"`
	ParentID       string      `json:"parent_id,omitempty"`
	Archived       *bool       `json:"archived,omitempty"`
}

func (s *Service) UpsertAccount(ctx context.Context, in UpsertAccountInput) (*Account, error) {
	now := s.now().UTC()
	if in.ID == "" {
		name := strings.TrimSpace(in.Name)
		if name == "" {
			return nil, errors.New("name is required when creating an account")
		}
		purposeID := UnclassifiedID
		if in.ParentID != "" {
			parent, err := s.repo.GetAccount(ctx, in.ParentID)
			if err != nil {
				return nil, err
			}
			if parent.ParentID != "" {
				return nil, errors.New("只允许两级账户：组合下不能再建组合")
			}
			if parent.Archived {
				return nil, errors.New("上级账户已归档")
			}
			if parent.Type == AccountLiability {
				return nil, errors.New("负债账户不能作为上级账户")
			}
			has, err := s.repo.HasAnySnapshot(ctx, parent.ID)
			if err != nil {
				return nil, err
			}
			if has {
				return nil, errors.New("已有快照的账户不能作为上级账户")
			}
			in.Type = parent.Type
			in.Currency = parent.Currency
			purposeID = parent.PurposeID
			owner := parent.Owner
			in.Owner = &owner
			if in.Platform == "" {
				in.Platform = parent.Platform
			}
		}
		if !in.Type.Valid() {
			return nil, fmt.Errorf("type %q must be one of cash, fund, stock, mixed, liability, other", in.Type)
		}
		currency := strings.ToUpper(in.Currency)
		if currency == "" {
			currency = "CNY"
		}
		if in.Archived == nil || !*in.Archived {
			if err := s.ensureUniqueName(ctx, in.ParentID, name, ""); err != nil {
				return nil, err
			}
		}
		owner := ""
		if in.Owner != nil {
			owner = strings.TrimSpace(*in.Owner)
		}
		account := &Account{
			ID:              newID("acc"),
			PurposeID:       purposeID,
			InheritsPurpose: in.ParentID != "",
			Name:            name,
			Platform:        in.Platform,
			Type:            in.Type,
			Currency:        currency,
			Owner:           owner,
			ParentID:        in.ParentID,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if in.Archived != nil {
			account.Archived = *in.Archived
		}
		if err := setAccountClassification(account, in.Classification); err != nil {
			return nil, err
		}
		if err := s.repo.UpsertAccount(ctx, account); err != nil {
			return nil, err
		}
		return account, nil
	}

	account, err := s.repo.GetAccount(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	wasArchived := account.Archived
	wasName := account.Name
	cascade := false
	if in.Name != "" {
		name := strings.TrimSpace(in.Name)
		if name == "" {
			return nil, errors.New("名称不能为空")
		}
		account.Name = name
	}
	if in.Platform != "" {
		account.Platform = in.Platform
	}
	if account.ParentID != "" {
		// A portfolio always mirrors its parent; individual type/currency
		// changes are ignored, like owner changes.
		parent, err := s.repo.GetAccount(ctx, account.ParentID)
		if err != nil {
			return nil, err
		}
		if parent.Archived {
			return nil, errors.New("上级账户已归档，请先恢复后再修改组合")
		}
		account.Type = parent.Type
		account.Currency = parent.Currency
	} else {
		newType := account.Type
		if in.Type != "" {
			if !in.Type.Valid() {
				return nil, fmt.Errorf("type %q must be one of cash, fund, stock, mixed, liability, other", in.Type)
			}
			newType = in.Type
		}
		newCurrency := account.Currency
		if in.Currency != "" {
			newCurrency = strings.ToUpper(in.Currency)
		}
		typeChanged := newType != account.Type
		currencyChanged := newCurrency != account.Currency
		if typeChanged || currencyChanged {
			hasChildren, err := s.repo.HasChildren(ctx, account.ID)
			if err != nil {
				return nil, err
			}
			if hasChildren {
				if typeChanged && newType == AccountLiability {
					return nil, errors.New("负债账户不能作为上级账户")
				}
				if currencyChanged {
					if _, err := s.conflictingChildSnapshotCurrency(ctx, account.ID, newCurrency); err != nil {
						return nil, err
					}
				}
			}
			account.Type = newType
			account.Currency = newCurrency
			cascade = typeChanged || currencyChanged
		}
	}
	ownerChanged := in.Owner != nil && account.ParentID == ""
	if ownerChanged {
		account.Owner = strings.TrimSpace(*in.Owner)
	}
	if in.ParentID != "" && in.ParentID != account.ParentID {
		return nil, errors.New("不支持修改上级账户")
	}
	if in.Archived != nil {
		if *in.Archived && !account.Archived {
			hasChildren, err := s.repo.HasChildren(ctx, account.ID)
			if err != nil {
				return nil, err
			}
			if hasChildren {
				return nil, errors.New("有组合的账户不能归档")
			}
			hasSnapshots, err := s.repo.HasAnySnapshot(ctx, account.ID)
			if err != nil {
				return nil, err
			}
			if hasSnapshots {
				return nil, errors.New("有快照的账户不能归档")
			}
		}
		account.Archived = *in.Archived
	}
	nameChanged := in.Name != "" && account.Name != wasName
	if !account.Archived && (nameChanged || (wasArchived && in.Archived != nil && !*in.Archived)) {
		if err := s.ensureUniqueName(ctx, account.ParentID, account.Name, account.ID); err != nil {
			return nil, err
		}
	}
	account.UpdatedAt = now
	if err := setAccountClassification(account, in.Classification); err != nil {
		return nil, err
	}
	if err := s.repo.UpsertAccount(ctx, account); err != nil {
		return nil, err
	}
	if ownerChanged || cascade {
		accounts, err := s.repo.ListAccounts(ctx)
		if err != nil {
			return nil, err
		}
		for i := range accounts {
			if accounts[i].ParentID != account.ID {
				continue
			}
			if ownerChanged {
				accounts[i].Owner = account.Owner
			}
			if cascade {
				accounts[i].Type = account.Type
				accounts[i].Currency = account.Currency
			}
			accounts[i].UpdatedAt = now
			if err := s.repo.UpsertAccount(ctx, &accounts[i]); err != nil {
				return nil, err
			}
		}
	}
	return account, nil
}

func setAccountClassification(account *Account, classification *string) error {
	if classification != nil {
		account.Classification = *classification
	}
	switch account.Classification {
	case "":
		return nil
	case ClassificationRealEstate:
	case ClassificationCreditCard:
		if account.Type != AccountLiability {
			return errors.New("信用卡分类只适用于负债账户")
		}
	default:
		return errors.New("未知账户分类")
	}
	if account.ParentID != "" {
		return errors.New("组合分类跟随上级账户")
	}
	return nil
}

// writableAccount rejects writes to archived accounts and to portfolios whose
// parent account is archived.
func (s *Service) writableAccount(ctx context.Context, id, action string) (*Account, error) {
	account, err := s.repo.GetAccount(ctx, id)
	if err != nil {
		return nil, err
	}
	if account.Archived {
		return nil, fmt.Errorf("账户已归档，请先恢复后再%s", action)
	}
	if account.ParentID != "" {
		parent, err := s.repo.GetAccount(ctx, account.ParentID)
		if err != nil {
			return nil, err
		}
		if parent.Archived {
			return nil, fmt.Errorf("上级账户已归档，请先恢复后再%s", action)
		}
	}
	return account, nil
}

func (s *Service) ensureUniqueName(ctx context.Context, parentID, name, excludeID string) error {
	accounts, err := s.repo.ListAccounts(ctx)
	if err != nil {
		return err
	}
	trimmed := strings.TrimSpace(name)
	for _, account := range accounts {
		if account.ID == excludeID || account.Archived || account.ParentID != parentID {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(account.Name), trimmed) {
			if parentID == "" {
				return errors.New("同名账户已存在")
			}
			return errors.New("该账户下已有同名组合")
		}
	}
	return nil
}

func (s *Service) conflictingChildSnapshotCurrency(ctx context.Context, parentID, currency string) (*Snapshot, error) {
	accounts, err := s.repo.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	pending, err := s.repo.ListPending(ctx)
	if err != nil {
		return nil, err
	}
	for _, account := range accounts {
		if account.ParentID != parentID {
			continue
		}
		confirmed, err := s.repo.ListConfirmed(ctx, account.ID, "", "")
		if err != nil {
			return nil, err
		}
		for _, snapshot := range append(confirmed, pending...) {
			if snapshot.AccountID == account.ID && snapshot.Currency != currency {
				return snapshot, fmt.Errorf("组合「%s」已有 %s 币种的快照，不能把上级账户币种改为 %s", account.Name, snapshot.Currency, currency)
			}
		}
	}
	return nil, nil
}

func (s *Service) audit(ctx context.Context, action string, snapshot *Snapshot, detail string) error {
	return s.repo.AddAudit(ctx, AuditEntry{
		Action:     action,
		AccountID:  snapshot.AccountID,
		SnapshotID: snapshot.ID,
		Detail:     detail,
		CreatedAt:  s.now().UTC(),
	})
}

func newID(prefix string) string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return prefix + "_" + hex.EncodeToString(b)
}
