// Package backup creates, validates and restores consistent single-file copies
// of the Mio SQLite database. It depends only on paths and the schema version
// embedded in the binary, so the CLI, desktop app and tests share one
// implementation.
package backup

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var (
	// ErrNotMio reports a SQLite file that is not a Mio database.
	ErrNotMio = errors.New("不是 Mio 数据库")
	// ErrSchemaNewer reports a database written by a newer Mio version.
	ErrSchemaNewer = errors.New("备份来自更新版本的 Mio")
)

// File describes a file written by Backup.
type File struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
}

// Info describes a validated Mio database file.
type Info struct {
	SchemaVersion int `json:"schema_version"`
}

// RestoreResult reports what a successful restore did.
type RestoreResult struct {
	Source       string `json:"source"`
	SafetyBackup string `json:"safety_backup,omitempty"`
	WillMigrate  bool   `json:"will_migrate"`
}

// RestoreOptions tunes a restore. The zero value uses the current time and the
// real process probe.
type RestoreOptions struct {
	Now        time.Time
	RunningMio func() ([]string, bool)
}

// Backup writes a consistent copy of dbPath to destPath. It runs VACUUM INTO
// through its own short-lived connection so a running desktop or MCP listener
// is neither stopped nor written through, verifies the copy opens, sets mode
// 0600 and renames it into place. A failure never leaves a partial file.
func Backup(dbPath, destPath string) (File, error) {
	dest, err := filepath.Abs(destPath)
	if err != nil {
		return File{}, err
	}
	if SamePath(dbPath, dest) {
		return File{}, errors.New("备份目标不能是当前数据库")
	}
	dir := filepath.Dir(dest)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return File{}, fmt.Errorf("备份目录不可用：%s", dir)
	}
	tmp, err := uniquePath(dir, ".mio-backup-", ".db")
	if err != nil {
		return File{}, err
	}
	defer os.Remove(tmp)
	if err := vacuumInto(dbPath, tmp); err != nil {
		return File{}, fmt.Errorf("备份数据库：%w", err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return File{}, fmt.Errorf("设置备份权限：%w", err)
	}
	if err := checkIntegrity(tmp); err != nil {
		return File{}, fmt.Errorf("校验备份副本：%w", err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		return File{}, fmt.Errorf("写入备份文件：%w", err)
	}
	info, err := os.Stat(dest)
	if err != nil {
		return File{}, err
	}
	return File{Path: dest, SizeBytes: info.Size()}, nil
}

// Validate opens path read-only and requires an intact Mio database whose
// schema version is not newer than latestSchemaVersion. A non-positive
// latestSchemaVersion skips the upper-bound check.
func Validate(path string, latestSchemaVersion int) (Info, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Info{}, fmt.Errorf("无法读取备份文件：%w", err)
	}
	if !info.Mode().IsRegular() {
		return Info{}, errors.New("备份路径不是文件")
	}
	db, err := sql.Open("sqlite", readOnlyDSN(path))
	if err != nil {
		return Info{}, fmt.Errorf("无法打开备份文件：%w", err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()

	var integrity string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil {
		return Info{}, fmt.Errorf("无法读取备份文件：%w", err)
	}
	if integrity != "ok" {
		return Info{}, fmt.Errorf("备份文件完整性校验失败：%s", integrity)
	}
	var tables int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master
		WHERE type = 'table' AND name IN ('schema_version', 'accounts')`).Scan(&tables); err != nil {
		return Info{}, fmt.Errorf("无法读取备份文件：%w", err)
	}
	if tables < 2 {
		return Info{}, ErrNotMio
	}
	var version int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_version`).Scan(&version); err != nil {
		return Info{}, fmt.Errorf("%w：无法读取 schema_version", ErrNotMio)
	}
	if version <= 0 {
		return Info{}, fmt.Errorf("%w：缺少 schema_version", ErrNotMio)
	}
	if latestSchemaVersion > 0 && version > latestSchemaVersion {
		return Info{}, fmt.Errorf("%w：备份为 %d，当前程序支持到 %d", ErrSchemaNewer, version, latestSchemaVersion)
	}
	return Info{SchemaVersion: version}, nil
}

// Restore replaces dbPath with a validated copy of fromPath. It copies and
// validates the source first, then backs up the current database, and only
// then removes the old WAL and renames the copy into place. Every failure
// before the rename leaves the current database untouched.
func Restore(fromPath, dbPath string, latestSchemaVersion int, opts RestoreOptions) (RestoreResult, error) {
	from, err := filepath.Abs(fromPath)
	if err != nil {
		return RestoreResult{}, err
	}
	db, err := filepath.Abs(dbPath)
	if err != nil {
		return RestoreResult{}, err
	}
	if SamePath(from, db) {
		return RestoreResult{}, errors.New("恢复源不能是当前数据库")
	}
	if _, err := os.Stat(from); err != nil {
		return RestoreResult{}, fmt.Errorf("恢复源不可用：%w", err)
	}
	probe := opts.RunningMio
	if probe == nil {
		probe = RunningMio
	}
	if names, checked := probe(); checked && len(names) > 0 {
		return RestoreResult{}, fmt.Errorf("检测到 Mio 仍在运行（%s），请先退出 Mio 再恢复", strings.Join(names, "、"))
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	dir := filepath.Dir(db)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return RestoreResult{}, fmt.Errorf("创建数据库目录：%w", err)
	}
	tmp, err := uniquePath(dir, ".mio-restore-", ".db")
	if err != nil {
		return RestoreResult{}, err
	}
	replaced := false
	defer func() {
		if !replaced {
			os.Remove(tmp)
		}
	}()
	if err := copyFile(from, tmp, 0o600); err != nil {
		return RestoreResult{}, fmt.Errorf("复制恢复文件：%w", err)
	}
	info, err := Validate(tmp, latestSchemaVersion)
	if err != nil {
		return RestoreResult{}, fmt.Errorf("恢复文件校验失败：%w", err)
	}

	safety := ""
	if _, err := os.Stat(db); err == nil {
		safety = nextSafetyPath(db, now)
		if err := safetyBackup(db, safety); err != nil {
			return RestoreResult{}, fmt.Errorf("创建安全备份失败，当前数据库未改动：%w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return RestoreResult{}, fmt.Errorf("读取当前数据库：%w", err)
	}

	// The old WAL holds committed data that must not replay into the restored
	// file. The safety copy above already contains it.
	if err := os.Remove(db + "-wal"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return RestoreResult{}, fmt.Errorf("移除旧 WAL：%w", err)
	}
	os.Remove(db + "-shm")
	os.Remove(db + "-journal")
	if err := os.Rename(tmp, db); err != nil {
		return RestoreResult{}, fmt.Errorf("替换数据库失败，安全备份在 %s：%w", safety, err)
	}
	replaced = true
	return RestoreResult{
		Source:       from,
		SafetyBackup: safety,
		WillMigrate:  latestSchemaVersion > 0 && info.SchemaVersion < latestSchemaVersion,
	}, nil
}

// WriteFileAtomic writes dest through a unique 0600 temp file in the same
// directory and renames it into place. It returns the written size.
func WriteFileAtomic(dest string, write func(io.Writer) error) (int64, error) {
	path, err := filepath.Abs(dest)
	if err != nil {
		return 0, err
	}
	dir := filepath.Dir(path)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return 0, fmt.Errorf("目标目录不可用：%s", dir)
	}
	tmp, err := uniquePath(dir, ".mio-write-", ".tmp")
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp)
	file, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, err
	}
	if err := write(file); err != nil {
		file.Close()
		return 0, err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return 0, err
	}
	if err := file.Close(); err != nil {
		return 0, err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return 0, err
	}
	info, err := os.Stat(tmp)
	if err != nil {
		return 0, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// SamePath reports whether a and b name the same file. Missing paths still
// compare by cleaned absolute name.
func SamePath(a, b string) bool {
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA == nil && errB == nil && filepath.Clean(aa) == filepath.Clean(bb) {
		return true
	}
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(ai, bi)
}

// vacuumInto copies src to a new file at dst with VACUUM INTO. The source
// connection is opened read/write because modernc's SQLite refuses VACUUM INTO
// on a mode=ro handle, but only the destination is written. Never point this at
// a store handle: Store caps connections at one and a live request could
// deadlock behind the backup.
func vacuumInto(src, dst string) error {
	abs, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	dsn := &url.URL{Scheme: "file", Path: filepath.ToSlash(abs), RawQuery: "mode=rw&_pragma=busy_timeout(5000)"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	if _, err := db.ExecContext(context.Background(), `VACUUM INTO ?`, dst); err != nil {
		return err
	}
	return nil
}

func readOnlyDSN(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(abs),
		RawQuery: "mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)"}).String()
}

// checkIntegrity confirms that path is an openable, intact SQLite database.
func checkIntegrity(path string) error {
	db, err := sql.Open("sqlite", readOnlyDSN(path))
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	var integrity string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil {
		return err
	}
	if integrity != "ok" {
		return fmt.Errorf("完整性校验失败：%s", integrity)
	}
	return nil
}

// safetyBackup copies the current database to dest. VACUUM INTO produces a
// single clean file; when the database cannot be vacuumed it falls back to a
// raw copy of the database plus WAL and SHM. A partial fallback is removed.
func safetyBackup(dbPath, dest string) error {
	if err := vacuumInto(dbPath, dest); err == nil {
		return os.Chmod(dest, 0o600)
	}
	os.Remove(dest)
	copies := [][2]string{{dbPath, dest}}
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(dbPath + suffix); err == nil {
			copies = append(copies, [2]string{dbPath + suffix, dest + suffix})
		}
	}
	created := []string{}
	fail := func(err error) error {
		for _, path := range created {
			os.Remove(path)
		}
		return err
	}
	for _, pair := range copies {
		if err := copyFile(pair[0], pair[1], 0o600); err != nil {
			return fail(err)
		}
		created = append(created, pair[1])
	}
	return nil
}

func nextSafetyPath(dbPath string, now time.Time) string {
	base := dbPath + ".before-restore-" + now.Format("20060102-150405")
	path := base
	for i := 2; ; i++ {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return path
		}
		path = fmt.Sprintf("%s-%d", base, i)
	}
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(dst)
		return err
	}
	return os.Chmod(dst, mode)
}

// uniquePath reserves a random, currently unused file name in dir.
func uniquePath(dir, prefix, suffix string) (string, error) {
	for range 100 {
		var raw [8]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return "", err
		}
		path := filepath.Join(dir, prefix+hex.EncodeToString(raw[:])+suffix)
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return path, nil
		}
	}
	return "", errors.New("无法生成唯一的临时文件名")
}
