package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/curiselven/mio-money/internal/domain"
)

const selectFundIndex = `SELECT code, index_name, created_at, updated_at FROM plan_fund_indexes`

// ListFundIndexes returns every fund code with a tracked index, ordered by
// index name then code.
func (s *Store) ListFundIndexes(ctx context.Context) ([]domain.FundIndex, error) {
	rows, err := s.db.QueryContext(ctx, selectFundIndex+` ORDER BY index_name, code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.FundIndex{}
	for rows.Next() {
		index, err := scanFundIndex(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *index)
	}
	return out, rows.Err()
}

// GetFundIndex returns nil, nil when the code has no tracked index.
func (s *Store) GetFundIndex(ctx context.Context, code string) (*domain.FundIndex, error) {
	index, err := scanFundIndex(s.db.QueryRowContext(ctx,
		selectFundIndex+` WHERE code = ?`, code))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return index, err
}

// UpsertFundIndex keeps the original created_at for an existing code.
func (s *Store) UpsertFundIndex(ctx context.Context, index *domain.FundIndex) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO plan_fund_indexes(code, index_name, created_at, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(code) DO UPDATE SET
			index_name = excluded.index_name,
			updated_at = excluded.updated_at`,
		index.Code, index.IndexName, formatTime(index.CreatedAt), formatTime(index.UpdatedAt))
	return err
}

// DeleteFundIndex is idempotent: removing a missing index is fine.
func (s *Store) DeleteFundIndex(ctx context.Context, code string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM plan_fund_indexes WHERE code = ?`, code)
	if err != nil {
		return false, err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return changed > 0, nil
}

func scanFundIndex(row rowScanner) (*domain.FundIndex, error) {
	var index domain.FundIndex
	var created, updated string
	if err := row.Scan(&index.Code, &index.IndexName, &created, &updated); err != nil {
		return nil, err
	}
	index.CreatedAt = parseTime(created)
	index.UpdatedAt = parseTime(updated)
	return &index, nil
}
