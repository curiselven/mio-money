import assert from "node:assert/strict";
import test from "node:test";

import {
  KEEP_BACKUPS,
  RESTORE_QUITTING_HINT,
  backupCountLabel,
  backupDirectoryLabel,
  backupInfoText,
  backupRow,
  backupRows,
  bindDataBackup,
  deleteConfirmText,
  formatBackupTime,
  formatBytes,
  formatMegabytes,
  prunePlan,
  restoreCommand,
  restoreConfirmText,
  restoreResultNotice,
  shellQuote,
} from "./data_backup.mjs";

test("restore command quotes paths that need a shell", () => {
  assert.equal(shellQuote("/Users/example/mio.db"), "/Users/example/mio.db");
  assert.equal(shellQuote("/Users/example/Mio 备份.db"), "'/Users/example/Mio 备份.db'");
  assert.equal(shellQuote("/tmp/o'brien.db"), "'/tmp/o'\\''brien.db'");
  assert.equal(
    restoreCommand("/Users/example/Mio 备份.db"),
    "./bin/mio restore --from '/Users/example/Mio 备份.db'",
  );
});

test("file sizes stay readable", () => {
  assert.equal(formatBytes(0), "0 B");
  assert.equal(formatBytes(1023), "1023 B");
  assert.equal(formatBytes(1024), "1.0 KB");
  assert.equal(formatBytes(1536), "1.5 KB");
  assert.equal(formatBytes(10 * 1024 * 1024), "10 MB");
  assert.equal(formatMegabytes(0), "0 MB");
  assert.equal(formatMegabytes(1536), "<0.1 MB");
  assert.equal(formatMegabytes(1.5 * 1024 * 1024), "1.5 MB");
  assert.equal(formatMegabytes(96 * 1024 * 1024), "96 MB");
});

test("backup time is shown in local readable form", () => {
  const local = new Date(2026, 9, 18, 9, 5, 0);
  assert.equal(formatBackupTime(local.toISOString()), "2026-10-18 09:05");
  assert.equal(formatBackupTime(""), "—");
  assert.equal(formatBackupTime("not a date"), "—");
});

test("backup list labels and row data", () => {
  const list = {
    directory: "/tmp/fictional/backups",
    total_bytes: 3 * 1024 * 1024,
    backups: [
      { path: "/tmp/fictional/backups/mio-20261018-090500.db", name: "mio-20261018-090500.db",
        size_bytes: 2048, modified_at: new Date(2026, 9, 18, 9, 5, 0).toISOString() },
      { path: "/tmp/fictional/backups/mio-backup-20261017-120000.db", name: "mio-backup-20261017-120000.db",
        size_bytes: 1024, modified_at: "bad" },
    ],
  };
  assert.equal(backupDirectoryLabel(list), "备份目录：/tmp/fictional/backups");
  assert.equal(backupCountLabel(list), "共 2 份 · 3.0 MB");
  assert.equal(backupDirectoryLabel({}), "备份目录：—");
  assert.equal(backupCountLabel({}), "共 0 份 · 0 MB");
  assert.deepEqual(backupRows(list.backups), [
    {
      path: "/tmp/fictional/backups/mio-20261018-090500.db",
      name: "mio-20261018-090500.db",
      modifiedLabel: "2026-10-18 09:05",
      sizeLabel: "2.0 KB",
    },
    {
      path: "/tmp/fictional/backups/mio-backup-20261017-120000.db",
      name: "mio-backup-20261017-120000.db",
      modifiedLabel: "—",
      sizeLabel: "1.0 KB",
    },
  ]);
  assert.equal(backupRow(list.backups[0]).name, "mio-20261018-090500.db");
});

