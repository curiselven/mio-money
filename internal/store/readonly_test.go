package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// 防止只读模式接受版本过旧或缺少必要列的数据库。
func TestCheckReadOnlySchemaRejectsOldDatabase(t *testing.T) {
	for _, tc := range []struct {
		name         string
		version      int
		parentColumn bool
	}{
		{"old-version", 6, false},
		{"missing-parent-column", 11, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, err := OpenReadOnly(writeSchemaDB(t, tc.version, tc.parentColumn))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			err = st.CheckReadOnlySchema(context.Background())
			if !errors.Is(err, ErrSchemaOutdated) || !strings.Contains(err.Error(), "桌面") {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

// 防止桌面偏好迁移阻断只读 CLI 打开原本可用的旧库。
func TestReadOnlyAcceptsSchemaBeforeAccountLayout(t *testing.T) {
	st, err := OpenReadOnly(writeSchemaDB(t, 11, true))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.CheckReadOnlySchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	settings, err := st.ModuleSettings(t.Context())
	if err != nil || !settings.Assets || settings.Content {
		t.Fatalf("old database modules: %+v %v", settings, err)
	}
}

// 0024 只加偏好列，只读 CLI 仍能打开 0023 的数据库。
func TestReadOnlyAcceptsSchemaBeforeUpDownColors(t *testing.T) {
	st, err := OpenReadOnly(writeSchemaDB(t, 23, true))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.CheckReadOnlySchema(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func writeSchemaDB(t *testing.T, version int, parentColumn bool) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	parent := ""
	if parentColumn {
		parent = ", parent_id TEXT"
	}
	for _, statement := range []string{
		`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`,
		`CREATE TABLE accounts (id TEXT PRIMARY KEY, name TEXT NOT NULL` + parent + `)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO schema_version(version, applied_at) VALUES (?, '2026-01-01T00:00:00Z')`, version); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLiveReadOnlySeesLaterCommitsAndRejectsWrites(t *testing.T) {
	path := writeSchemaDB(t, 8, true)
	reader, err := OpenLiveReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	writer, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	if _, err := writer.Exec("INSERT INTO accounts(id,name) VALUES ('fixture','虚构账户')"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := reader.db.QueryRow("SELECT COUNT(*) FROM accounts").Scan(&count); err != nil || count != 1 {
		t.Fatalf("read after commit: count=%d err=%v", count, err)
	}
	if _, err := reader.db.Exec("DELETE FROM accounts"); err == nil {
		t.Fatal("read-only connection accepted a write")
	}
}

// 只读 CLI 接受含 index_codes 的最新迁移 0026。
func TestReadOnlyAcceptsIndexCodesSchema(t *testing.T) {
	st, err := OpenReadOnly(writeSchemaDB(t, IndexCodesSchemaVersion, true))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.CheckReadOnlySchema(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// 只读 CLI 接受含 cash_flows 的迁移 0027 和含 external_id 的最新迁移 0028。
func TestReadOnlyAcceptsCashFlowsSchema(t *testing.T) {
	for _, version := range []int{CashFlowsSchemaVersion, CashFlowExternalIDSchemaVersion} {
		st, err := OpenReadOnly(writeSchemaDB(t, version, true))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.CheckReadOnlySchema(t.Context()); err != nil {
			st.Close()
			t.Fatal(err)
		}
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// 只读 CLI 接受含 transfers 的迁移 0030，也继续接受迁移 0029。
func TestReadOnlyAcceptsTransfersSchema(t *testing.T) {
	for _, version := range []int{SnapshotTransferSchemaVersion, TransfersSchemaVersion, RecurringPlansSchemaVersion} {
		st, err := OpenReadOnly(writeSchemaDB(t, version, true))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.CheckReadOnlySchema(t.Context()); err != nil {
			st.Close()
			t.Fatal(err)
		}
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
