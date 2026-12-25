package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
)

// TransfersSchemaVersion is the migration that adds the internal transfers
// table. A read-only server only exposes list_transfers when the database is at
// least this version.
const TransfersSchemaVersion = 30

const transferColumns = `t.id, t.as_of, t.from_account_id, fa.name, t.to_account_id, ta.name,
	t.amount_cents, t.note, t.from_snapshot_id, t.to_snapshot_id,
	COALESCE(fs.status, ''), COALESCE(ts.status, ''), t.created_at, t.undone_at`

const transferFrom = ` FROM transfers t
	JOIN accounts fa ON fa.id = t.from_account_id
	JOIN accounts ta ON ta.id = t.to_account_id
	LEFT JOIN snapshots fs ON fs.id = t.from_snapshot_id
	LEFT JOIN snapshots ts ON ts.id = t.to_snapshot_id`

func scanTransfer(row rowScanner) (*domain.Transfer, error) {
	var t domain.Transfer
	var fromStatus, toStatus, created string
	var undone sql.NullString
	if err := row.Scan(&t.ID, &t.AsOf, &t.FromAccountID, &t.FromAccountName, &t.ToAccountID, &t.ToAccountName,
		&t.AmountCents, &t.Note, &t.FromSnapshotID, &t.ToSnapshotID,
		&fromStatus, &toStatus, &created, &undone); err != nil {
		return nil, err
	}
	t.Status = domain.TransferStatusFromSnapshots(domain.SnapshotStatus(fromStatus), domain.SnapshotStatus(toStatus))
	t.CreatedAt = parseTime(created)
	if undone.Valid {
		at := parseTime(undone.String)
		t.UndoneAt = &at
	}
	return &t, nil
}

// InsertTransfer writes the transfer row, both generated snapshots and their
// audit entries in one transaction. Before writing, it confirms each account's
// latest confirmed snapshot on or before as_of is still the base the service
// built from, so a concurrent write cannot leave a silently wrong balance.
func (s *Store) InsertTransfer(ctx context.Context, t *domain.Transfer, fromSnapshot, toSnapshot *domain.Snapshot, fromBaseID, toBaseID string, entries []domain.AuditEntry) error {
	return s.insertTransfer(ctx, t, fromSnapshot, toSnapshot, fromBaseID, toBaseID, entries, nil)
}

// InsertTransferWithRun writes the transfer, both snapshots and the recurring
// plan run in the same transaction so a crash cannot duplicate the transfer.
func (s *Store) InsertTransferWithRun(ctx context.Context, t *domain.Transfer, fromSnapshot, toSnapshot *domain.Snapshot, fromBaseID, toBaseID string, entries []domain.AuditEntry, run *domain.RecurringRun) error {
	return s.insertTransfer(ctx, t, fromSnapshot, toSnapshot, fromBaseID, toBaseID, entries, run)
}

