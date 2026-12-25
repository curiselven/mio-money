package domain

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// RecurringPlanKind is what a monthly recurring plan writes.
type RecurringPlanKind string

const (
	PlanKindTransfer RecurringPlanKind = "transfer"
	PlanKindDeposit  RecurringPlanKind = "deposit"
)

// RecurringRunStatus is the state of one plan month. Generated runs derive
// pending/confirmed/undone/rejected/partial from the transfer or snapshot they
// point at; skipped/failed runs have no linked object and keep their stored
// status.
type RecurringRunStatus string

const (
	RunPending   RecurringRunStatus = "pending"
	RunConfirmed RecurringRunStatus = "confirmed"
	RunSkipped   RecurringRunStatus = "skipped"
	RunFailed    RecurringRunStatus = "failed"
	RunUndone    RecurringRunStatus = "undone"
	RunRejected  RecurringRunStatus = "rejected"
	RunPartial   RecurringRunStatus = "partial"
)

const (
	maxRecurringName   = 100
	maxRecurringNote   = 200
	maxRecurringMonths = 600
	minRecurringMonth  = "2000-01"
	maxRecurringMonth  = "2100-12"
)

var (
	ErrRecurringPlanNotFound = errors.New("周期计划不存在")
	ErrRecurringRunNotFound  = errors.New("周期执行记录不存在")
	// ErrRecurringRunExists means the plan already has a run for that month;
	// a concurrent sync or a duplicate request lost the unique(plan_id, month).
	ErrRecurringRunExists = errors.New("该周期计划当月已有执行记录")
)

