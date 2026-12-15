package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/curiselven/mio-money/internal/domain"
)

// IndexCodesSchemaVersion is the migration that adds the display code per
// index name. A read-only server can open databases from this version.
const IndexCodesSchemaVersion = 26

const selectIndexCode = `SELECT index_name, code FROM index_codes`

// ListIndexCodes returns every index display code ordered by index name.
func (s *Store) ListIndexCodes(ctx context.Context) ([]domain.IndexCode, error) {
	rows, err := s.db.QueryContext(ctx, selectIndexCode+` ORDER BY index_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.IndexCode{}
	for rows.Next() {
		var code domain.IndexCode
		if err := rows.Scan(&code.IndexName, &code.Code); err != nil {
			return nil, err
		}
		out = append(out, code)
	}
	return out, rows.Err()
}

// GetIndexCode returns nil, nil when the index has no registered code.
func (s *Store) GetIndexCode(ctx context.Context, indexName string) (*domain.IndexCode, error) {
	var code domain.IndexCode
	err := s.db.QueryRowContext(ctx, selectIndexCode+` WHERE index_name = ?`, indexName).
		Scan(&code.IndexName, &code.Code)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &code, nil
}

// UpsertIndexCode replaces the code of an existing index name.
func (s *Store) UpsertIndexCode(ctx context.Context, code *domain.IndexCode) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO index_codes(index_name, code)
		VALUES (?, ?)
		ON CONFLICT(index_name) DO UPDATE SET code = excluded.code`,
		code.IndexName, code.Code)
	return err
}

// DeleteIndexCode is idempotent: removing a missing mapping is fine.
func (s *Store) DeleteIndexCode(ctx context.Context, indexName string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM index_codes WHERE index_name = ?`, indexName)
	if err != nil {
		return false, err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return changed > 0, nil
}
