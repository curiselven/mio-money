package store

import (
	"context"
	"database/sql"

	"github.com/curiselven/mio-money/internal/domain"
)

// IndexQuotesSchemaVersion is the migration that adds stored index quotes. A
// read-only server only exposes the quote read tool when the database is at
// least this version.
const IndexQuotesSchemaVersion = 23

const selectIndexQuote = `SELECT index_name, as_of, close, change_pct, pe_ttm, pb, pe_percentile_3y, source, fetched_at FROM index_quotes`

// UpsertIndexQuotes writes every quote in one transaction. Re-submitting the
// same (index_name, as_of) replaces the stored metrics, source and fetched_at.
func (s *Store) UpsertIndexQuotes(ctx context.Context, quotes []domain.IndexQuote) error {
	if len(quotes) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	statement, err := tx.PrepareContext(ctx, `INSERT INTO index_quotes
		(index_name, as_of, close, change_pct, pe_ttm, pb, pe_percentile_3y, source, fetched_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(index_name, as_of) DO UPDATE SET
			close = excluded.close,
			change_pct = excluded.change_pct,
			pe_ttm = excluded.pe_ttm,
			pb = excluded.pb,
			pe_percentile_3y = excluded.pe_percentile_3y,
			source = excluded.source,
			fetched_at = excluded.fetched_at`)
	if err != nil {
		return err
	}
	defer statement.Close()
	for _, quote := range quotes {
		if _, err := statement.ExecContext(ctx,
			quote.IndexName, quote.AsOf, nullableFloat(quote.Close), nullableFloat(quote.ChangePct),
			nullableFloat(quote.PETTM), nullableFloat(quote.PB), nullableFloat(quote.PEPercentile3Y),
			quote.Source, formatTime(quote.FetchedAt)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LatestIndexQuotes returns the newest row per index, ordered by index name.
func (s *Store) LatestIndexQuotes(ctx context.Context) ([]domain.IndexQuote, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT q.index_name, q.as_of, q.close, q.change_pct, q.pe_ttm, q.pb,
			q.pe_percentile_3y, q.source, q.fetched_at
		FROM index_quotes q
		JOIN (SELECT index_name, MAX(as_of) AS as_of FROM index_quotes GROUP BY index_name) latest
			ON latest.index_name = q.index_name AND latest.as_of = q.as_of
		ORDER BY q.index_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.IndexQuote{}
	for rows.Next() {
		quote, err := scanIndexQuote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *quote)
	}
	return out, rows.Err()
}

// ListIndexQuotes returns one index's history ordered by data date.
func (s *Store) ListIndexQuotes(ctx context.Context, indexName string) ([]domain.IndexQuote, error) {
	rows, err := s.db.QueryContext(ctx, selectIndexQuote+` WHERE index_name = ? ORDER BY as_of`, indexName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.IndexQuote{}
	for rows.Next() {
		quote, err := scanIndexQuote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *quote)
	}
	return out, rows.Err()
}

func scanIndexQuote(row rowScanner) (*domain.IndexQuote, error) {
	var quote domain.IndexQuote
	var closeValue, change, pe, pb, percentile sql.NullFloat64
	var fetched string
	if err := row.Scan(&quote.IndexName, &quote.AsOf, &closeValue, &change, &pe, &pb,
		&percentile, &quote.Source, &fetched); err != nil {
		return nil, err
	}
	quote.Close = floatOf(closeValue)
	quote.ChangePct = floatOf(change)
	quote.PETTM = floatOf(pe)
	quote.PB = floatOf(pb)
	quote.PEPercentile3Y = floatOf(percentile)
	quote.FetchedAt = parseTime(fetched)
	return &quote, nil
}

func nullableFloat(value *float64) any {
	if value == nil {
		return nil
	}
	return *value
}

func floatOf(value sql.NullFloat64) *float64 {
	if !value.Valid {
		return nil
	}
	number := value.Float64
	return &number
}
