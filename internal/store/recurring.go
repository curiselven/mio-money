package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
)

// RecurringPlansSchemaVersion is the migration that adds recurring_plans and
// recurring_plan_runs. Read-only servers only expose recurring tools when the
// database is at least this version.
const RecurringPlansSchemaVersion = 31

const recurringPlanColumns = `p.id, p.name, p.kind, COALESCE(p.from_account_id, ''), COALESCE(fa.name, ''),
	p.to_account_id, COALESCE(ta.name, ''), p.amount_cents, p.day_of_month, p.start_month,
	p.active, p.note, p.created_at, p.updated_at`

const recurringPlanFrom = ` FROM recurring_plans p
	LEFT JOIN accounts fa ON fa.id = p.from_account_id
	JOIN accounts ta ON ta.id = p.to_account_id`

const recurringRunColumns = `r.id, r.plan_id, r.plan_name, r.kind, r.month, r.as_of, r.amount_cents,
	r.status, r.reason, COALESCE(r.transfer_id, ''), COALESCE(r.snapshot_id, ''),
	COALESCE(fs.status, ''), COALESCE(ts.status, ''), COALESCE(sn.status, ''), r.created_at`

const recurringRunFrom = ` FROM recurring_plan_runs r
	LEFT JOIN transfers t ON t.id = r.transfer_id
	LEFT JOIN snapshots fs ON fs.id = t.from_snapshot_id
	LEFT JOIN snapshots ts ON ts.id = t.to_snapshot_id
	LEFT JOIN snapshots sn ON sn.id = r.snapshot_id`

func scanRecurringPlan(row rowScanner) (*domain.RecurringPlan, error) {
	var p domain.RecurringPlan
	var active int
	var created, updated string
	if err := row.Scan(&p.ID, &p.Name, &p.Kind, &p.FromAccountID, &p.FromAccountName,
		&p.ToAccountID, &p.ToAccountName, &p.AmountCents, &p.DayOfMonth, &p.StartMonth,
		&active, &p.Note, &created, &updated); err != nil {
		return nil, err
	}
	p.Active = active != 0
	p.CreatedAt = parseTime(created)
	p.UpdatedAt = parseTime(updated)
	return &p, nil
}

func scanRecurringRun(row rowScanner) (*domain.RecurringRun, error) {
	var run domain.RecurringRun
	var status, created string
	var fromStatus, toStatus, snapStatus string
	if err := row.Scan(&run.ID, &run.PlanID, &run.PlanName, &run.Kind, &run.Month, &run.AsOf,
		&run.AmountCents, &status, &run.Reason, &run.TransferID, &run.SnapshotID,
		&fromStatus, &toStatus, &snapStatus, &created); err != nil {
		return nil, err
	}
	run.Status = domain.RecurringRunStatus(status)
	if run.TransferID != "" && fromStatus != "" && toStatus != "" {
		run.Status = domain.RecurringRunStatus(domain.TransferStatusFromSnapshots(
			domain.SnapshotStatus(fromStatus), domain.SnapshotStatus(toStatus)))
	} else if run.SnapshotID != "" && snapStatus != "" {
		run.Status = domain.RecurringRunStatus(snapStatus)
	}
	run.CreatedAt = parseTime(created)
	return &run, nil
}

func (s *Store) recurringSchemaReady(ctx context.Context) (bool, error) {
	version, err := s.SchemaVersion(ctx)
	if err != nil {
		return false, err
	}
	return version >= RecurringPlansSchemaVersion, nil
}

func (s *Store) CreateRecurringPlan(ctx context.Context, plan *domain.RecurringPlan) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO recurring_plans
		(id, name, kind, from_account_id, to_account_id, amount_cents, day_of_month, start_month, active, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		plan.ID, plan.Name, plan.Kind, nullableText(plan.FromAccountID), plan.ToAccountID,
		plan.AmountCents, plan.DayOfMonth, plan.StartMonth, boolInt(plan.Active), plan.Note,
		formatTime(plan.CreatedAt), formatTime(plan.UpdatedAt))
	return err
}

func (s *Store) UpdateRecurringPlan(ctx context.Context, plan *domain.RecurringPlan) error {
	res, err := s.db.ExecContext(ctx, `UPDATE recurring_plans
		SET name = ?, amount_cents = ?, day_of_month = ?, start_month = ?, active = ?, note = ?, updated_at = ?
		WHERE id = ?`,
		plan.Name, plan.AmountCents, plan.DayOfMonth, plan.StartMonth, boolInt(plan.Active),
		plan.Note, formatTime(plan.UpdatedAt), plan.ID)
	if err != nil {
		return err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return fmt.Errorf("%w: %s", domain.ErrRecurringPlanNotFound, plan.ID)
	}
	return nil
}

func (s *Store) DeleteRecurringPlan(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM recurring_plans WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return changed > 0, nil
}

