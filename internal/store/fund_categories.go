package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/curiselven/mio-money/internal/domain"
)

const selectFundCategory = `SELECT code, category, created_at, updated_at FROM plan_fund_categories`

// ListFundCategories returns every classified fund code in category order.
func (s *Store) ListFundCategories(ctx context.Context) ([]domain.FundCategory, error) {
	rows, err := s.db.QueryContext(ctx, selectFundCategory+` ORDER BY category, code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.FundCategory{}
	for rows.Next() {
		category, err := scanFundCategory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *category)
	}
	return out, rows.Err()
}

// GetFundCategory returns nil, nil when the code has no category.
func (s *Store) GetFundCategory(ctx context.Context, code string) (*domain.FundCategory, error) {
	category, err := scanFundCategory(s.db.QueryRowContext(ctx,
		selectFundCategory+` WHERE code = ?`, code))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return category, err
}

// UpsertFundCategory keeps the original created_at for an existing code.
func (s *Store) UpsertFundCategory(ctx context.Context, category *domain.FundCategory) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO plan_fund_categories(code, category, created_at, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(code) DO UPDATE SET
			category = excluded.category,
			updated_at = excluded.updated_at`,
		category.Code, category.Category, formatTime(category.CreatedAt), formatTime(category.UpdatedAt))
	return err
}

// DeleteFundCategory is idempotent: removing a missing classification is fine.
func (s *Store) DeleteFundCategory(ctx context.Context, code string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM plan_fund_categories WHERE code = ?`, code)
	if err != nil {
		return false, err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return changed > 0, nil
}

func scanFundCategory(row rowScanner) (*domain.FundCategory, error) {
	var category domain.FundCategory
	var created, updated string
	if err := row.Scan(&category.Code, &category.Category, &created, &updated); err != nil {
		return nil, err
	}
	category.CreatedAt = parseTime(created)
	category.UpdatedAt = parseTime(updated)
	return &category, nil
}
