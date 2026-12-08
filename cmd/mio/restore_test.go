package main

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/curiselven/mio-money/internal/backup"
	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

func stubNoMio(t *testing.T) {
	t.Helper()
	old := restoreRunningMio
	restoreRunningMio = func() ([]string, bool) { return nil, true }
	t.Cleanup(func() { restoreRunningMio = old })
}

func writeAccount(t *testing.T, dbPath, id, name string) {
	t.Helper()
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UTC()
	if err := st.UpsertAccount(t.Context(), &domain.Account{
		ID: id, Name: name, Type: domain.AccountCash, Currency: "CNY",
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
}

func readAccountNames(t *testing.T, dbPath string) []string {
	t.Helper()
	st, err := store.OpenReadOnly(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if st == nil {
		t.Fatalf("%s does not exist", dbPath)
	}
	defer st.Close()
	accounts, err := st.ListAccounts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(accounts))
	for i, account := range accounts {
		names[i] = account.Name
	}
	return names
}

func TestRestoreCommandReplacesDatabaseAndKeepsSafetyBackup(t *testing.T) {
	stubNoMio(t)
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	sourceDB := filepath.Join(dir, "source.db")
	source := filepath.Join(dir, "fictional-backup.db")
	writeAccount(t, sourceDB, "acc_backup", "恢复账户")
	if _, err := backup.Backup(sourceDB, source); err != nil {
		t.Fatal(err)
	}
	writeAccount(t, dbPath, "acc_replaced", "被替换账户")

	var out bytes.Buffer
	if err := runRestore([]string{"--db", dbPath, "--from", source}, &out); err != nil {
		t.Fatal(err)
	}
	names := readAccountNames(t, dbPath)
	if strings.Join(names, ",") != "恢复账户" {
		t.Fatalf("restored accounts = %v", names)
	}
	safety, err := filepath.Glob(dbPath + ".before-restore-*")
	if err != nil || len(safety) != 1 {
		t.Fatalf("safety backups = %v, err = %v", safety, err)
	}
	if names := readAccountNames(t, safety[0]); strings.Join(names, ",") != "被替换账户" {
		t.Fatalf("safety accounts = %v", names)
	}
	for _, want := range []string{"已从 " + source, "安全备份：" + safety[0], "无需迁移"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("output %q does not contain %q", out.String(), want)
		}
	}
}

func TestRestoreCommandLeavesDatabaseOnInvalidBackup(t *testing.T) {
	stubNoMio(t)
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	writeAccount(t, dbPath, "acc_current", "当前账户")
	before, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	random := filepath.Join(dir, "random.bin")
	if err := os.WriteFile(random, []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := runRestore([]string{"--db", dbPath, "--from", random}, &out); err == nil {
		t.Fatal("invalid backup was accepted")
	}
	after, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("current database changed after a failed restore")
	}
	if names := readAccountNames(t, dbPath); strings.Join(names, ",") != "当前账户" {
		t.Fatalf("current accounts = %v", names)
	}
	if safety, _ := filepath.Glob(dbPath + ".before-restore-*"); len(safety) != 0 {
		t.Fatalf("safety backup created for a rejected restore: %v", safety)
	}
}

func TestRestoreCommandRefusesCurrentDatabase(t *testing.T) {
	stubNoMio(t)
	dbPath := filepath.Join(t.TempDir(), "mio.db")
	writeAccount(t, dbPath, "acc_current", "当前账户")

	var out bytes.Buffer
	err := runRestore([]string{"--db", dbPath, "--from", dbPath}, &out)
	if err == nil || !strings.Contains(err.Error(), "当前数据库") {
		t.Fatalf("err = %v", err)
	}
}

func TestRestoreCommandRefusesNewerSchema(t *testing.T) {
	stubNoMio(t)
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	writeAccount(t, dbPath, "acc_current", "当前账户")
	source := filepath.Join(dir, "newer.db")
	writeAccount(t, source, "acc_newer", "更新账户")
	db, err := sql.Open("sqlite", "file:"+source)
	if err != nil {
		t.Fatal(err)
	}
	latest, err := store.LatestSchemaVersion()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_version(version, applied_at) VALUES (?, '2026-12-08T00:00:00Z')`, latest+1); err != nil {
		t.Fatal(err)
	}
	db.Close()

	var out bytes.Buffer
	err = runRestore([]string{"--db", dbPath, "--from", source}, &out)
	if !errors.Is(err, backup.ErrSchemaNewer) && (err == nil || !strings.Contains(err.Error(), "更新版本")) {
		t.Fatalf("err = %v, want a newer-schema refusal", err)
	}
	if names := readAccountNames(t, dbPath); strings.Join(names, ",") != "当前账户" {
		t.Fatalf("current accounts = %v", names)
	}
}

func TestRestoreCommandRefusesRunningMio(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	writeAccount(t, dbPath, "acc_current", "当前账户")
	source := filepath.Join(dir, "source.db")
	writeAccount(t, source, "acc_source", "恢复账户")
	old := restoreRunningMio
	restoreRunningMio = func() ([]string, bool) { return []string{"42 Mio"}, true }
	t.Cleanup(func() { restoreRunningMio = old })

	var out bytes.Buffer
	err := runRestore([]string{"--db", dbPath, "--from", source}, &out)
	if err == nil || !strings.Contains(err.Error(), "先退出 Mio") {
		t.Fatalf("err = %v", err)
	}
	if names := readAccountNames(t, dbPath); strings.Join(names, ",") != "当前账户" {
		t.Fatalf("current accounts = %v", names)
	}
}

func TestRestoreCommandRequiresFrom(t *testing.T) {
	var out bytes.Buffer
	if err := runRestore([]string{"--db", filepath.Join(t.TempDir(), "mio.db")}, &out); err == nil {
		t.Fatal("restore without --from succeeded")
	}
}
