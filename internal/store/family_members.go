package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/curiselven/mio-money/internal/domain"
)

const maxFamilyMemberNameRunes = 30

const selectFamilyMember = `SELECT id, name, position, created_at, updated_at FROM family_members`

// FamilyMembersSchemaVersion is the migration that adds the member registry.
const FamilyMembersSchemaVersion = 22

func newFamilyMemberID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return "mem_" + hex.EncodeToString(b)
}

func normalizeFamilyMemberName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("成员名称不能为空")
	}
	if utf8.RuneCountInString(name) > maxFamilyMemberNameRunes {
		return "", fmt.Errorf("成员名称不能超过 %d 个字", maxFamilyMemberNameRunes)
	}
	if strings.EqualFold(name, domain.UnownedScope) {
		return "", errors.New("成员名称不可用")
	}
	return name, nil
}

func scanFamilyMember(row rowScanner) (*domain.FamilyMember, error) {
	var member domain.FamilyMember
	var created, updated string
	if err := row.Scan(&member.ID, &member.Name, &member.Position, &created, &updated); err != nil {
		return nil, err
	}
	member.CreatedAt = parseTime(created)
	member.UpdatedAt = parseTime(updated)
	return &member, nil
}

// ListFamilyMembers returns members in the owner-chosen order.
func (s *Store) ListFamilyMembers(ctx context.Context) ([]domain.FamilyMember, error) {
	rows, err := s.db.QueryContext(ctx, selectFamilyMember+` ORDER BY position, created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.FamilyMember{}
	for rows.Next() {
		member, err := scanFamilyMember(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *member)
	}
	return out, rows.Err()
}

func (s *Store) AddFamilyMember(ctx context.Context, name string) (*domain.FamilyMember, error) {
	name, err := normalizeFamilyMemberName(name)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var exists int
	err = tx.QueryRowContext(ctx, `SELECT 1 FROM family_members WHERE name = ? COLLATE NOCASE LIMIT 1`, name).Scan(&exists)
	if err == nil {
		return nil, errors.New("成员名称已存在")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	var position int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(position) + 1, 0) FROM family_members`).Scan(&position); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	member := &domain.FamilyMember{ID: newFamilyMemberID(), Name: name, Position: position, CreatedAt: now, UpdatedAt: now}
	if _, err := tx.ExecContext(ctx, `INSERT INTO family_members(id, name, position, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)`, member.ID, member.Name, member.Position, formatTime(now), formatTime(now)); err != nil {
		if strings.Contains(err.Error(), "family_members_name_unique") {
			return nil, errors.New("成员名称已存在")
		}
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return member, nil
}

// RenameFamilyMember updates the registry row and every account owned by the
// member in one transaction, so a rename never leaves orphaned owners.
func (s *Store) RenameFamilyMember(ctx context.Context, id, name string) (*domain.FamilyMember, error) {
	name, err := normalizeFamilyMemberName(name)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	member, err := scanFamilyMember(tx.QueryRowContext(ctx, selectFamilyMember+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("成员不存在")
	}
	if err != nil {
		return nil, err
	}
	var exists int
	err = tx.QueryRowContext(ctx, `SELECT 1 FROM family_members WHERE name = ? COLLATE NOCASE AND id <> ? LIMIT 1`, name, id).Scan(&exists)
	if err == nil {
		return nil, errors.New("成员名称已存在")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `UPDATE family_members SET name = ?, updated_at = ? WHERE id = ?`,
		name, formatTime(now), id); err != nil {
		if strings.Contains(err.Error(), "family_members_name_unique") {
			return nil, errors.New("成员名称已存在")
		}
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET owner = ?, updated_at = ?
		WHERE trim(owner) = trim(?) COLLATE NOCASE`, name, formatTime(now), member.Name); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET owner = ?, updated_at = ?
		WHERE parent_id IN (SELECT id FROM accounts WHERE parent_id IS NULL AND owner = ?)`,
		name, formatTime(now), name); err != nil {
		return nil, err
	}
	// Cash flow records store the member display name, so a rename must carry
	// them along or the member's monthly totals would split in two.
	if _, err := tx.ExecContext(ctx, `UPDATE cash_flows SET member = ?, updated_at = ?
		WHERE trim(member) = trim(?) COLLATE NOCASE`, name, formatTime(now), member.Name); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	member.Name = name
	member.UpdatedAt = now
	return member, nil
}

// DeleteFamilyMember refuses while any account, archived or active, is owned
// by the member (directly or through its parent portfolio).
func (s *Store) DeleteFamilyMember(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var name string
	err = tx.QueryRowContext(ctx, `SELECT name FROM family_members WHERE id = ?`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("成员不存在")
	}
	if err != nil {
		return err
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts a
		WHERE trim(a.owner) = trim(?) COLLATE NOCASE
		   OR (a.parent_id IS NOT NULL AND EXISTS (
		       SELECT 1 FROM accounts p WHERE p.id = a.parent_id AND trim(p.owner) = trim(?) COLLATE NOCASE
		   ))`, name, name).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("该成员名下还有 %d 个账户，请先改归属后再删除", count)
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM cash_flows
		WHERE trim(member) = trim(?) COLLATE NOCASE`, name).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("该成员还有 %d 条收支记录，请先修改记录归属后再删除", count)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM family_members WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}
