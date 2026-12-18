package backup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// KeepBackups is how many of the newest files in the backup directory are kept
// by automatic and manual pruning.
const KeepBackups = 10

// BackupFile describes one Mio backup file returned by ListBackups.
type BackupFile struct {
	Path       string    `json:"path"`
	Name       string    `json:"name"`
	SizeBytes  int64     `json:"size_bytes"`
	ModifiedAt time.Time `json:"modified_at"`
}

// PruneResult reports what PruneBackups removed.
type PruneResult struct {
	Deleted    int   `json:"deleted"`
	FreedBytes int64 `json:"freed_bytes"`
}

// BackupDir returns the backup directory that belongs to dbPath.
func BackupDir(dbPath string) string {
	abs, err := filepath.Abs(dbPath)
	if err != nil {
		abs = filepath.Clean(dbPath)
	}
	return filepath.Join(filepath.Dir(abs), "backups")
}

// ListBackups lists the Mio backups in BackupDir(dbPath), newest first. Only
// regular files named mio-*.db or mio-backup-*.db are included; safety copies
// (.before-restore-*), WAL/SHM sidecars, hidden temp files, directories and
// symlinks are skipped. A missing directory is an empty list, not an error.
func ListBackups(dbPath string) ([]BackupFile, error) {
	dir := BackupDir(dbPath)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []BackupFile{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取备份目录：%w", err)
	}
	files := make([]BackupFile, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !IsBackupName(name) {
			continue
		}
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("读取备份文件信息：%w", err)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		files = append(files, BackupFile{
			Path:       path,
			Name:       name,
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime(),
		})
	}
	sort.Slice(files, func(i, j int) bool {
		if !files[i].ModifiedAt.Equal(files[j].ModifiedAt) {
			return files[i].ModifiedAt.After(files[j].ModifiedAt)
		}
		return files[i].Name > files[j].Name
	})
	return files, nil
}

// IsBackupName reports whether name is a file name that belongs to the backup
// listing: mio-*.db or mio-backup-*.db, without directories or a hidden prefix.
func IsBackupName(name string) bool {
	if name == "" || name != filepath.Base(name) || strings.HasPrefix(name, ".") {
		return false
	}
	if !strings.HasSuffix(name, ".db") {
		return false
	}
	stem := strings.TrimSuffix(name, ".db")
	return strings.HasPrefix(stem, "mio-") && len(stem) > len("mio-")
}

// DeleteBackup removes one backup in BackupDir(dbPath) and its -wal/-shm
// sidecars. Paths outside the backup directory, the current database and
// anything that is not a listed backup file are refused. It returns the number
// of bytes freed, including removed sidecars.
func DeleteBackup(dbPath, target string) (int64, error) {
	dir := BackupDir(dbPath)
	abs, err := filepath.Abs(target)
	if err != nil {
		return 0, err
	}
	if filepath.Dir(abs) != dir {
		return 0, errors.New("只能删除备份目录里的备份文件")
	}
	name := filepath.Base(abs)
	if !IsBackupName(name) {
		return 0, errors.New("只能删除 Mio 备份文件")
	}
	if SamePath(abs, dbPath) {
		return 0, errors.New("不能删除当前数据库")
	}
	info, err := os.Lstat(abs)
	if errors.Is(err, os.ErrNotExist) {
		return 0, errors.New("备份文件不存在")
	}
	if err != nil {
		return 0, fmt.Errorf("读取备份文件：%w", err)
	}
	if !info.Mode().IsRegular() {
		return 0, errors.New("只能删除备份文件")
	}
	if err := os.Remove(abs); err != nil {
		return 0, fmt.Errorf("删除备份文件：%w", err)
	}
	freed := info.Size()
	for _, suffix := range []string{"-wal", "-shm"} {
		sibling := abs + suffix
		siblingInfo, err := os.Lstat(sibling)
		if err != nil || !siblingInfo.Mode().IsRegular() {
			continue
		}
		if err := os.Remove(sibling); err == nil {
			freed += siblingInfo.Size()
		}
	}
	return freed, nil
}

// PruneBackups keeps the newest keep backups in BackupDir(dbPath) and deletes
// the rest together with their sidecars. keep must be at least 1.
func PruneBackups(dbPath string, keep int) (PruneResult, error) {
	if keep < 1 {
		return PruneResult{}, errors.New("保留的备份数量至少为 1")
	}
	files, err := ListBackups(dbPath)
	if err != nil {
		return PruneResult{}, err
	}
	result := PruneResult{}
	if len(files) <= keep {
		return result, nil
	}
	for _, file := range files[keep:] {
		freed, err := DeleteBackup(dbPath, file.Path)
		if err != nil {
			return result, err
		}
		result.Deleted++
		result.FreedBytes += freed
	}
	return result, nil
}