test("confirm and notice texts explain the restart restore flow", () => {
  const restoreText = restoreConfirmText({ source: "/tmp/mio-old.db", will_migrate: true });
  assert.match(restoreText, /\/tmp\/mio-old\.db/);
  assert.match(restoreText, /mio\.db\.before-restore-<时间>/);
  assert.match(restoreText, /Mio 会退出/);
  assert.match(restoreText, /自动迁移数据库/);
  assert.doesNotMatch(restoreConfirmText({ source: "/tmp/new.db", will_migrate: false }), /迁移/);
  assert.match(deleteConfirmText("mio-20261018-090500.db"), /只删除备份文件 mio-20261018-090500\.db，不影响当前数据/);

  assert.equal(
    restoreResultNotice({ ok: true, source: "/tmp/mio-old.db", safety_backup: "/tmp/mio.db.before-restore-1" }),
    "已从 /tmp/mio-old.db 恢复，安全备份：/tmp/mio.db.before-restore-1",
  );
  assert.equal(
    restoreResultNotice({ ok: false, error: "检测到 Mio 仍在运行" }),
    "恢复失败，数据库未改动：检测到 Mio 仍在运行",
  );
  assert.equal(restoreResultNotice(null), "");
  assert.match(backupInfoText({ schema_version: 27, will_migrate: true }, "/tmp/a.db"), /备份有效（数据库版本 27，下次打开会执行数据库迁移）/);
});

test("prune plan keeps the newest backups", () => {
  const files = Array.from({ length: 12 }, (_, index) => ({
    name: `mio-${index}.db`,
    path: `/tmp/backups/mio-${index}.db`,
    size_bytes: (index + 1) * 1024 * 1024,
  }));
  const plan = prunePlan(files);
  assert.equal(KEEP_BACKUPS, 10);
  assert.equal(plan.count, 2);
  assert.equal(plan.freedBytes, (11 + 12) * 1024 * 1024);
  assert.equal(plan.disabled, false);
  assert.equal(plan.label, "清理旧备份（保留最近 10 份）");
  assert.match(plan.confirmText, /将删除 2 份较旧的备份，释放约 23 MB/);

  const few = prunePlan(files.slice(0, 10));
  assert.equal(few.disabled, true);
  assert.equal(few.count, 0);
  assert.equal(few.confirmText, "没有需要清理的旧备份。");
  assert.equal(prunePlan(files, 5).count, 7);
});

function fakeNode(tag, text = "") {
  const element = {
    tag,
    textContent: text,
    hidden: false,
    disabled: false,
    className: "",
    title: "",
    open: false,
    children: [],
    attrs: {},
    listeners: {},
    addEventListener(type, listener) {
      this.listeners[type] = listener;
    },
    replaceChildren(...children) {
      this.children = children;
    },
    append(...children) {
      this.children.push(...children);
    },
    setAttribute(name, value) {
      this.attrs[name] = value;
    },
    showModal() {
      this.open = true;
    },
    close() {
      this.open = false;
    },
    click() {
      return this.listeners.click?.({ preventDefault() {} });
    },
  };
  return element;
}

function findButtons(root, text) {
  const found = [];
  const visit = node => {
    if (node.tag === "button" && node.textContent === text) found.push(node);
    for (const child of node.children || []) visit(child);
  };
  visit(root);
  return found;
}

globalThis.document = { createElement: tag => fakeNode(tag) };

function fixture(handlers = {}) {
  const elements = {
    backup: fakeNode("button", "立即备份"),
    choose: fakeNode("button", "选择备份文件…"),
    exportButton: fakeNode("button", "导出数据"),
    hint: fakeNode("div"),
    command: fakeNode("code"),
    selectedText: fakeNode("p"),
    restoreSelected: fakeNode("button", "恢复此文件"),
    directory: fakeNode("span"),
    count: fakeNode("span"),
    rows: fakeNode("tbody"),
    empty: fakeNode("div"),
    table: fakeNode("div"),
    refresh: fakeNode("button", "刷新"),
    prune: fakeNode("button", "清理旧备份（保留最近 10 份）"),
    confirmDialog: fakeNode("dialog"),
    confirmTitle: fakeNode("h2"),
    confirmText: fakeNode("p"),
    confirmCancel: fakeNode("button", "取消"),
    confirmOk: fakeNode("button", "确认"),
  };
  elements.hint.hidden = true;
  const messages = [];
  const calls = [];
  const call = async (method, ...args) => {
    calls.push([method, ...args]);
    return handlers[method]?.(...args);
  };
  const load = bindDataBackup(elements, call, (...args) => messages.push(args), error => error.message);
  return { elements, messages, calls, load };
}

