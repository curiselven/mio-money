import assert from "node:assert/strict";
import { accountDetailChanges, accountEditValues, openingDebtCents, accountOwnerNote, accountPortfolioView } from "./account_form.mjs";

// 防止切回资产或留空时误记欠款，也防止金额舍入或正负号颠倒。
assert.equal(openingDebtCents("cash", "12.34"), null);
assert.equal(openingDebtCents("liability", " "), null);
assert.equal(openingDebtCents("liability", "12.34"), 1234);
assert.equal(openingDebtCents("liability", "0"), 0);
assert.throws(() => openingDebtCents("liability", "-1"), /非负/);
assert.throws(() => openingDebtCents("liability", "1.234"), /两位小数/);

for (const type of ["fund", "mixed", "cash", "stock", "other"]) {
  const values = accountEditValues({
    name: "示例账户",
    type,
    currency: "CNY",
    owner: "示例成员A",
    platform: "旧平台",
  });
  assert.equal(values.type, type);
  assert.equal(values.name, "示例账户");
  assert.equal(values.owner, "示例成员A");
  assert.equal("platform" in values, false);
}

// 防止编辑既有负债时清掉信用卡分类。
assert.equal(accountEditValues({ type: "liability", classification: "credit_card" }).classification, "credit_card");
assert.throws(() => accountEditValues({ type: "unknown" }), /不支持的账户类型/);
assert.throws(() => accountEditValues(null), /账户不存在/);

const portfolio = accountEditValues({ name: "示例组合", type: "fund", parent_id: "acc_parent" });
assert.equal(portfolio.isPortfolio, true);

const accounts = [
  { id: "acc_parent", owner: "示例成员A" },
  { id: "acc_empty", owner: " " },
];
assert.equal(accountOwnerNote({ parent_id: "acc_parent" }, accounts), "归属：跟随账户（示例成员A）");
assert.equal(accountOwnerNote({ parent_id: "acc_empty" }, accounts), "归属：跟随账户（未归属）");
assert.equal(accountOwnerNote({ parent_id: "acc_missing" }, accounts), "归属：跟随账户（未归属）");
assert.equal(accountOwnerNote({ owner: "示例成员A" }, accounts), "");

const portfolios = [
  { id: "p1", parent_id: "acc_a" },
  { id: "p2", parent_id: "acc_a" },
  { id: "p3", parent_id: "acc_b" },
];

assert.deepEqual(accountPortfolioView({ id: "acc_cash", child_count: 0 }, portfolios), {
  items: [],
  count: 0,
  showCount: false,
});
assert.deepEqual(accountPortfolioView({ id: "acc_a", child_count: 2 }, portfolios), {
  items: portfolios.slice(0, 2),
  count: 2,
  showCount: true,
});
assert.deepEqual(accountPortfolioView({ id: "acc_b" }, portfolios), {
  items: [portfolios[2]],
  count: 1,
  showCount: true,
});

console.log("account_form: ok");

// 防止仅改用途时重写资料，或组合把隐藏的账户字段提交给上级。
const item = { id: "loan", name: "示例负债", type: "liability", currency: "CNY", classification: "credit_card" };
assert.equal(accountDetailChanges(item, accountEditValues(item)), null);
assert.deepEqual(accountDetailChanges(item, { ...accountEditValues(item), classification: "" }), { id: "loan", classification: "" });
assert.deepEqual(accountDetailChanges({ ...item, parent_id: "p" }, { name: "新组合", owner: "其他" }), { id: "loan", name: "新组合" });
assert.throws(() => accountDetailChanges(item, { name: " " }), /名称不能为空/);

// 防止已有负债在编辑表单里被改成资产。
assert.equal(accountDetailChanges(item, { ...accountEditValues(item), type: "cash" }), null);
