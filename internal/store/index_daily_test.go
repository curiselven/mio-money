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

// 0025 只新增 index_daily：从 0024 的旧库升级后日线可写，已有行情和计划数据不动。
func TestIndexDailyMigrationKeepsExistingData(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v24.db")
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
		if err != nil || version > 24 {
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
		`INSERT INTO schema_version(version, applied_at) VALUES (24, '` + now + `')`,
		`INSERT INTO index_quotes(index_name, as_of, close, source, fetched_at)
			VALUES ('沪深300', '2026-12-15', 4012.34, '虚构行情源', '` + now + `')`,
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
	if quotes, err := st.ListIndexQuotes(ctx, "沪深300"); err != nil || len(quotes) != 1 {
		t.Fatalf("quotes after migration = %+v, err = %v", quotes, err)
	}
	if err := st.UpsertIndexDaily(ctx, []domain.IndexDaily{{
		IndexName: "沪深300", TradeDate: "2026-12-15", Close: 4012.34,
		Source: "虚构行情源", FetchedAt: time.Now().UTC(),
	}}); err != nil {
		t.Fatalf("upsert on migrated database: %v", err)
	}
}

func TestUpsertIndexDailyReplacesSameDayAndKeepsHistory(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "daily.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UTC()
	if err := st.UpsertIndexDaily(ctx, []domain.IndexDaily{
		{IndexName: "沪深300", TradeDate: "2026-12-14", Close: 4000, Source: "虚构行情源", FetchedAt: now},
		{IndexName: "沪深300", TradeDate: "2026-12-15", Close: 4020, Source: "虚构行情源", FetchedAt: now},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertIndexDaily(ctx, []domain.IndexDaily{
		{IndexName: "沪深300", TradeDate: "2026-12-14", Close: 4012.34, Source: "虚构行情源二版", FetchedAt: now.Add(time.Minute)},
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := st.ListIndexDaily(ctx, "沪深300", "", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].TradeDate != "2026-12-14" || rows[1].TradeDate != "2026-12-15" {
		t.Fatalf("history = %+v", rows)
	}
	if rows[0].Close != 4012.34 || rows[0].Source != "虚构行情源二版" {
		t.Fatalf("same-day upsert = %+v", rows[0])
	}
	limited, err := st.ListIndexDaily(ctx, "沪深300", "2026-12-14", "2026-12-15", 1)
	if err != nil || len(limited) != 1 || limited[0].TradeDate != "2026-12-15" {
		t.Fatalf("limited history = %+v, %v", limited, err)
	}
}

func TestIndexDailyWindowCoversFiveYearsAndReportsFirstDate(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "window.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UTC()
	if err := st.UpsertIndexDaily(ctx, []domain.IndexDaily{
		{IndexName: "沪深300", TradeDate: "2021-12-14", Close: 900, Source: "虚构行情源", FetchedAt: now},
		{IndexName: "沪深300", TradeDate: "2021-12-15", Close: 100, Source: "虚构行情源", FetchedAt: now},
		{IndexName: "沪深300", TradeDate: "2026-12-15", Close: 120, Source: "虚构行情源", FetchedAt: now},
		{IndexName: "中证医疗", TradeDate: "2026-12-15", Close: 8000, Source: "虚构行情源", FetchedAt: now},
	}); err != nil {
		t.Fatal(err)
	}
	series, err := st.IndexDailyWindow(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(series) != 2 {
		t.Fatalf("series = %+v", series)
	}
	// Ordered by index name under Go string ordering: 中证医疗 before 沪深300.
	if series[0].IndexName != "中证医疗" || len(series[0].Rows) != 1 {
		t.Fatalf("medical series = %+v", series[0])
	}
	csi := series[1]
	if csi.IndexName != "沪深300" || csi.FirstDate != "2021-12-14" || len(csi.Rows) != 2 {
		t.Fatalf("沪深300 series = %+v", csi)
	}
	if csi.Rows[0].TradeDate != "2021-12-15" || csi.Rows[1].TradeDate != "2026-12-15" {
		t.Fatalf("沪深300 window rows = %+v", csi.Rows)
	}
}