function backupFile(index, size = 2048) {
  return {
    path: `/tmp/fictional/backups/mio-202610${String(index).padStart(2, "0")}-090500.db`,
    name: `mio-202610${String(index).padStart(2, "0")}-090500.db`,
    size_bytes: size,
    modified_at: new Date(2026, 9, index, 9, 5, 0).toISOString(),
  };
}

test("backup reports the path and size", async () => {
  const { elements, messages, calls } = fixture({
    "DataService.ChooseBackupDestination": () => "/tmp/fictional-backup.db",
    "DataService.BackupTo": () => ({ path: "/tmp/fictional-backup.db", size_bytes: 2048 }),
  });
  await elements.backup.click();
  assert.deepEqual(calls, [
    ["DataService.ChooseBackupDestination"],
    ["DataService.BackupTo", "/tmp/fictional-backup.db"],
  ]);
  assert.equal(messages.at(-1)[0], "已备份到 /tmp/fictional-backup.db（2.0 KB）");
  assert.equal(elements.backup.disabled, false);
});

test("choosing a backup offers in-app restore and asks for confirmation", async () => {
  const { elements, messages, calls } = fixture({
    "DataService.ChooseBackupSource": () => "/tmp/old backup.db",
    "DataService.InspectBackup": () => ({ schema_version: 13, will_migrate: true }),
    "DataService.RequestRestore": path => ({ source: path, will_migrate: true }),
    "DataService.QuitForRestore": () => null,
  });
  await elements.choose.click();
  assert.equal(elements.command.textContent, "./bin/mio restore --from '/tmp/old backup.db'");
  assert.match(elements.selectedText.textContent, /备份有效（数据库版本 13，下次打开会执行数据库迁移）/);
  assert.equal(elements.hint.hidden, false);
  assert.match(messages.at(-1)[0], /备份有效（数据库版本 13，下次打开会执行数据库迁移）/);
  assert.equal(elements.confirmDialog.open, false);

  await elements.confirmCancel.click();
  assert.equal(elements.confirmDialog.open, false);
  assert.equal(calls.some(([method]) => method === "DataService.RequestRestore"), false);

  await elements.restoreSelected.click();
  assert.equal(elements.confirmDialog.open, true);
  assert.equal(elements.confirmTitle.textContent, "恢复这个备份？");
  assert.match(elements.confirmText.textContent, /\/tmp\/old backup\.db/);
  assert.match(elements.confirmText.textContent, /mio\.db\.before-restore-<时间>/);
  assert.match(elements.confirmText.textContent, /自动迁移数据库/);
  assert.equal(elements.confirmOk.textContent, "恢复并退出");

  await elements.confirmOk.click();
  assert.equal(elements.confirmDialog.open, false);
  assert.deepEqual(
    calls.filter(([method]) => method.startsWith("DataService.") && method !== "DataService.InspectBackup" && method !== "DataService.ChooseBackupSource"),
    [
      ["DataService.RequestRestore", "/tmp/old backup.db"],
      ["DataService.QuitForRestore"],
    ],
  );
  assert.deepEqual(messages.at(-1), [RESTORE_QUITTING_HINT, "loading"]);
  assert.equal(elements.restoreSelected.disabled, false);
});

