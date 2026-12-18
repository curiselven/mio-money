import assert from "node:assert/strict";
import test from "node:test";
import { accountGroups, showLoanAction, accountRows, allocationTotals, movedAccountOrder, hiddenZeroAccounts } from "./account_tree.mjs";

const accounts = [
  {
    account_id: "acc_top",
    name: "示例账户",
    type: "fund",
    as_of: "2026-10-01",
    value_cents: 100000,
    share_percent: 10,
    items: [],
  },
  {
    account_id: "acc_child",
    parent_id: "acc_top",
    name: "示例组合",
    type: "fund",
    as_of: "2026-10-18",
    value_cents: 250000,
    share_percent: 25,
    items: [{ name: "示例基金" }],
  },
];

let rows = accountRows(accounts, new Set());
assert.equal(rows.get("acc_top").totalCents, 350000);
assert.equal(rows.get("acc_top").totalShare, 35);
assert.equal(rows.get("acc_top").totalAsOf, "2026-10-18");
assert.equal(rows.get("acc_top").root, true);
assert.equal(rows.get("acc_top").visible, true);
assert.equal(rows.get("acc_top").detailVisible, false);
assert.equal(rows.get("acc_child").root, false);
assert.equal(rows.get("acc_child").visible, false);
assert.equal(rows.get("acc_child").detailVisible, false);

rows = accountRows(accounts, new Set(["acc_top"]));
assert.equal(rows.get("acc_child").visible, true);
assert.equal(rows.get("acc_child").detailVisible, false);
assert.equal(rows.get("acc_child").expandable, true);

rows = accountRows(accounts, new Set(["acc_top", "acc_child"]));
assert.equal(rows.get("acc_child").detailVisible, true);

rows = accountRows(accounts, new Set(["acc_child"]));
assert.equal(rows.get("acc_child").visible, false);
assert.equal(rows.get("acc_child").detailVisible, false);

const cashOnly = accountRows([{ account_id: "acc_cash", value_cents: 0, share_percent: 0, cash_cents: 500 }], new Set());
assert.equal(cashOnly.get("acc_cash").expandable, true);
assert.equal(cashOnly.get("acc_cash").hasChildren, false);

const totals = allocationTotals(accounts);
assert.equal(totals.get("fund"), 350000);

const orphan = accountRows([{ account_id: "acc_orphan", parent_id: "acc_missing", value_cents: 1, share_percent: 1 }], new Set());
assert.equal(orphan.get("acc_orphan").root, true);
assert.equal(orphan.get("acc_orphan").visible, true);

// 防止信用卡出现设置贷款入口，同时保留历史计划的编辑入口。
assert.equal(showLoanAction({ type: "liability", classification: "credit_card" }), false);
assert.equal(showLoanAction({ type: "liability", classification: "credit_card", loan: {} }), true);
assert.equal(showLoanAction({ type: "liability" }), true);
assert.equal(showLoanAction({ type: "other" }), false);

// 防止排除房产后资产构成继续计算该账户下的组合。
assert.equal(allocationTotals(accounts.map(account => ({ ...account, excluded: true }))).size, 0);
console.log("account_tree: ok");

// 防止展开组合后重复计入小计，或排除房贷时连账户行也被隐藏。
test("小计含组合且受不动产口径约束", () => {
  const records = [...accounts,
    {account_id: "home", type: "other", value_cents: 900},
    {account_id: "mortgage", type: "liability", value_cents: -200},
    {account_id: "card", type: "liability", value_cents: -50},
  ];
  for (const include of [true, false]) {
    const data = records.map(a => ({...a, excluded: !include && ["home", "mortgage"].includes(a.account_id)}));
    const groups = accountGroups(data, accountRows(data, new Set(["acc_top"])), {mode: "manual"});
    assert.deepEqual(groups.map(g => [g.id, g.subtotal]), [
      ["investment", 350000], ["other", include ? 900 : 0], ["liability", include ? -250 : -50],
    ]);
    assert.deepEqual(groups.map(g => g.accounts.length), [1, 1, 2]);
  }
});

