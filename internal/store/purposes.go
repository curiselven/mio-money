package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/curiselven/mio-money/internal/domain"
)

func (s *Store) ListPurposes(ctx context.Context) ([]domain.Purpose, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, target_cents FROM purposes ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var purposes []domain.Purpose
	for rows.Next() {
		var p domain.Purpose
		if err := rows.Scan(&p.ID, &p.Name, &p.TargetCents); err != nil {
			return nil, err
		}
		purposes = append(purposes, p)
	}
	return purposes, rows.Err()
}

// Keep assignments, goals and balances in the same SQLite read snapshot.
func (s *Store) PurposeBalances(ctx context.Context, purposeID string) ([]domain.PurposeProgress, error) {
	rows, err := s.db.QueryContext(ctx, `WITH balances AS (
		SELECT a.effective_purpose_id AS purpose_id,
			COALESCE(NULLIF(sn.currency, ''), a.currency) AS currency,
			COALESCE(sn.cash_cents, 0) + COALESCE((
				SELECT SUM(market_value_cents) FROM snapshot_items WHERE snapshot_id = sn.id
			), 0) AS cents
		FROM accounts_with_purpose a JOIN snapshots sn ON sn.id = (
			SELECT id FROM snapshots WHERE account_id = a.id AND status = 'confirmed'`+latestConfirmedOrder+`
		)
		WHERE a.archived = 0 AND a.parent_archived = 0 AND a.type <> 'liability'
	)
	SELECT p.id, p.name, p.target_cents, COALESCE(b.currency, 'CNY'), COALESCE(SUM(b.cents), 0)
	FROM purposes p LEFT JOIN balances b ON b.purpose_id = p.id
	WHERE ? = '' OR p.id = ?
	GROUP BY p.id, b.currency ORDER BY p.id = 'unclassified', p.rowid, b.currency`, purposeID, purposeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.PurposeProgress{}
	for rows.Next() {
		var p domain.Purpose
		var currency string
		var cents int64
		if err := rows.Scan(&p.ID, &p.Name, &p.TargetCents, &currency, &cents); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != p.ID {
			out = append(out, domain.PurposeProgress{Purpose: p})
		}
		row := &out[len(out)-1]
		if currency == "CNY" {
			row.TotalCents = cents
		} else {
			if row.OtherTotalsCents == nil {
				row.OtherTotalsCents = map[string]int64{}
			}
			row.OtherTotalsCents[currency] = cents
		}
	}
	return out, rows.Err()
}

func (s *Store) InsertPurposeChange(ctx context.Context, change *domain.PurposeChange) error {
	data, err := json.Marshal(change)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO purpose_changes(id, preview, status, created_at)
		VALUES (?, ?, 'pending', ?)`, change.ID, string(data), nowString()); err != nil {
		return err
	}
	if change.Status == domain.StatusConfirmed {
		if _, err := resolvePurposeChange(ctx, tx, change.ID, change.Status, ""); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) PendingPurposeChanges(ctx context.Context) ([]domain.PurposeChange, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT preview FROM purpose_changes WHERE status = 'pending' ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.PurposeChange{}
	for rows.Next() {
		var data []byte
		var c domain.PurposeChange
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) ResolvePurposeChange(ctx context.Context, id string, status domain.SnapshotStatus, reason string) (*domain.PurposeChange, error) {
	if status != domain.StatusConfirmed && status != domain.StatusRejected {
		return nil, errors.New("请选择确认或丢弃")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	change, err := resolvePurposeChange(ctx, tx, id, status, reason)
	if err != nil {
		return nil, err
	}
	return change, tx.Commit()
}

func resolvePurposeChange(ctx context.Context, tx *sql.Tx, id string, status domain.SnapshotStatus, reason string) (*domain.PurposeChange, error) {
	var data []byte
	now := nowString()
	err := tx.QueryRowContext(ctx, `UPDATE purpose_changes SET status = ?, resolved_at = ?, reason = ?
		WHERE id = ? AND status = 'pending' RETURNING preview`, status, now, reason, id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("用途变更不存在或已处理")
	}
	if err != nil {
		return nil, err
	}
	var c domain.PurposeChange
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	if status == domain.StatusConfirmed {
		if err := applyPurposeChange(ctx, tx, c, now); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log(action, account_id, snapshot_id, detail, created_at)
		VALUES (?, ?, '', ?, ?)`, "purpose_"+string(status), c.AccountID, c.ID, now); err != nil {
		return nil, err
	}
	c.Status = status
	return &c, nil
}

func applyPurposeChange(ctx context.Context, tx *sql.Tx, c domain.PurposeChange, now string) error {
	var res sql.Result
	var err error
	switch c.Action {
	case "create":
		res, err = tx.ExecContext(ctx, `INSERT INTO purposes(id, name, target_cents) VALUES (?, ?, ?)`,
			c.After.ID, c.After.Name, c.After.TargetCents)
	case "update":
		res, err = tx.ExecContext(ctx, `UPDATE purposes SET name = ?, target_cents = ?
			WHERE id = ? AND name = ? COLLATE BINARY AND target_cents IS ?`,
			c.After.Name, c.After.TargetCents, c.Before.ID, c.Before.Name, c.Before.TargetCents)
	case "delete":
		res, err = tx.ExecContext(ctx, `DELETE FROM purposes WHERE id = ? AND name = ? COLLATE BINARY AND target_cents IS ?`,
			c.Before.ID, c.Before.Name, c.Before.TargetCents)
	case "assign":
		var assignment any = c.After.ID
		if c.Inherit {
			assignment = nil
		}
		res, err = tx.ExecContext(ctx, `UPDATE accounts SET purpose_id = ?, updated_at = ?
			WHERE id IN (SELECT id FROM accounts_with_purpose WHERE id = ? AND archived = 0 AND parent_archived = 0
				AND effective_purpose_id = ? AND inherits_purpose = ?
				AND (NOT ? OR parent_purpose_id = ?))
			AND EXISTS (SELECT 1 FROM purposes WHERE id = ? AND name = ? COLLATE BINARY)
			AND EXISTS (SELECT 1 FROM purposes WHERE id = ? AND name = ? COLLATE BINARY)`,
			assignment, now, c.AccountID, c.Before.ID, c.WasInherited, c.Inherit, c.After.ID,
			c.Before.ID, c.Before.Name, c.After.ID, c.After.Name)
	default:
		return errors.New("未知用途操作")
	}
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed: purposes.name") {
			return errors.New("用途名称已存在")
		}
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		if c.Status == domain.StatusPending {
			return errors.New("账户或用途已变化，请丢弃这条记录并重新提交")
		}
		return errors.New("账户或用途已变化，请刷新后重新提交")
	}
	return err
}