test("cancel writes nothing and an invalid backup shows an error", async () => {
  const cancelled = fixture({ "DataService.ChooseBackupDestination": () => "" });
  await cancelled.elements.backup.click();
  assert.equal(cancelled.messages.length, 0);

  const invalid = fixture({
    "DataService.ChooseBackupSource": () => "/tmp/random.bin",
    "DataService.InspectBackup": () => {
      throw new Error("不是 Mio 数据库");
    },
  });
  await invalid.elements.choose.click();
  assert.equal(invalid.elements.hint.hidden, true);
  assert.deepEqual(invalid.messages.at(-1), ["不是 Mio 数据库", "error"]);
  assert.equal(invalid.elements.choose.disabled, false);

  await invalid.elements.restoreSelected.click();
  assert.equal(invalid.elements.confirmDialog.open, false);
  assert.equal(invalid.calls.some(([method]) => method === "DataService.RequestRestore"), false);
});

test("export reports the path and warns about financial data", async () => {
  const { elements, messages } = fixture({
    "DataService.ChooseExportDestination": () => "/tmp/mio-export.json",
    "DataService.ExportTo": () => ({ path: "/tmp/mio-export.json", size_bytes: 512 }),
  });
  await elements.exportButton.click();
  assert.match(messages.at(-1)[0], /已导出到 \/tmp\/mio-export\.json（512 B）/);
  assert.match(messages.at(-1)[0], /请勿分享/);
});

test("loading settings lists backups, shows the restore result once, and handles empty state", async () => {
  const backups = [backupFile(18), backupFile(17, 1024 * 1024)];
  const { elements, messages, calls, load } = fixture({
    "DataService.TakeRestoreResult": () => ({ ok: false, error: "检测到 Mio 仍在运行" }),
    "DataService.ListBackups": () => ({
      directory: "/tmp/fictional/backups",
      backups,
      total_bytes: backups[0].size_bytes + backups[1].size_bytes,
      keep: 10,
    }),
  });
  await load();
  assert.deepEqual(calls, [
    ["DataService.TakeRestoreResult"],
    ["DataService.ListBackups"],
  ]);
  assert.equal(elements.directory.textContent, "备份目录：/tmp/fictional/backups");
  assert.equal(elements.count.textContent, "共 2 份 · 1.0 MB");
  assert.equal(elements.table.hidden, false);
  assert.equal(elements.empty.hidden, true);
  assert.equal(elements.rows.children.length, 2);
  assert.equal(elements.rows.children[0].children[0].textContent, "mio-20261018-090500.db");
  assert.equal(elements.rows.children[0].children[1].textContent, "2026-10-18 09:05");
  assert.equal(elements.rows.children[0].children[2].textContent, "2.0 KB");
  assert.equal(findButtons(elements.rows, "恢复").length, 2);
  assert.equal(findButtons(elements.rows, "删除").length, 2);
  assert.equal(elements.prune.disabled, true);
  assert.deepEqual(messages.at(-1), ["恢复失败，数据库未改动：检测到 Mio 仍在运行", "error"]);

  const empty = fixture({
    "DataService.TakeRestoreResult": () => null,
    "DataService.ListBackups": () => ({ directory: "/tmp/fictional/backups", backups: [], total_bytes: 0, keep: 10 }),
  });
  await empty.load();
  assert.equal(empty.elements.table.hidden, true);
  assert.equal(empty.elements.empty.hidden, false);
  assert.equal(empty.elements.prune.disabled, true);
  assert.equal(empty.messages.length, 0);
});

test("restoring a listed backup validates, confirms, requests restore and quits", async () => {
  const file = backupFile(18);
  const { elements, messages, calls, load } = fixture({
    "DataService.TakeRestoreResult": () => null,
    "DataService.ListBackups": () => ({ directory: "/tmp/fictional/backups", backups: [file], total_bytes: file.size_bytes, keep: 10 }),
    "DataService.InspectBackup": () => ({ schema_version: 27, will_migrate: false }),
    "DataService.RequestRestore": path => ({ source: path, will_migrate: false }),
    "DataService.QuitForRestore": () => null,
  });
  await load();
  const [restore] = findButtons(elements.rows, "恢复");
  await restore.click();
  assert.equal(elements.confirmDialog.open, true);
  assert.match(elements.confirmText.textContent, new RegExp(file.path.replaceAll(".", "\\.")));
  assert.doesNotMatch(elements.confirmText.textContent, /自动迁移/);
  await elements.confirmOk.click();
  assert.deepEqual(
    calls.filter(([method]) => !["DataService.TakeRestoreResult", "DataService.ListBackups"].includes(method)),
    [
      ["DataService.InspectBackup", file.path],
      ["DataService.RequestRestore", file.path],
      ["DataService.QuitForRestore"],
    ],
  );
  assert.deepEqual(messages.at(-1), [RESTORE_QUITTING_HINT, "loading"]);
});

