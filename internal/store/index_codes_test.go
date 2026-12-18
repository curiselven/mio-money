package store_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

// 0026 预置 17 个已知指数代码，未登记的指数（债券、原油、黄金等）保持无记录。
func TestIndexCodesSeedAndMutations(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "codes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if version, err := st.SchemaVersion(ctx); err != nil || version != store.CashFlowExternalIDSchemaVersion {
		t.Fatalf("schema version = %d, err = %v", version, err)
	}
	codes, err := st.ListIndexCodes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]string{}
	for _, code := range codes {
		byName[code.IndexName] = code.Code
	}
	if len(codes) != 17 || byName["沪深300"] != "000300" || byName["恒生科技"] != "HSTECH" ||
		byName["标普500"] != "SPX" || byName["中证红利低波动100"] != "930955" {
		t.Fatalf("seeded codes = %+v", codes)
	}
	if _, exists := byName["原油"]; exists {
		t.Fatalf("原油 should have no seeded code: %+v", codes)
	}
	if err := st.UpsertIndexCode(ctx, &domain.IndexCode{IndexName: "原油", Code: "CL"}); err != nil {
		t.Fatal(err)
	}
	if saved, err := st.GetIndexCode(ctx, "原油"); err != nil || saved == nil || saved.Code != "CL" {
		t.Fatalf("upserted code = %+v, err = %v", saved, err)
	}
	if removed, err := st.DeleteIndexCode(ctx, "原油"); err != nil || !removed {
		t.Fatalf("delete = %v, %v", removed, err)
	}
	if saved, err := st.GetIndexCode(ctx, "原油"); err != nil || saved != nil {
		t.Fatalf("code after delete = %+v, err = %v", saved, err)
	}
}

// 从 0025 的旧库升级后补上 index_codes，已有行情和日线不动。
func TestIndexCodesMigrationKeepsExistingData(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v25.db")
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
		if err != nil || version > 25 {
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
	now := "2026-12-15T00:00:00Z"
	for _, statement := range []string{
		`INSERT INTO schema_version(version, applied_at) VALUES (25, '` + now + `')`,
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
	if code, err := st.GetIndexCode(ctx, "沪深300"); err != nil || code == nil || code.Code != "000300" {
		t.Fatalf("seeded code = %+v, err = %v", code, err)
	}
	if quotes, err := st.ListIndexQuotes(ctx, "沪深300"); err != nil || len(quotes) != 1 {
		t.Fatalf("quotes after migration = %+v, err = %v", quotes, err)
	}
}