var recurringMonthPattern = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// RecurringPlan is one monthly rule: on day_of_month from start_month onward,
// move amount_cents from from_account_id to to_account_id (transfer) or credit
// to_account_id (deposit). Active false pauses future months without touching
// what was already generated.
type RecurringPlan struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	Kind            RecurringPlanKind  `json:"kind"`
	FromAccountID   string             `json:"from_account_id,omitempty"`
	FromAccountName string             `json:"from_account_name,omitempty"`
	ToAccountID     string             `json:"to_account_id"`
	ToAccountName   string             `json:"to_account_name,omitempty"`
	AmountCents     int64              `json:"amount_cents"`
	DayOfMonth      int                `json:"day_of_month"`
	StartMonth      string             `json:"start_month"`
	Active          bool               `json:"active"`
	Note            string             `json:"note,omitempty"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
	LastRunStatus   RecurringRunStatus `json:"last_run_status,omitempty"`
	LastRunMonth    string             `json:"last_run_month,omitempty"`
	LastRunAsOf     string             `json:"last_run_as_of,omitempty"`
}

// RecurringRun is one generated or skipped month of a plan. PlanName, Kind and
// AmountCents are copied when the run is written so the history survives plan
// edits and deletion.
type RecurringRun struct {
	ID          string             `json:"id"`
	PlanID      string             `json:"plan_id"`
	PlanName    string             `json:"plan_name"`
	Kind        RecurringPlanKind  `json:"kind"`
	Month       string             `json:"month"`
	AsOf        string             `json:"as_of"`
	AmountCents int64              `json:"amount_cents"`
	Status      RecurringRunStatus `json:"status"`
	Reason      string             `json:"reason,omitempty"`
	TransferID  string             `json:"transfer_id,omitempty"`
	SnapshotID  string             `json:"snapshot_id,omitempty"`
	CreatedAt   time.Time          `json:"created_at"`
}

type CreateRecurringPlanInput struct {
	Name          string
	Kind          RecurringPlanKind
	FromAccountID string
	ToAccountID   string
	AmountCents   int64
	DayOfMonth    int
	StartMonth    string
	Note          string
}

type UpdateRecurringPlanInput struct {
	PlanID      string
	Name        *string
	AmountCents *int64
	DayOfMonth  *int
	StartMonth  *string
	Note        *string
	Active      *bool
}

// RecurringSyncItem reports one month handled by SyncRecurringPlans.
type RecurringSyncItem struct {
	PlanID      string             `json:"plan_id"`
	PlanName    string             `json:"plan_name"`
	Kind        RecurringPlanKind  `json:"kind"`
	Month       string             `json:"month"`
	AsOf        string             `json:"as_of"`
	AmountCents int64              `json:"amount_cents"`
	Status      RecurringRunStatus `json:"status"`
	Reason      string             `json:"reason,omitempty"`
	RunID       string             `json:"run_id,omitempty"`
	TransferID  string             `json:"transfer_id,omitempty"`
	SnapshotID  string             `json:"snapshot_id,omitempty"`
}

type RecurringSyncResult struct {
	AsOf      string              `json:"as_of"`
	Generated int                 `json:"generated"`
	Confirmed int                 `json:"confirmed"`
	Pending   int                 `json:"pending"`
	Skipped   int                 `json:"skipped"`
	Failed    int                 `json:"failed"`
	Items     []RecurringSyncItem `json:"items"`
}

func validRecurringMonth(v string) error {
	if !recurringMonthPattern.MatchString(v) || v < minRecurringMonth || v > maxRecurringMonth {
		return fmt.Errorf("月份 %q 格式应为 YYYY-MM（%s 到 %s）", v, minRecurringMonth, maxRecurringMonth)
	}
	return nil
}

func nextMonth(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return t.AddDate(0, 1, 0).Format("2006-01")
}

func recurringNote(prefix, name, note string) string {
	text := prefix + name
	if note != "" {
		text += " · " + note
	}
	return truncateRunes(text, maxTransferNote)
}

func truncateRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	runes := []rune(s)
	return string(runes[:limit])
}

// CreateRecurringPlan validates the rule and accounts, then stores the plan.
// It does not write any snapshot; SyncRecurringPlans does that on the due date.
func (s *Service) CreateRecurringPlan(ctx context.Context, in CreateRecurringPlanInput) (*RecurringPlan, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, errors.New("name 不能为空")
	}
	if utf8.RuneCountInString(name) > maxRecurringName {
		return nil, fmt.Errorf("名称最多 %d 字", maxRecurringName)
	}
	if in.Kind != PlanKindTransfer && in.Kind != PlanKindDeposit {
		return nil, errors.New("kind 必须是 transfer 或 deposit")
	}
	if in.AmountCents <= 0 {
		return nil, errors.New("金额必须为正数（整数分）")
	}
	if in.AmountCents > MaxTransferCents {
		return nil, fmt.Errorf("金额不能超过 %d（分）", int64(MaxTransferCents))
	}
	if in.DayOfMonth < 1 || in.DayOfMonth > 28 {
		return nil, errors.New("每月日必须在 1 到 28 之间")
	}
	startMonth := strings.TrimSpace(in.StartMonth)
	if startMonth == "" {
		startMonth = nextMonth(s.today()[:7])
	}
	if err := validRecurringMonth(startMonth); err != nil {
		return nil, fmt.Errorf("start_month: %w", err)
	}
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > maxRecurringNote {
		return nil, fmt.Errorf("备注最多 %d 字", maxRecurringNote)
	}
	fromID := strings.TrimSpace(in.FromAccountID)
	toID := strings.TrimSpace(in.ToAccountID)
	if toID == "" {
		return nil, errors.New("to_account_id is required")
	}
	if in.Kind == PlanKindTransfer {
		if fromID == "" {
			return nil, errors.New("from_account_id is required for transfer plans")
		}
		if fromID == toID {
			return nil, errors.New("转出账户和转入账户不能相同")
		}
		if _, err := s.transferAccount(ctx, fromID, "转出", "记录周期计划"); err != nil {
			return nil, err
		}
	} else if fromID != "" {
		return nil, errors.New("deposit 计划不需要 from_account_id")
	}
	if _, err := s.transferAccount(ctx, toID, "转入", "记录周期计划"); err != nil {
		return nil, err
	}
	now := s.now().UTC()
	plan := &RecurringPlan{
		ID:            newID("rpl"),
		Name:          name,
		Kind:          in.Kind,
		FromAccountID: fromID,
		ToAccountID:   toID,
		AmountCents:   in.AmountCents,
		DayOfMonth:    in.DayOfMonth,
		StartMonth:    startMonth,
		Active:        true,
		Note:          note,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if in.Kind == PlanKindDeposit {
		plan.FromAccountID = ""
	}
	if err := s.repo.CreateRecurringPlan(ctx, plan); err != nil {
		return nil, err
	}
	return s.GetRecurringPlan(ctx, plan.ID)
}

func (s *Service) GetRecurringPlan(ctx context.Context, id string) (*RecurringPlan, error) {
	plan, err := s.repo.GetRecurringPlan(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if err := s.attachLastRun(ctx, plan); err != nil {
		return nil, err
	}
	return plan, nil
}

func (s *Service) attachLastRun(ctx context.Context, plan *RecurringPlan) error {
	runs, err := s.repo.ListRecurringRuns(ctx, plan.ID, 1)
	if err != nil {
		return err
	}
	if len(runs) > 0 {
		plan.LastRunStatus = runs[0].Status
		plan.LastRunMonth = runs[0].Month
		plan.LastRunAsOf = runs[0].AsOf
	}
	return nil
}

// UpdateRecurringPlan edits the rule only. Months already generated keep their
// snapshots, transfers and runs; future unexecuted months use the new values.
func (s *Service) UpdateRecurringPlan(ctx context.Context, in UpdateRecurringPlanInput) (*RecurringPlan, error) {
	plan, err := s.repo.GetRecurringPlan(ctx, strings.TrimSpace(in.PlanID))
	if err != nil {
		return nil, err
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, errors.New("name 不能为空")
		}
		if utf8.RuneCountInString(name) > maxRecurringName {
			return nil, fmt.Errorf("名称最多 %d 字", maxRecurringName)
		}
		plan.Name = name
	}
	if in.AmountCents != nil {
		if *in.AmountCents <= 0 {
			return nil, errors.New("金额必须为正数（整数分）")
		}
		if *in.AmountCents > MaxTransferCents {
			return nil, fmt.Errorf("金额不能超过 %d（分）", int64(MaxTransferCents))
		}
		plan.AmountCents = *in.AmountCents
	}
	if in.DayOfMonth != nil {
		if *in.DayOfMonth < 1 || *in.DayOfMonth > 28 {
			return nil, errors.New("每月日必须在 1 到 28 之间")
		}
		plan.DayOfMonth = *in.DayOfMonth
	}
	if in.StartMonth != nil {
		startMonth := strings.TrimSpace(*in.StartMonth)
		if err := validRecurringMonth(startMonth); err != nil {
			return nil, fmt.Errorf("start_month: %w", err)
		}
		plan.StartMonth = startMonth
	}
	if in.Note != nil {
		note := strings.TrimSpace(*in.Note)
		if utf8.RuneCountInString(note) > maxRecurringNote {
			return nil, fmt.Errorf("备注最多 %d 字", maxRecurringNote)
		}
		plan.Note = note
	}
	if in.Active != nil {
		plan.Active = *in.Active
	}
	plan.UpdatedAt = s.now().UTC()
	if err := s.repo.UpdateRecurringPlan(ctx, plan); err != nil {
		return nil, err
	}
	return s.GetRecurringPlan(ctx, plan.ID)
}

// DeleteRecurringPlan removes only the rule. Historical runs, transfers and
// snapshots stay in place.
func (s *Service) DeleteRecurringPlan(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("plan_id is required")
	}
	deleted, err := s.repo.DeleteRecurringPlan(ctx, id)
	if err != nil {
		return err
	}
	if !deleted {
		return fmt.Errorf("%w: %s", ErrRecurringPlanNotFound, id)
	}
	return nil
}

// ListRecurringPlans returns every plan with account names and the newest run
// summary.
func (s *Service) ListRecurringPlans(ctx context.Context) ([]RecurringPlan, error) {
	plans, err := s.repo.ListRecurringPlans(ctx)
	if err != nil {
		return nil, err
	}
	runs, err := s.repo.ListRecurringRuns(ctx, "", 0)
	if err != nil {
		return nil, err
	}
	latest := map[string]RecurringRun{}
	for _, run := range runs {
		if _, ok := latest[run.PlanID]; !ok {
			latest[run.PlanID] = run
		}
	}
	if plans == nil {
		plans = []RecurringPlan{}
	}
	for i := range plans {
		if run, ok := latest[plans[i].ID]; ok {
			plans[i].LastRunStatus = run.Status
			plans[i].LastRunMonth = run.Month
			plans[i].LastRunAsOf = run.AsOf
		}
	}
	return plans, nil
}

// ListRecurringRuns returns runs newest month first. limit defaults to 20 and
// is capped at 100; planID empty lists every plan.
func (s *Service) ListRecurringRuns(ctx context.Context, planID string, limit int) ([]RecurringRun, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return s.repo.ListRecurringRuns(ctx, strings.TrimSpace(planID), limit)
}

// SyncRecurringPlans writes every due month that has no run yet. Months run
// oldest first and plans run by day of month inside each month, so same-day
// plans on one account cascade and later months build on earlier ones.
// Re-running is a no-op: any existing run (confirmed, pending, skipped,
// failed, undone or rejected) blocks that month.
func (s *Service) SyncRecurringPlans(ctx context.Context, today string) (*RecurringSyncResult, error) {
	if err := validDate(today); err != nil {
		return nil, fmt.Errorf("today: %w", err)
	}
	result := &RecurringSyncResult{AsOf: today, Items: []RecurringSyncItem{}}
	plans, err := s.repo.ListRecurringPlans(ctx)
	if err != nil {
		return nil, err
	}
	active := make([]RecurringPlan, 0, len(plans))
	minMonth := ""
	for _, plan := range plans {
		if !plan.Active {
			continue
		}
		active = append(active, plan)
		if minMonth == "" || plan.StartMonth < minMonth {
			minMonth = plan.StartMonth
		}
	}
	currentMonth := today[:7]
	if len(active) == 0 || minMonth == "" || minMonth > currentMonth {
		return result, nil
	}
	sort.SliceStable(active, func(i, j int) bool {
		if active[i].DayOfMonth != active[j].DayOfMonth {
			return active[i].DayOfMonth < active[j].DayOfMonth
		}
		if !active[i].CreatedAt.Equal(active[j].CreatedAt) {
			return active[i].CreatedAt.Before(active[j].CreatedAt)
		}
		return active[i].ID < active[j].ID
	})
	months := 0
	for month := minMonth; month <= currentMonth; month = nextMonth(month) {
		months++
		if months > maxRecurringMonths {
			break
		}
		for _, plan := range active {
			if plan.StartMonth > month {
				continue
			}
			due := fmt.Sprintf("%s-%02d", month, plan.DayOfMonth)
			if due > today {
				continue
			}
			existing, err := s.repo.GetRecurringRunForMonth(ctx, plan.ID, month)
			if err != nil {
				return nil, err
			}
			if existing != nil {
				continue
			}
			item, err := s.runRecurringPlanMonth(ctx, plan, month, due)
			if err != nil {
				return nil, err
			}
			if item == nil {
				continue
			}
			result.Items = append(result.Items, *item)
			switch item.Status {
			case RunConfirmed:
				result.Generated++
				result.Confirmed++
			case RunPending:
				result.Generated++
				result.Pending++
			case RunSkipped:
				result.Skipped++
			case RunFailed:
				result.Failed++
			}
		}
	}
	return result, nil
}

func (s *Service) runRecurringPlanMonth(ctx context.Context, plan RecurringPlan, month, due string) (*RecurringSyncItem, error) {
	var fromAccount, toAccount *Account
	var err error
	if plan.Kind == PlanKindTransfer {
		fromAccount, err = s.transferAccount(ctx, plan.FromAccountID, "转出", "记录周期计划")
		if err != nil {
			return s.recordRecurringOutcome(ctx, plan, month, due, RunFailed, err.Error())
		}
	}
	toAccount, err = s.transferAccount(ctx, plan.ToAccountID, "转入", "记录周期计划")
	if err != nil {
		return s.recordRecurringOutcome(ctx, plan, month, due, RunFailed, err.Error())
	}
	var conflicts []string
	if fromAccount != nil {
		reason, err := s.recurringConflict(ctx, fromAccount, due)
		if err != nil {
			return nil, err
		}
		if reason != "" {
			conflicts = append(conflicts, reason)
		}
	}
	reason, err := s.recurringConflict(ctx, toAccount, due)
	if err != nil {
		return nil, err
	}
	if reason != "" {
		conflicts = append(conflicts, reason)
	}
	if len(conflicts) > 0 {
		return s.recordRecurringOutcome(ctx, plan, month, due, RunSkipped, strings.Join(conflicts, "；"))
	}
	if plan.Kind == PlanKindTransfer {
		return s.runRecurringTransfer(ctx, plan, month, due)
	}
	return s.runRecurringDeposit(ctx, plan, month, due, toAccount)
}

// recurringConflict returns a non-empty reason when the account cannot take a
// snapshot dated due: it has no confirmed snapshot at or before due, or its
// latest confirmed snapshot is dated after due (for example the owner reported
// the balance on the 21st for a plan due on the 20th). Same-day snapshots are
// allowed so several plans on one account cascade.
func (s *Service) recurringConflict(ctx context.Context, account *Account, due string) (string, error) {
	latest, err := s.repo.LastConfirmedBefore(ctx, account.ID, "")
	if err != nil {
		return "", err
	}
	if latest == nil {
		return fmt.Sprintf("账户「%s」在 %s 及之前没有已确认快照", account.Name, due), nil
	}
	if latest.AsOf > due {
		return fmt.Sprintf("账户「%s」已有更晚的已确认快照 %s（晚于周期日 %s）", account.Name, latest.AsOf, due), nil
	}
	return "", nil
}

func (s *Service) runRecurringTransfer(ctx context.Context, plan RecurringPlan, month, due string) (*RecurringSyncItem, error) {
	now := s.now().UTC()
	run := &RecurringRun{
		ID:          newID("rpr"),
		PlanID:      plan.ID,
		PlanName:    plan.Name,
		Kind:        plan.Kind,
		Month:       month,
		AsOf:        due,
		AmountCents: plan.AmountCents,
		CreatedAt:   now,
	}
	transfer, err := s.createTransfer(ctx, CreateTransferInput{
		FromAccountID: plan.FromAccountID,
		ToAccountID:   plan.ToAccountID,
		AmountCents:   plan.AmountCents,
		AsOf:          due,
		Note:          recurringNote("周期计划：", plan.Name, plan.Note),
	}, run)
	if err != nil {
		if errors.Is(err, ErrRecurringRunExists) {
			return nil, nil
		}
		if errors.Is(err, ErrTransferConflict) {
			return s.recordRecurringOutcome(ctx, plan, month, due, RunSkipped, "基础快照在记录过程中发生变化")
		}
		return s.recordRecurringOutcome(ctx, plan, month, due, RunFailed, err.Error())
	}
	run.TransferID = transfer.ID
	run.Status = RecurringRunStatus(transfer.Status)
	return syncItemFromRun(run), nil
}

func (s *Service) runRecurringDeposit(ctx context.Context, plan RecurringPlan, month, due string, account *Account) (*RecurringSyncItem, error) {
	base, err := s.repo.LastConfirmedBefore(ctx, account.ID, due)
	if err != nil {
		return nil, err
	}
	if base == nil {
		return s.recordRecurringOutcome(ctx, plan, month, due, RunSkipped,
			fmt.Sprintf("账户「%s」在 %s 及之前没有已确认快照", account.Name, due))
	}
	now := s.now().UTC()
	prefs, err := s.repo.Preferences(ctx)
	if err != nil {
		return nil, err
	}
	status, action := StatusPending, "submit"
	var confirmedAt *time.Time
	if !prefs.ConfirmLargeChanges {
		status, action = StatusConfirmed, "confirm_direct"
		confirmedAt = &now
	}
	snapshot, err := incomingTransferSnapshot(base, account, due, plan.AmountCents,
		recurringNote("周期计划：", plan.Name, plan.Note), "", now, status, confirmedAt)
	if err != nil {
		return s.recordRecurringOutcome(ctx, plan, month, due, RunFailed, err.Error())
	}
	if _, err := validateSnapshotItems(snapshot.Items); err != nil {
		return s.recordRecurringOutcome(ctx, plan, month, due, RunFailed, err.Error())
	}
	run := &RecurringRun{
		ID:          newID("rpr"),
		PlanID:      plan.ID,
		PlanName:    plan.Name,
		Kind:        plan.Kind,
		Month:       month,
		AsOf:        due,
		AmountCents: plan.AmountCents,
		Status:      RecurringRunStatus(status),
		SnapshotID:  snapshot.ID,
		CreatedAt:   now,
	}
	entry := AuditEntry{
		Action:     action,
		AccountID:  account.ID,
		SnapshotID: snapshot.ID,
		Detail:     "周期计划 " + plan.ID + " " + month,
		CreatedAt:  now,
	}
	if err := s.repo.InsertRecurringSnapshot(ctx, snapshot, base.ID, entry, run); err != nil {
		if errors.Is(err, ErrRecurringRunExists) {
			return nil, nil
		}
		if errors.Is(err, ErrTransferConflict) {
			return s.recordRecurringOutcome(ctx, plan, month, due, RunSkipped, "基础快照在记录过程中发生变化")
		}
		return nil, err
	}
	return syncItemFromRun(run), nil
}

func (s *Service) recordRecurringOutcome(ctx context.Context, plan RecurringPlan, month, due string, status RecurringRunStatus, reason string) (*RecurringSyncItem, error) {
	run := &RecurringRun{
		ID:          newID("rpr"),
		PlanID:      plan.ID,
		PlanName:    plan.Name,
		Kind:        plan.Kind,
		Month:       month,
		AsOf:        due,
		AmountCents: plan.AmountCents,
		Status:      status,
		Reason:      reason,
		CreatedAt:   s.now().UTC(),
	}
	if err := s.repo.InsertRecurringRun(ctx, run); err != nil {
		if errors.Is(err, ErrRecurringRunExists) {
			return nil, nil
		}
		return nil, err
	}
	return syncItemFromRun(run), nil
}

func syncItemFromRun(run *RecurringRun) *RecurringSyncItem {
	return &RecurringSyncItem{
		PlanID:      run.PlanID,
		PlanName:    run.PlanName,
		Kind:        run.Kind,
		Month:       run.Month,
		AsOf:        run.AsOf,
		AmountCents: run.AmountCents,
		Status:      run.Status,
		Reason:      run.Reason,
		RunID:       run.ID,
		TransferID:  run.TransferID,
		SnapshotID:  run.SnapshotID,
	}
}

// SkipRecurringMonth marks one month skipped so no snapshot is written when
// its due day arrives. month defaults to the current calendar month; an
// explicit month may be any month from the plan's start_month onward. A month
// that already has a run is refused.
func (s *Service) SkipRecurringMonth(ctx context.Context, planID, month string) (*RecurringRun, error) {
	plan, err := s.repo.GetRecurringPlan(ctx, strings.TrimSpace(planID))
	if err != nil {
		return nil, err
	}
	if !plan.Active {
		return nil, errors.New("计划已暂停，不能跳过")
	}
	month = strings.TrimSpace(month)
	if month == "" {
		month = s.today()[:7]
	}
	if err := validRecurringMonth(month); err != nil {
		return nil, err
	}
	if plan.StartMonth > month {
		return nil, fmt.Errorf("月份 %s 早于计划起始月 %s", month, plan.StartMonth)
	}
	existing, err := s.repo.GetRecurringRunForMonth(ctx, plan.ID, month)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, fmt.Errorf("%w：%s %s", ErrRecurringRunExists, plan.Name, month)
	}
	run := &RecurringRun{
		ID:          newID("rpr"),
		PlanID:      plan.ID,
		PlanName:    plan.Name,
		Kind:        plan.Kind,
		Month:       month,
		AsOf:        fmt.Sprintf("%s-%02d", month, plan.DayOfMonth),
		AmountCents: plan.AmountCents,
		Status:      RunSkipped,
		Reason:      "手动跳过本月",
		CreatedAt:   s.now().UTC(),
	}
	if err := s.repo.InsertRecurringRun(ctx, run); err != nil {
		if errors.Is(err, ErrRecurringRunExists) {
			return nil, fmt.Errorf("%w：%s %s", ErrRecurringRunExists, plan.Name, month)
		}
		return nil, err
	}
	return run, nil
}

// UndoRecurringRun undoes one generated month. Transfers follow UndoTransfer
// (both snapshots confirmed and still each account's latest confirmed);
// deposits follow the snapshot rule (confirmed and still the account's latest
// confirmed). The run becomes undone and its month is never regenerated.
func (s *Service) UndoRecurringRun(ctx context.Context, runID string) (*RecurringRun, error) {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return nil, errors.New("run_id is required")
	}
	run, err := s.repo.GetRecurringRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run.Status == RunUndone {
		return nil, errors.New("该周期执行已撤销，不能重复撤销")
	}
	switch {
	case run.TransferID != "":
		if _, err := s.undoTransfer(ctx, run.TransferID, run.ID); err != nil {
			return nil, err
		}
	case run.SnapshotID != "":
		if err := s.undoRecurringDeposit(ctx, run); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("该执行记录没有可撤销的转账或快照")
	}
	run.Status = RunUndone
	return run, nil
}

func (s *Service) undoRecurringDeposit(ctx context.Context, run *RecurringRun) error {
	snapshot, err := s.repo.GetSnapshot(ctx, run.SnapshotID)
	if err != nil {
		return err
	}
	if snapshot.Status == StatusUndone {
		return errors.New("该周期执行已撤销，不能重复撤销")
	}
	if snapshot.Status != StatusConfirmed {
		return fmt.Errorf("快照当前状态是 %s（%s），只有已确认且仍是账户最新已确认快照时才能撤销", snapshotStatusLabel(snapshot.Status), snapshot.Status)
	}
	latest, err := s.repo.LastConfirmed(ctx, snapshot.AccountID)
	if err != nil {
		return err
	}
	if latest == nil || latest.ID != snapshot.ID {
		return errors.New("该快照不是账户当前最新的已确认快照，不能撤销；请先撤销更新的快照")
	}
	now := s.now().UTC()
	entry := AuditEntry{
		Action:     "undo",
		AccountID:  snapshot.AccountID,
		SnapshotID: snapshot.ID,
		Detail:     "撤销周期计划：" + run.PlanName + " " + run.Month,
		CreatedAt:  now,
	}
	ok, err := s.repo.UndoRecurringDeposit(ctx, snapshot.AccountID, snapshot.ID, run.ID, now, entry)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("该快照不是账户当前最新的已确认快照，不能撤销；请刷新后重试")
	}
	return nil
}

func snapshotStatusLabel(status SnapshotStatus) string {
	switch status {
	case StatusPending:
		return "待确认"
	case StatusConfirmed:
		return "已确认"
	case StatusRejected:
		return "已拒绝"
	case StatusUndone:
		return "已撤销"
	}
	return string(status)
}
