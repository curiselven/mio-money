import assert from "node:assert/strict";
import test from "node:test";
import {
  canUndoTransfer,
  transferAccountOptions,
  transferAmountCents,
  transferDateRange,
  transferFormRequest,
  transferRoute,
  transferStatusClass,
  transferStatusLabel,
  transferStatusTitle,
  transferSuccessMessage,
  transferUndoText,
} from "./transfers.mjs";

test("transfer status labels, classes and undo eligibility", () => {
  assert.equal(transferStatusLabel("confirmed"), "已生效");
  assert.equal(transferStatusLabel("pending"), "待确认");
  assert.equal(transferStatusLabel("partial"), "部分生效");
  assert.equal(transferStatusLabel("undone"), "已撤销");
  assert.equal(transferStatusLabel("rejected"), "已拒绝");
  assert.equal(transferStatusLabel("mystery"), "mystery");
  assert.match(transferStatusClass("confirmed"), /ok-tag/);
  assert.match(transferStatusClass("pending"), /warn-tag/);
  assert.match(transferStatusClass("partial"), /warn-tag/);
  assert.match(transferStatusClass("undone"), /muted-tag/);
  assert.match(transferStatusClass("rejected"), /muted-tag/);
  assert.match(transferStatusTitle("confirmed"), /最新已确认快照/);
  assert.match(transferStatusTitle("pending"), /待确认/);
  assert.equal(canUndoTransfer("confirmed"), true);
  for (const status of ["pending", "partial", "undone", "rejected", ""]) {
    assert.equal(canUndoTransfer(status), false, status);
  }
});

test("account options list unarchived accounts and portfolios with parents disabled", () => {
  const tree = {
    accounts: [
      { id: "broker", name: "证券", currency: "CNY", archived: false, has_children: true },
      { id: "cash", name: "现金", currency: "CNY", archived: false, has_children: false },
      { id: "usd", name: "美元", currency: "USD", archived: false, has_children: false },
      { id: "both", name: "美元组合户", currency: "usd", archived: false, has_children: true },
      { id: "old", name: "旧账户", currency: "CNY", archived: true, has_children: false },
    ],
    portfolios: [
      { id: "growth", name: "成长", parent_id: "broker", currency: "CNY", archived: false },
      { id: "old-child", name: "旧组合", parent_id: "old", currency: "CNY", archived: false },
      { id: "archived-child", name: "归档组合", parent_id: "broker", currency: "CNY", archived: true },
      { id: "usd-child", name: "美元组合", parent_id: "cash", currency: "USD", archived: false },
    ],
  };
  const options = transferAccountOptions(tree);
  assert.deepEqual(options.map((option) => option.id), ["broker", "cash", "usd", "both", "growth", "usd-child"]);
  const byID = new Map(options.map((option) => [option.id, option]));
  assert.equal(byID.get("broker").disabled, true);
  assert.match(byID.get("broker").label, /有组合，请选组合/);
  assert.equal(byID.get("cash").disabled, false);
  assert.equal(byID.get("cash").label, "账户：现金");
  assert.equal(byID.get("usd").disabled, true);
  assert.match(byID.get("usd").label, /仅支持 CNY，当前 USD/);
  assert.equal(byID.get("both").disabled, true);
  assert.match(byID.get("both").label, /有组合，请选组合；仅支持 CNY，当前 USD/);
  assert.equal(byID.get("growth").disabled, false);
  assert.equal(byID.get("growth").label, "组合：证券 / 成长");
  assert.equal(byID.get("usd-child").disabled, true);
  assert.match(byID.get("usd-child").label, /组合：现金 \/ 美元组合（仅支持 CNY，当前 USD）/);
  assert.equal(options.some((option) => option.id === "old" || option.id === "old-child" || option.id === "archived-child"), false);
});

test("amount parsing accepts yuan with up to two decimals and rejects invalid values", () => {
  assert.equal(transferAmountCents("1000"), 100_000);
  assert.equal(transferAmountCents(" 12.5 "), 1_250);
  assert.equal(transferAmountCents("0.01"), 1);
  assert.equal(transferAmountCents("0002.00"), 200);
  assert.equal(transferAmountCents("10000000000.00"), 1_000_000_000_000);
  for (const [input, pattern] of [
    ["", /须为正数/],
    ["0", /大于 0/],
    ["0.00", /大于 0/],
    ["-5", /须为正数/],
    ["1.234", /须为正数/],
    ["abc", /须为正数/],
    ["10000000000.01", /不能超过 100 亿元/],
    ["99999999999999999999", /转账金额过大/],
  ]) {
    assert.throws(() => transferAmountCents(input), pattern, input);
  }
});

