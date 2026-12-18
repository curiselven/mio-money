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

// 默认必须是红涨绿跌；更新后重启仍保留，其他偏好不受影响。
func TestUpDownColorsDefaultUpdateAndPersistence(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "prefs.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	prefs, err := st.Preferences(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.UpDownColors != domain.UpDownColorsRedUp {
		t.Fatalf("default up_down_colors = %q, want %q", prefs.UpDownColors, domain.UpDownColorsRedUp)
	}
	if err := st.SetIncludeRealEstate(ctx, false); err != nil {
		t.Fatal(err)
	}
	if err := st.SetConfirmLargeChanges(ctx, true); err != nil {
		t.Fatal(err)
	}
	if err := st.SetUpDownColors(ctx, domain.UpDownColorsGreenUp); err != nil {
		t.Fatal(err)
	}
	if err := st.SetUpDownColors(ctx, "blue_up"); err == nil {
		t.Fatal("invalid up_down_colors accepted")
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	prefs, err = reopened.Preferences(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.UpDownColors != domain.UpDownColorsGreenUp || prefs.IncludeRealEstate || !prefs.ConfirmLargeChanges {
		t.Fatalf("reopened preferences = %+v, err = %v", prefs, err)
	}
}

// 0024 在已有 0023 数据库上只加列：旧偏好保留，新列默认红涨绿跌。
func TestUpDownColorsMigrationKeepsExistingPreferences(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v23.db")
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
		if err != nil || version > 23 {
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
		`INSERT INTO schema_version(version, applied_at) VALUES (23, '` + now + `')`,
		`UPDATE preferences SET include_real_estate = 0, confirm_large_changes = 1 WHERE id = 1`,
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
	prefs, err := st.Preferences(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.IncludeRealEstate || !prefs.ConfirmLargeChanges || prefs.UpDownColors != domain.UpDownColorsRedUp {
		t.Fatalf("migrated preferences = %+v", prefs)
	}
	if err := st.SetUpDownColors(ctx, domain.UpDownColorsGreenUp); err != nil {
		t.Fatal(err)
	}
}

// 防止「隐藏 0 元账户」无法关闭，或更新它时冲掉排序与折叠偏好。
func TestAccountLayoutHideZeroToggleAndPersistence(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "layout.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := st.AccountLayout(ctx)
	if err != nil || layout.HideZero != nil {
		t.Fatalf("default layout = %+v, err = %v", layout, err)
	}
	if _, err := st.UpdateAccountLayout(ctx, store.AccountLayout{Mode: "manual", Collapsed: map[string]bool{"other": true}}); err != nil {
		t.Fatal(err)
	}
	on := true
	if _, err := st.UpdateAccountLayout(ctx, store.AccountLayout{HideZero: &on}); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	layout, err = reopened.AccountLayout(ctx)
	if err != nil || layout.HideZero == nil || !*layout.HideZero || layout.Mode != "manual" || !layout.Collapsed["other"] {
		t.Fatalf("reopened layout = %+v, err = %v", layout, err)
	}
	off := false
	if _, err := reopened.UpdateAccountLayout(ctx, store.AccountLayout{HideZero: &off}); err != nil {
		t.Fatal(err)
	}
	layout, err = reopened.AccountLayout(ctx)
	if err != nil || layout.HideZero == nil || *layout.HideZero || layout.Mode != "manual" || !layout.Collapsed["other"] {
		t.Fatalf("after turning off = %+v, err = %v", layout, err)
	}
	if _, err := reopened.UpdateAccountLayout(ctx, store.AccountLayout{Mode: "amount"}); err != nil {
		t.Fatal(err)
	}
	layout, err = reopened.AccountLayout(ctx)
	if err != nil || layout.HideZero == nil || *layout.HideZero || layout.Mode != "amount" {
		t.Fatalf("mode update dropped hide_zero = %+v, err = %v", layout, err)
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}

	final, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer final.Close()
	layout, err = final.AccountLayout(ctx)
	if err != nil || layout.HideZero == nil || *layout.HideZero || layout.Mode != "amount" {
		t.Fatalf("final layout = %+v, err = %v", layout, err)
	}
}
