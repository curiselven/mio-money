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

// SnapshotTransferSchemaVersion is the migration that adds the explicit
// transfer_cents column to snapshots.
const SnapshotTransferSchemaVersion = 29

// snapshotColumns lists the scanned snapshot columns. A read-only connection
// may open a database from before migration 0029; there transfer_cents reads
// as 0 so every existing query keeps working.
func (s *Store) snapshotColumns(ctx context.Context, prefix string) string {
	version, err := s.SchemaVersion(ctx)
	if err != nil {
		version = 0
	}
	return snapshotColumnsFor(version, prefix)
}

// snapshotColumnsFor builds the column list for a known schema version. Export
// calls it with the version it read inside its own transaction, because the
// single-connection pool would deadlock on a nested query.
func snapshotColumnsFor(version int, prefix string) string {
	transfer := prefix + "transfer_cents"
	if version < SnapshotTransferSchemaVersion {
		transfer = "0 AS transfer_cents"
	}
	return prefix + "id, " + prefix + "account_id, " + prefix + "as_of, " + prefix + "status, " +
		prefix + "source, " + prefix + "source_note, " + prefix + "currency, " + prefix + "cash_cents, " +
		transfer + ", " + prefix + "created_at, " + prefix + "confirmed_at"
}

// TransferCentsSince sums the explicit transfer_cents of the account's
// confirmed snapshots with as_of in (after, to]. A database from before
// migration 0029 has no such column and reports 0.
func (s *Store) TransferCentsSince(ctx context.Context, accountID, after, to string) (int64, error) {
	version, err := s.SchemaVersion(ctx)
	if err != nil {
		return 0, err
	}
	if version < SnapshotTransferSchemaVersion {
		return 0, nil
	}
	q := `SELECT COALESCE(SUM(transfer_cents), 0) FROM snapshots
		WHERE account_id = ? AND status = 'confirmed' AND as_of > ?`
	args := []any{accountID, after}
	if to != "" {
		q += ` AND as_of <= ?`
		args = append(args, to)
	}
	var total int64
	err = s.db.QueryRowContext(ctx, q, args...).Scan(&total)
	return total, err
}

func (s *Store) InsertSnapshot(ctx context.Context, sn *domain.Snapshot) error {
	return s.insertSnapshot(ctx, sn, nil)
}

func (s *Store) InsertSubmittedSnapshot(ctx context.Context, sn *domain.Snapshot, entry domain.AuditEntry) error {
	return s.insertSnapshot(ctx, sn, &entry)
}

