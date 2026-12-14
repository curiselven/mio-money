package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/curiselven/mio-money/internal/domain"
)

// PlansSchemaVersion is the migration that lets one external holding split its
// 份 across several plan funds. A read-only server only exposes plan tools when
// the database is at least this version.
const PlansSchemaVersion = 19

const selectPlanAccount = `SELECT account_id, base_units, unit_cents, created_at, updated_at FROM plan_accounts`
const selectPlanTarget = `SELECT account_id, code, name, target_units, created_at, updated_at FROM plan_targets`
const selectPlanUnit = `SELECT account_id, code, units, note, created_at, updated_at FROM plan_units`
const selectPlanHoldingLink = `SELECT external_account_id, code, plan_account_id, plan_code, units, created_at, updated_at FROM plan_holding_links`

func (s *Store) ListPlanAccounts(ctx context.Context) ([]domain.PlanAccount, error) {
	rows, err := s.db.QueryContext(ctx, selectPlanAccount+` ORDER BY created_at, account_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.PlanAccount{}
	for rows.Next() {
		plan, err := scanPlanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *plan)
	}
	return out, rows.Err()
}

// GetPlanAccount returns nil, nil when the account is not a plan account.
func (s *Store) GetPlanAccount(ctx context.Context, accountID string) (*domain.PlanAccount, error) {
	plan, err := scanPlanAccount(s.db.QueryRowContext(ctx, selectPlanAccount+` WHERE account_id = ?`, accountID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return plan, err
}

// UpsertPlanAccount keeps the original created_at for an existing plan account.
func (s *Store) UpsertPlanAccount(ctx context.Context, plan *domain.PlanAccount) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO plan_accounts(account_id, base_units, unit_cents, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(account_id) DO UPDATE SET
			base_units = excluded.base_units,
			unit_cents = excluded.unit_cents,
			updated_at = excluded.updated_at`,
		plan.AccountID, nullableString(plan.BaseUnits), plan.UnitCents,
		formatTime(plan.CreatedAt), formatTime(plan.UpdatedAt))
	if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
		return errors.New("账户不存在，无法标记为长赢计划")
	}
	return err
}

// DeletePlanAccount is idempotent: removing a marking that is not there is fine.
func (s *Store) DeletePlanAccount(ctx context.Context, accountID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM plan_accounts WHERE account_id = ?`, accountID)
	return err
}

// ListPlanTargets returns every target when accountID is empty.
func (s *Store) ListPlanTargets(ctx context.Context, accountID string) ([]domain.PlanTarget, error) {
	rows, err := s.db.QueryContext(ctx, selectPlanTarget+`
		WHERE ? = '' OR account_id = ? ORDER BY account_id, code`, accountID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.PlanTarget{}
	for rows.Next() {
		target, err := scanPlanTarget(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *target)
	}
	return out, rows.Err()
}

// GetPlanTarget returns nil, nil when the plan account has no target for code.
func (s *Store) GetPlanTarget(ctx context.Context, accountID, code string) (*domain.PlanTarget, error) {
	target, err := scanPlanTarget(s.db.QueryRowContext(ctx,
		selectPlanTarget+` WHERE account_id = ? AND code = ?`, accountID, code))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return target, err
}

func (s *Store) UpsertPlanTarget(ctx context.Context, target *domain.PlanTarget) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO plan_targets(account_id, code, name, target_units, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(account_id, code) DO UPDATE SET
			name = excluded.name,
			target_units = excluded.target_units,
			updated_at = excluded.updated_at`,
		target.AccountID, target.Code, target.Name, target.TargetUnits,
		formatTime(target.CreatedAt), formatTime(target.UpdatedAt))
	return err
}

