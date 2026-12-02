package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
)

func TestPurposeMigrationPreservesV8AccountsAndSnapshots(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "fictional-v8.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() >= "0009" {
			break
		}
		script, err := migrations.ReadFile("migrations/" + entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(string(script)); err != nil {
			t.Fatal(err)
		}
	}
	_, err = db.Exec(`
		CREATE TABLE schema_version(version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);
		INSERT INTO schema_version VALUES (8, '2026-01-10');
		INSERT INTO accounts(id, name, type, created_at, updated_at) VALUES ('a', '虚构账户', 'fund', '2026-01-01', '2026-01-01');
		INSERT INTO accounts(id, name, type, parent_id, created_at, updated_at) VALUES ('b', '虚构组合', 'fund', 'a', '2026-01-01', '2026-01-01');
		INSERT INTO snapshots(id, account_id, as_of, status, source, currency, cash_cents, created_at, confirmed_at)
			VALUES ('s', 'b', '2026-01-01', 'confirmed', 'manual', 'CNY', 12, '2026-01-02', '2026-01-02');
		INSERT INTO snapshot_items(snapshot_id, position, name, market_value_cents) VALUES ('s', 0, '虚构持仓', 123);
		INSERT INTO audit_log(action, account_id, snapshot_id, detail, created_at) VALUES ('confirm', 'b', 's', '虚构记录', '2026-01-02');
	`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	accounts, err := st.ListAccounts(ctx)
	if err != nil || len(accounts) != 2 || accounts[0].PurposeID != domain.UnclassifiedID || accounts[1].PurposeID != domain.UnclassifiedID || accounts[1].ParentID != "a" {
		t.Fatalf("old accounts: %+v, %v", accounts, err)
	}
	got, err := st.PurposeBalances(ctx, "")
	if err != nil || len(got) != 6 {
		t.Fatalf("defaults: %+v, %v", got, err)
	}
	for i, name := range []string{"应急金", "长期投资", "养老", "子女教育", "日常开销", "未分类"} {
		if got[i].Name != name || got[i].TargetCents != nil {
			t.Fatalf("purpose %d: %+v", i, got[i])
		}
	}
	if got[5].TotalCents != 135 {
		t.Fatalf("old holdings: %+v", got[5])
	}
	log, err := st.ListAudit(ctx, "s")
	if err != nil || len(log) != 1 || log[0].Detail != "虚构记录" {
		t.Fatalf("audit: %+v, %v", log, err)
	}
	// A seed removed by a user must stay deleted on subsequent opens.
	svc := domain.NewService(st, 0)
	change, err := svc.SubmitPurposeChange(ctx, domain.PurposeChangeInput{Action: "delete", PurposeID: "daily"})
	if err != nil {
		t.Fatal(err)
	}
	if change.Status != domain.StatusConfirmed {
		t.Fatalf("default deletion status = %s", change.Status)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	purposes, err := reopened.ListPurposes(ctx)
	if err != nil || len(purposes) != 5 {
		t.Fatalf("seeds after reopen: %+v, %v", purposes, err)
	}
}