func (s *Store) insertSnapshot(ctx context.Context, sn *domain.Snapshot, entry *domain.AuditEntry) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := insertSnapshotTx(ctx, tx, sn); err != nil {
		return err
	}
	if entry != nil {
		if err := insertAuditTx(ctx, tx, *entry); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func insertSnapshotTx(ctx context.Context, tx *sql.Tx, sn *domain.Snapshot) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO snapshots
		(id, account_id, as_of, status, source, source_note, currency, cash_cents, transfer_cents, created_at, confirmed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sn.ID, sn.AccountID, sn.AsOf, sn.Status, sn.Source, sn.SourceNote, sn.Currency,
		nullableCents(sn.CashCents), sn.TransferCents, formatTime(sn.CreatedAt), nullableTime(sn.ConfirmedAt)); err != nil {
		return err
	}
	for i, it := range sn.Items {
		if _, err := tx.ExecContext(ctx, `INSERT INTO snapshot_items
			(snapshot_id, position, name, code, quantity, market_value_cents, cost_cents, note)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			sn.ID, i, it.Name, it.Code, it.Quantity, it.MarketValueCents, nullableCents(it.CostCents), it.Note); err != nil {
			return err
		}
	}
	return nil
}

func insertAuditTx(ctx context.Context, tx *sql.Tx, entry domain.AuditEntry) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_log(action, account_id, snapshot_id, detail, created_at) VALUES (?,?,?,?,?)`,
		entry.Action, entry.AccountID, entry.SnapshotID, entry.Detail, formatTime(entry.CreatedAt))
	return err
}

func (s *Store) GetSnapshot(ctx context.Context, id string) (*domain.Snapshot, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+s.snapshotColumns(ctx, "")+` FROM snapshots WHERE id = ?`, id)
	sn, err := scanSnapshot(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("snapshot %s: %w", id, ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	items, err := s.loadItems(ctx, []string{id})
	if err != nil {
		return nil, err
	}
	sn.Items = items[id]
	return sn, nil
}

func (s *Store) TransitionSnapshot(ctx context.Context, id string, from, to domain.SnapshotStatus, confirmedAt *time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE snapshots SET status = ?, confirmed_at = ? WHERE id = ? AND status = ?`,
		to, nullableTime(confirmedAt), id, from)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *Store) UndoSnapshotIfCurrent(ctx context.Context, accountID, snapshotID string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE snapshots SET status = 'undone' WHERE id = ? AND status = 'confirmed'
		AND id = (SELECT id FROM snapshots WHERE account_id = ? AND status = 'confirmed'
		ORDER BY confirmed_at DESC, rowid DESC LIMIT 1)`, snapshotID, accountID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

const latestConfirmedOrder = ` ORDER BY as_of DESC, confirmed_at DESC, rowid DESC LIMIT 1`

// LastConfirmedBefore returns the latest confirmed snapshot with as_of <= date.
// Empty date means no upper bound.
func (s *Store) LastConfirmedBefore(ctx context.Context, accountID, date string) (*domain.Snapshot, error) {
	q := `SELECT ` + s.snapshotColumns(ctx, "") + `
		FROM snapshots WHERE account_id = ? AND status = 'confirmed'`
	args := []any{accountID}
	if date != "" {
		q += ` AND as_of <= ?`
		args = append(args, date)
	}
	q += latestConfirmedOrder
	sn, err := scanSnapshot(s.db.QueryRowContext(ctx, q, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	items, err := s.loadItems(ctx, []string{sn.ID})
	if err != nil {
		return nil, err
	}
	sn.Items = items[sn.ID]
	return sn, nil
}

// LastConfirmed returns the most recently confirmed snapshot of an account,
// ordered by confirmation time (this is what undo_snapshot reverts).
func (s *Store) LastConfirmed(ctx context.Context, accountID string) (*domain.Snapshot, error) {
	sn, err := scanSnapshot(s.db.QueryRowContext(ctx, `SELECT `+s.snapshotColumns(ctx, "")+` FROM snapshots
		WHERE account_id = ? AND status = 'confirmed'
		ORDER BY confirmed_at DESC, rowid DESC LIMIT 1`, accountID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	items, err := s.loadItems(ctx, []string{sn.ID})
	if err != nil {
		return nil, err
	}
	sn.Items = items[sn.ID]
	return sn, nil
}

// LatestConfirmedPerAccount returns the current confirmed snapshot of every
// account, optionally bounded by as_of.
func (s *Store) LatestConfirmedPerAccount(ctx context.Context, asOf string) ([]*domain.Snapshot, error) {
	q := `SELECT ` + s.snapshotColumns(ctx, "s.") + `
		FROM snapshots s
		WHERE s.status = 'confirmed'`
	args := []any{}
	if asOf != "" {
		q += ` AND s.as_of <= ?`
		args = append(args, asOf)
	}
	q += ` AND NOT EXISTS (
			SELECT 1 FROM snapshots n
			WHERE n.account_id = s.account_id AND n.status = 'confirmed'`
	if asOf != "" {
		q += ` AND n.as_of <= ?`
		args = append(args, asOf)
	}
	q += ` AND (n.as_of > s.as_of OR (n.as_of = s.as_of AND
			       (n.confirmed_at > s.confirmed_at OR (n.confirmed_at = s.confirmed_at AND n.rowid > s.rowid))))
		)`
	q += ` ORDER BY s.account_id`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	var out []*domain.Snapshot
	for rows.Next() {
		sn, err := scanSnapshot(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, sn)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	ids := make([]string, len(out))
	for i, sn := range out {
		ids[i] = sn.ID
	}
	items, err := s.loadItems(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, sn := range out {
		sn.Items = items[sn.ID]
	}
	return out, nil
}

// ListConfirmed returns confirmed snapshots of an account (or all accounts
// when accountID is empty) with as_of in [from, to]. Empty bounds are open.
func (s *Store) ListConfirmed(ctx context.Context, accountID, from, to string) ([]*domain.Snapshot, error) {
	q := `SELECT ` + s.snapshotColumns(ctx, "s.") + `
		FROM snapshots s WHERE s.status = 'confirmed'`
	args := []any{}
	if accountID != "" {
		q += ` AND s.account_id = ?`
		args = append(args, accountID)
	}
	if from != "" {
		q += ` AND s.as_of >= ?`
		args = append(args, from)
	}
	if to != "" {
		q += ` AND s.as_of <= ?`
		args = append(args, to)
	}
	q += ` ORDER BY s.as_of, s.confirmed_at, s.rowid`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	var out []*domain.Snapshot
	for rows.Next() {
		sn, err := scanSnapshot(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, sn)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if len(out) == 0 {
		return []*domain.Snapshot{}, nil
	}
	ids := make([]string, len(out))
	for i, sn := range out {
		ids[i] = sn.ID
	}
	items, err := s.loadItems(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, sn := range out {
		sn.Items = items[sn.ID]
	}
	return out, nil
}

func (s *Store) ListPending(ctx context.Context) ([]*domain.Snapshot, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+s.snapshotColumns(ctx, "s.")+`
		FROM snapshots s WHERE s.status = 'pending' ORDER BY s.created_at`)
	if err != nil {
		return nil, err
	}
	var out []*domain.Snapshot
	for rows.Next() {
		sn, err := scanSnapshot(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, sn)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	ids := make([]string, len(out))
	for i, sn := range out {
		ids[i] = sn.ID
	}
	items, err := s.loadItems(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, sn := range out {
		sn.Items = items[sn.ID]
	}
	return out, nil
}

func (s *Store) AddAudit(ctx context.Context, e domain.AuditEntry) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO audit_log(action, account_id, snapshot_id, detail, created_at)
		VALUES (?, ?, ?, ?, ?)`, e.Action, e.AccountID, e.SnapshotID, e.Detail, formatTime(e.CreatedAt))
	return err
}

func (s *Store) ListAudit(ctx context.Context, snapshotID string) ([]domain.AuditEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, action, account_id, snapshot_id, detail, created_at
		FROM audit_log WHERE snapshot_id = ? ORDER BY id`, snapshotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.AuditEntry{}
	for rows.Next() {
		var entry domain.AuditEntry
		var created string
		if err := rows.Scan(&entry.ID, &entry.Action, &entry.AccountID, &entry.SnapshotID,
			&entry.Detail, &created); err != nil {
			return nil, err
		}
		entry.CreatedAt = parseTime(created)
		out = append(out, entry)
	}
	return out, rows.Err()
}

func (s *Store) loadItems(ctx context.Context, snapshotIDs []string) (map[string][]domain.Item, error) {
	out := map[string][]domain.Item{}
	if len(snapshotIDs) == 0 {
		return out, nil
	}
	placeholders := strings.Repeat("?,", len(snapshotIDs))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, len(snapshotIDs))
	for i, id := range snapshotIDs {
		args[i] = id
	}
	rows, err := s.db.QueryContext(ctx, `SELECT snapshot_id, name, code, quantity, market_value_cents, cost_cents, note
		FROM snapshot_items WHERE snapshot_id IN (`+placeholders+`) ORDER BY snapshot_id, position`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var snapshotID string
		var it domain.Item
		var cost sql.NullInt64
		if err := rows.Scan(&snapshotID, &it.Name, &it.Code, &it.Quantity, &it.MarketValueCents, &cost, &it.Note); err != nil {
			return nil, err
		}
		it.CostCents = centsOf(cost)
		out[snapshotID] = append(out[snapshotID], it)
	}
	return out, rows.Err()
}

func scanSnapshot(row rowScanner) (*domain.Snapshot, error) {
	var sn domain.Snapshot
	var cash sql.NullInt64
	var created string
	var confirmed sql.NullString
	if err := row.Scan(&sn.ID, &sn.AccountID, &sn.AsOf, &sn.Status, &sn.Source, &sn.SourceNote,
		&sn.Currency, &cash, &sn.TransferCents, &created, &confirmed); err != nil {
		return nil, err
	}
	sn.CashCents = centsOf(cash)
	sn.CreatedAt = parseTime(created)
	if confirmed.Valid {
		t := parseTime(confirmed.String)
		sn.ConfirmedAt = &t
	}
	sn.Items = []domain.Item{}
	return &sn, nil
}

func nullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return formatTime(*t)
}
