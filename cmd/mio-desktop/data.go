package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"time"

	"github.com/curiselven/mio-money/internal/backup"
	"github.com/curiselven/mio-money/internal/store"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// DataService owns the Settings data tools. The path-only methods do the work
// and are testable without a dialog; the Choose* methods only pick paths.
type DataService struct {
	store  *store.Store
	dbPath string
}

func NewDataService(st *store.Store, dbPath string) *DataService {
	return &DataService{store: st, dbPath: dbPath}
}

// BackupResult reports where a backup was written.
type BackupResult struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
}

// ExportResult reports where a JSON export was written.
type ExportResult struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
}

// BackupInfo is the result of validating a selected backup file.
type BackupInfo struct {
	Path          string `json:"path"`
	SchemaVersion int    `json:"schema_version"`
	WillMigrate   bool   `json:"will_migrate"`
}

func (s *DataService) ChooseBackupDestination() (string, error) {
	return application.Get().Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title:    "备份 Mio 数据库",
		Filename: "mio-backup-YYYYMMDD-HHMMSS.db",
		Filters:  []application.FileFilter{{DisplayName: "Mio 数据库", Pattern: "*.db"}},
	}).PromptForSingleSelection()
}

func (s *DataService) ChooseBackupSource() (string, error) {
	return application.Get().Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Title:                "选择 Mio 备份文件",
		CanChooseFiles:       true,
		CanChooseDirectories: false,
		Filters:              []application.FileFilter{{DisplayName: "Mio 数据库", Pattern: "*.db;*.pu"}},
	}).PromptForSingleSelection()
}

func (s *DataService) ChooseExportDestination() (string, error) {
	return application.Get().Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title:    "导出 Mio 数据",
		Filename: "mio-export-" + time.Now().Format("20060102-150405") + ".json",
		Filters:  []application.FileFilter{{DisplayName: "JSON", Pattern: "*.json"}},
	}).PromptForSingleSelection()
}

// BackupTo writes a consistent copy of the open database to dest.
func (s *DataService) BackupTo(dest string) (BackupResult, error) {
	if dest == "" {
		return BackupResult{}, errors.New("请选择备份位置")
	}
	file, err := backup.Backup(s.dbPath, dest)
	if err != nil {
		return BackupResult{}, err
	}
	return BackupResult{Path: file.Path, SizeBytes: file.SizeBytes}, nil
}

// InspectBackup validates a selected backup without writing anything.
func (s *DataService) InspectBackup(path string) (BackupInfo, error) {
	if path == "" {
		return BackupInfo{}, errors.New("请选择备份文件")
	}
	latest, err := store.LatestSchemaVersion()
	if err != nil {
		return BackupInfo{}, err
	}
	info, err := backup.Validate(path, latest)
	if err != nil {
		return BackupInfo{}, err
	}
	return BackupInfo{
		Path:          path,
		SchemaVersion: info.SchemaVersion,
		WillMigrate:   info.SchemaVersion < latest,
	}, nil
}

// ExportTo writes the versioned JSON export to dest.
func (s *DataService) ExportTo(dest string) (ExportResult, error) {
	if dest == "" {
		return ExportResult{}, errors.New("请选择导出位置")
	}
	abs, err := filepath.Abs(dest)
	if err != nil {
		return ExportResult{}, err
	}
	if backup.SamePath(abs, s.dbPath) {
		return ExportResult{}, errors.New("导出文件不能覆盖当前数据库")
	}
	doc, err := s.store.ExportData(context.Background())
	if err != nil {
		return ExportResult{}, err
	}
	size, err := backup.WriteFileAtomic(abs, func(w io.Writer) error {
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(doc)
	})
	if err != nil {
		return ExportResult{}, err
	}
	return ExportResult{Path: abs, SizeBytes: size}, nil
}

// BackupList is the backup directory listing shown in Settings.
type BackupList struct {
	Directory  string              `json:"directory"`
	Backups    []backup.BackupFile `json:"backups"`
	TotalBytes int64               `json:"total_bytes"`
	Keep       int                 `json:"keep"`
}

// DeleteBackupResult reports how much space deleting one backup freed.
type DeleteBackupResult struct {
	FreedBytes int64 `json:"freed_bytes"`
}

// ListBackups lists the backups in the directory next to the database, newest
// first.
func (s *DataService) ListBackups() (BackupList, error) {
	files, err := backup.ListBackups(s.dbPath)
	if err != nil {
		return BackupList{}, err
	}
	list := BackupList{
		Directory: backup.BackupDir(s.dbPath),
		Backups:   files,
		Keep:      backup.KeepBackups,
	}
	for _, file := range files {
		list.TotalBytes += file.SizeBytes
	}
	return list, nil
}

// DeleteBackup removes one listed backup and its WAL/SHM sidecars.
func (s *DataService) DeleteBackup(path string) (DeleteBackupResult, error) {
	freed, err := backup.DeleteBackup(s.dbPath, path)
	if err != nil {
		return DeleteBackupResult{}, err
	}
	return DeleteBackupResult{FreedBytes: freed}, nil
}

// PruneBackups keeps the newest backup.KeepBackups backups and deletes the
// rest.
func (s *DataService) PruneBackups() (backup.PruneResult, error) {
	return backup.PruneBackups(s.dbPath, backup.KeepBackups)
}