test("deleting a backup confirms and refreshes the list; cancel deletes nothing", async () => {
  let backups = [backupFile(18), backupFile(17)];
  const { elements, messages, calls, load } = fixture({
    "DataService.TakeRestoreResult": () => null,
    "DataService.ListBackups": () => ({
      directory: "/tmp/fictional/backups",
      backups,
      total_bytes: backups.reduce((sum, file) => sum + file.size_bytes, 0),
      keep: 10,
    }),
    "DataService.DeleteBackup": path => {
      backups = backups.filter(file => file.path !== path);
      return { freed_bytes: 2048 };
    },
  });
  await load();
  const targetPath = backups[0].path;
  const [remove] = findButtons(elements.rows, "删除");
  await remove.click();
  assert.equal(elements.confirmDialog.open, true);
  assert.equal(elements.confirmTitle.textContent, "删除这个备份？");
  assert.match(elements.confirmText.textContent, /只删除备份文件 mio-20261018-090500\.db，不影响当前数据/);
  elements.confirmCancel.click();
  assert.equal(elements.confirmDialog.open, false);
  assert.equal(calls.some(([method]) => method === "DataService.DeleteBackup"), false);

  await remove.click();
  await elements.confirmOk.click();
  assert.deepEqual(calls.filter(([method]) => method === "DataService.DeleteBackup"), [
    ["DataService.DeleteBackup", targetPath],
  ]);
  assert.equal(elements.rows.children.length, 1);
  assert.equal(messages.at(-1)[0], "已删除备份 mio-20261018-090500.db（释放 2.0 KB）");
});

test("pruning confirms how many files and bytes are freed, then refreshes", async () => {
  let backups = Array.from({ length: 12 }, (_, index) => backupFile(18 - index, 2 * 1024 * 1024));
  const { elements, messages, calls, load } = fixture({
    "DataService.TakeRestoreResult": () => null,
    "DataService.ListBackups": () => ({
      directory: "/tmp/fictional/backups",
      backups,
      total_bytes: backups.reduce((sum, file) => sum + file.size_bytes, 0),
      keep: 10,
    }),
    "DataService.PruneBackups": () => {
      const removed = backups.length - 10;
      backups = backups.slice(0, 10);
      return { deleted: removed, freed_bytes: removed * 2 * 1024 * 1024 };
    },
  });
  await load();
  assert.equal(elements.prune.disabled, false);
  assert.equal(elements.prune.textContent, "清理旧备份（保留最近 10 份）");
  await elements.prune.click();
  assert.equal(elements.confirmDialog.open, true);
  assert.equal(elements.confirmTitle.textContent, "清理旧备份？");
  assert.match(elements.confirmText.textContent, /将删除 2 份较旧的备份，释放约 4.0 MB/);
  elements.confirmCancel.click();
  assert.equal(calls.some(([method]) => method === "DataService.PruneBackups"), false);

  await elements.prune.click();
  await elements.confirmOk.click();
  assert.equal(calls.filter(([method]) => method === "DataService.PruneBackups").length, 1);
  assert.equal(elements.rows.children.length, 10);
  assert.equal(elements.prune.disabled, true);
  assert.equal(messages.at(-1)[0], "已清理 2 份旧备份，释放 4.0 MB");
});
