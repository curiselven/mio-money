import assert from "node:assert/strict";
import test from "node:test";

import { bindDataBackup, formatBytes, restoreCommand, shellQuote } from "./data_backup.mjs";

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
});

function button(label) {
  return {
    label,
    disabled: false,
    addEventListener(_, listener) {
      this.click = listener;
    },
  };
}

function fixture(handlers) {
  const elements = {
    backup: button("backup"),
    choose: button("choose"),
    exportButton: button("export"),
    hint: { hidden: true },
    command: { textContent: "" },
  };
  const messages = [];
  const calls = [];
  const call = async (method, ...args) => {
    calls.push([method, ...args]);
    return handlers[method]?.(...args);
  };
  bindDataBackup(elements, call, (...args) => messages.push(args), error => error.message);
  return { elements, messages, calls };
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

test("choosing a backup validates it and shows the restore command", async () => {
  const { elements, messages } = fixture({
    "DataService.ChooseBackupSource": () => "/tmp/old backup.db",
    "DataService.InspectBackup": () => ({ schema_version: 13, will_migrate: true }),
  });
  await elements.choose.click();
  assert.equal(elements.command.textContent, "./bin/mio restore --from '/tmp/old backup.db'");
  assert.equal(elements.hint.hidden, false);
  assert.match(messages.at(-1)[0], /备份有效（数据库版本 13，下次打开会执行数据库迁移）/);
  assert.match(messages.at(-1)[0], /先退出 Mio/);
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
