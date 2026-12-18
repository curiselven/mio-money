package store_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/curiselven/mio-money/internal/store"
)

// 防止 token 明文落库、撤销后仍可通过鉴权，或最近连接不更新。
func TestGrantLifecycle(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "fictional.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	createdAt := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	const token = "fictional-grant-token-0123456789"
	created, err := st.CreateGrant(ctx, "grt_example", "示例 Claude Code", store.GrantKindClaudeCode, token, createdAt)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != "grt_example" || created.Label != "示例 Claude Code" ||
		created.ClientKind != store.GrantKindClaudeCode || !created.CreatedAt.Equal(createdAt) {
		t.Fatalf("created = %+v", created)
	}
	if created.LastSeenAt != nil || created.RevokedAt != nil {
		t.Fatalf("new grant should be unused and active: %+v", created)
	}

	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	var hash string
	if err := db.QueryRow(`SELECT token_hash FROM grants WHERE id = 'grt_example'`).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if hash == token || len(hash) != 64 {
		t.Fatalf("token_hash = %q, want a sha256 hex digest", hash)
	}

	id, err := st.AuthenticateGrant(ctx, token)
	if err != nil || id != "grt_example" {
		t.Fatalf("authenticate: id=%q err=%v", id, err)
	}
	grants, err := st.ListGrants(ctx)
	if err != nil || len(grants) != 1 {
		t.Fatalf("grants = %+v, err=%v", grants, err)
	}
	if grants[0].LastSeenAt == nil {
		t.Fatal("last_seen_at was not recorded")
	}

	if err := st.RecordGrantClient(ctx, "grt_example", "claude-code", "2.1.0"); err != nil {
		t.Fatal(err)
	}
	grants, err = st.ListGrants(ctx)
	if err != nil || grants[0].ClientName != "claude-code" || grants[0].ClientVersion != "2.1.0" {
		t.Fatalf("client info = %+v, err=%v", grants, err)
	}

	revokedAt := createdAt.Add(time.Hour)
	if err := st.RevokeGrant(ctx, "grt_example", revokedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AuthenticateGrant(ctx, token); !errors.Is(err, store.ErrGrantInvalid) {
		t.Fatalf("revoked token was accepted: %v", err)
	}
	if again, err := st.EnsureGrantForToken(ctx, token, "默认", store.GrantKindOther, revokedAt); err != nil {
		t.Fatal(err)
	} else if again.ID != "grt_example" || again.RevokedAt == nil {
		t.Fatalf("ensure resurrected a revoked grant: %+v", again)
	}
	if err := st.RevokeGrant(ctx, "grt_example", revokedAt); err != nil {
		t.Fatalf("revoking twice should converge: %v", err)
	}
	if err := st.RevokeGrant(ctx, "grt_missing", revokedAt); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown grant = %v", err)
	}

	if _, err := st.AuthenticateGrant(ctx, "fictional-unknown-token-0123456789"); !errors.Is(err, store.ErrGrantInvalid) {
		t.Fatalf("unknown token = %v", err)
	}
}

// 防止启动时的兼容登记重复插入，或覆盖已有授权。
func TestEnsureGrantForTokenIsIdempotent(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "fictional.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Now().UTC()
	const token = "fictional-cli-token-0123456789"
	first, err := st.EnsureGrantForToken(ctx, token, "默认", store.GrantKindOther, now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.EnsureGrantForToken(ctx, token, "另一个名称", store.GrantKindOther, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID || second.Label != "默认" {
		t.Fatalf("second ensure changed the grant: %+v -> %+v", first, second)
	}
	if _, err := st.EnsureGrantForToken(ctx, "fictional-second-token-0123456789", "命令行", store.GrantKindOther, now); err != nil {
		t.Fatal(err)
	}
	grants, err := st.ListGrants(ctx)
	if err != nil || len(grants) != 2 {
		t.Fatalf("grants = %+v, err=%v", grants, err)
	}
}

// 防止迁移脚本重复执行时报错或改变已有授权。
func TestGrantMigrationIsRepeatable(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "fictional.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if version, err := st.SchemaVersion(ctx); err != nil || version != store.CashFlowExternalIDSchemaVersion {
		t.Fatalf("version = %d, err = %v", version, err)
	}
	if _, err := st.CreateGrant(ctx, "grt_keep", "默认", store.GrantKindOther, "fictional-token-0123456789", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	st.Close()

	body, err := os.ReadFile(filepath.Join("migrations", "0015_grants.sql"))
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := db.Exec(string(body)); err != nil {
			t.Fatalf("rerun %d: %v", i+1, err)
		}
	}
	db.Close()

	st, err = store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	grants, err := st.ListGrants(ctx)
	if err != nil || len(grants) != 1 || grants[0].ID != "grt_keep" {
		t.Fatalf("grants after rerun = %+v, err=%v", grants, err)
	}
}

// 防止只读 CLI 在旧库上写授权失败却没有明确提示。
func TestOpenGrantStoreRequiresGrantTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	if _, err := store.OpenGrantStore(path); err == nil || !strings.Contains(err.Error(), "迁移") {
		t.Fatalf("open old database = %v", err)
	}
}