func (s *Store) insertTransfer(ctx context.Context, t *domain.Transfer, fromSnapshot, toSnapshot *domain.Snapshot, fromBaseID, toBaseID string, entries []domain.AuditEntry, run *domain.RecurringRun) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := verifyTransferBase(ctx, tx, fromSnapshot.AccountID, t.AsOf, fromBaseID); err != nil {
		return err
	}
	if err := verifyTransferBase(ctx, tx, toSnapshot.AccountID, t.AsOf, toBaseID); err != nil {
		return err
	}
	if err := insertSnapshotTx(ctx, tx, fromSnapshot); err != nil {
		return err
	}
	if err := insertSnapshotTx(ctx, tx, toSnapshot); err != nil {
		return err
	}
	for _, entry := range entries {
		if err := insertAuditTx(ctx, tx, entry); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO transfers
		(id, as_of, from_account_id, to_account_id, amount_cents, note, from_snapshot_id, to_snapshot_id, created_at, undone_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.AsOf, t.FromAccountID, t.ToAccountID, t.AmountCents, t.Note,
		t.FromSnapshotID, t.ToSnapshotID, formatTime(t.CreatedAt), nullableTime(t.UndoneAt)); err != nil {
		return err
	}
	if run != nil {
		if err := insertRecurringRunTx(ctx, tx, run); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func verifyTransferBase(ctx context.Context, tx *sql.Tx, accountID, asOf, want string) error {
	if want == "" {
		return domain.ErrTransferConflict
	}
	var id string
	err := tx.QueryRowContext(ctx, `SELECT id FROM snapshots WHERE account_id = ? AND status = 'confirmed' AND as_of <= ?
		ORDER BY as_of DESC, confirmed_at DESC, rowid DESC LIMIT 1`, accountID, asOf).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrTransferConflict
	}
	if err != nil {
		return err
	}
	if id != want {
		return domain.ErrTransferConflict
	}
	return nil
}

// GetTransfer returns one transfer with account names and derived status.
func (s *Store) GetTransfer(ctx context.Context, id string) (*domain.Transfer, error) {
	version, err := s.SchemaVersion(ctx)
	if err != nil {
		return nil, err
	}
	if version < TransfersSchemaVersion {
		return nil, fmt.Errorf("%w: %s", domain.ErrTransferNotFound, id)
	}
	t, err := scanTransfer(s.db.QueryRowContext(ctx, `SELECT `+transferColumns+transferFrom+` WHERE t.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: %s", domain.ErrTransferNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	return t, nil
}

// ListTransfers returns the newest transfers first. A database from before
// migration 0030 has no transfers table and reports none.
func (s *Store) ListTransfers(ctx context.Context, limit int) ([]domain.Transfer, error) {
	out := []domain.Transfer{}
	version, err := s.SchemaVersion(ctx)
	if err != nil {
		return nil, err
	}
	if version < TransfersSchemaVersion {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+transferColumns+transferFrom+`
		ORDER BY t.created_at DESC, t.rowid DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		t, err := scanTransfer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// UndoTransfer marks both generated snapshots undone and records undone_at in
// one transaction. Each snapshot is only undone when it is still its account's
// latest confirmed snapshot; if either moved on, nothing changes and ok is
// false.
func (s *Store) UndoTransfer(ctx context.Context, transferID, fromAccountID, fromSnapshotID, toAccountID, toSnapshotID string, at time.Time, entries []domain.AuditEntry) (bool, error) {
	return s.undoTransfer(ctx, transferID, fromAccountID, fromSnapshotID, toAccountID, toSnapshotID, at, entries, "")
}

// UndoTransferWithRun also marks the recurring run undone in the same
// transaction when runID is non-empty.
func (s *Store) UndoTransferWithRun(ctx context.Context, transferID, fromAccountID, fromSnapshotID, toAccountID, toSnapshotID string, at time.Time, entries []domain.AuditEntry, runID string) (bool, error) {
	return s.undoTransfer(ctx, transferID, fromAccountID, fromSnapshotID, toAccountID, toSnapshotID, at, entries, runID)
}

func (s *Store) undoTransfer(ctx context.Context, transferID, fromAccountID, fromSnapshotID, toAccountID, toSnapshotID string, at time.Time, entries []domain.AuditEntry, runID string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	ok, err := undoSnapshotIfCurrentTx(ctx, tx, fromAccountID, fromSnapshotID)
	if err != nil || !ok {
		return false, err
	}
	ok, err = undoSnapshotIfCurrentTx(ctx, tx, toAccountID, toSnapshotID)
	if err != nil || !ok {
		return false, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE transfers SET undone_at = ? WHERE id = ? AND undone_at IS NULL`,
		formatTime(at), transferID)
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
	if runID != "" {
		res, err = tx.ExecContext(ctx, `UPDATE recurring_plan_runs SET status = 'undone' WHERE id = ? AND status <> 'undone'`, runID)
		if err != nil {
			return false, err
		}
		changed, err = res.RowsAffected()
		if err != nil {
			return false, err
		}
		if changed == 0 {
			return false, nil
		}
	}
	for _, entry := range entries {
		if err := insertAuditTx(ctx, tx, entry); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func undoSnapshotIfCurrentTx(ctx context.Context, tx *sql.Tx, accountID, snapshotID string) (bool, error) {
	res, err := tx.ExecContext(ctx, `UPDATE snapshots SET status = 'undone' WHERE id = ? AND status = 'confirmed'
		AND id = (SELECT id FROM snapshots WHERE account_id = ? AND status = 'confirmed'
		ORDER BY confirmed_at DESC, rowid DESC LIMIT 1)`, snapshotID, accountID)
	if err != nil {
		return false, err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return changed > 0, nil
}
