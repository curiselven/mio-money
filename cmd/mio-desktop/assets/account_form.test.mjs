import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { accountDetailChanges, accountEditValues, amountCents, defaultAccountType, defaultAccountOwner, accountOwnerNote, accountPortfolioView } from "./account_form.mjs";
import { UNOWNED_SCOPE } from "./overview_scope.mjs";

// 防止空输入生成零金额快照，也防止金额舍入或负数被放行；正负号由后端按账户类型决定。
assert.equal(amountCents(" "), null);
assert.equal(amountCents("12.34"), 1234);
assert.equal(amountCents("0"), 0);
assert.throws(() => amountCents("-1"), /非负/);
assert.throws(() => amountCents("1.234"), /两位小数/);

const indexHtml = readFileSync(new URL("./index.html", import.meta.url), "utf8");
const typeSelect = /<select name="type">([\s\S]*?)<\/select>/.exec(indexHtml);
assert.ok(typeSelect, "账户类型下拉框缺失");
const typeOrder = [...typeSelect[1].matchAll(/<option value="([^"]+)"/g)].map((match) => match[1]);
assert.deepEqual(typeOrder, ["cash", "fund", "stock", "mixed", "other", "liability"]);
assert.equal(typeOrder[0], defaultAccountType);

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

// 默认归属优先「我」，成员列表里没有「我」时退回第一位成员。
assert.equal(defaultAccountOwner([{ name: "示例成员A" }, { name: "我" }]), "我");
assert.equal(defaultAccountOwner([{ name: "示例成员A" }, { name: "示例成员B" }]), "示例成员A");
assert.equal(defaultAccountOwner([]), "");
// 账户管理按成员查看时，新建账户默认归属当前成员；未归属范围默认留空。
assert.equal(defaultAccountOwner([{ name: "示例成员A" }, { name: "我" }], "示例成员B"), "我");
assert.equal(defaultAccountOwner([{ name: "示例成员A" }, { name: "我" }, { name: "示例成员B" }], "示例成员B"), "示例成员B");
assert.equal(defaultAccountOwner([{ name: "示例成员A" }], "示例成员A"), "示例成员A");
assert.equal(defaultAccountOwner([{ name: "示例成员A" }], UNOWNED_SCOPE), "");
assert.equal(defaultAccountOwner([{ name: "示例成员A" }], "已删除成员"), "示例成员A");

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
