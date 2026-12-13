package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Grant is one independently revocable MCP credential. Only the token hash is
// stored; the plaintext token exists in memory when it is created.
type Grant struct {
	ID            string     `json:"id"`
	Label         string     `json:"label"`
	ClientKind    string     `json:"client_kind"`
	ClientName    string     `json:"client_name"`
	ClientVersion string     `json:"client_version"`
	CreatedAt     time.Time  `json:"created_at"`
	LastSeenAt    *time.Time `json:"last_seen_at"`
	RevokedAt     *time.Time `json:"revoked_at"`

	tokenHash string
}

const (
	GrantKindClaudeCode = "claude_code"
	GrantKindCodex      = "codex"
	GrantKindOrca       = "orca"
	GrantKindOther      = "other"
)

// GrantsSchemaVersion is the migration that adds the grants table.
const GrantsSchemaVersion = 15

// ErrGrantInvalid means the presented token has no active grant.
var ErrGrantInvalid = errors.New("grant token is invalid or revoked")

// HashToken maps a presented token to the value stored in grants.token_hash.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// AuthenticateGrant resolves a token to an active grant and records the
// connection time. Revocation is checked in the same statement, so a revoked
// grant is refused on the very next request.
func (s *Store) AuthenticateGrant(ctx context.Context, token string) (string, error) {
	if token == "" {
		return "", ErrGrantInvalid
	}
	var id string
	err := s.db.QueryRowContext(ctx,
		`UPDATE grants SET last_seen_at = ? WHERE token_hash = ? AND revoked_at IS NULL RETURNING id`,
		nowString(), HashToken(token)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrGrantInvalid
	}
	if err != nil {
		return "", err
	}
	return id, nil
}

// CreateGrant stores a hashed token. The caller owns the plaintext token and
// must show it to the user exactly once.
func (s *Store) CreateGrant(ctx context.Context, id, label, clientKind, token string, createdAt time.Time) (Grant, error) {
	if token == "" {
		return Grant{}, errors.New("grant token must not be empty")
	}
	hash := HashToken(token)
	if err := s.insertGrant(ctx, id, label, clientKind, hash, createdAt); err != nil {
		return Grant{}, err
	}
	grant, err := s.grantByTokenHash(ctx, hash)
	if err != nil {
		return Grant{}, err
	}
	return *grant, nil
}

// EnsureGrantForToken registers the token used by an existing installation or
// CLI when it has no grant yet, and leaves an existing grant (including a
// revoked one) untouched. Re-running it converges on one grant per token.
func (s *Store) EnsureGrantForToken(ctx context.Context, token, label, clientKind string, createdAt time.Time) (Grant, error) {
	if token == "" {
		return Grant{}, errors.New("grant token must not be empty")
	}
	hash := HashToken(token)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO grants(id, label, client_kind, token_hash, created_at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT(token_hash) DO NOTHING`,
		newGrantID(), label, clientKind, hash, formatTime(createdAt)); err != nil {
		return Grant{}, err
	}
	grant, err := s.grantByTokenHash(ctx, hash)
	if err != nil {
		return Grant{}, err
	}
	return *grant, nil
}

func (s *Store) insertGrant(ctx context.Context, id, label, clientKind, tokenHash string, createdAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO grants(id, label, client_kind, token_hash, created_at)
		VALUES (?, ?, ?, ?, ?)`, id, label, clientKind, tokenHash, formatTime(createdAt))
	return err
}

func (s *Store) grantByTokenHash(ctx context.Context, hash string) (*Grant, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, label, client_kind, token_hash, client_name, client_version,
		created_at, last_seen_at, revoked_at FROM grants WHERE token_hash = ?`, hash)
	return scanGrant(row)
}

// ListGrants returns every grant, newest first. Revoked grants stay listed so
// the user can see what was connected before.
func (s *Store) ListGrants(ctx context.Context) ([]Grant, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, label, client_kind, token_hash, client_name, client_version,
		created_at, last_seen_at, revoked_at FROM grants ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	grants := []Grant{}
	for rows.Next() {
		grant, err := scanGrant(rows)
		if err != nil {
			return nil, err
		}
		grants = append(grants, *grant)
	}
	return grants, rows.Err()
}

// RevokeGrant disables a grant without deleting its history. Revoking twice
// converges on the same state; an unknown id reports ErrNotFound.
func (s *Store) RevokeGrant(ctx context.Context, id string, revokedAt time.Time) error {
	result, err := s.db.ExecContext(ctx,
		`UPDATE grants SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, formatTime(revokedAt), id)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil {
		return err
	} else if changed > 0 {
		return nil
	}
	var exists int
	err = s.db.QueryRowContext(ctx, `SELECT 1 FROM grants WHERE id = ?`, id).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// RecordGrantClient attaches the MCP initialize clientInfo to the grant that
// carried the request. Fields are bounded so a client cannot grow the row.
func (s *Store) RecordGrantClient(ctx context.Context, grantID, name, version string) error {
	if grantID == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE grants SET client_name = ?, client_version = ? WHERE id = ?`,
		truncateRunes(strings.TrimSpace(name), 100), truncateRunes(strings.TrimSpace(version), 50), grantID)
	return err
}

func scanGrant(row interface{ Scan(...any) error }) (*Grant, error) {
	var grant Grant
	var createdAt string
	var lastSeen, revoked sql.NullString
	if err := row.Scan(&grant.ID, &grant.Label, &grant.ClientKind, &grant.tokenHash, &grant.ClientName,
		&grant.ClientVersion, &createdAt, &lastSeen, &revoked); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	grant.CreatedAt = parseTime(createdAt)
	grant.LastSeenAt = nullableGrantTime(lastSeen)
	grant.RevokedAt = nullableGrantTime(revoked)
	return &grant, nil
}

func nullableGrantTime(value sql.NullString) *time.Time {
	if !value.Valid {
		return nil
	}
	t := parseTime(value.String)
	if t.IsZero() {
		return nil
	}
	return &t
}

func newGrantID() string {
	return "grt_" + strings.ToLower(rand.Text())
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

// OpenGrantStore opens an existing database read-write for grant bookkeeping
// only. The read-only CLI uses it so it can record last_seen_at without running
// migrations or touching financial tables.
func OpenGrantStore(path string) (*Store, error) {
	dsn := path
	if !strings.HasPrefix(dsn, "file:") {
		dsn = "file:" + dsn
	}
	separator := "?"
	if strings.Contains(dsn, "?") {
		separator = "&"
	}
	dsn += separator + "_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	var found int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'grants'`).Scan(&found); err != nil {
		db.Close()
		return nil, err
	}
	if found == 0 {
		db.Close()
		return nil, fmt.Errorf("数据库缺少授权表，请先启动 Mio 桌面完成迁移")
	}
	return &Store{db: db}, nil
}
