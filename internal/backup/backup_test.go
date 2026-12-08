package backup

import (
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

const latestFixtureVersion = 14

func makeMioDB(t *testing.T, path string, version int, marker string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, stmt := range []string{
		`PRAGMA journal_mode=WAL`,
		`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`,
		`CREATE TABLE accounts (id TEXT PRIMARY KEY, name TEXT NOT NULL)`,
		`CREATE TABLE notes (body TEXT NOT NULL)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO schema_version VALUES (?, '2026-01-01T00:00:00Z')`, version); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO accounts VALUES ('acc_fixture', ?)`, marker); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO notes VALUES ('虚构记录')`); err != nil {
		t.Fatal(err)
	}
}

func accountName(t *testing.T, path string) string {
	t.Helper()
	db, err := sql.Open("sqlite", readOnlyDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var name string
	if err := db.QueryRow(`SELECT name FROM accounts WHERE id = 'acc_fixture'`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

func noRunningMio() ([]string, bool) { return nil, true }

func TestBackupProducesVerifiedPrivateCopy(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	makeMioDB(t, dbPath, latestFixtureVersion, "虚构账户")

	dest := filepath.Join(dir, "backups", "mio.db")
	if err := os.Mkdir(filepath.Dir(dest), 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := Backup(dbPath, dest)
	if err != nil {
		t.Fatal(err)
	}
	if file.Path != dest || file.SizeBytes == 0 {
		t.Fatalf("file = %+v", file)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600", info.Mode().Perm())
	}
	if got := accountName(t, dest); got != "虚构账户" {
		t.Fatalf("rows = %q", got)
	}
	validated, err := Validate(dest, latestFixtureVersion)
	if err != nil || validated.SchemaVersion != latestFixtureVersion {
		t.Fatalf("validate = %+v, %v", validated, err)
	}
}

func TestBackupRefusesDatabaseAsDestinationAndLeavesNoTemp(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	makeMioDB(t, dbPath, latestFixtureVersion, "虚构账户")
	if _, err := Backup(dbPath, dbPath); err == nil {
		t.Fatal("backup onto the database succeeded")
	}
	out := filepath.Join(dir, "missing", "out.db")
	if _, err := Backup(dbPath, out); err == nil {
		t.Fatal("backup into a missing directory succeeded")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".mio-backup-") {
			t.Fatalf("partial temp file left behind: %s", entry.Name())
		}
	}
}

func TestValidateAcceptsRealBackupAndRejectsBadFiles(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	makeMioDB(t, dbPath, latestFixtureVersion, "虚构账户")
	backupPath := filepath.Join(dir, "backup.db")
	if _, err := Backup(dbPath, backupPath); err != nil {
		t.Fatal(err)
	}

	t.Run("real backup", func(t *testing.T) {
		info, err := Validate(backupPath, latestFixtureVersion)
		if err != nil || info.SchemaVersion != latestFixtureVersion {
			t.Fatalf("info = %+v, err = %v", info, err)
		}
	})

	t.Run("random file", func(t *testing.T) {
		path := filepath.Join(dir, "random.bin")
		if err := os.WriteFile(path, []byte("not a database at all"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Validate(path, latestFixtureVersion); err == nil {
			t.Fatal("random file accepted")
		}
	})

	t.Run("corrupt file", func(t *testing.T) {
		path := filepath.Join(dir, "corrupt.db")
		makeMioDB(t, path, latestFixtureVersion, "虚构账户")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data[:len(data)/3], 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Validate(path, latestFixtureVersion); err == nil {
			t.Fatal("corrupt file accepted")
		}
	})

	t.Run("non-Mio sqlite", func(t *testing.T) {
		path := filepath.Join(dir, "other.db")
		db, err := sql.Open("sqlite", "file:"+path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`CREATE TABLE unrelated (x TEXT)`); err != nil {
			t.Fatal(err)
		}
		db.Close()
		_, err = Validate(path, latestFixtureVersion)
		if !errors.Is(err, ErrNotMio) {
			t.Fatalf("err = %v, want ErrNotMio", err)
		}
	})

	t.Run("newer schema", func(t *testing.T) {
		path := filepath.Join(dir, "newer.db")
		makeMioDB(t, path, latestFixtureVersion+1, "虚构账户")
		_, err := Validate(path, latestFixtureVersion)
		if !errors.Is(err, ErrSchemaNewer) {
			t.Fatalf("err = %v, want ErrSchemaNewer", err)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		if _, err := Validate(filepath.Join(dir, "absent.db"), latestFixtureVersion); err == nil {
			t.Fatal("missing file accepted")
		}
	})
}

func TestRestoreFailureLeavesCurrentDatabaseUntouched(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	makeMioDB(t, dbPath, latestFixtureVersion, "当前账户")
	random := filepath.Join(dir, "random.bin")
	if err := os.WriteFile(random, []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := Restore(random, dbPath, latestFixtureVersion, RestoreOptions{RunningMio: noRunningMio})
	if err == nil {
		t.Fatal("restore of a random file succeeded")
	}
	if got := accountName(t, dbPath); got != "当前账户" {
		t.Fatalf("current database changed: %q", got)
	}
	safety, err := filepath.Glob(dbPath + ".before-restore-*")
	if err != nil {
		t.Fatal(err)
	}
	if len(safety) != 0 {
		t.Fatalf("safety backup created before validation: %v", safety)
	}
}

func TestRestoreRefusesCurrentDatabaseAndRunningMio(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	makeMioDB(t, dbPath, latestFixtureVersion, "当前账户")

	if _, err := Restore(dbPath, dbPath, latestFixtureVersion, RestoreOptions{RunningMio: noRunningMio}); err == nil {
		t.Fatal("restore from the current database succeeded")
	}
	source := filepath.Join(dir, "source.db")
	makeMioDB(t, source, latestFixtureVersion, "恢复账户")
	running := func() ([]string, bool) { return []string{"42 Mio"}, true }
	_, err := Restore(source, dbPath, latestFixtureVersion, RestoreOptions{RunningMio: running})
	if err == nil || !strings.Contains(err.Error(), "Mio") {
		t.Fatalf("err = %v, want a running-Mio refusal", err)
	}
}

func TestRestoreReplacesDatabaseAndKeepsSafetyBackup(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	makeMioDB(t, dbPath, latestFixtureVersion, "当前账户")
	source := filepath.Join(dir, "restore-source.db")
	makeMioDB(t, source, latestFixtureVersion, "恢复账户")
	staleWAL := dbPath + "-wal"
	if err := os.WriteFile(staleWAL, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	result, err := Restore(source, dbPath, latestFixtureVersion, RestoreOptions{
		Now:        time.Date(2026, 12, 8, 10, 11, 12, 0, time.UTC),
		RunningMio: noRunningMio,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Source != source || result.WillMigrate {
		t.Fatalf("result = %+v", result)
	}
	wantSafety := dbPath + ".before-restore-20261208-101112"
	if result.SafetyBackup != wantSafety {
		t.Fatalf("safety = %q, want %q", result.SafetyBackup, wantSafety)
	}
	if _, err := os.Stat(staleWAL); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale WAL still present: %v", err)
	}
	if got := accountName(t, dbPath); got != "恢复账户" {
		t.Fatalf("restored account = %q", got)
	}
	if got := accountName(t, result.SafetyBackup); got != "当前账户" {
		t.Fatalf("safety account = %q", got)
	}
	info, err := os.Stat(result.SafetyBackup)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("safety mode = %v", info.Mode().Perm())
	}
	if _, err := Validate(result.SafetyBackup, latestFixtureVersion); err != nil {
		t.Fatalf("safety backup is not valid: %v", err)
	}
}

func TestRestoreFallsBackToRawSafetyCopy(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	makeMioDB(t, dbPath, latestFixtureVersion, "损坏账户")
	raw, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dbPath, raw[:len(raw)/3], 0o600); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "restore-source.db")
	makeMioDB(t, source, latestFixtureVersion, "恢复账户")

	result, err := Restore(source, dbPath, latestFixtureVersion, RestoreOptions{
		Now:        time.Date(2026, 12, 8, 10, 11, 12, 0, time.UTC),
		RunningMio: noRunningMio,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.SafetyBackup == "" {
		t.Fatal("no safety backup recorded")
	}
	info, err := os.Stat(result.SafetyBackup)
	if err != nil || info.Size() == 0 {
		t.Fatalf("raw safety backup = %+v, %v", info, err)
	}
	if got := accountName(t, dbPath); got != "恢复账户" {
		t.Fatalf("restored account = %q", got)
	}
}

func TestRestoreReportsMigration(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	makeMioDB(t, dbPath, latestFixtureVersion, "当前账户")
	source := filepath.Join(dir, "old-source.db")
	makeMioDB(t, source, latestFixtureVersion-2, "旧账户")

	result, err := Restore(source, dbPath, latestFixtureVersion, RestoreOptions{RunningMio: noRunningMio})
	if err != nil {
		t.Fatal(err)
	}
	if !result.WillMigrate {
		t.Fatalf("result = %+v, want WillMigrate", result)
	}
}

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "export.json")
	size, err := WriteFileAtomic(dest, func(w io.Writer) error {
		_, err := w.Write([]byte(`{"hello":"world"}`))
		return err
	})
	if err != nil || size != int64(len(`{"hello":"world"}`)) {
		t.Fatalf("size = %d, err = %v", size, err)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", info.Mode().Perm())
	}
	data, err := os.ReadFile(dest)
	if err != nil || string(data) != `{"hello":"world"}` {
		t.Fatalf("content = %q, %v", data, err)
	}
	if _, err := WriteFileAtomic(dest, func(w io.Writer) error {
		_, err := w.Write([]byte("second"))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(dest); string(data) != "second" {
		t.Fatalf("content = %q", data)
	}
}

func TestParseProcessesExcludesSelfAndSimilarNames(t *testing.T) {
	fixture := []byte(`  101 /Applications/Mio.app/Contents/MacOS/Mio
  102 /usr/local/bin/mio-desktop
  103 /usr/bin/zsh
  104 /Users/example/bin/mio
  105 /Users/example/bin/mio-extra
  106 mio
`)
	got := parseProcesses(fixture, 104)
	want := []string{"101 Mio", "102 mio-desktop", "106 mio"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("processes = %v, want %v", got, want)
	}
}
