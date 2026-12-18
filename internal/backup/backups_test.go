package backup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeFixtureFile(t *testing.T, path string, content string, modified time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}
}

func TestListBackupsMissingDirectoryIsEmpty(t *testing.T) {
	files, err := ListBackups(filepath.Join(t.TempDir(), "mio.db"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("files = %+v", files)
	}
}

func TestListBackupsFiltersSortsAndReportsMetadata(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	backups := filepath.Join(dir, "backups")
	if backups != BackupDir(dbPath) {
		t.Fatalf("BackupDir = %q, want %q", BackupDir(dbPath), backups)
	}
	if err := os.MkdirAll(backups, 0o700); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	writeFixtureFile(t, filepath.Join(backups, "mio-20261218-100000.db"), "newest", base.Add(2*time.Hour))
	writeFixtureFile(t, filepath.Join(backups, "mio-backup-20261218-090000.db"), "middle", base.Add(time.Hour))
	writeFixtureFile(t, filepath.Join(backups, "mio-20261218-080000.db"), "oldest", base)
	writeFixtureFile(t, filepath.Join(backups, "mio-20261218-100000.db-wal"), "wal", base.Add(3*time.Hour))
	writeFixtureFile(t, filepath.Join(backups, "mio-20261218-100000.db-shm"), "shm", base.Add(3*time.Hour))
	writeFixtureFile(t, filepath.Join(backups, "mio.db.before-restore-20261218-120000"), "safety", base.Add(4*time.Hour))
	writeFixtureFile(t, filepath.Join(backups, ".mio-temp.db"), "hidden", base.Add(4*time.Hour))
	writeFixtureFile(t, filepath.Join(backups, "other.db"), "other", base.Add(4*time.Hour))
	writeFixtureFile(t, filepath.Join(backups, "mio-.db"), "empty-stem", base.Add(4*time.Hour))
	if err := os.Mkdir(filepath.Join(backups, "mio-dir.db"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(backups, "mio-20261218-080000.db"), filepath.Join(backups, "mio-link.db")); err != nil {
		t.Fatal(err)
	}

	files, err := ListBackups(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		name string
		size int64
	}{
		{"mio-20261218-100000.db", int64(len("newest"))},
		{"mio-backup-20261218-090000.db", int64(len("middle"))},
		{"mio-20261218-080000.db", int64(len("oldest"))},
	}
	if len(files) != len(want) {
		t.Fatalf("files = %+v", files)
	}
	for i, expected := range want {
		file := files[i]
		if file.Name != expected.name || file.SizeBytes != expected.size {
			t.Fatalf("files[%d] = %+v, want %+v", i, file, expected)
		}
		if file.Path != filepath.Join(backups, expected.name) {
			t.Fatalf("files[%d].Path = %q", i, file.Path)
		}
		if file.ModifiedAt.IsZero() {
			t.Fatalf("files[%d].ModifiedAt is zero", i)
		}
	}
}

func TestDeleteBackupRemovesSidecarsAndRefusesOutsidePaths(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	writeFixtureFile(t, dbPath, "current", time.Now())
	backups := filepath.Join(dir, "backups")
	target := filepath.Join(backups, "mio-20261218-100000.db")
	writeFixtureFile(t, target, "backup-body", time.Now())
	writeFixtureFile(t, target+"-wal", "wal-body", time.Now())
	writeFixtureFile(t, target+"-shm", "shm", time.Now())
	keep := filepath.Join(backups, "mio-20261217-100000.db")
	writeFixtureFile(t, keep, "keep", time.Now())
	safety := filepath.Join(backups, "mio.db.before-restore-20261218-120000")
	writeFixtureFile(t, safety, "safety", time.Now())
	other := filepath.Join(backups, "notes.txt")
	writeFixtureFile(t, other, "notes", time.Now())
	outside := filepath.Join(dir, "mio-outside.db")
	writeFixtureFile(t, outside, "outside", time.Now())
	outsideBackups := filepath.Join(dir, "other", "mio-20261218-100000.db")
	writeFixtureFile(t, outsideBackups, "elsewhere", time.Now())
	backupDirEntry := filepath.Join(backups, "mio-dir.db")
	if err := os.Mkdir(backupDirEntry, 0o700); err != nil {
		t.Fatal(err)
	}

	for _, rejected := range []string{outside, outsideBackups, safety, other, backupDirEntry, filepath.Join(backups, "mio-missing.db")} {
		if _, err := DeleteBackup(dbPath, rejected); err == nil {
			t.Fatalf("DeleteBackup accepted %s", rejected)
		}
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("outside file was touched: %v", err)
	}

	freed, err := DeleteBackup(dbPath, target)
	if err != nil {
		t.Fatal(err)
	}
	wantFreed := int64(len("backup-body") + len("wal-body") + len("shm"))
	if freed != wantFreed {
		t.Fatalf("freed = %d, want %d", freed, wantFreed)
	}
	for _, removed := range []string{target, target + "-wal", target + "-shm"} {
		if _, err := os.Stat(removed); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s still exists: %v", removed, err)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("other backup was touched: %v", err)
	}
}

func TestDeleteBackupRefusesCurrentDatabase(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	writeFixtureFile(t, dbPath, "current", time.Now())
	backups := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backups, 0o700); err != nil {
		t.Fatal(err)
	}
	hardLink := filepath.Join(backups, "mio-hardlink.db")
	if err := os.Link(dbPath, hardLink); err != nil {
		t.Fatal(err)
	}
	if _, err := DeleteBackup(dbPath, hardLink); err == nil {
		t.Fatal("current database hard link was deleted")
	}
}

func TestPruneBackupsKeepsNewest(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "mio.db")
	backups := filepath.Join(dir, "backups")
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := range 12 {
		path := filepath.Join(backups, fmt.Sprintf("mio-202612%02d-000000.db", i+1))
		writeFixtureFile(t, path, fmt.Sprintf("backup-%02d", i+1), base.Add(time.Duration(i)*time.Hour))
		if i < 2 {
			writeFixtureFile(t, path+"-wal", "wal", base.Add(time.Duration(i)*time.Hour))
		}
	}
	safety := filepath.Join(backups, "mio.db.before-restore-20261218-120000")
	writeFixtureFile(t, safety, "safety", base)

	result, err := PruneBackups(dbPath, KeepBackups)
	if err != nil {
		t.Fatal(err)
	}
	if result.Deleted != 2 {
		t.Fatalf("deleted = %d, want 2", result.Deleted)
	}
	wantFreed := int64(len("backup-01") + len("wal") + len("backup-02") + len("wal"))
	if result.FreedBytes != wantFreed {
		t.Fatalf("freed = %d, want %d", result.FreedBytes, wantFreed)
	}
	files, err := ListBackups(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != KeepBackups {
		t.Fatalf("remaining = %d, want %d", len(files), KeepBackups)
	}
	if files[0].Name != "mio-20261212-000000.db" || files[len(files)-1].Name != "mio-20261203-000000.db" {
		t.Fatalf("remaining files = %+v", files)
	}
	if _, err := os.Stat(safety); err != nil {
		t.Fatalf("safety backup was touched: %v", err)
	}
	for _, removed := range []string{"mio-20261201-000000.db", "mio-20261201-000000.db-wal", "mio-20261202-000000.db"} {
		if _, err := os.Stat(filepath.Join(backups, removed)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s still exists: %v", removed, err)
		}
	}

	again, err := PruneBackups(dbPath, KeepBackups)
	if err != nil || again.Deleted != 0 || again.FreedBytes != 0 {
		t.Fatalf("second prune = %+v, %v", again, err)
	}
	if _, err := PruneBackups(dbPath, 0); err == nil {
		t.Fatal("keep 0 was accepted")
	}
	if _, err := PruneBackups(dbPath, -1); err == nil {
		t.Fatal("keep -1 was accepted")
	}
	if _, err := PruneBackups(filepath.Join(t.TempDir(), "mio.db"), KeepBackups); err != nil {
		t.Fatalf("missing directory prune failed: %v", err)
	}
}
