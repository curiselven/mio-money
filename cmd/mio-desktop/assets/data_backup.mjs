// Settings data tools: back up, validate a restore source, manage the backup
// directory, and schedule an in-app restore for the next launch.
export const KEEP_BACKUPS = 10;
export const RESTORE_QUITTING_HINT = "已安排恢复，正在退出…重新打开 Mio 生效";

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

// Backup totals are shown in MB even when the directory is tiny.
export function formatMegabytes(bytes) {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 MB";
  const mb = bytes / (1024 * 1024);
  if (mb < 0.05) return "<0.1 MB";
  return `${mb >= 10 ? mb.toFixed(0) : mb.toFixed(1)} MB`;
}

export function formatBackupTime(value) {
  if (!value) return "—";
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  const pad = number => String(number).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

export function backupDirectoryLabel(list) {
  return `备份目录：${list?.directory || "—"}`;
}

export function backupCountLabel(list) {
  const count = list?.backups?.length ?? 0;
  return `共 ${count} 份 · ${formatMegabytes(list?.total_bytes ?? 0)}`;
}

export function backupRow(file) {
  return {
    path: file.path,
    name: file.name,
    modifiedLabel: formatBackupTime(file.modified_at),
    sizeLabel: formatBytes(file.size_bytes),
  };
}

export function backupRows(files) {
  return (files || []).map(backupRow);
}

export function backupInfoText(info, source) {
  const migrate = info?.will_migrate ? "，下次打开会执行数据库迁移" : "";
  return `备份有效（数据库版本 ${info?.schema_version}${migrate}）：${source}`;
}

export function restoreConfirmText({ source, will_migrate: willMigrate }) {
  const lines = [
    `将用备份 ${source} 替换当前数据库。`,
    "恢复前会自动把当前数据库另存为 mio.db.before-restore-<时间>。",
    "确认后 Mio 会退出，重新打开 Mio 即完成恢复。",
  ];
  if (willMigrate) lines.push("该备份来自较旧版本，重新打开后会自动迁移数据库。");
  return lines.join("\n");
}

export function deleteConfirmText(name) {
  return `只删除备份文件 ${name}，不影响当前数据。`;
}

export function prunePlan(files, keep = KEEP_BACKUPS) {
  const list = files || [];
  const extra = list.slice(keep);
  const count = extra.length;
  const freedBytes = extra.reduce((sum, file) => sum + (Number(file.size_bytes) || 0), 0);
  return {
    count,
    freedBytes,
    disabled: count === 0,
    label: `清理旧备份（保留最近 ${keep} 份）`,
    confirmText: count === 0
      ? "没有需要清理的旧备份。"
      : `将删除 ${count} 份较旧的备份，释放约 ${formatBytes(freedBytes)}。只删除备份目录里的旧文件，不影响当前数据。`,
  };
}

export function restoreResultNotice(result) {
  if (!result) return "";
  if (result.ok) {
    const safety = result.safety_backup ? `，安全备份：${result.safety_backup}` : "";
    return `已从 ${result.source} 恢复${safety}`;
  }
  return `恢复失败，数据库未改动：${result.error || "未知错误"}`;
}

function nextFrame() {
  if (typeof requestAnimationFrame === "function") {
    return new Promise(resolve => requestAnimationFrame(resolve));
  }
  return Promise.resolve();
}

// The dialogs return an empty string on cancel; a cancel must write nothing.
export function bindDataBackup(nodes, call, showStatus, errorText) {
  const {
    backup, choose, exportButton, hint, command, selectedText, restoreSelected,
    directory, count, rows, empty, table, refresh, prune,
    confirmDialog, confirmTitle, confirmText, confirmCancel, confirmOk,
  } = nodes;
  const busyButtons = [backup, choose, exportButton, refresh, restoreSelected];
  let backups = [];
  let selected = null;
  let confirmAction = null;
  let busy = false;

  const setBusy = value => {
    for (const button of busyButtons) button.disabled = value;
  };
  const updatePrune = () => {
    const plan = prunePlan(backups);
    prune.textContent = plan.label;
    prune.disabled = busy || plan.disabled;
  };
  const run = async action => {
    if (busy) return;
    busy = true;
    setBusy(true);
    updatePrune();
    try {
      await action();
    } catch (error) {
      showStatus(errorText(error), "error");
    } finally {
      busy = false;
      setBusy(false);
      updatePrune();
    }
  };

  const closeConfirm = () => {
    confirmAction = null;
    if (confirmDialog.open) confirmDialog.close();
  };
  const openConfirm = ({ title, text, confirmLabel, danger = false, action }) => {
    confirmTitle.textContent = title;
    confirmText.textContent = text;
    confirmOk.textContent = confirmLabel;
    confirmOk.className = danger ? "btn danger" : "btn pri";
    confirmAction = action;
    if (typeof confirmDialog.showModal === "function") confirmDialog.showModal();
    else confirmDialog.open = true;
  };

  const renderRows = () => {
    rows.replaceChildren();
    const list = backupRows(backups);
    const hasRows = list.length > 0;
    table.hidden = !hasRows;
    empty.hidden = hasRows;
    for (const row of list) {
      const tr = document.createElement("tr");
      const name = document.createElement("td");
      name.className = "l backup-name";
      name.textContent = row.name;
      name.title = row.path;
      const modified = document.createElement("td");
      modified.className = "num";
      modified.textContent = row.modifiedLabel;
      const size = document.createElement("td");
      size.className = "num";
      size.textContent = row.sizeLabel;
      const actions = document.createElement("td");
      const group = document.createElement("div");
      group.className = "backup-row-actions";
      const restore = document.createElement("button");
      restore.type = "button";
      restore.className = "btn small";
      restore.textContent = "恢复";
      restore.setAttribute("aria-label", `恢复备份 ${row.name}`);
      restore.addEventListener("click", () => run(() => inspectAndAskRestore(row.path)));
      const remove = document.createElement("button");
      remove.type = "button";
      remove.className = "btn warn small";
      remove.textContent = "删除";
      remove.setAttribute("aria-label", `删除备份 ${row.name}`);
      remove.addEventListener("click", () => askDelete(row));
      group.append(restore, remove);
      actions.append(group);
      tr.append(name, modified, size, actions);
      rows.append(tr);
    }
  };

  const loadBackups = async () => {
    const list = await call("DataService.ListBackups");
    backups = list?.backups || [];
    directory.textContent = backupDirectoryLabel(list);
    count.textContent = backupCountLabel(list);
    renderRows();
    updatePrune();
    return list;
  };

  const inspectAndAskRestore = async path => {
    const info = await call("DataService.InspectBackup", path);
    openConfirm({
      title: "恢复这个备份？",
      text: restoreConfirmText({ source: path, will_migrate: info?.will_migrate }),
      confirmLabel: "恢复并退出",
      action: async () => {
        await call("DataService.RequestRestore", path);
        closeConfirm();
        showStatus(RESTORE_QUITTING_HINT, "loading");
        await nextFrame();
        await call("DataService.QuitForRestore");
      },
    });
  };

  const askDelete = row => {
    openConfirm({
      title: "删除这个备份？",
      text: deleteConfirmText(row.name),
      confirmLabel: "删除",
      danger: true,
      action: async () => {
        const result = await call("DataService.DeleteBackup", row.path);
        closeConfirm();
        await loadBackups();
        showStatus(`已删除备份 ${row.name}（释放 ${formatBytes(result?.freed_bytes || 0)}）`);
      },
    });
  };

  confirmCancel.addEventListener("click", closeConfirm);
  confirmOk.addEventListener("click", () => run(async () => {
    const action = confirmAction;
    if (!action) return;
    await action();
  }));
  if (typeof confirmDialog.addEventListener === "function") {
    confirmDialog.addEventListener("cancel", () => {
      confirmAction = null;
    });
  }

  backup.addEventListener("click", () => run(async () => {
    const dest = await call("DataService.ChooseBackupDestination");
    if (!dest) return;
    const result = await call("DataService.BackupTo", dest);
    showStatus(`已备份到 ${result.path}（${formatBytes(result.size_bytes)}）`);
  }));

  choose.addEventListener("click", () => run(async () => {
    hint.hidden = true;
    selected = null;
    const source = await call("DataService.ChooseBackupSource");
    if (!source) return;
    const info = await call("DataService.InspectBackup", source);
    selected = { source, info };
    selectedText.textContent = backupInfoText(info, source);
    command.textContent = restoreCommand(source);
    hint.hidden = false;
    showStatus(backupInfoText(info, source));
  }));

  restoreSelected.addEventListener("click", () => run(async () => {
    if (!selected) return;
    openConfirm({
      title: "恢复这个备份？",
      text: restoreConfirmText({ source: selected.source, will_migrate: selected.info?.will_migrate }),
      confirmLabel: "恢复并退出",
      action: async () => {
        await call("DataService.RequestRestore", selected.source);
        closeConfirm();
        showStatus(RESTORE_QUITTING_HINT, "loading");
        await nextFrame();
        await call("DataService.QuitForRestore");
      },
    });
  }));

  refresh.addEventListener("click", () => run(loadBackups));

  prune.addEventListener("click", () => run(async () => {
    const plan = prunePlan(backups);
    if (plan.disabled) return;
    openConfirm({
      title: "清理旧备份？",
      text: plan.confirmText,
      confirmLabel: "清理",
      danger: true,
      action: async () => {
        const result = await call("DataService.PruneBackups");
        closeConfirm();
        await loadBackups();
        showStatus(`已清理 ${result?.deleted ?? 0} 份旧备份，释放 ${formatBytes(result?.freed_bytes || 0)}`);
      },
    });
  }));

  exportButton.addEventListener("click", () => run(async () => {
    const dest = await call("DataService.ChooseExportDestination");
    if (!dest) return;
    const result = await call("DataService.ExportTo", dest);
    showStatus(`已导出到 ${result.path}（${formatBytes(result.size_bytes)}）。文件含财务数据，请勿分享。`);
  }));

  updatePrune();
  return async function load() {
    const [result] = await Promise.all([call("DataService.TakeRestoreResult"), loadBackups()]);
    if (result) showStatus(restoreResultNotice(result), result.ok ? "ok" : "error");
  };
}