test("form request validates accounts, date, note and returns service arguments", () => {
  assert.deepEqual(
    transferFormRequest({
      from_account_id: "cash",
      to_account_id: "growth",
      amount: "2000.50",
      as_of: "2026-10-18",
      note: "  备用金  ",
    }),
    {
      from_account_id: "cash",
      to_account_id: "growth",
      amount_cents: 200_050,
      as_of: "2026-10-18",
      note: "备用金",
    },
  );
  assert.equal(transferFormRequest({ from_account_id: "a", to_account_id: "b", amount: "1", as_of: "2026-10-18" }).note, "");
  assert.throws(() => transferFormRequest({ to_account_id: "b", amount: "1", as_of: "2026-10-18" }), /请选择转出账户/);
  assert.throws(() => transferFormRequest({ from_account_id: "a", amount: "1", as_of: "2026-10-18" }), /请选择转入账户/);
  assert.throws(() => transferFormRequest({ from_account_id: "a", to_account_id: "a", amount: "1", as_of: "2026-10-18" }), /不能相同/);
  assert.throws(() => transferFormRequest({ from_account_id: "a", to_account_id: "b", amount: "1", as_of: "" }), /请选择日期/);
  assert.throws(() => transferFormRequest({ from_account_id: "a", to_account_id: "b", amount: "1", as_of: "2026/10/18" }), /YYYY-MM-DD/);
  const emojiNote = "😀".repeat(201);
  assert.throws(() => transferFormRequest({ from_account_id: "a", to_account_id: "b", amount: "1", as_of: "2026-10-18", note: emojiNote }), /最多 200 字/);
  assert.equal(transferFormRequest({ from_account_id: "a", to_account_id: "b", amount: "1", as_of: "2026-10-18", note: "😀".repeat(200) }).note.length, 400);
});

test("date range starts at the later latest snapshot of both accounts", () => {
  const tree = {
    accounts: [
      { id: "cash", latest_as_of: "2026-10-03" },
      { id: "lend", latest_as_of: "2026-10-18" },
      { id: "empty" },
    ],
    portfolios: [{ id: "growth", latest_as_of: "2026-10-17" }],
  };
  assert.deepEqual(transferDateRange(tree, "cash", "lend", "2026-10-18"), { min: "2026-10-18", max: "2026-10-18" });
  assert.deepEqual(transferDateRange(tree, "cash", "growth", "2026-10-18"), { min: "2026-10-17", max: "2026-10-18" });
  assert.deepEqual(transferDateRange(tree, "cash", "empty", "2026-10-18"), { min: "2026-10-03", max: "2026-10-18" });
  assert.deepEqual(transferDateRange(tree, "empty", "missing", "2026-10-18"), { min: "", max: "2026-10-18" });
  assert.deepEqual(transferDateRange({ accounts: [{ id: "future", latest_as_of: "2026-10-20" }] }, "future", "", "2026-10-18"), { min: "2026-10-18", max: "2026-10-18" });
});

test("result and undo messages include route, amount and state", () => {
  const format = (cents) => `¥${(cents / 100).toFixed(2)}`;
  const confirmed = { from_account_name: "招行", to_account_name: "稳钱", amount_cents: 200_000, as_of: "2026-12-24", status: "confirmed" };
  assert.equal(transferRoute(confirmed), "招行 → 稳钱");
  assert.equal(transferRoute({ from_account_id: "a", to_account_id: "b" }), "a → b");
  assert.equal(transferSuccessMessage(confirmed, format), "内部转账已记录：招行 → 稳钱 ¥2000.00");
  assert.equal(transferSuccessMessage({ ...confirmed, status: "pending" }, format), "内部转账已提交，待确认：招行 → 稳钱 ¥2000.00");
  assert.equal(transferSuccessMessage({ ...confirmed, status: "partial" }, format), "内部转账状态：部分生效 · 招行 → 稳钱 ¥2000.00");
  const undo = transferUndoText(confirmed, format);
  assert.match(undo, /2026-12-24 的 招行 → 稳钱 ¥2000\.00/);
  assert.match(undo, /两侧快照/);
  assert.match(undo, /最新已确认快照/);
});
