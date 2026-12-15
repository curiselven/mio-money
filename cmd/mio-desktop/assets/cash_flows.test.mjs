import assert from "node:assert/strict";
import { test } from "node:test";

import {
  amountCents, cashFlowCards, cashFlowCategories, cashFlowFormErrors, cashFlowFormInput,
  cashFlowRange, cashFlowRangeLabel, cashFlowRow, categoryBreakdown, centsToYuanText,
  currentMonth, formatMoney, isDate, isMonth, monthLabel, monthShift, monthSummaryRows,
  savingsRate,
} from "./cash_flows.mjs";

test("months parse, shift across years and format for display", () => {
  assert.equal(isMonth("2026-01"), true);
  assert.equal(isMonth("2026-13"), false);
  assert.equal(isMonth("2026-1"), false);
  assert.equal(isMonth(""), false);
  assert.equal(monthShift("2026-01", -1), "2025-12");
  assert.equal(monthShift("2026-12", 1), "2027-01");
  assert.equal(monthShift("2026-11", -11), "2025-12");
  assert.equal(monthShift("bad", 1), "");
  assert.equal(monthLabel("2026-03"), "2026年3月");
  assert.equal(monthLabel("2026-03-01"), "");
});

test("range presets cover this year, the last twelve months and everything", () => {
  const now = new Date(2026, 11, 15);
  assert.equal(currentMonth(now), "2026-12");
  assert.deepEqual(cashFlowRange("year", now), { from_month: "2026-01", to_month: "2026-12" });
  assert.deepEqual(cashFlowRange("last12", now), { from_month: "2026-01", to_month: "2026-12" });
  assert.deepEqual(cashFlowRange("all", now), { from_month: "", to_month: "" });
  assert.deepEqual(cashFlowRange(undefined, now), { from_month: "2026-01", to_month: "2026-12" });
  assert.equal(cashFlowRangeLabel("2026-01", "2026-03"), "2026年1月 至 2026年3月");
  assert.equal(cashFlowRangeLabel("2026-03", "2026-03"), "2026年3月");
  assert.equal(cashFlowRangeLabel("", ""), "全部记录");
  assert.equal(cashFlowRangeLabel("2026-03", ""), "2026年3月 起");
  assert.equal(cashFlowRangeLabel("", "2026-03"), "截至 2026年3月");
});

test("money formats with a currency sign and thousands separators", () => {
  assert.equal(formatMoney(0), "¥0.00");
  assert.equal(formatMoney(123_456), "¥1,234.56");
  assert.equal(formatMoney(-98_700), "-¥987.00");
  assert.equal(formatMoney(1_000_000_000), "¥10,000,000.00");
});

test("amount input accepts commas and two decimals, and rejects zero or junk", () => {
  assert.equal(amountCents("1,234.5"), 123_450);
  assert.equal(amountCents(" 88 "), 8_800);
  assert.equal(amountCents("0.29"), 29);
  for (const bad of ["", "0", "-5", "1.234", "1e3", "abc", "1,2,3.4.5"]) {
    assert.equal(amountCents(bad), null, bad);
  }
  assert.equal(centsToYuanText(123_450), "1234.50");
});

test("savings rate is net over income and absent without income", () => {
  assert.equal(savingsRate(0, 100), null);
  const rate = savingsRate(2_000_000, 1_500_000);
  assert.equal(rate.label, "75.0%");
  assert.ok(Math.abs(rate.percent - 75) < 1e-9);
  assert.equal(savingsRate(1_000_000, -200_000).label, "-20.0%");
});

test("cards keep transfers separate from income, expense and net", () => {
  const cards = cashFlowCards({
    income_cents: 2_000_000, expense_cents: 500_000, net_cents: 1_500_000,
    transfer_cents: 500_000, entries: 3,
  });
  assert.deepEqual(cards.map(card => card.key), ["income", "expense", "net", "transfer"]);
  assert.equal(cards[0].cents, 2_000_000);
  assert.equal(cards[1].note, "占收入 25.0%");
  assert.equal(cards[2].cents, 1_500_000);
  assert.equal(cards[2].note, "储蓄率 75.0%");
  assert.equal(cards[2].tone, "net");
  assert.equal(cards[3].cents, 500_000);
  assert.equal(cards[3].note, "不计入收支和结余");
  assert.equal(cashFlowCards({ income_cents: 0, net_cents: -1 }).find(card => card.key === "net").tone, "negative");
  assert.equal(cashFlowCards({}).find(card => card.key === "net").note, "收入为 0，暂无储蓄率");
});

