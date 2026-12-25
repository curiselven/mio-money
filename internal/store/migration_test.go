package store_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

// TestLoanMigrationKeepsExistingData builds a database at migration 1, then
// opens it with store.Open so 0002 rebuilds snapshots without losing rows.
func TestLoanMigrationKeepsExistingData(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	init, err := os.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(init)); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, stmt := range []string{
		`INSERT INTO schema_version(version, applied_at) VALUES (1, '` + now + `')`,
		`INSERT INTO accounts(id, name, type, created_at, updated_at) VALUES ('acc_old', '旧账户', 'liability', '` + now + `', '` + now + `')`,
		`INSERT INTO snapshots(id, account_id, as_of, status, source, currency, cash_cents, created_at)
			VALUES ('snp_old', 'acc_old', '2026-01-01', 'confirmed', 'manual', 'CNY', -1000, '` + now + `')`,
		`INSERT INTO snapshot_items(snapshot_id, position, name, market_value_cents) VALUES ('snp_old', 0, '旧持仓', 100)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	snapshot, err := st.GetSnapshot(ctx, "snp_old")
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.CashCents == nil || *snapshot.CashCents != -1000 || len(snapshot.Items) != 1 {
		t.Fatalf("snapshot after migration = %+v", snapshot)
	}
	cash := int64(-900)
	if err := st.InsertSnapshot(ctx, &domain.Snapshot{
		ID: "snp_loan", AccountID: "acc_old", AsOf: "2026-02-01", Status: domain.StatusConfirmed,
		Source: domain.SourceLoan, Currency: "CNY", CashCents: &cash, CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("insert loan snapshot: %v", err)
	}
	has, err := st.HasSnapshotAt(ctx, "acc_old", "2026-02-01")
	if err != nil || !has {
		t.Fatalf("has snapshot = %v, err = %v", has, err)
	}
}

// TestLoanHistoryMigrationKeepsAnchorLoan builds a 0002 database with anchor
// terms, then opens it so 0003 runs on top without touching the loans row.
// 防止旧库升级时改变贷款、误标账户或丢失偏好。
func TestLoanHistoryMigrationKeepsAnchorLoan(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v2.db")
	init, err := os.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	loans, err := os.ReadFile("migrations/0002_loans.sql")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(init)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(loans)); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, stmt := range []string{
		`INSERT INTO schema_version(version, applied_at) VALUES (1, '` + now + `'), (2, '` + now + `')`,
		`INSERT INTO accounts(id, name, type, created_at, updated_at) VALUES ('acc_old', '旧房贷', 'liability', '` + now + `', '` + now + `')`,
		`INSERT INTO loans(account_id, anchor_date, anchor_principal_cents, annual_rate, method, payment_day, remaining_periods, created_at, updated_at)
		 VALUES ('acc_old', '2026-01-01', 100000000, '3.10', 'equal_installment', 20, 240, '` + now + `', '` + now + `')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	loan, err := st.GetLoan(ctx, "acc_old")
	if err != nil || loan == nil || loan.DayCount != domain.Act360 || loan.AnchorPrincipalCents != 100_000_000 {
		t.Fatalf("loan = %+v, err = %v", loan, err)
	}
	account, err := st.GetAccount(ctx, "acc_old")
	if err != nil || account.Classification != "" {
		t.Fatalf("旧账户分类 %+v, %v", account, err)
	}
	prefs, err := st.Preferences(ctx)
	if err != nil || !prefs.IncludeRealEstate || prefs.ConfirmLargeChanges || prefs.UpDownColors != domain.UpDownColorsRedUp {
		t.Fatalf("升级后的偏好 %+v, %v", prefs, err)
	}
	layout, err := st.AccountLayout(ctx)
	if err != nil || layout.Mode != "manual" || len(layout.Order) != 0 || len(layout.Collapsed) != 0 {
		t.Fatalf("升级后的账户列表偏好 %+v, %v", layout, err)
	}
	if _, err := st.UpdateAccountLayout(ctx, store.AccountLayout{Order: map[string][]string{"cash": {"example_b", "example_a"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateAccountLayout(ctx, store.AccountLayout{Mode: "amount", Collapsed: map[string]bool{"other": true}}); err != nil {
		t.Fatal(err)
	}
	if err = st.SetIncludeRealEstate(ctx, false); err != nil {
		t.Fatal(err)
	}
	if err = st.SetConfirmLargeChanges(ctx, true); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	layout, err = reopened.AccountLayout(ctx)
	if err != nil || layout.Mode != "amount" || !layout.Collapsed["other"] || !slices.Equal(layout.Order["cash"], []string{"example_b", "example_a"}) {
		t.Fatalf("重开数据库后账户列表偏好 %+v, %v", layout, err)
	}
	prefs, err = reopened.Preferences(ctx)
	if err != nil || prefs.IncludeRealEstate || !prefs.ConfirmLargeChanges || prefs.UpDownColors != domain.UpDownColorsRedUp {
		t.Fatalf("重开数据库后 %+v, %v", prefs, err)
	}
	if history, err := st.GetLoanHistory(ctx, "acc_old"); err != nil || history != nil {
		t.Fatalf("history = %+v, err = %v", history, err)
	}
	if version, err := st.SchemaVersion(ctx); err != nil || version != store.RecurringPlansSchemaVersion {
		t.Fatalf("version = %d, err = %v", version, err)
	}
}

// TestDisbursementMigrationKeepsHistory builds a 0003 database with a history
// plan, then opens it so 0004 adds the column and 0005 backfills principal_rule.
// 防止旧历史计划在升级后丢失调息规则或采用错误的计息基准。
func TestDisbursementMigrationKeepsHistory(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v3.db")
	scripts := make([]string, 0, 3)
	for _, name := range []string{"0001_init.sql", "0002_loans.sql", "0003_loan_histories.sql"} {
		body, err := os.ReadFile(filepath.Join("migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		scripts = append(scripts, string(body))
	}
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatal(err)
	}
	for _, script := range scripts {
		if _, err := db.Exec(script); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, stmt := range []string{
		`INSERT INTO schema_version(version, applied_at) VALUES (1, '` + now + `'), (2, '` + now + `'), (3, '` + now + `')`,
		`INSERT INTO accounts(id, name, type, created_at, updated_at) VALUES ('acc_old', '旧房贷', 'liability', '` + now + `', '` + now + `')`,
		`INSERT INTO loan_histories(account_id, original_principal_cents, first_payment_date, total_periods, method,
			initial_annual_rate, rate_changes, prepayments, created_at, updated_at)
		 VALUES ('acc_old', 100000000, '2026-01-20', 360, 'equal_installment', '4.90',
			'[{"date":"2026-01-01","annual_rate":"4.70"},{"date":"2026-06-01","annual_rate":"4.50","principal_rule":"old_schedule"}]', '[]', '` + now + `', '` + now + `')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	history, err := st.GetLoanHistory(ctx, "acc_old")
	if err != nil || history == nil || history.DayCount != domain.Act360 || history.TotalPeriods != 360 || len(history.RateChanges) != 2 {
		t.Fatalf("history = %+v, err = %v", history, err)
	}
	// 0005 backfills the missing rule and keeps an explicit one.
	if history.RateChanges[0].PrincipalRule != domain.PrincipalNewSchedule ||
		history.RateChanges[1].PrincipalRule != domain.PrincipalOldSchedule {
		t.Fatalf("rules = %+v", history.RateChanges)
	}
	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	var storedRule string
	if err := raw.QueryRow(`SELECT json_extract(rate_changes, '$[0].principal_rule')
		FROM loan_histories WHERE account_id = 'acc_old'`).Scan(&storedRule); err != nil {
		t.Fatal(err)
	}
	if storedRule != "new_schedule" {
		t.Fatalf("migration stored rule = %q", storedRule)
	}
	if history.DisbursementDate != "" {
		t.Fatalf("disbursement = %q", history.DisbursementDate)
	}
	history.DisbursementDate = "2025-12-15"
	history.UpdatedAt = time.Now().UTC()
	if err := st.UpsertLoanHistory(ctx, history); err != nil {
		t.Fatal(err)
	}
	updated, err := st.GetLoanHistory(ctx, "acc_old")
	if err != nil || updated == nil || updated.DisbursementDate != "2025-12-15" {
		t.Fatalf("updated = %+v, err = %v", updated, err)
	}
	if version, err := st.SchemaVersion(ctx); err != nil || version != store.RecurringPlansSchemaVersion {
		t.Fatalf("version = %d, err = %v", version, err)
	}
}

// 防止升级后丢失旧快照或无法导入新快照。
func TestEfundSourceMigrationKeepsSnapshots(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v5.db")
	names := []string{
		"0001_init.sql", "0002_loans.sql", "0003_loan_histories.sql",
		"0004_loan_disbursement.sql", "0005_principal_rule.sql",
	}
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		body, err := os.ReadFile(filepath.Join("migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(body)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, stmt := range []string{
		`INSERT INTO schema_version(version, applied_at) VALUES (1, '` + now + `'), (2, '` + now + `'),
			(3, '` + now + `'), (4, '` + now + `'), (5, '` + now + `')`,
		`INSERT INTO accounts(id, name, type, created_at, updated_at) VALUES ('acc_old', '旧基金账户', 'fund', '` + now + `', '` + now + `')`,
		`INSERT INTO snapshots(id, account_id, as_of, status, source, currency, cash_cents, created_at)
			VALUES ('snp_old', 'acc_old', '2026-01-01', 'confirmed', 'manual', 'CNY', 100, '` + now + `')`,
		`INSERT INTO snapshot_items(snapshot_id, position, name, market_value_cents) VALUES ('snp_old', 0, '旧持仓', 100)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	snapshot, err := st.GetSnapshot(ctx, "snp_old")
	if err != nil || len(snapshot.Items) != 1 {
		t.Fatalf("snapshot = %+v, err = %v", snapshot, err)
	}
	if err := st.InsertSnapshot(ctx, &domain.Snapshot{
		ID: "snp_efund", AccountID: "acc_old", AsOf: "2026-11-17", Status: domain.StatusConfirmed,
		Source: domain.SourceEfundImport, Currency: "CNY", CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("insert efund snapshot: %v", err)
	}
	if version, err := st.SchemaVersion(ctx); err != nil || version != store.RecurringPlansSchemaVersion {
		t.Fatalf("version = %d, err = %v", version, err)
	}
}

// 防止升级后旧账户的层级发生变化。
func TestAccountParentMigration(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v6.db")
	names := []string{
		"0001_init.sql", "0002_loans.sql", "0003_loan_histories.sql",
		"0004_loan_disbursement.sql", "0005_principal_rule.sql", "0006_efund_import_source.sql",
	}
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		body, err := os.ReadFile(filepath.Join("migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(body)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, stmt := range []string{
		`INSERT INTO schema_version(version, applied_at) VALUES (1, '` + now + `'), (2, '` + now + `'),
			(3, '` + now + `'), (4, '` + now + `'), (5, '` + now + `'), (6, '` + now + `')`,
		`INSERT INTO accounts(id, name, type, created_at, updated_at) VALUES ('acc_old', '旧账户', 'fund', '` + now + `', '` + now + `')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	old, err := st.GetAccount(ctx, "acc_old")
	if err != nil || old.ParentID != "" {
		t.Fatalf("old account = %+v, err=%v", old, err)
	}
	child := &domain.Account{
		ID: "acc_child", Name: "示例组合", ParentID: "acc_old", Type: domain.AccountFund,
		Currency: "CNY", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := st.UpsertAccount(ctx, child); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetAccount(ctx, "acc_child")
	if err != nil || got.ParentID != "acc_old" {
		t.Fatalf("child = %+v, err=%v", got, err)
	}
	if version, err := st.SchemaVersion(ctx); err != nil || version != store.RecurringPlansSchemaVersion {
		t.Fatalf("version = %d, err = %v", version, err)
	}
}

// 防止旧库的重名账户阻塞升级。
func TestSiblingNameIndexSkipsExistingDuplicates(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v7.db")
	names := []string{
		"0001_init.sql", "0002_loans.sql", "0003_loan_histories.sql",
		"0004_loan_disbursement.sql", "0005_principal_rule.sql",
		"0006_efund_import_source.sql", "0007_account_parent.sql",
	}
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		body, err := os.ReadFile(filepath.Join("migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(body)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, stmt := range []string{
		`INSERT INTO schema_version(version, applied_at) VALUES (1, '` + now + `'), (2, '` + now + `'),
			(3, '` + now + `'), (4, '` + now + `'), (5, '` + now + `'), (6, '` + now + `'), (7, '` + now + `')`,
		`INSERT INTO accounts(id, name, type, created_at, updated_at) VALUES
			('acc_dup1', '示例账户', 'fund', '` + now + `', '` + now + `'),
			('acc_dup2', '示例账户', 'fund', '` + now + `', '` + now + `')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("migration with duplicates failed: %v", err)
	}
	if version, err := st.SchemaVersion(ctx); err != nil || version != store.RecurringPlansSchemaVersion {
		t.Fatalf("version = %d, err = %v", version, err)
	}
	if hasSiblingNameIndex(t, path) {
		t.Fatal("unique index was created over existing duplicates")
	}
	st.Close()

	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`UPDATE accounts SET archived = 1 WHERE id = 'acc_dup2'`); err != nil {
		t.Fatal(err)
	}
	raw.Close()

	st, err = store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if !hasSiblingNameIndex(t, path) {
		t.Fatal("unique index was not created after duplicates were archived")
	}
	err = st.UpsertAccount(ctx, &domain.Account{
		ID: "acc_new", Name: "示例账户", Type: domain.AccountFund, Currency: "CNY",
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	})
	if err == nil || !strings.Contains(err.Error(), "同名账户已存在") {
		t.Fatalf("duplicate insert error = %v", err)
	}
}

func hasSiblingNameIndex(t *testing.T, path string) bool {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master
		WHERE type = 'index' AND name = 'accounts_sibling_name_unique'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count > 0
}

// TestPlanAccountMigrationDropsStandalonePlanTables 防止 0016 的「计划 / 品种」
// 表和 0017 的账户级模型并存，让后来的人不知道哪套才是数据源。
func TestPlanAccountMigrationDropsStandalonePlanTables(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "plans.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	version, err := st.SchemaVersion(ctx)
	if err != nil {
		st.Close()
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if version != store.RecurringPlansSchemaVersion {
		t.Fatalf("schema version = %d", version)
	}

	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	tables := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"plan_accounts", "plan_targets", "plan_units", "plan_holding_links"} {
		if !tables[name] {
			t.Fatalf("missing table %s (tables: %v)", name, tables)
		}
	}
	for _, name := range []string{"plans", "plan_items", "plan_unit_entries"} {
		if tables[name] {
			t.Fatalf("0016 table %s still exists", name)
		}
	}
}

// TestPlanBaseUnitsMigrationKeepsRows builds a database at migration 17 and
// opens it with store.Open so 0018 rebuilds plan_accounts without losing the
// existing base or targets; the rebuilt table accepts a NULL base afterwards.
func TestPlanBaseUnitsMigrationKeepsRows(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v17.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 20 {
		t.Fatalf("migrations = %d", len(files))
	}
	for _, file := range files {
		version, err := strconv.Atoi(filepath.Base(file)[:4])
		if err != nil || version > 17 {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(raw)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, stmt := range []string{
		`INSERT INTO schema_version(version, applied_at) VALUES (17, '` + now + `')`,
		`INSERT INTO accounts(id, name, type, created_at, updated_at)
			VALUES ('acc_plan', '虚构长赢-150', 'fund', '` + now + `', '` + now + `')`,
		`INSERT INTO plan_accounts(account_id, base_units, unit_cents, created_at, updated_at)
			VALUES ('acc_plan', '150', 100000, '` + now + `', '` + now + `')`,
		`INSERT INTO plan_targets(account_id, code, name, target_units, created_at, updated_at)
			VALUES ('acc_plan', '000001', '虚构医疗', '10', '` + now + `', '` + now + `')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	plan, err := st.GetPlanAccount(ctx, "acc_plan")
	if err != nil {
		t.Fatal(err)
	}
	if plan == nil || plan.BaseUnits == nil || *plan.BaseUnits != "150" || plan.UnitCents != 100000 {
		t.Fatalf("plan after migration = %+v", plan)
	}
	target, err := st.GetPlanTarget(ctx, "acc_plan", "000001")
	if err != nil {
		t.Fatal(err)
	}
	if target == nil || target.TargetUnits != "10" {
		t.Fatalf("target after migration = %+v", target)
	}

	plan.BaseUnits = nil
	plan.UpdatedAt = time.Now().UTC()
	if err := st.UpsertPlanAccount(ctx, plan); err != nil {
		t.Fatalf("nullable base rejected: %v", err)
	}
	plan, err = st.GetPlanAccount(ctx, "acc_plan")
	if err != nil {
		t.Fatal(err)
	}
	if plan.BaseUnits != nil {
		t.Fatalf("cleared base = %+v", plan.BaseUnits)
	}
}

// TestPlanHoldingLinkMigrationKeepsRows builds a database at migration 18 and
// opens it so 0019 rebuilds plan_holding_links with the four-column key. 防止
// 升级后丢掉旧关联，或仍然只允许一笔外部持仓挂一个品种。
func TestPlanHoldingLinkMigrationKeepsRows(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v18.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		version, err := strconv.Atoi(filepath.Base(file)[:4])
		if err != nil || version > 18 {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(raw)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, stmt := range []string{
		`INSERT INTO schema_version(version, applied_at) VALUES (18, '` + now + `')`,
		`INSERT INTO accounts(id, name, type, created_at, updated_at)
			VALUES ('acc_plan_150', '虚构长赢-150', 'fund', '` + now + `', '` + now + `'),
			       ('acc_plan_s', '虚构长赢-S', 'fund', '` + now + `', '` + now + `'),
			       ('acc_snowball', '虚构雪球', 'fund', '` + now + `', '` + now + `')`,
		`INSERT INTO plan_accounts(account_id, base_units, unit_cents, created_at, updated_at)
			VALUES ('acc_plan_150', '150', 100000, '` + now + `', '` + now + `'),
			       ('acc_plan_s', NULL, 100000, '` + now + `', '` + now + `')`,
		`INSERT INTO plan_targets(account_id, code, name, target_units, created_at, updated_at)
			VALUES ('acc_plan_150', '000001', '虚构医疗', '10', '` + now + `', '` + now + `'),
			       ('acc_plan_s', '000001', '虚构医疗', '5', '` + now + `', '` + now + `')`,
		`INSERT INTO plan_holding_links(external_account_id, code, plan_account_id, plan_code, units, created_at, updated_at)
			VALUES ('acc_snowball', '000001', 'acc_plan_150', '000001', '1.2', '` + now + `', '` + now + `')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	link, err := st.GetPlanLink(ctx, "acc_snowball", "000001", "acc_plan_150", "000001")
	if err != nil || link == nil || link.Units != "1.2" {
		t.Fatalf("old link after migration = %+v, err = %v", link, err)
	}
	second := &domain.PlanHoldingLink{
		ExternalAccountID: "acc_snowball", Code: "000001",
		PlanAccountID: "acc_plan_s", PlanCode: "000001", Units: "0.8",
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := st.UpsertPlanLink(ctx, second); err != nil {
		t.Fatalf("second plan link rejected: %v", err)
	}
	links, err := st.ListPlanLinks(ctx, "")
	if err != nil || len(links) != 2 {
		t.Fatalf("links after split = %+v, err = %v", links, err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec(`INSERT INTO plan_holding_links
		(external_account_id, code, plan_account_id, plan_code, units, created_at, updated_at)
		VALUES ('acc_snowball', '000001', 'acc_plan_150', '000001', '0.5', ?, ?)`, now, now); err == nil {
		t.Fatal("duplicate four-column link was accepted")
	}
}

// 0020 seeds the owner's initial fund-code categories and lets new codes be
// added or cleared.
func TestPlanFundCategoryMigrationSeedsCodes(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v19.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		version, err := strconv.Atoi(filepath.Base(file)[:4])
		if err != nil || version > 19 {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(raw)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := db.Exec(`INSERT INTO schema_version(version, applied_at) VALUES (19, '` + now + `')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	categories, err := st.ListFundCategories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(categories) != 47 {
		t.Fatalf("seeded categories = %d, want 47", len(categories))
	}
	byCode := map[string]int{}
	for _, category := range categories {
		byCode[category.Code] = category.Category
	}
	for code, want := range map[string]int{
		"000509": 1, "000051": 2, "000369": 6, "501018": 7, "000216": 8,
	} {
		if byCode[code] != want {
			t.Fatalf("category %s = %d, want %d", code, byCode[code], want)
		}
	}
	if categories[0].Category != 1 || categories[len(categories)-1].Category != 8 {
		t.Fatalf("categories not ordered 1→8: first=%+v last=%+v", categories[0], categories[len(categories)-1])
	}

	saved := &domain.FundCategory{
		Code: "999999", Category: 4, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := st.UpsertFundCategory(ctx, saved); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetFundCategory(ctx, "999999")
	if err != nil || got == nil || got.Category != 4 {
		t.Fatalf("new category = %+v, err = %v", got, err)
	}
	if removed, err := st.DeleteFundCategory(ctx, "999999"); err != nil || !removed {
		t.Fatalf("delete category = %v, err = %v", removed, err)
	}
	if got, err := st.GetFundCategory(ctx, "999999"); err != nil || got != nil {
		t.Fatalf("category after delete = %+v, err = %v", got, err)
	}
}

// 0021 seeds the owner's initial fund-code indexes from v20 without touching
// existing plans, targets, units, links or categories, and lets codes change.
func TestPlanFundIndexMigrationSeedsCodesAndKeepsData(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v20.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		version, err := strconv.Atoi(filepath.Base(file)[:4])
		if err != nil || version > 20 {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(raw)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := db.Exec(`INSERT INTO schema_version(version, applied_at) VALUES (20, '` + now + `')`); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO accounts(id, name, type, currency, created_at, updated_at)
			VALUES ('acc_plan', '虚构长赢-150', 'fund', 'CNY', '` + now + `', '` + now + `')`,
		`INSERT INTO accounts(id, name, type, currency, created_at, updated_at)
			VALUES ('acc_ext', '虚构外部账户', 'fund', 'CNY', '` + now + `', '` + now + `')`,
		`INSERT INTO plan_accounts(account_id, base_units, unit_cents, created_at, updated_at)
			VALUES ('acc_plan', '150', 100000, '` + now + `', '` + now + `')`,
		`INSERT INTO plan_targets(account_id, code, name, target_units, created_at, updated_at)
			VALUES ('acc_plan', '000051', '虚构沪深300', '20', '` + now + `', '` + now + `')`,
		`INSERT INTO plan_units(account_id, code, units, note, created_at, updated_at)
			VALUES ('acc_plan', '000051', '8.5', '虚构对账', '` + now + `', '` + now + `')`,
		`INSERT INTO plan_holding_links(external_account_id, code, plan_account_id, plan_code, units, created_at, updated_at)
			VALUES ('acc_ext', '000051', 'acc_plan', '000051', '1.2', '` + now + `', '` + now + `')`,
		`INSERT INTO plan_fund_categories(code, category, created_at, updated_at)
			VALUES ('999998', 4, '` + now + `', '` + now + `')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	version, err := st.SchemaVersion(ctx)
	if err != nil || version != store.RecurringPlansSchemaVersion {
		t.Fatalf("version = %d, err = %v", version, err)
	}
	indexes, err := st.ListFundIndexes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(indexes) != 32 {
		t.Fatalf("seeded indexes = %d, want 32", len(indexes))
	}
	byCode := map[string]string{}
	for _, index := range indexes {
		byCode[index.Code] = index.IndexName
	}
	for code, want := range map[string]string{
		"000051": "沪深300", "020602": "中证红利低波动", "021550": "中证红利低波动100",
		"006327": "中证海外中国互联网50", "164906": "中证海外中国互联网",
		"001092": "纳斯达克生物科技", "000369": "标普全球1200医疗保健",
		"501018": "原油", "000216": "黄金",
	} {
		if byCode[code] != want {
			t.Fatalf("index %s = %q, want %q", code, byCode[code], want)
		}
	}
	for _, code := range []string{"000509", "000727", "001257", "004424"} {
		if _, ok := byCode[code]; ok {
			t.Fatalf("active code %s was seeded with an index", code)
		}
	}

	plan, err := st.GetPlanAccount(ctx, "acc_plan")
	if err != nil || plan == nil || plan.BaseUnits == nil || *plan.BaseUnits != "150" {
		t.Fatalf("plan account lost: %+v, err = %v", plan, err)
	}
	target, err := st.GetPlanTarget(ctx, "acc_plan", "000051")
	if err != nil || target == nil || target.TargetUnits != "20" {
		t.Fatalf("plan target lost: %+v, err = %v", target, err)
	}
	unit, err := st.GetPlanUnit(ctx, "acc_plan", "000051")
	if err != nil || unit == nil || unit.Units != "8.5" || unit.Note != "虚构对账" {
		t.Fatalf("plan unit lost: %+v, err = %v", unit, err)
	}
	link, err := st.GetPlanLink(ctx, "acc_ext", "000051", "acc_plan", "000051")
	if err != nil || link == nil || link.Units != "1.2" {
		t.Fatalf("plan link lost: %+v, err = %v", link, err)
	}
	category, err := st.GetFundCategory(ctx, "999998")
	if err != nil || category == nil || category.Category != 4 {
		t.Fatalf("category lost: %+v, err = %v", category, err)
	}

	saved := &domain.FundIndex{
		Code: "999999", IndexName: "虚构指数", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := st.UpsertFundIndex(ctx, saved); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetFundIndex(ctx, "999999")
	if err != nil || got == nil || got.IndexName != "虚构指数" {
		t.Fatalf("new index = %+v, err = %v", got, err)
	}
	if removed, err := st.DeleteFundIndex(ctx, "999999"); err != nil || !removed {
		t.Fatalf("delete index = %v, err = %v", removed, err)
	}
	if got, err := st.GetFundIndex(ctx, "999999"); err != nil || got != nil {
		t.Fatalf("index after delete = %+v, err = %v", got, err)
	}
}

// 0022 seeds existing account owners first in stable order, dedupes names
// case-insensitively, appends 我, and leaves existing account owners untouched.
func TestFamilyMemberMigrationSeedsExistingOwners(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v21.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		version, err := strconv.Atoi(filepath.Base(file)[:4])
		if err != nil || version > 21 {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(raw)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, stmt := range []string{
		`INSERT INTO schema_version(version, applied_at) VALUES (21, '` + now + `')`,
		`INSERT INTO accounts(id, name, type, currency, owner, created_at, updated_at) VALUES
			('acc_b', '示例B账户', 'fund', 'CNY', '示例成员B', '2026-01-02T00:00:00Z', '` + now + `'),
			('acc_a', '示例A账户', 'fund', 'CNY', '示例成员A', '2026-01-01T00:00:00Z', '` + now + `'),
			('acc_a2', '示例A账户二', 'fund', 'CNY', ' 示例成员a ', '2026-01-03T00:00:00Z', '` + now + `'),
			('acc_empty', '示例无主账户', 'cash', 'CNY', '', '` + now + `', '` + now + `')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if version, err := st.SchemaVersion(ctx); err != nil || version != store.RecurringPlansSchemaVersion {
		t.Fatalf("version = %d, err = %v", version, err)
	}
	members, err := st.ListFamilyMembers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(members))
	for i, member := range members {
		names[i] = member.Name
		if member.Position != i {
			t.Fatalf("member %d position = %d", i, member.Position)
		}
	}
	if strings.Join(names, ",") != "示例成员A,示例成员B,我" {
		t.Fatalf("members = %+v", names)
	}
	stored, err := st.GetAccount(ctx, "acc_a2")
	if err != nil || stored.Owner != " 示例成员a " {
		t.Fatalf("existing owner changed: %+v, %v", stored, err)
	}
	if _, err := st.AddFamilyMember(ctx, "示例成员a"); err == nil || !strings.Contains(err.Error(), "已存在") {
		t.Fatalf("case-insensitive duplicate accepted: %v", err)
	}
}

// 0027 在已有数据的库上只新增 cash_flows，不动账户、成员和快照。
func TestCashFlowsMigrationKeepsExistingData(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v26.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		version, err := strconv.Atoi(filepath.Base(file)[:4])
		if err != nil || version > 26 {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(raw)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, stmt := range []string{
		`INSERT INTO schema_version(version, applied_at) VALUES (26, '` + now + `')`,
		`INSERT INTO accounts(id, name, type, currency, owner, created_at, updated_at)
			VALUES ('acc_keep', '示例保留账户', 'cash', 'CNY', '我', '` + now + `', '` + now + `')`,
		`INSERT INTO snapshots(id, account_id, as_of, status, source, currency, cash_cents, created_at)
			VALUES ('snp_keep', 'acc_keep', '2026-11-01', 'confirmed', 'manual', 'CNY', 12300, '` + now + `')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if version, err := st.SchemaVersion(ctx); err != nil || version != store.RecurringPlansSchemaVersion {
		t.Fatalf("version = %d, err = %v", version, err)
	}
	if snapshot, err := st.GetSnapshot(ctx, "snp_keep"); err != nil || snapshot == nil ||
		snapshot.CashCents == nil || *snapshot.CashCents != 12300 {
		t.Fatalf("snapshot after migration = %+v, %v", snapshot, err)
	}
	rows, err := st.ListCashFlows(ctx, domain.CashFlowQuery{})
	if err != nil || len(rows) != 0 {
		t.Fatalf("cash flows after migration = %+v, %v", rows, err)
	}
}

// 0028 给 cash_flows 增加 external_id：升级保留已有记录，只读客户端仍能读 0027 的库。
func TestCashFlowExternalIDMigrationKeepsExistingData(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v27.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		version, err := strconv.Atoi(filepath.Base(file)[:4])
		if err != nil || version > 27 {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(raw)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, stmt := range []string{
		`INSERT INTO schema_version(version, applied_at) VALUES (27, '` + now + `')`,
		`INSERT INTO cash_flows(id, month, occurred_on, member, direction, category, amount_cents, note, source, created_at, updated_at)
			VALUES ('cf_old', '2026-11', '2026-11-08', '我', 'expense', '生活', 1250, '旧记录', 'manual', '` + now + `', '` + now + `')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reader, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.CheckReadOnlySchema(ctx); err != nil {
		reader.Close()
		t.Fatal(err)
	}
	rows, err := reader.ListCashFlows(ctx, domain.CashFlowQuery{})
	if err != nil || len(rows) != 1 || rows[0].ID != "cf_old" || rows[0].ExternalID != "" {
		reader.Close()
		t.Fatalf("readonly rows = %+v, %v", rows, err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if version, err := st.SchemaVersion(ctx); err != nil || version != store.RecurringPlansSchemaVersion {
		t.Fatalf("version = %d, err = %v", version, err)
	}
	rows, err = st.ListCashFlows(ctx, domain.CashFlowQuery{})
	if err != nil || len(rows) != 1 || rows[0].ID != "cf_old" || rows[0].ExternalID != "" {
		t.Fatalf("rows after migration = %+v, %v", rows, err)
	}
	if err := st.InsertCashFlows(ctx, []domain.CashFlow{{
		ID: "cf_new", Month: "2026-11", OccurredOn: "2026-11-09", Member: "我",
		Direction: domain.CashFlowExpense, Category: "生活", AmountCents: 100,
		Source: "微信账单", ExternalID: "wechat:42001",
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}}); err != nil {
		t.Fatal(err)
	}
	added, err := st.GetCashFlow(ctx, "cf_new")
	if err != nil || added == nil || added.ExternalID != "wechat:42001" {
		t.Fatalf("new row = %+v, %v", added, err)
	}
}

// 0029 给 snapshots 增加 transfer_cents：升级保留已有快照且默认 0，只读客户端仍能读 0028 的库。
func TestSnapshotTransferMigrationKeepsExistingData(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v28.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		version, err := strconv.Atoi(filepath.Base(file)[:4])
		if err != nil || version > 28 {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(raw)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, stmt := range []string{
		`INSERT INTO schema_version(version, applied_at) VALUES (28, '` + now + `')`,
		`INSERT INTO accounts(id, name, type, currency, created_at, updated_at)
			VALUES ('acc_old', '示例老账户', 'cash', 'CNY', '` + now + `', '` + now + `')`,
		`INSERT INTO snapshots(id, account_id, as_of, status, source, currency, cash_cents, created_at)
			VALUES ('snp_old', 'acc_old', '2026-11-01', 'confirmed', 'manual', 'CNY', 12300, '` + now + `')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reader, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.CheckReadOnlySchema(ctx); err != nil {
		reader.Close()
		t.Fatal(err)
	}
	legacy, err := reader.GetSnapshot(ctx, "snp_old")
	if err != nil || legacy == nil || legacy.TransferCents != 0 {
		reader.Close()
		t.Fatalf("readonly snapshot = %+v, %v", legacy, err)
	}
	if total, err := reader.TransferCentsSince(ctx, "acc_old", "2026-10-01", "2026-12-01"); err != nil || total != 0 {
		reader.Close()
		t.Fatalf("readonly transfer = %d, %v", total, err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if version, err := st.SchemaVersion(ctx); err != nil || version != store.RecurringPlansSchemaVersion {
		t.Fatalf("version = %d, err = %v", version, err)
	}
	migrated, err := st.GetSnapshot(ctx, "snp_old")
	if err != nil || migrated == nil || migrated.TransferCents != 0 ||
		migrated.CashCents == nil || *migrated.CashCents != 12300 {
		t.Fatalf("snapshot after migration = %+v, %v", migrated, err)
	}
	if err := st.InsertSnapshot(ctx, &domain.Snapshot{
		ID: "snp_new", AccountID: "acc_old", AsOf: "2026-11-02", Status: domain.StatusConfirmed,
		Source: domain.SourceManual, Currency: "CNY", TransferCents: -2500, CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if total, err := st.TransferCentsSince(ctx, "acc_old", "2026-11-01", "2026-11-02"); err != nil || total != -2500 {
		t.Fatalf("transfer total = %d, %v", total, err)
	}
}

// 0030 新增 transfers 表：0029 的旧库只读可打开，升级后保留原有快照和转入/转出，
// 并能记录和撤销内部转账。
func TestTransfersMigrationKeepsExistingData(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v29.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		version, err := strconv.Atoi(filepath.Base(file)[:4])
		if err != nil || version > 29 {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(raw)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, stmt := range []string{
		`INSERT INTO schema_version(version, applied_at) VALUES (29, '` + now + `')`,
		`INSERT INTO accounts(id, name, type, currency, created_at, updated_at)
			VALUES ('acc_old', '示例老账户', 'cash', 'CNY', '` + now + `', '` + now + `')`,
		`INSERT INTO snapshots(id, account_id, as_of, status, source, currency, cash_cents, transfer_cents, created_at)
			VALUES ('snp_old', 'acc_old', '2026-11-01', 'confirmed', 'manual', 'CNY', 12300, -2500, '` + now + `')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reader, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.CheckReadOnlySchema(ctx); err != nil {
		reader.Close()
		t.Fatal(err)
	}
	if transfers, err := reader.ListTransfers(ctx, 10); err != nil || len(transfers) != 0 {
		reader.Close()
		t.Fatalf("readonly transfers = %+v, %v", transfers, err)
	}
	if _, err := reader.GetTransfer(ctx, "trf_missing"); !errors.Is(err, domain.ErrTransferNotFound) {
		reader.Close()
		t.Fatalf("readonly missing transfer error = %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if version, err := st.SchemaVersion(ctx); err != nil || version != store.RecurringPlansSchemaVersion {
		t.Fatalf("version = %d, err = %v", version, err)
	}
	migrated, err := st.GetSnapshot(ctx, "snp_old")
	if err != nil || migrated.TransferCents != -2500 || migrated.CashCents == nil || *migrated.CashCents != 12300 {
		t.Fatalf("snapshot after migration = %+v, %v", migrated, err)
	}
	other := &domain.Account{ID: "acc_other", Name: "示例新账户", Type: domain.AccountCash, Currency: "CNY", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := st.UpsertAccount(ctx, other); err != nil {
		t.Fatal(err)
	}
	nowTime := time.Now().UTC()
	if err := st.InsertSnapshot(ctx, &domain.Snapshot{
		ID: "snp_other", AccountID: other.ID, AsOf: "2026-11-01", Status: domain.StatusConfirmed,
		Source: domain.SourceManual, Currency: "CNY", CashCents: storeTestInt64p(50_000), CreatedAt: nowTime, ConfirmedAt: &nowTime,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetConfirmLargeChanges(ctx, false); err != nil {
		t.Fatal(err)
	}
	svc := domain.NewService(st, 0.2)
	transfer, err := svc.CreateTransfer(ctx, domain.CreateTransferInput{
		FromAccountID: "acc_old", ToAccountID: other.ID, AmountCents: 1_000, AsOf: "2026-11-02",
	})
	if err != nil {
		t.Fatalf("create transfer on migrated database: %v", err)
	}
	if transfer.Status != domain.TransferConfirmed || transfer.FromSnapshot.CashCents == nil ||
		*transfer.FromSnapshot.CashCents != 11_300 || transfer.ToSnapshot.CashCents == nil ||
		*transfer.ToSnapshot.CashCents != 51_000 {
		t.Fatalf("transfer = %+v", transfer)
	}
	if _, err := svc.UndoTransfer(ctx, transfer.ID); err != nil {
		t.Fatalf("undo transfer: %v", err)
	}
}

func storeTestInt64p(v int64) *int64 { return &v }

// 0031 新增 recurring_plans 和 recurring_plan_runs：0030 的旧库只读可打开，
// 升级后保留原有快照和内部转账，并能建周期计划生成快照。
func TestRecurringPlansMigrationKeepsExistingData(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v30.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		version, err := strconv.Atoi(filepath.Base(file)[:4])
		if err != nil || version > 30 {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(raw)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, stmt := range []string{
		`INSERT INTO schema_version(version, applied_at) VALUES (30, '` + now + `')`,
		`INSERT INTO accounts(id, name, type, currency, created_at, updated_at)
			VALUES ('acc_old', '示例老账户', 'cash', 'CNY', '` + now + `', '` + now + `')`,
		`INSERT INTO snapshots(id, account_id, as_of, status, source, currency, cash_cents, transfer_cents, created_at)
			VALUES ('snp_old', 'acc_old', '2026-11-01', 'confirmed', 'manual', 'CNY', 12300, -2500, '` + now + `')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reader, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.CheckReadOnlySchema(ctx); err != nil {
		reader.Close()
		t.Fatal(err)
	}
	if plans, err := reader.ListRecurringPlans(ctx); err != nil || len(plans) != 0 {
		reader.Close()
		t.Fatalf("readonly plans = %+v, %v", plans, err)
	}
	if runs, err := reader.ListRecurringRuns(ctx, "", 10); err != nil || len(runs) != 0 {
		reader.Close()
		t.Fatalf("readonly runs = %+v, %v", runs, err)
	}
	if _, err := reader.GetRecurringPlan(ctx, "rpl_missing"); !errors.Is(err, domain.ErrRecurringPlanNotFound) {
		reader.Close()
		t.Fatalf("readonly missing plan error = %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if version, err := st.SchemaVersion(ctx); err != nil || version != store.RecurringPlansSchemaVersion {
		t.Fatalf("version = %d, err = %v", version, err)
	}
	migrated, err := st.GetSnapshot(ctx, "snp_old")
	if err != nil || migrated.TransferCents != -2500 || migrated.CashCents == nil || *migrated.CashCents != 12300 {
		t.Fatalf("snapshot after migration = %+v, %v", migrated, err)
	}
	if err := st.SetConfirmLargeChanges(ctx, false); err != nil {
		t.Fatal(err)
	}
	svc := domain.NewService(st, 0.2)
	plan, err := svc.CreateRecurringPlan(ctx, domain.CreateRecurringPlanInput{
		Name: "示例周期缴存", Kind: domain.PlanKindDeposit, ToAccountID: "acc_old",
		AmountCents: 1_000, DayOfMonth: 15, StartMonth: "2026-11",
	})
	if err != nil {
		t.Fatalf("create recurring plan: %v", err)
	}
	result, err := svc.SyncRecurringPlans(ctx, "2026-11-20")
	if err != nil || result.Generated != 1 || result.Confirmed != 1 {
		t.Fatalf("sync = %+v, %v", result, err)
	}
	latest, err := st.LastConfirmed(ctx, "acc_old")
	if err != nil || latest == nil || latest.AsOf != "2026-11-15" || latest.CashCents == nil || *latest.CashCents != 13_300 ||
		latest.TransferCents != 1_000 || latest.Source != domain.SourceManual {
		t.Fatalf("recurring snapshot = %+v, %v", latest, err)
	}
	runs, err := svc.ListRecurringRuns(ctx, plan.ID, 10)
	if err != nil || len(runs) != 1 || runs[0].Status != domain.RunConfirmed || runs[0].SnapshotID != latest.ID {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
}
