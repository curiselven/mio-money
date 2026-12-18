package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/backup"
	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

func noOtherMio() ([]string, bool) { return nil, true }

func writeRestoreDB(t *testing.T, path, name string) {
	t.Helper()
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := st.UpsertAccount(t.Context(), &domain.Account{
		ID: "acc_restore", Name: name, Type: domain.AccountFund,
		Currency: "CNY", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		st.Close()
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
}

func restoreAccountName(t *testing.T, path string) string {
	t.Helper()
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	accounts, err := st.ListAccounts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) == 0 {
		return ""
	}
	return accounts[0].Name
}

func makeRestoreSource(t *testing.T, name, backupPath string) {
	t.Helper()
	sourceDir := t.TempDir()
	source := filepath.Join(sourceDir, "source.db")
	writeRestoreDB(t, source, name)
	if err := os.MkdirAll(filepath.Dir(backupPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.Backup(source, backupPath); err != nil {
		t.Fatal(err)
	}
}

func latestForTest(t *testing.T) int {
	t.Helper()
	latest, err := store.LatestSchemaVersion()
	if err != nil {
		t.Fatal(err)
	}
	return latest
}

func TestRequestRestoreWritesMarkerAndStartupAppliesIt(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	writeRestoreDB(t, dbPath, "当前账户")
	backupPath := filepath.Join(dir, "backups", "mio-20261218-120000.db")
	makeRestoreSource(t, "恢复账户", backupPath)

	service := NewDataService(nil, dbPath)
	request, err := service.RequestRestore(backupPath)
	if err != nil {
		t.Fatal(err)
	}
	if request.Source != backupPath || request.WillMigrate || request.RequestedAt.IsZero() {
		t.Fatalf("request = %+v", request)
	}
	marker := pendingRestorePath(dbPath)
	info, err := os.Stat(marker)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("marker mode = %v", info.Mode().Perm())
	}
	markerData, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(markerData), backupPath) {
		t.Fatalf("marker = %s", markerData)
	}
	if got := restoreAccountName(t, dbPath); got != "当前账户" {
		t.Fatalf("database changed by RequestRestore: %q", got)
	}

	outcome := applyPendingRestore(dbPath, latestForTest(t), backup.RestoreOptions{RunningMio: noOtherMio})
	if outcome == nil || !outcome.OK {
		t.Fatalf("outcome = %+v", outcome)
	}
	if outcome.Source != backupPath || outcome.SafetyBackup == "" || outcome.WillMigrate {
		t.Fatalf("outcome = %+v", outcome)
	}
	if _, err := os.Stat(outcome.SafetyBackup); err != nil {
		t.Fatalf("safety backup missing: %v", err)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker still exists: %v", err)
	}
	resultInfo, err := os.Stat(restoreResultPath(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	if resultInfo.Mode().Perm() != 0o600 {
		t.Fatalf("result mode = %v", resultInfo.Mode().Perm())
	}
	if got := restoreAccountName(t, dbPath); got != "恢复账户" {
		t.Fatalf("restored database account = %q", got)
	}

	taken, err := service.TakeRestoreResult()
	if err != nil || taken == nil {
		t.Fatalf("TakeRestoreResult = %+v, %v", taken, err)
	}
	if !taken.OK || taken.Source != backupPath || taken.SafetyBackup != outcome.SafetyBackup {
		t.Fatalf("taken = %+v", taken)
	}
	if _, err := os.Stat(restoreResultPath(dbPath)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("result file still exists: %v", err)
	}
	again, err := service.TakeRestoreResult()
	if err != nil || again != nil {
		t.Fatalf("second TakeRestoreResult = %+v, %v", again, err)
	}
}

func TestPendingRestoreFailureKeepsDatabaseAndResultIsTakenOnce(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	writeRestoreDB(t, dbPath, "当前账户")
	backupPath := filepath.Join(dir, "backups", "mio-20261218-120000.db")
	makeRestoreSource(t, "恢复账户", backupPath)

	service := NewDataService(nil, dbPath)
	if _, err := service.RequestRestore(backupPath); err != nil {
		t.Fatal(err)
	}
	running := func() ([]string, bool) { return []string{"42 Mio"}, true }
	outcome := applyPendingRestore(dbPath, latestForTest(t), backup.RestoreOptions{RunningMio: running})
	if outcome == nil || outcome.OK || !strings.Contains(outcome.Error, "Mio") {
		t.Fatalf("outcome = %+v", outcome)
	}
	if outcome.Source != backupPath {
		t.Fatalf("outcome source = %q", outcome.Source)
	}
	if got := restoreAccountName(t, dbPath); got != "当前账户" {
		t.Fatalf("failed restore changed database: %q", got)
	}
	if _, err := os.Stat(pendingRestorePath(dbPath)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker still exists: %v", err)
	}
	if next := applyPendingRestore(dbPath, latestForTest(t), backup.RestoreOptions{RunningMio: noOtherMio}); next != nil {
		t.Fatalf("failed restore left a retry marker: %+v", next)
	}
	taken, err := service.TakeRestoreResult()
	if err != nil || taken == nil || taken.OK || taken.Error == "" {
		t.Fatalf("taken = %+v, %v", taken, err)
	}
}

func TestPendingRestoreHandlesMissingSourceAndCorruptMarker(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	writeRestoreDB(t, dbPath, "当前账户")
	latest := latestForTest(t)

	backupPath := filepath.Join(dir, "backups", "mio-20261218-120000.db")
	makeRestoreSource(t, "恢复账户", backupPath)
	service := NewDataService(nil, dbPath)
	if _, err := service.RequestRestore(backupPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(backupPath); err != nil {
		t.Fatal(err)
	}
	outcome := applyPendingRestore(dbPath, latest, backup.RestoreOptions{RunningMio: noOtherMio})
	if outcome == nil || outcome.OK || outcome.Error == "" {
		t.Fatalf("missing source outcome = %+v", outcome)
	}
	if got := restoreAccountName(t, dbPath); got != "当前账户" {
		t.Fatalf("database changed: %q", got)
	}
	if _, err := service.TakeRestoreResult(); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(pendingRestorePath(dbPath), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	corrupt := applyPendingRestore(dbPath, latest, backup.RestoreOptions{RunningMio: noOtherMio})
	if corrupt == nil || corrupt.OK || corrupt.Error == "" {
		t.Fatalf("corrupt marker outcome = %+v", corrupt)
	}
	if _, err := os.Stat(pendingRestorePath(dbPath)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("corrupt marker still exists: %v", err)
	}
	if got := restoreAccountName(t, dbPath); got != "当前账户" {
		t.Fatalf("database changed after corrupt marker: %q", got)
	}
}

func TestRequestRestoreRejectsInvalidSources(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	writeRestoreDB(t, dbPath, "当前账户")
	service := NewDataService(nil, dbPath)

	random := filepath.Join(dir, "random.bin")
	if err := os.WriteFile(random, []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", random, dbPath, filepath.Join(dir, "missing.db")} {
		if _, err := service.RequestRestore(path); err == nil {
			t.Fatalf("RequestRestore accepted %q", path)
		}
	}
	if _, err := os.Stat(pendingRestorePath(dbPath)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker written for rejected requests: %v", err)
	}
}

func prepareTwelveBackups(t *testing.T, dbPath, sourceName string) (string, string) {
	t.Helper()
	backups := backup.BackupDir(dbPath)
	oldest := filepath.Join(backups, "mio-20261201-000000.db")
	makeRestoreSource(t, sourceName, oldest)
	base := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)
	if err := os.Chtimes(oldest, base, base); err != nil {
		t.Fatal(err)
	}
	for day := 2; day <= 12; day++ {
		path := filepath.Join(backups, fmt.Sprintf("mio-202612%02d-000000.db", day))
		if err := os.WriteFile(path, []byte("placeholder"), 0o600); err != nil {
			t.Fatal(err)
		}
		modified := base.Add(time.Duration(day) * time.Hour)
		if err := os.Chtimes(path, modified, modified); err != nil {
			t.Fatal(err)
		}
	}
	return backups, oldest
}

func TestPendingRestoreRunsBeforeStartupPrune(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	writeRestoreDB(t, dbPath, "当前账户")
	_, oldest := prepareTwelveBackups(t, dbPath, "恢复账户")

	service := NewDataService(nil, dbPath)
	if _, err := service.RequestRestore(oldest); err != nil {
		t.Fatal(err)
	}
	outcome := applyPendingRestore(dbPath, latestForTest(t), backup.RestoreOptions{RunningMio: noOtherMio})
	if outcome == nil || !outcome.OK {
		t.Fatalf("outcome = %+v", outcome)
	}
	if got := restoreAccountName(t, dbPath); got != "恢复账户" {
		t.Fatalf("restored account = %q", got)
	}
	result := pruneBackupsOnStartup(dbPath)
	if result.Deleted != 2 {
		t.Fatalf("prune result = %+v, want 2 deleted", result)
	}
	remaining, err := backup.ListBackups(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != backup.KeepBackups {
		t.Fatalf("remaining = %d, want %d", len(remaining), backup.KeepBackups)
	}
	if _, err := os.Stat(oldest); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("prune kept the old restore source: %v", err)
	}
}

func TestStartupRestoreSkipsPruneOnFailureAndPrunesOnSuccess(t *testing.T) {
	t.Run("failure keeps backups and restore source", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "mio.db")
		writeRestoreDB(t, dbPath, "当前账户")
		_, oldest := prepareTwelveBackups(t, dbPath, "恢复账户")
		service := NewDataService(nil, dbPath)
		if _, err := service.RequestRestore(oldest); err != nil {
			t.Fatal(err)
		}
		running := func() ([]string, bool) { return []string{"42 Mio"}, true }
		outcome := startupRestore(dbPath, latestForTest(t), backup.RestoreOptions{RunningMio: running})
		if outcome == nil || outcome.OK {
			t.Fatalf("outcome = %+v", outcome)
		}
		if got := restoreAccountName(t, dbPath); got != "当前账户" {
			t.Fatalf("failed restore changed database: %q", got)
		}
		files, err := backup.ListBackups(dbPath)
		if err != nil {
			t.Fatal(err)
		}
		if len(files) != 12 {
			t.Fatalf("backups after failed restore = %d, want 12", len(files))
		}
		if _, err := os.Stat(oldest); err != nil {
			t.Fatalf("restore source was removed after failed restore: %v", err)
		}
	})

	t.Run("success prunes to newest ten", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "mio.db")
		writeRestoreDB(t, dbPath, "当前账户")
		_, oldest := prepareTwelveBackups(t, dbPath, "恢复账户")
		service := NewDataService(nil, dbPath)
		if _, err := service.RequestRestore(oldest); err != nil {
			t.Fatal(err)
		}
		outcome := startupRestore(dbPath, latestForTest(t), backup.RestoreOptions{RunningMio: noOtherMio})
		if outcome == nil || !outcome.OK {
			t.Fatalf("outcome = %+v", outcome)
		}
		if got := restoreAccountName(t, dbPath); got != "恢复账户" {
			t.Fatalf("restored account = %q", got)
		}
		files, err := backup.ListBackups(dbPath)
		if err != nil {
			t.Fatal(err)
		}
		if len(files) != backup.KeepBackups {
			t.Fatalf("remaining backups = %d, want %d", len(files), backup.KeepBackups)
		}
		if _, err := os.Stat(oldest); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("prune kept the old restore source: %v", err)
		}
	})
}
