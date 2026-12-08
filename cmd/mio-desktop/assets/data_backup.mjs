// Settings data tools: back up, validate a restore source, and export.
export function shellQuote(value) {
  if (/^[A-Za-z0-9_@%+=:,./~-]+$/.test(value)) return value;
  return `'${value.replaceAll("'", "'\\''")}'`;
}

export function restoreCommand(path) {
  return `./bin/mio restore --from ${shellQuote(path)}`;
}

export function formatBytes(bytes) {
  if (!Number.isFinite(bytes) || bytes < 0) return String(bytes);
  if (bytes < 1024) return `${bytes} B`;
  const units = ["KB", "MB", "GB", "TB"];
  let value = bytes / 1024;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  return `${value.toFixed(value >= 10 ? 0 : 1)} ${units[unit]}`;
}

// The dialogs return an empty string on cancel; a cancel must write nothing.
export function bindDataBackup({ backup, choose, exportButton, hint, command }, call, showStatus, errorText) {
  const buttons = [backup, choose, exportButton];
  const setBusy = busy => {
    for (const button of buttons) button.disabled = busy;
  };
  const run = async action => {
    setBusy(true);
    try {
      await action();
    } catch (error) {
      showStatus(errorText(error), "error");
    } finally {
      setBusy(false);
    }
  };

  backup.addEventListener("click", () => run(async () => {
    const dest = await call("DataService.ChooseBackupDestination");
    if (!dest) return;
    const result = await call("DataService.BackupTo", dest);
    showStatus(`已备份到 ${result.path}（${formatBytes(result.size_bytes)}）`);
  }));

  choose.addEventListener("click", () => run(async () => {
    hint.hidden = true;
    const source = await call("DataService.ChooseBackupSource");
    if (!source) return;
    const info = await call("DataService.InspectBackup", source);
    command.textContent = restoreCommand(source);
    hint.hidden = false;
    const migrate = info.will_migrate ? "，下次打开会执行数据库迁移" : "";
    showStatus(`备份有效（数据库版本 ${info.schema_version}${migrate}）。恢复前请先退出 Mio。`);
  }));

  exportButton.addEventListener("click", () => run(async () => {
    const dest = await call("DataService.ChooseExportDestination");
    if (!dest) return;
    const result = await call("DataService.ExportTo", dest);
    showStatus(`已导出到 ${result.path}（${formatBytes(result.size_bytes)}）。文件含财务数据，请勿分享。`);
  }));
}