test("month rows sort newest first and ignore non-month groups", () => {
  const rows = monthSummaryRows([
    { key: "2026-01", income_cents: 100, expense_cents: 40, net_cents: 60, transfer_cents: 0, entries: 2 },
    { key: "2026-11", income_cents: 300, expense_cents: 120, net_cents: 180, transfer_cents: 50, entries: 3 },
    { key: "示例成员A", income_cents: 999 },
  ]);
  assert.deepEqual(rows.map(row => row.key), ["2026-11", "2026-01"]);
  assert.equal(rows[0].label, "2026年11月");
  assert.equal(rows[0].transfer_cents, 50);
  assert.deepEqual(monthSummaryRows(), []);
});

test("category breakdown groups one direction, sorts by amount and keeps transfers out", () => {
  const items = [
    { direction: "expense", category: "生活", amount_cents: 500_000 },
    { direction: "expense", category: "教育", amount_cents: 800_000 },
    { direction: "expense", category: "生活", amount_cents: 100_000 },
    { direction: "income", category: "工资", amount_cents: 2_000_000 },
    { direction: "transfer", category: "内部转账", amount_cents: 500_000 },
  ];
  const expenses = categoryBreakdown(items, "expense");
  assert.deepEqual(expenses.map(row => row.category), ["教育", "生活"]);
  assert.equal(expenses[0].cents, 800_000);
  assert.equal(expenses[1].cents, 600_000);
  assert.equal(expenses[1].entries, 2);
  assert.ok(Math.abs(expenses[0].percent - (800_000 / 1_400_000) * 100) < 1e-9);
  assert.equal(expenses[0].width, (800_000 / 1_400_000) * 100);
  assert.deepEqual(categoryBreakdown(items, "transfer").map(row => row.category), ["内部转账"]);
  assert.deepEqual(categoryBreakdown([], "expense"), []);
});

test("form validation reports each bad field and accepts a complete record", () => {
  assert.deepEqual(cashFlowFormErrors({
    month: "2026-11", member: "示例成员A", direction: "expense", category: "生活", amount: "12.34",
  }), {});
  const errors = cashFlowFormErrors({ month: "", member: "", direction: "saving", category: " ", amount: "0" });
  assert.deepEqual(Object.keys(errors).sort(), ["amount", "category", "direction", "member", "month"]);
  assert.equal(cashFlowFormErrors({ month: "2026-11", member: "A", direction: "income",
    category: "工资", amount: "1", occurred_on: "2026-12-01" }).occurred_on, "日期必须属于所选月份");
  assert.equal(cashFlowFormErrors({ month: "2026-11", member: "A", direction: "income",
    category: "工资", amount: "1", occurred_on: "2026-11-31" }).occurred_on, "日期格式为 YYYY-MM-DD");

  assert.deepEqual(cashFlowFormInput({
    month: "2026-11", occurred_on: "2026-11-08", member: " 示例成员A ",
    direction: "expense", category: " 生活 ", amount: "1,234.5", note: " 虚构超市 ",
  }), {
    month: "2026-11", occurred_on: "2026-11-08", member: "示例成员A",
    direction: "expense", category: "生活", amount_cents: 123_450, note: "虚构超市",
  });
  assert.deepEqual(cashFlowFormInput({
    month: "2026-11", member: "示例成员A", direction: "income", category: "工资", amount: "1",
  }, "cf_1"), {
    id: "cf_1", month: "2026-11", member: "示例成员A", direction: "income", category: "工资", amount_cents: 100,
  });
  assert.throws(() => cashFlowFormInput({ month: "", member: "A", direction: "income", category: "工资", amount: "1" }),
    /月份/);
});

test("detail rows label direction and keep the amount positive", () => {
  const row = cashFlowRow({
    id: "cf_1", month: "2026-11", occurred_on: "2026-11-08", member: "示例成员A",
    direction: "expense", category: "生活", amount_cents: 123_450, note: "虚构超市", source: "manual",
  });
  assert.equal(row.direction_label, "支出");
  assert.equal(row.month_label, "2026年11月");
  assert.equal(row.amount_text, "¥1,234.50");
  assert.equal(row.amount_cents, 123_450);
  assert.equal(cashFlowRow({}).direction_label, "");
});

test("category suggestions exist for every direction", () => {
  for (const direction of ["income", "expense", "transfer"]) {
    assert.ok(cashFlowCategories[direction].length > 0, direction);
  }
  assert.ok(cashFlowCategories.transfer.includes("内部转账"));
});
