import assert from "node:assert/strict";
import test from "node:test";

import {
  canSkipRecurringMonth,
  canUndoRecurringRun,
  centsToYuan,
  currentMonth,
  nextMonth,
  recurringDeleteText,
  recurringFormRequest,
  recurringFormValues,
  recurringKindLabel,
  recurringPlanRoute,
  recurringRunStatusClass,
  recurringRunStatusLabel,
  recurringRunStatusTitle,
  recurringSchedule,
  recurringSkipText,
  recurringUndoText,
  validMonth,
} from "./recurring.mjs";

test("labels, routes and schedule follow plan kind", () => {
  assert.equal(recurringKindLabel("transfer"), "内部转账");
  assert.equal(recurringKindLabel("deposit"), "缴存转入");
  assert.equal(recurringKindLabel(""), "未知");
  assert.equal(recurringPlanRoute({
    kind: "transfer", from_account_name: "招行", to_account_name: "稳钱",
  }), "招行 → 稳钱");
  assert.equal(recurringPlanRoute({ kind: "deposit", to_account_name: "公积金" }), "入账 公积金");
  assert.equal(recurringSchedule({ day_of_month: 22 }), "每月 22 号");
  assert.equal(recurringSchedule({}), "每月 ? 号");
});

test("run status labels, classes and undo visibility", () => {
  assert.equal(recurringRunStatusLabel("confirmed"), "已生效");
  assert.equal(recurringRunStatusLabel("skipped"), "已跳过");
  assert.equal(recurringRunStatusLabel("failed"), "失败");
  assert.equal(recurringRunStatusLabel("undone"), "已撤销");
  assert.equal(recurringRunStatusLabel("weird"), "weird");
  assert.match(recurringRunStatusClass("confirmed"), /ok-tag/);
  assert.match(recurringRunStatusClass("pending"), /warn-tag/);
  assert.match(recurringRunStatusClass("failed"), /warn-tag/);
  assert.match(recurringRunStatusClass("skipped"), /muted-tag/);
  assert.match(recurringRunStatusClass("undone"), /muted-tag/);
  assert.match(recurringRunStatusTitle("skipped"), /更新快照/);
  assert.equal(canUndoRecurringRun({ status: "confirmed", snapshot_id: "snp_1" }), true);
  assert.equal(canUndoRecurringRun({ status: "confirmed", transfer_id: "trf_1" }), true);
  assert.equal(canUndoRecurringRun({ status: "confirmed" }), false);
  assert.equal(canUndoRecurringRun({ status: "pending", snapshot_id: "snp_1" }), false);
  assert.equal(canUndoRecurringRun({ status: "skipped" }), false);
  assert.equal(canUndoRecurringRun({ status: "undone", transfer_id: "trf_1" }), false);
});

