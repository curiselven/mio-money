package store_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

func floatp(value float64) *float64 { return &value }

// 0023 只新增 index_quotes：从 0022 的旧库升级后行情可写，已有计划和成员数据不动。
func TestIndexQuoteMigrationKeepsPlanData(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v22.db")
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
		if err != nil || version > 22 {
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
	for _, statement := range []string{
		`INSERT INTO schema_version(version, applied_at) VALUES (22, '` + now + `')`,
		`INSERT INTO accounts(id, name, type, currency, created_at, updated_at)
			VALUES ('acc_plan', '虚构长赢-150', 'fund', 'CNY', '` + now + `', '` + now + `')`,
		`INSERT INTO plan_accounts(account_id, base_units, unit_cents, created_at, updated_at)
			VALUES ('acc_plan', '150', 100000, '` + now + `', '` + now + `')`,
		`INSERT INTO plan_targets(account_id, code, name, target_units, created_at, updated_at)
			VALUES ('acc_plan', '000051', '虚构沪深300', '20', '` + now + `', '` + now + `')`,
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
	if version, err := st.SchemaVersion(ctx); err != nil || version != store.CashFlowExternalIDSchemaVersion {
		t.Fatalf("version = %d, err = %v", version, err)
	}
	if target, err := st.GetPlanTarget(ctx, "acc_plan", "000051"); err != nil || target == nil || target.TargetUnits != "20" {
		t.Fatalf("target after migration = %+v, err = %v", target, err)
	}
	if err := st.UpsertIndexQuotes(ctx, []domain.IndexQuote{{
		IndexName: "沪深300", AsOf: "2026-12-15", Close: floatp(4012.34),
		Source: "虚构行情源", FetchedAt: time.Now().UTC(),
	}}); err != nil {
		t.Fatalf("upsert on migrated database: %v", err)
	}
}

// 防止同一天重复提交产生多行，或历史查询拿不到旧日期。
func TestUpsertIndexQuotesReplacesSameDayAndKeepsHistory(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "quotes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UTC()
	first := []domain.IndexQuote{{
		IndexName: "沪深300", AsOf: "2026-12-14", Close: floatp(4000), ChangePct: floatp(-0.5),
		PETTM: floatp(12.1), PB: floatp(1.3), PEPercentile3Y: floatp(20),
		Source: "虚构行情源", FetchedAt: now,
	}, {
		IndexName: "中债1-3年国开债", AsOf: "2026-12-14", Close: floatp(101.2),
		Source: "虚构行情源", FetchedAt: now,
	}}
	if err := st.UpsertIndexQuotes(ctx, first); err != nil {
		t.Fatal(err)
	}
	second := []domain.IndexQuote{{
		IndexName: "沪深300", AsOf: "2026-12-14", Close: floatp(4012.34),
		ChangePct: floatp(0.31), Source: "虚构行情源二版", FetchedAt: now.Add(time.Minute),
	}, {
		IndexName: "沪深300", AsOf: "2026-12-15", Close: floatp(4020),
		PEPercentile3Y: floatp(22), Source: "虚构行情源", FetchedAt: now.Add(2 * time.Minute),
	}}
	if err := st.UpsertIndexQuotes(ctx, second); err != nil {
		t.Fatal(err)
	}
	latest, err := st.LatestIndexQuotes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(latest) != 2 {
		t.Fatalf("latest quotes = %+v", latest)
	}
	// Ordered by index name: 中债… then 沪深300 under Go string ordering.
	byName := map[string]domain.IndexQuote{}
	for _, quote := range latest {
		byName[quote.IndexName] = quote
	}
	csi, bond := byName["沪深300"], byName["中债1-3年国开债"]
	if csi.AsOf != "2026-12-15" || csi.Close == nil || *csi.Close != 4020 ||
		csi.PETTM != nil || csi.PEPercentile3Y == nil || *csi.PEPercentile3Y != 22 {
		t.Fatalf("latest 沪深300 = %+v", csi)
	}
	if bond.AsOf != "2026-12-14" || bond.Close == nil || *bond.Close != 101.2 || bond.PETTM != nil {
		t.Fatalf("latest bond = %+v", bond)
	}
	history, err := st.ListIndexQuotes(ctx, "沪深300")
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 || history[0].AsOf != "2026-12-14" || history[1].AsOf != "2026-12-15" {
		t.Fatalf("history = %+v", history)
	}
	if history[0].Close == nil || *history[0].Close != 4012.34 || history[0].Source != "虚构行情源二版" {
		t.Fatalf("same-day upsert = %+v", history[0])
	}
}
