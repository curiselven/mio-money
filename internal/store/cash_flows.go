package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/curiselven/mio-money/internal/domain"
)

// CashFlowsSchemaVersion is the migration that adds family cash flow records.
// A read-only server only exposes the cash flow read tools when the database is
// at least this version.
const CashFlowsSchemaVersion = 27

// CashFlowExternalIDSchemaVersion is the migration that adds external_id to
// cash_flows so CSV bill imports can skip rows that were imported before.
const CashFlowExternalIDSchemaVersion = 28

const selectCashFlow = `SELECT id, month, COALESCE(occurred_on, ''), member, direction, category,
	amount_cents, note, source, external_id, created_at, updated_at FROM cash_flows`

// selectCashFlowLegacy reads a database that has not yet applied migration
// 0028, which read-only clients may still open. external_id is reported empty.
const selectCashFlowLegacy = `SELECT id, month, COALESCE(occurred_on, ''), member, direction, category,
	amount_cents, note, source, '' AS external_id, created_at, updated_at FROM cash_flows`

// cashFlowSelect picks the external_id-aware query when the schema has the
// column, so a read-only client can still list rows from a version 27 database.
func (s *Store) cashFlowSelect(ctx context.Context) string {
	version, err := s.SchemaVersion(ctx)
	if err == nil && version >= CashFlowExternalIDSchemaVersion {
		return selectCashFlow
	}
	return selectCashFlowLegacy
}

// InsertCashFlows writes every record in one transaction. The service has
// already validated the whole batch.
func (s *Store) InsertCashFlows(ctx context.Context, rows []domain.CashFlow) error {
	if len(rows) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	statement, err := tx.PrepareContext(ctx, `INSERT INTO cash_flows
		(id, month, occurred_on, member, direction, category, amount_cents, note, source, external_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer statement.Close()
	for _, row := range rows {
		if _, err := statement.ExecContext(ctx,
			row.ID, row.Month, nullableText(row.OccurredOn), row.Member, string(row.Direction),
			row.Category, row.AmountCents, row.Note, row.Source, row.ExternalID,
			formatTime(row.CreatedAt), formatTime(row.UpdatedAt)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListCashFlows returns the filtered records newest month first, then newest
// creation, so the detail list reads as a ledger.
func (s *Store) ListCashFlows(ctx context.Context, q domain.CashFlowQuery) ([]domain.CashFlow, error) {
	query := s.cashFlowSelect(ctx) + ` WHERE 1 = 1`
	args := []any{}
	if q.FromMonth != "" {
		query += ` AND month >= ?`
		args = append(args, q.FromMonth)
	}
	if q.ToMonth != "" {
		query += ` AND month <= ?`
		args = append(args, q.ToMonth)
	}
	if q.Member != "" {
		query += ` AND member = ? COLLATE NOCASE`
		args = append(args, q.Member)
	}
	if q.Direction != "" {
		query += ` AND direction = ?`
		args = append(args, q.Direction)
	}
	if q.Category != "" {
		query += ` AND category = ?`
		args = append(args, q.Category)
	}
	// Undated rows sort after dated rows inside the same month, which keeps the
	// ledger stable whether or not occurred_on is filled in.
	query += ` ORDER BY month DESC, COALESCE(occurred_on, month || '-00') DESC, created_at DESC, id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.CashFlow{}
	for rows.Next() {
		row, err := scanCashFlow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *row)
	}
	return out, rows.Err()
}

// GetCashFlow returns nil, nil when the record does not exist.
func (s *Store) GetCashFlow(ctx context.Context, id string) (*domain.CashFlow, error) {
	row, err := scanCashFlow(s.db.QueryRowContext(ctx, s.cashFlowSelect(ctx)+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return row, nil
}

// UpdateCashFlow replaces the editable fields of an existing record.
func (s *Store) UpdateCashFlow(ctx context.Context, row *domain.CashFlow) error {
	res, err := s.db.ExecContext(ctx, `UPDATE cash_flows SET
		month = ?, occurred_on = ?, member = ?, direction = ?, category = ?,
		amount_cents = ?, note = ?, updated_at = ?
		WHERE id = ?`,
		row.Month, nullableText(row.OccurredOn), row.Member, string(row.Direction),
		row.Category, row.AmountCents, row.Note, formatTime(row.UpdatedAt), row.ID)
	if err != nil {
		return err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return domain.ErrCashFlowNotFound
	}
	return nil
}

// DeleteCashFlow reports whether a row was removed.
func (s *Store) DeleteCashFlow(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM cash_flows WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return changed > 0, nil
}

func scanCashFlow(row rowScanner) (*domain.CashFlow, error) {
	var flow domain.CashFlow
	var direction, created, updated string
	if err := row.Scan(&flow.ID, &flow.Month, &flow.OccurredOn, &flow.Member, &direction,
		&flow.Category, &flow.AmountCents, &flow.Note, &flow.Source, &flow.ExternalID,
		&created, &updated); err != nil {
		return nil, err
	}
	flow.Direction = domain.CashFlowDirection(direction)
	flow.CreatedAt = parseTime(created)
	flow.UpdatedAt = parseTime(updated)
	return &flow, nil
}
