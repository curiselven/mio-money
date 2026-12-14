package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/curiselven/mio-money/internal/domain"
)

// PlansSchemaVersion is the migration that adds investment plans. A read-only
// server only exposes plan tools when the database is at least this version.
const PlansSchemaVersion = 16

const selectPlan = `SELECT id, name, base_units, unit_cents, created_at, updated_at FROM plans`
const selectPlanItem = `SELECT id, plan_id, code, name, target_units, created_at, updated_at FROM plan_items`
const selectPlanUnitEntry = `SELECT id, plan_item_id, units, note, recorded_at FROM plan_unit_entries`
const selectPlanHoldingLink = `SELECT id, plan_item_id, account_id, code, units, created_at, updated_at FROM plan_holding_links`

func (s *Store) ListPlans(ctx context.Context) ([]domain.Plan, error) {
	rows, err := s.db.QueryContext(ctx, selectPlan+` ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Plan{}
	for rows.Next() {
		plan, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *plan)
	}
	return out, rows.Err()
}

func (s *Store) GetPlan(ctx context.Context, id string) (*domain.Plan, error) {
	plan, err := scanPlan(s.db.QueryRowContext(ctx, selectPlan+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("plan %s: %w", id, ErrNotFound)
	}
	return plan, err
}

// GetPlanByName returns nil, nil when no plan has the name (case-insensitive).
func (s *Store) GetPlanByName(ctx context.Context, name string) (*domain.Plan, error) {
	plan, err := scanPlan(s.db.QueryRowContext(ctx, selectPlan+` WHERE name = ? COLLATE NOCASE`, name))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return plan, err
}

func (s *Store) UpsertPlan(ctx context.Context, plan *domain.Plan) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO plans(id, name, base_units, unit_cents, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			base_units = excluded.base_units,
			unit_cents = excluded.unit_cents,
			updated_at = excluded.updated_at`,
		plan.ID, plan.Name, plan.BaseUnits, plan.UnitCents, formatTime(plan.CreatedAt), formatTime(plan.UpdatedAt))
	if err != nil && strings.Contains(err.Error(), "plans.name") {
		return errors.New("计划名称已存在")
	}
	return err
}

func (s *Store) DeletePlan(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM plans WHERE id = ?`, id)
	if err != nil {
		return err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return fmt.Errorf("plan %s: %w", id, ErrNotFound)
	}
	return nil
}

func (s *Store) ListPlanItems(ctx context.Context, planID string) ([]domain.PlanItem, error) {
	rows, err := s.db.QueryContext(ctx, selectPlanItem+`
		WHERE ? = '' OR plan_id = ? ORDER BY created_at, id`, planID, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.PlanItem{}
	for rows.Next() {
		item, err := scanPlanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *item)
	}
	return out, rows.Err()
}

func (s *Store) GetPlanItem(ctx context.Context, id string) (*domain.PlanItem, error) {
	item, err := scanPlanItem(s.db.QueryRowContext(ctx, selectPlanItem+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("plan item %s: %w", id, ErrNotFound)
	}
	return item, err
}

// GetPlanItemByCode returns nil, nil when the plan has no item with the code.
func (s *Store) GetPlanItemByCode(ctx context.Context, planID, code string) (*domain.PlanItem, error) {
	item, err := scanPlanItem(s.db.QueryRowContext(ctx, selectPlanItem+` WHERE plan_id = ? AND code = ?`, planID, code))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return item, err
}

func (s *Store) UpsertPlanItem(ctx context.Context, item *domain.PlanItem) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO plan_items(id, plan_id, code, name, target_units, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			target_units = excluded.target_units,
			updated_at = excluded.updated_at`,
		item.ID, item.PlanID, item.Code, item.Name, item.TargetUnits, formatTime(item.CreatedAt), formatTime(item.UpdatedAt))
	if err != nil && strings.Contains(err.Error(), "plan_items.plan_id") {
		return errors.New("该计划已有此基金代码")
	}
	return err
}

