package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/curiselven/mio-money/internal/backup"
	"github.com/curiselven/mio-money/internal/store"
)

const (
	pendingRestoreSuffix = ".pending-restore.json"
	restoreResultSuffix  = ".restore-result.json"
	quitForRestoreDelay  = 300 * time.Millisecond
)

// RestoreRequest is returned when a restore is scheduled for the next launch.
type RestoreRequest struct {
	Source      string    `json:"source"`
	RequestedAt time.Time `json:"requested_at"`
	WillMigrate bool      `json:"will_migrate"`
}

type pendingRestore struct {
	Source      string    `json:"source"`
	RequestedAt time.Time `json:"requested_at"`
}

// RestoreOutcome is the result of the pending restore applied at startup. It
// stays on disk until the Settings page reads it once.
type RestoreOutcome struct {
	OK           bool      `json:"ok"`
	Source       string    `json:"source,omitempty"`
	SafetyBackup string    `json:"safety_backup,omitempty"`
	WillMigrate  bool      `json:"will_migrate"`
	Error        string    `json:"error,omitempty"`
	At           time.Time `json:"at"`
}

func pendingRestorePath(dbPath string) string { return dbPath + pendingRestoreSuffix }
func restoreResultPath(dbPath string) string  { return dbPath + restoreResultSuffix }

// RequestRestore validates path as a Mio backup and writes a pending marker
// next to the database. The current database is left untouched; the restore is
// applied on the next launch before the database is opened.
func (s *DataService) RequestRestore(path string) (RestoreRequest, error) {
	if path == "" {
		return RestoreRequest{}, errors.New("请选择备份文件")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return RestoreRequest{}, err
	}
	if backup.SamePath(abs, s.dbPath) {
		return RestoreRequest{}, errors.New("恢复源不能是当前数据库")
	}
	latest, err := store.LatestSchemaVersion()
	if err != nil {
		return RestoreRequest{}, err
	}
	info, err := backup.Validate(abs, latest)
	if err != nil {
		return RestoreRequest{}, err
	}
	request := RestoreRequest{
		Source:      abs,
		RequestedAt: time.Now(),
		WillMigrate: info.SchemaVersion < latest,
	}
	data, err := json.MarshalIndent(pendingRestore{Source: request.Source, RequestedAt: request.RequestedAt}, "", "  ")
	if err != nil {
		return RestoreRequest{}, err
	}
	if _, err := backup.WriteFileAtomic(pendingRestorePath(s.dbPath), func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}); err != nil {
		return RestoreRequest{}, fmt.Errorf("写入待恢复标记：%w", err)
	}
	return request, nil
}

// QuitForRestore exits the app shortly after returning so the frontend can
// render its "restarting" hint first.
func (s *DataService) QuitForRestore() error {
	app := application.Get()
	if app == nil {
		return errors.New("应用尚未就绪")
	}
	time.AfterFunc(quitForRestoreDelay, app.Quit)
	return nil
}

// TakeRestoreResult returns the outcome of the last startup restore and removes
// the result file. It returns nil when there is no result.
func (s *DataService) TakeRestoreResult() (*RestoreOutcome, error) {
	path := restoreResultPath(s.dbPath)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var outcome RestoreOutcome
	if err := json.Unmarshal(data, &outcome); err != nil {
		return nil, nil
	}
	return &outcome, nil
}

// applyPendingRestore runs before store.Open. It never returns an error and
// never prevents startup: a failed restore leaves the current database in
// place, records the failure and removes the marker so the next launch does
// not retry in a loop.
func applyPendingRestore(dbPath string, latest int, opts backup.RestoreOptions) *RestoreOutcome {
	pendingPath := pendingRestorePath(dbPath)
	data, err := os.ReadFile(pendingPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	outcome := RestoreOutcome{At: time.Now()}
	switch {
	case err != nil:
		outcome.Error = fmt.Sprintf("读取待恢复标记：%v", err)
	default:
		var pending pendingRestore
		if err := json.Unmarshal(data, &pending); err != nil {
			outcome.Error = fmt.Sprintf("解析待恢复标记：%v", err)
		} else if pending.Source == "" {
			outcome.Error = "待恢复标记缺少恢复源"
		} else {
			outcome.Source = pending.Source
			result, restoreErr := backup.Restore(pending.Source, dbPath, latest, opts)
			if restoreErr != nil {
				outcome.Error = restoreErr.Error()
			} else {
				outcome.OK = true
				outcome.Source = result.Source
				outcome.SafetyBackup = result.SafetyBackup
				outcome.WillMigrate = result.WillMigrate
			}
		}
	}
	writeRestoreResult(dbPath, outcome)
	if err := os.Remove(pendingPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("remove pending restore marker: %v", err)
	}
	return &outcome
}

func writeRestoreResult(dbPath string, outcome RestoreOutcome) {
	data, err := json.MarshalIndent(outcome, "", "  ")
	if err != nil {
		log.Printf("encode restore result: %v", err)
		return
	}
	if _, err := backup.WriteFileAtomic(restoreResultPath(dbPath), func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}); err != nil {
		log.Printf("write restore result: %v", err)
	}
}

// startupRestore applies a pending restore, then prunes old backups unless the
// restore failed. Skipping cleanup on failure keeps the restore source even
// when fewer than backup.KeepBackups newer backups exist.
func startupRestore(dbPath string, latest int, opts backup.RestoreOptions) *RestoreOutcome {
	outcome := applyPendingRestore(dbPath, latest, opts)
	if outcome != nil && !outcome.OK {
		log.Printf("backup cleanup skipped: pending restore failed, keeping restore source")
		return outcome
	}
	pruneBackupsOnStartup(dbPath)
	return outcome
}

// pruneBackupsOnStartup keeps the newest backup.KeepBackups files. startupRestore
// calls it after handling a pending restore so the restore source is still
// present.
func pruneBackupsOnStartup(dbPath string) backup.PruneResult {
	result, err := backup.PruneBackups(dbPath, backup.KeepBackups)
	if err != nil {
		log.Printf("backup cleanup failed: %v", err)
		return result
	}
	if result.Deleted == 0 {
		log.Printf("backup cleanup: kept newest %d, nothing to prune", backup.KeepBackups)
	} else {
		log.Printf("backup cleanup: removed %d old backups, freed %d bytes, kept newest %d",
			result.Deleted, result.FreedBytes, backup.KeepBackups)
	}
	return result
}