test("form request validates deposit and transfer plans", () => {
  assert.deepEqual(recurringFormRequest({
    name: " 公积金缴存 ", kind: "deposit", from_account_id: "acc_ignored",
    to_account_id: "acc_fund", amount: "4250", day_of_month: "22",
    start_month: "2026-12", note: " 每月 ",
  }), {
    name: "公积金缴存", kind: "deposit", from_account_id: "", to_account_id: "acc_fund",
    amount_cents: 425000, day_of_month: 22, start_month: "2026-12", note: "每月",
  });
  assert.deepEqual(recurringFormRequest({
    name: "稳钱", kind: "transfer", from_account_id: "acc_bank", to_account_id: "acc_fund",
    amount: "2000.5", day_of_month: 20, start_month: "2027-01",
  }), {
    name: "稳钱", kind: "transfer", from_account_id: "acc_bank", to_account_id: "acc_fund",
    amount_cents: 200050, day_of_month: 20, start_month: "2027-01", note: "",
  });
  const cases = [
    [{ name: "", kind: "deposit", to_account_id: "a", amount: "1", day_of_month: 1, start_month: "2026-12" }, "名称"],
    [{ name: "x", kind: "other", to_account_id: "a", amount: "1", day_of_month: 1, start_month: "2026-12" }, "类型"],
    [{ name: "x", kind: "deposit", to_account_id: "", amount: "1", day_of_month: 1, start_month: "2026-12" }, "入账账户"],
    [{ name: "x", kind: "transfer", from_account_id: "", to_account_id: "a", amount: "1", day_of_month: 1, start_month: "2026-12" }, "转出账户"],
    [{ name: "x", kind: "transfer", from_account_id: "a", to_account_id: "a", amount: "1", day_of_month: 1, start_month: "2026-12" }, "不能相同"],
    [{ name: "x", kind: "deposit", to_account_id: "a", amount: "0", day_of_month: 1, start_month: "2026-12" }, "大于 0"],
    [{ name: "x", kind: "deposit", to_account_id: "a", amount: "1.234", day_of_month: 1, start_month: "2026-12" }, "两位小数"],
    [{ name: "x", kind: "deposit", to_account_id: "a", amount: "1", day_of_month: 0, start_month: "2026-12" }, "1–28"],
    [{ name: "x", kind: "deposit", to_account_id: "a", amount: "1", day_of_month: 29, start_month: "2026-12" }, "1–28"],
    [{ name: "x", kind: "deposit", to_account_id: "a", amount: "1", day_of_month: "1.5", start_month: "2026-12" }, "1–28"],
    [{ name: "x", kind: "deposit", to_account_id: "a", amount: "1", day_of_month: 1, start_month: "2026-13" }, "起始月"],
    [{ name: "x", kind: "deposit", to_account_id: "a", amount: "1", day_of_month: 1, start_month: "1999-12" }, "起始月"],
    [{ name: "x", kind: "deposit", to_account_id: "a", amount: "1", day_of_month: 1, start_month: "2026-12", note: "字".repeat(201) }, "备注"],
  ];
  for (const [values, want] of cases) {
    assert.throws(() => recurringFormRequest(values), new RegExp(want));
  }
});

test("month helpers and edit prefill", () => {
  assert.equal(nextMonth("2026-12-25"), "2027-01");
  assert.equal(nextMonth("2026-01-01"), "2026-02");
  assert.equal(nextMonth("bad"), "");
  assert.equal(currentMonth("2026-12-25"), "2026-12");
  assert.equal(validMonth("2026-12"), true);
  assert.equal(validMonth("2026-1"), false);
  assert.equal(validMonth("2101-01"), false);
  assert.equal(centsToYuan(425000), "4250.00");
  assert.deepEqual(recurringFormValues({
    id: "rpl_1", name: "公积金", kind: "deposit", to_account_id: "acc_fund",
    amount_cents: 425000, day_of_month: 22, start_month: "2026-12", note: "缴存",
  }), {
    id: "rpl_1", name: "公积金", kind: "deposit", from_account_id: "", to_account_id: "acc_fund",
    amount: "4250.00", day_of_month: 22, start_month: "2026-12", note: "缴存",
  });
  assert.equal(recurringFormValues({ name: "新计划" }, "2026-12-25").start_month, "2027-01");
});

test("skip visibility and confirm texts", () => {
  const plan = { id: "rpl_1", name: "公积金", active: true, start_month: "2026-11" };
  assert.equal(canSkipRecurringMonth(plan, [], "2026-12-25"), true);
  assert.equal(canSkipRecurringMonth(plan, [{ plan_id: "rpl_1", month: "2026-12" }], "2026-12-25"), false);
  assert.equal(canSkipRecurringMonth(plan, [{ plan_id: "rpl_1", month: "2026-11" }], "2026-12-25"), true);
  assert.equal(canSkipRecurringMonth({ ...plan, active: false }, [], "2026-12-25"), false);
  assert.equal(canSkipRecurringMonth({ ...plan, start_month: "2027-01" }, [], "2026-12-25"), false);
  assert.match(recurringSkipText(plan, "2026-12"), /2026-12/);
  assert.match(recurringDeleteText(plan), /公积金/);
  assert.match(recurringDeleteText(plan), /保留/);
  const money = (cents) => `¥${(cents / 100).toFixed(2)}`;
  const transferText = recurringUndoText({
    month: "2026-12", plan_name: "稳钱", amount_cents: 200000, transfer_id: "trf_1",
  }, money);
  assert.match(transferText, /两侧快照/);
  assert.match(transferText, /¥2000\.00/);
  const depositText = recurringUndoText({
    month: "2026-12", plan_name: "公积金", amount_cents: 425000, snapshot_id: "snp_1",
  }, money);
  assert.match(depositText, /该期快照/);
  assert.match(depositText, /¥4250\.00/);
});