func (s *Store) DeletePlanItem(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM plan_items WHERE id = ?`, id)
	if err != nil {
		return err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return fmt.Errorf("plan item %s: %w", id, ErrNotFound)
	}
	return nil
}

// LatestPlanUnits returns the newest manual 份 entry per item (planID empty
// means every plan).
func (s *Store) LatestPlanUnits(ctx context.Context, planID string) (map[string]domain.PlanUnitEntry, error) {
	rows, err := s.db.QueryContext(ctx, selectPlanUnitEntry+`
		WHERE (? = '' OR plan_item_id IN (SELECT id FROM plan_items WHERE plan_id = ?))
		  AND rowid = (SELECT MAX(later.rowid) FROM plan_unit_entries later
		               WHERE later.plan_item_id = plan_unit_entries.plan_item_id)
		ORDER BY plan_item_id`, planID, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]domain.PlanUnitEntry{}
	for rows.Next() {
		entry, err := scanPlanUnitEntry(rows)
		if err != nil {
			return nil, err
		}
		out[entry.PlanItemID] = *entry
	}
	return out, rows.Err()
}

func (s *Store) ListPlanUnitEntries(ctx context.Context, planID string) ([]domain.PlanUnitEntry, error) {
	rows, err := s.db.QueryContext(ctx, selectPlanUnitEntry+`
		WHERE (? = '' OR plan_item_id IN (SELECT id FROM plan_items WHERE plan_id = ?))
		ORDER BY plan_item_id, recorded_at, id`, planID, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.PlanUnitEntry{}
	for rows.Next() {
		entry, err := scanPlanUnitEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *entry)
	}
	return out, rows.Err()
}

func (s *Store) InsertPlanUnitEntry(ctx context.Context, entry *domain.PlanUnitEntry) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO plan_unit_entries(id, plan_item_id, units, note, recorded_at)
		VALUES (?, ?, ?, ?, ?)`,
		entry.ID, entry.PlanItemID, entry.Units, entry.Note, formatTime(entry.RecordedAt))
	return err
}

func (s *Store) ListPlanLinks(ctx context.Context, planID string) ([]domain.PlanHoldingLink, error) {
	rows, err := s.db.QueryContext(ctx, selectPlanHoldingLink+`
		WHERE (? = '' OR plan_item_id IN (SELECT id FROM plan_items WHERE plan_id = ?))
		ORDER BY created_at, id`, planID, planID)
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

// GetPlanHoldingLink returns nil, nil when the holding is not linked.
func (s *Store) GetPlanHoldingLink(ctx context.Context, accountID, code string) (*domain.PlanHoldingLink, error) {
	link, err := scanPlanHoldingLink(s.db.QueryRowContext(ctx,
		selectPlanHoldingLink+` WHERE account_id = ? AND code = ?`, accountID, code))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return link, err
}

func (s *Store) UpsertPlanHoldingLink(ctx context.Context, link *domain.PlanHoldingLink) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO plan_holding_links
		(id, plan_item_id, account_id, code, units, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(account_id, code) DO UPDATE SET
			plan_item_id = excluded.plan_item_id,
			units = excluded.units,
			updated_at = excluded.updated_at`,
		link.ID, link.PlanItemID, link.AccountID, link.Code, link.Units,
		formatTime(link.CreatedAt), formatTime(link.UpdatedAt))
	return err
}

func (s *Store) DeletePlanHoldingLink(ctx context.Context, itemID, accountID string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM plan_holding_links WHERE plan_item_id = ? AND account_id = ?`, itemID, accountID)
	if err != nil {
		return false, err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return changed > 0, nil
}

func scanPlan(row rowScanner) (*domain.Plan, error) {
	var plan domain.Plan
	var created, updated string
	if err := row.Scan(&plan.ID, &plan.Name, &plan.BaseUnits, &plan.UnitCents, &created, &updated); err != nil {
		return nil, err
	}
	plan.CreatedAt = parseTime(created)
	plan.UpdatedAt = parseTime(updated)
	return &plan, nil
}

func scanPlanItem(row rowScanner) (*domain.PlanItem, error) {
	var item domain.PlanItem
	var created, updated string
	if err := row.Scan(&item.ID, &item.PlanID, &item.Code, &item.Name, &item.TargetUnits, &created, &updated); err != nil {
		return nil, err
	}
	item.CreatedAt = parseTime(created)
	item.UpdatedAt = parseTime(updated)
	return &item, nil
}

func scanPlanUnitEntry(row rowScanner) (*domain.PlanUnitEntry, error) {
	var entry domain.PlanUnitEntry
	var recorded string
	if err := row.Scan(&entry.ID, &entry.PlanItemID, &entry.Units, &entry.Note, &recorded); err != nil {
		return nil, err
	}
	entry.RecordedAt = parseTime(recorded)
	return &entry, nil
}

func scanPlanHoldingLink(row rowScanner) (*domain.PlanHoldingLink, error) {
	var link domain.PlanHoldingLink
	var created, updated string
	if err := row.Scan(&link.ID, &link.PlanItemID, &link.AccountID, &link.Code, &link.Units, &created, &updated); err != nil {
		return nil, err
	}
	link.CreatedAt = parseTime(created)
	link.UpdatedAt = parseTime(updated)
	return &link, nil
}
