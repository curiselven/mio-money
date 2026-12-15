package store

import (
	"context"

	"github.com/curiselven/mio-money/internal/domain"
)

// IndexDailySchemaVersion is the migration that adds stored index daily
// closes. A read-only server only exposes the daily history read tool when the
// database is at least this version.
const IndexDailySchemaVersion = 25

const selectIndexDaily = `SELECT index_name, trade_date, close, source, fetched_at FROM index_daily`

// UpsertIndexDaily writes every daily close in one transaction. Re-submitting
// the same (index_name, trade_date) replaces the stored close, source and
// fetched_at.
func (s *Store) UpsertIndexDaily(ctx context.Context, rows []domain.IndexDaily) error {
	if len(rows) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	statement, err := tx.PrepareContext(ctx, `INSERT INTO index_daily
		(index_name, trade_date, close, source, fetched_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(index_name, trade_date) DO UPDATE SET
			close = excluded.close,
			source = excluded.source,
			fetched_at = excluded.fetched_at`)
	if err != nil {
		return err
	}
	defer statement.Close()
	for _, row := range rows {
		if _, err := statement.ExecContext(ctx,
			row.IndexName, row.TradeDate, row.Close, row.Source, formatTime(row.FetchedAt)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListIndexDaily returns one index's daily closes within the optional date
// bounds ordered by trade_date ascending. When limited, the newest rows are
// kept.
func (s *Store) ListIndexDaily(ctx context.Context, indexName, from, to string, limit int) ([]domain.IndexDaily, error) {
	query := selectIndexDaily + ` WHERE index_name = ?`
	args := []any{indexName}
	if from != "" {
		query += ` AND trade_date >= ?`
		args = append(args, from)
	}
	if to != "" {
		query += ` AND trade_date <= ?`
		args = append(args, to)
	}
	query += ` ORDER BY trade_date DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.IndexDaily{}
	for rows.Next() {
		row, err := scanIndexDaily(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// IndexDailyWindow returns each index's rows from its latest trade date back
// five calendar years (inclusive), ordered by index name and trade date. It
// also carries the earliest stored trade date per index so callers can tell
// whether the stored history covers the full window.
func (s *Store) IndexDailyWindow(ctx context.Context) ([]domain.IndexDailySeries, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT d.index_name, d.trade_date, d.close, d.source, d.fetched_at, m.first_date
		FROM index_daily d
		JOIN (
			SELECT index_name, MAX(trade_date) AS latest, MIN(trade_date) AS first_date
			FROM index_daily GROUP BY index_name
		) m ON m.index_name = d.index_name
		WHERE d.trade_date >= date(m.latest, '-5 years')
		ORDER BY d.index_name, d.trade_date`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.IndexDailySeries{}
	for rows.Next() {
		var row domain.IndexDaily
		var firstDate, fetched string
		if err := rows.Scan(&row.IndexName, &row.TradeDate, &row.Close, &row.Source, &fetched, &firstDate); err != nil {
			return nil, err
		}
		row.FetchedAt = parseTime(fetched)
		if len(out) == 0 || out[len(out)-1].IndexName != row.IndexName {
			out = append(out, domain.IndexDailySeries{IndexName: row.IndexName, FirstDate: firstDate})
		}
		series := &out[len(out)-1]
		series.Rows = append(series.Rows, row)
	}
	return out, rows.Err()
}

func scanIndexDaily(row rowScanner) (*domain.IndexDaily, error) {
	var daily domain.IndexDaily
	var fetched string
	if err := row.Scan(&daily.IndexName, &daily.TradeDate, &daily.Close, &daily.Source, &fetched); err != nil {
		return nil, err
	}
	daily.FetchedAt = parseTime(fetched)
	return &daily, nil
}