func (s *Store) GetRecurringPlan(ctx context.Context, id string) (*domain.RecurringPlan, error) {
	ready, err := s.recurringSchemaReady(ctx)
	if err != nil {
		return nil, err
	}
	if !ready {
		return nil, fmt.Errorf("%w: %s", domain.ErrRecurringPlanNotFound, id)
	}
	plan, err := scanRecurringPlan(s.db.QueryRowContext(ctx,
		`SELECT `+recurringPlanColumns+recurringPlanFrom+` WHERE p.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: %s", domain.ErrRecurringPlanNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	return plan, nil
}

func (s *Store) ListRecurringPlans(ctx context.Context) ([]domain.RecurringPlan, error) {
	out := []domain.RecurringPlan{}
	ready, err := s.recurringSchemaReady(ctx)
	if err != nil {
		return nil, err
	}
	if !ready {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+recurringPlanColumns+recurringPlanFrom+`
		ORDER BY p.created_at, p.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		plan, err := scanRecurringPlan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *plan)
	}
	return out, rows.Err()
}

func (s *Store) GetRecurringRun(ctx context.Context, id string) (*domain.RecurringRun, error) {
	ready, err := s.recurringSchemaReady(ctx)
	if err != nil {
		return nil, err
	}
	if !ready {
		return nil, fmt.Errorf("%w: %s", domain.ErrRecurringRunNotFound, id)
	}
	run, err := scanRecurringRun(s.db.QueryRowContext(ctx,
		`SELECT `+recurringRunColumns+recurringRunFrom+` WHERE r.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: %s", domain.ErrRecurringRunNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	return run, nil
}

func (s *Store) GetRecurringRunForMonth(ctx context.Context, planID, month string) (*domain.RecurringRun, error) {
	ready, err := s.recurringSchemaReady(ctx)
	if err != nil {
		return nil, err
	}
	if !ready {
		return nil, nil
	}
	run, err := scanRecurringRun(s.db.QueryRowContext(ctx,
		`SELECT `+recurringRunColumns+recurringRunFrom+` WHERE r.plan_id = ? AND r.month = ?`, planID, month))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return run, nil
}

// ListRecurringRuns returns runs newest month first. limit <= 0 returns every
// matching run.
func (s *Store) ListRecurringRuns(ctx context.Context, planID string, limit int) ([]domain.RecurringRun, error) {
	out := []domain.RecurringRun{}
	ready, err := s.recurringSchemaReady(ctx)
	if err != nil {
		return nil, err
	}
	if !ready {
		return out, nil
	}
	q := `SELECT ` + recurringRunColumns + recurringRunFrom
	args := []any{}
	if planID != "" {
		q += ` WHERE r.plan_id = ?`
		args = append(args, planID)
	}
	q += ` ORDER BY r.month DESC, r.created_at DESC, r.id DESC`
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		run, err := scanRecurringRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *run)
	}
	return out, rows.Err()
}

func (s *Store) InsertRecurringRun(ctx context.Context, run *domain.RecurringRun) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := insertRecurringRunTx(ctx, tx, run); err != nil {
		return err
	}
	return tx.Commit()
}

func insertRecurringRunTx(ctx context.Context, tx *sql.Tx, run *domain.RecurringRun) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO recurring_plan_runs
		(id, plan_id, plan_name, kind, month, as_of, amount_cents, status, reason, transfer_id, snapshot_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		run.ID, run.PlanID, run.PlanName, run.Kind, run.Month, run.AsOf, run.AmountCents,
		run.Status, run.Reason, nullableText(run.TransferID), nullableText(run.SnapshotID),
		formatTime(run.CreatedAt))
	return mapRecurringRunError(err)
}

func mapRecurringRunError(err error) error {
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed: recurring_plan_runs") {
		return domain.ErrRecurringRunExists
	}
	return err
}

// InsertRecurringSnapshot writes a deposit snapshot, its audit entry and the
// run row in one transaction after confirming the base snapshot on or before
// as_of is still the one the service built from.
func (s *Store) InsertRecurringSnapshot(ctx context.Context, sn *domain.Snapshot, baseID string, entry domain.AuditEntry, run *domain.RecurringRun) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := verifyTransferBase(ctx, tx, sn.AccountID, sn.AsOf, baseID); err != nil {
		return err
	}
	if err := insertSnapshotTx(ctx, tx, sn); err != nil {
		return err
	}
	if err := insertAuditTx(ctx, tx, entry); err != nil {
		return err
	}
	if err := insertRecurringRunTx(ctx, tx, run); err != nil {
		return err
	}
	return tx.Commit()
}

// UndoRecurringDeposit marks the deposit snapshot undone and the run undone in
// one transaction, only when the snapshot is still the account's latest
// confirmed snapshot.
func (s *Store) UndoRecurringDeposit(ctx context.Context, accountID, snapshotID, runID string, at time.Time, entry domain.AuditEntry) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	ok, err := undoSnapshotIfCurrentTx(ctx, tx, accountID, snapshotID)
	if err != nil || !ok {
		return false, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE recurring_plan_runs SET status = 'undone' WHERE id = ? AND status <> 'undone'`, runID)
	if err != nil {
		return false, err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if changed == 0 {
		return false, nil
	}
	if err := insertAuditTx(ctx, tx, entry); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
