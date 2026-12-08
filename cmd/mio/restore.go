package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/curiselven/mio-money/internal/backup"
	"github.com/curiselven/mio-money/internal/store"
)

const restoreUsage = `用法：
  mio restore --from <backup.db> [--db <path>]

用备份文件替换当前数据库。恢复前必须先退出 Mio。
恢复前会在数据库同目录创建 <数据库名>.before-restore-<时间> 安全备份；
恢复文件校验失败时当前数据库保持不变。`

// restoreRunningMio is a variable so CLI tests can stub the process probe.
var restoreRunningMio = backup.RunningMio

func runRestore(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dbPath := fs.String("db", store.DefaultPath(), "SQLite database path")
	from := fs.String("from", "", "backup file to restore")
	fs.Usage = func() { fmt.Fprintln(stdout, restoreUsage) }
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return fmt.Errorf("%w\n\n%s", err, restoreUsage)
	}
	if *from == "" {
		return errors.New("缺少 --from\n\n" + restoreUsage)
	}
	latest, err := store.LatestSchemaVersion()
	if err != nil {
		return err
	}
	result, err := backup.Restore(*from, *dbPath, latest, backup.RestoreOptions{
		Now:        time.Now(),
		RunningMio: restoreRunningMio,
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "已从 %s 恢复数据库。\n", result.Source)
	if result.SafetyBackup != "" {
		fmt.Fprintf(stdout, "安全备份：%s\n", result.SafetyBackup)
	} else {
		fmt.Fprintln(stdout, "安全备份：无（恢复前没有数据库）")
	}
	if result.WillMigrate {
		fmt.Fprintln(stdout, "下次打开 Mio 时会执行数据库迁移。")
	} else {
		fmt.Fprintln(stdout, "数据库版本已是最新，下次打开无需迁移。")
	}
	return nil
}
