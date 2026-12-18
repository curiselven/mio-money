import assert from "node:assert/strict";
import test from "node:test";
import { accountRows } from "./account_tree.mjs";
import { daysBetween, staleStatus, staleAccounts, DEFAULT_STALE_AFTER_DAYS } from "./stale.mjs";

const today = "2026-11-20";

function overviewAccount(id, asOf, extra = {}) {
  return { account_id: id, name: id, type: "fund", as_of: asOf, value_cents: 100, share_percent: 10, items: [], ...extra };
}

test("daysBetween counts calendar days, not UTC midnights", () => {
  assert.equal(daysBetween("2026-11-10", today), 10);
  assert.equal(daysBetween("2026-10-21", today), 30);
  assert.equal(daysBetween("2026-10-01", today), 50);
  assert.equal(daysBetween("", today), null);
  assert.equal(daysBetween("2026-13-01", today), null);
  assert.equal(daysBetween("not-a-date", today), null);
});

test("staleStatus treats exactly the threshold as fresh", () => {
  assert.equal(staleStatus("2026-11-19", today, 30), "fresh");
  assert.equal(staleStatus("2026-10-21", today, 30), "fresh");
  assert.equal(staleStatus("2026-10-20", today, 30), "stale");
  assert.equal(staleStatus("", today, 30), "missing");
});

test("staleAccounts counts stale roots and keeps a status per account", () => {
  const accounts = [
    overviewAccount("acc_fresh", "2026-11-18"),
    overviewAccount("acc_stale", "2026-09-01"),
    overviewAccount("acc_missing", ""),
  ];
  const stale = staleAccounts(accounts, accountRows(accounts, new Set()), today, 30);
  assert.equal(stale.count, 1);
  assert.equal(stale.statuses.get("acc_fresh"), "fresh");
  assert.equal(stale.statuses.get("acc_stale"), "stale");
  assert.equal(stale.statuses.get("acc_missing"), "missing");
});

test("a fresh child keeps its root fresh and a stale child does not stale it", () => {
  const accounts = [
    overviewAccount("acc_parent", "2026-09-01", { has_children: true }),
    overviewAccount("acc_fresh_child", "2026-11-19", { parent_id: "acc_parent" }),
    overviewAccount("acc_stale_child", "2026-09-01", { parent_id: "acc_parent" }),
  ];
  const rows = accountRows(accounts, new Set(["acc_parent"]));
  const stale = staleAccounts(accounts, rows, today, 30);
  assert.equal(rows.get("acc_parent").totalAsOf, "2026-11-19");
  assert.equal(stale.count, 0);
  assert.equal(stale.statuses.get("acc_parent"), "fresh");
  assert.equal(stale.statuses.get("acc_fresh_child"), "fresh");
  assert.equal(stale.statuses.get("acc_stale_child"), "stale");
});

test("an empty portfolio has no stale roots", () => {
  const stale = staleAccounts([], accountRows([], new Set()), today, 30);
  assert.equal(stale.count, 0);
  assert.equal(stale.statuses.size, 0);
});

// 防止前端默认阈值和 domain.DefaultStaleAfterDays 漂移回 30 天。
test("默认未更新阈值为 14 天", () => {
  assert.equal(DEFAULT_STALE_AFTER_DAYS, 14);
  assert.equal(staleStatus("2026-11-06", today, DEFAULT_STALE_AFTER_DAYS), "fresh");
  assert.equal(staleStatus("2026-11-05", today, DEFAULT_STALE_AFTER_DAYS), "stale");
});
