package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/curiselven/mio-money/internal/domain"
)

const selectAccount = `SELECT id, name, platform, type, currency, owner, parent_id, effective_purpose_id,
	inherits_purpose, classification, archived, created_at, updated_at FROM accounts_with_purpose`

func (s *Store) GetAccount(ctx context.Context, id string) (*domain.Account, error) {
	row := s.db.QueryRowContext(ctx, selectAccount+` WHERE id = ?`, id)
	a, err := scanAccount(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("account %s: %w", id, ErrNotFound)
	}
	return a, err
}

func (s *Store) UpsertAccount(ctx context.Context, a *domain.Account) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO accounts(id, name, platform, type, currency, owner, parent_id, purpose_id, classification, archived, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			platform = excluded.platform,
			type = excluded.type,
			currency = excluded.currency,
			owner = excluded.owner,
			parent_id = excluded.parent_id,
			classification = excluded.classification,
            archived = excluded.archived,
			updated_at = excluded.updated_at`,
		a.ID, a.Name, a.Platform, a.Type, a.Currency, a.Owner, nullableText(a.ParentID), a.Classification, a.Archived,
		formatTime(a.CreatedAt), formatTime(a.UpdatedAt))
	if err != nil {
		if strings.Contains(err.Error(), "accounts_sibling_name_unique") {
			if a.ParentID == "" {
				return errors.New("同名账户已存在，请换一个名称")
			}
			return errors.New("该账户下已有同名组合，请换一个名称")
		}
		return err
	}
	if owner := strings.TrimSpace(a.Owner); owner != "" {
		now := nowString()
		if _, err := tx.ExecContext(ctx, `INSERT INTO family_members(id, name, position, created_at, updated_at)
			SELECT 'mem_' || lower(hex(randomblob(8))), ?, COALESCE((SELECT MAX(position) + 1 FROM family_members), 0), ?, ?
			WHERE NOT EXISTS (SELECT 1 FROM family_members WHERE name = ? COLLATE NOCASE)`,
			owner, now, now, owner); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListAccounts(ctx context.Context) ([]domain.Account, error) {
	rows, err := s.db.QueryContext(ctx, selectAccount+` ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Account{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

// LastConfirmedDates maps account id to the as_of date of its latest confirmed snapshot.
func (s *Store) LastConfirmedDates(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT account_id, MAX(as_of) FROM snapshots
		WHERE status = 'confirmed' GROUP BY account_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, asOf string
		if err := rows.Scan(&id, &asOf); err != nil {
			return nil, err
		}
		out[id] = asOf
	}
	return out, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAccount(row rowScanner) (*domain.Account, error) {
	var a domain.Account
	var created, updated string
	var parent sql.NullString
	if err := row.Scan(&a.ID, &a.Name, &a.Platform, &a.Type, &a.Currency, &a.Owner, &parent, &a.PurposeID, &a.InheritsPurpose, &a.Classification, &a.Archived, &created, &updated); err != nil {
		return nil, err
	}
	a.ParentID = parent.String
	a.CreatedAt = parseTime(created)
	a.UpdatedAt = parseTime(updated)
	return &a, nil
}

func (s *Store) HasChildren(ctx context.Context, accountID string) (bool, error) {
	var found int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM accounts WHERE parent_id = ? AND archived = 0 LIMIT 1`, accountID).Scan(&found)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) HasAnySnapshot(ctx context.Context, accountID string) (bool, error) {
	var found int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM snapshots WHERE account_id = ? LIMIT 1`, accountID).Scan(&found)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}