// ListPlanUnits returns every manual 份 row when accountID is empty.
func (s *Store) ListPlanUnits(ctx context.Context, accountID string) ([]domain.PlanUnit, error) {
	rows, err := s.db.QueryContext(ctx, selectPlanUnit+`
		WHERE ? = '' OR account_id = ? ORDER BY account_id, code`, accountID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.PlanUnit{}
	for rows.Next() {
		unit, err := scanPlanUnit(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *unit)
	}
	return out, rows.Err()
}

// GetPlanUnit returns nil, nil when the owner has not recorded 份 for the code.
func (s *Store) GetPlanUnit(ctx context.Context, accountID, code string) (*domain.PlanUnit, error) {
	unit, err := scanPlanUnit(s.db.QueryRowContext(ctx,
		selectPlanUnit+` WHERE account_id = ? AND code = ?`, accountID, code))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return unit, err
}

func (s *Store) UpsertPlanUnit(ctx context.Context, unit *domain.PlanUnit) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO plan_units(account_id, code, units, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(account_id, code) DO UPDATE SET
			units = excluded.units,
			note = excluded.note,
			updated_at = excluded.updated_at`,
		unit.AccountID, unit.Code, unit.Units, unit.Note,
		formatTime(unit.CreatedAt), formatTime(unit.UpdatedAt))
	return err
}

// ListPlanLinks returns every link when planAccountID is empty.
func (s *Store) ListPlanLinks(ctx context.Context, planAccountID string) ([]domain.PlanHoldingLink, error) {
	rows, err := s.db.QueryContext(ctx, selectPlanHoldingLink+`
		WHERE ? = '' OR plan_account_id = ? ORDER BY plan_account_id, external_account_id, code, plan_code`,
		planAccountID, planAccountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.PlanHoldingLink{}
	for rows.Next() {
		link, err := scanPlanHoldingLink(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *link)
	}
	return out, rows.Err()
}

// GetPlanLink returns nil, nil when that exact holding-to-fund link is absent.
// One external holding can have several links, one per plan fund.
func (s *Store) GetPlanLink(ctx context.Context, externalAccountID, code, planAccountID, planCode string) (*domain.PlanHoldingLink, error) {
	link, err := scanPlanHoldingLink(s.db.QueryRowContext(ctx,
		selectPlanHoldingLink+` WHERE external_account_id = ? AND code = ? AND plan_account_id = ? AND plan_code = ?`,
		externalAccountID, code, planAccountID, planCode))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return link, err
}

func (s *Store) UpsertPlanLink(ctx context.Context, link *domain.PlanHoldingLink) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO plan_holding_links
		(external_account_id, code, plan_account_id, plan_code, units, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(external_account_id, code, plan_account_id, plan_code) DO UPDATE SET
			units = excluded.units,
			updated_at = excluded.updated_at`,
		link.ExternalAccountID, link.Code, link.PlanAccountID, link.PlanCode, link.Units,
		formatTime(link.CreatedAt), formatTime(link.UpdatedAt))
	return err
}

func (s *Store) DeletePlanLink(ctx context.Context, externalAccountID, code, planAccountID, planCode string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM plan_holding_links
		 WHERE external_account_id = ? AND code = ? AND plan_account_id = ? AND plan_code = ?`,
		externalAccountID, code, planAccountID, planCode)
	if err != nil {
		return false, err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return changed > 0, nil
}

func scanPlanAccount(row rowScanner) (*domain.PlanAccount, error) {
	var plan domain.PlanAccount
	var base sql.NullString
	var created, updated string
	if err := row.Scan(&plan.AccountID, &base, &plan.UnitCents, &created, &updated); err != nil {
		return nil, err
	}
	plan.BaseUnits = nil
	if base.Valid {
		value := base.String
		plan.BaseUnits = &value
	}
	plan.CreatedAt = parseTime(created)
	plan.UpdatedAt = parseTime(updated)
	return &plan, nil
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func scanPlanTarget(row rowScanner) (*domain.PlanTarget, error) {
	var target domain.PlanTarget
	var created, updated string
	if err := row.Scan(&target.AccountID, &target.Code, &target.Name, &target.TargetUnits, &created, &updated); err != nil {
		return nil, err
	}
	target.CreatedAt = parseTime(created)
	target.UpdatedAt = parseTime(updated)
	return &target, nil
}

func scanPlanUnit(row rowScanner) (*domain.PlanUnit, error) {
	var unit domain.PlanUnit
	var created, updated string
	if err := row.Scan(&unit.AccountID, &unit.Code, &unit.Units, &unit.Note, &created, &updated); err != nil {
		return nil, err
	}
	unit.CreatedAt = parseTime(created)
	unit.UpdatedAt = parseTime(updated)
	return &unit, nil
}

func scanPlanHoldingLink(row rowScanner) (*domain.PlanHoldingLink, error) {
	var link domain.PlanHoldingLink
	var created, updated string
	if err := row.Scan(&link.ExternalAccountID, &link.Code, &link.PlanAccountID, &link.PlanCode,
		&link.Units, &created, &updated); err != nil {
		return nil, err
	}
	link.CreatedAt = parseTime(created)
	link.UpdatedAt = parseTime(updated)
	return &link, nil
}