// 防止切换排序丢失手动顺序、新账户插队、过期或跨组 ID 混入。
test("手动顺序只作用于本组现有的顶层账户", () => {
  const data = ["new2", "a", "new1", "b", "archived", "cash"].map((id, i) => ({
    account_id: id, name: id, type: ["mixed", "fund", "stock", "fund", "fund", "cash"][i],
    created_at_micros: [20, 1, 10, 2, 3, 4][i], value_cents: 100 - i, archived: id === "archived",
  }));
  const rows = accountRows(data, new Set());
  const order = {investment: ["gone", "b", "cash", "archived", "a"]};
  const ids = layout => accountGroups(data, rows, layout).find(g => g.id === "investment").accounts.map(a => a.account_id);
  assert.deepEqual(ids({mode: "manual", order}), ["b", "a", "new1", "new2"]);
  assert.deepEqual(ids({mode: "manual"}), ["new2", "a", "new1", "b"]);
  assert.deepEqual(ids({mode: "amount", order}), ids({mode: "manual"}));
});

const investmentIDs = ["demo_fund", "demo_stock", "demo_mixed"];
const investments = investmentIDs.map(account_id => ({ account_id }));

// 防止向下拖动少移一位、打乱中间账户，或在保存成功前改写原顺序。
test("首尾账户可双向移动到目标位置", () => {
  assert.deepEqual(movedAccountOrder(investments, "demo_fund", "demo_mixed"), ["demo_stock", "demo_mixed", "demo_fund"]);
  assert.deepEqual(movedAccountOrder(investments, "demo_mixed", "demo_fund"), ["demo_mixed", "demo_fund", "demo_stock"]);
  assert.deepEqual(investments.map(a => a.account_id), investmentIDs);
});

// 防止拖回自身、跨组拖放或过期 ID 触发顺序保存。
test("只接受同组内两个不同的有效账户", () => {
  assert.equal(movedAccountOrder(investments, "demo_stock", "demo_stock"), null);
  assert.equal(movedAccountOrder(investments, "demo_cash", "demo_stock"), null);
  assert.equal(movedAccountOrder(investments, "demo_stock", "demo_cash"), null);
  assert.equal(movedAccountOrder(investments, "demo_removed", "demo_fund"), null);
  assert.equal(movedAccountOrder(investments, "demo_fund", undefined), null);
});

// 防止管理页混合类型分组丢失归档记录，或把归档余额写入首页小计和手动顺序。
test("归档账户保留在资产组，活动账户沿用首页的排序与小计", () => {
  const archived = [
    { id: "demo_old_stock", type: "stock", latest_value_cents: 900 },
    { id: "demo_old_cash", type: "cash", latest_value_cents: 600 },
  ];
  const rows = accountRows(accounts, new Set());
  const layout = { mode: "manual", order: { investment: ["demo_old_stock", "acc_top"] } };
  const home = accountGroups(accounts, rows, layout);
  const [cash, investment] = accountGroups(accounts, rows, layout, archived);
  assert.deepEqual([cash.id, cash.accounts, cash.subtotal, cash.archived], ["cash", [], 0, [archived[1]]]);
  assert.deepEqual(investment.accounts, home[0].accounts);
  assert.equal(investment.subtotal, home[0].subtotal);
  assert.deepEqual(investment.archived, [archived[0]]);
});

// 防止「隐藏 0 元账户」误藏有余额的组合，或把负债 0 元漏掉。
test("隐藏 0 元账户只藏整棵树都为 0 的账户和自身为 0 的组合", () => {
  const data = [
    { account_id: "zero_root", name: "零元根", type: "other", value_cents: 0 },
    { account_id: "zero_child", name: "零元组合", type: "fund", parent_id: "zero_root", value_cents: 0 },
    { account_id: "parent", name: "上级", type: "fund", value_cents: 0 },
    { account_id: "funded_child", name: "有余额组合", type: "fund", parent_id: "parent", value_cents: 500 },
    { account_id: "zero_under_funded", name: "零元组合二", type: "fund", parent_id: "parent", value_cents: 0 },
    { account_id: "zero_card", name: "零元信用卡", type: "liability", value_cents: 0 },
  ];
  const rows = accountRows(data, new Set());
  const hidden = hiddenZeroAccounts(data, rows);
  assert.deepEqual([...hidden].sort(), ["zero_card", "zero_child", "zero_root", "zero_under_funded"]);
  const visible = data.filter((account) => !hidden.has(account.account_id)).map((account) => account.account_id);
  assert.deepEqual(visible, ["parent", "funded_child"]);
  const groups = accountGroups(data.filter((account) => !hidden.has(account.account_id)), rows, { mode: "amount" });
  assert.deepEqual(groups.map((group) => [group.id, group.subtotal]), [["investment", 500]]);
});
