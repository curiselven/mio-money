import assert from "node:assert/strict";
import {
  accountHasUnowned, accountScopeEmptyText, accountScopeTabs,
  filterAccountTree, filterOverviewAccounts, resolveAccountScope,
} from "./account_scope.mjs";
import { FAMILY_SCOPE, UNOWNED_SCOPE } from "./overview_scope.mjs";

const members = [
  { id: "mem_a", name: "示例成员A" },
  { id: "mem_b", name: "示例成员B" },
];
const accounts = [
  { id: "acc_a", owner: "示例成员A", parent_id: "" },
  { id: "acc_b", owner: "示例成员B", parent_id: "" },
  { id: "acc_none", owner: "", parent_id: "" },
  { id: "acc_a_old", owner: "示例成员A", parent_id: "", archived: true },
];
const portfolios = [
  { id: "port_a", owner: "示例成员A", parent_id: "acc_a" },
  { id: "port_b", owner: "示例成员A", parent_id: "acc_b" },
  { id: "port_none", owner: "", parent_id: "acc_none" },
];

assert.equal(accountHasUnowned(accounts, portfolios), true);
assert.equal(accountHasUnowned(accounts.slice(0, 2), portfolios.slice(0, 1)), false);
// 归档的未归属账户也要能通过「未归属」找到，避免隐藏后无法管理。
assert.equal(accountHasUnowned([{ id: "old", owner: "", archived: true }], []), true);

assert.deepEqual(accountScopeTabs(members, accounts, portfolios), [
  { scope: FAMILY_SCOPE, label: "全部", family: true, unowned: false },
  { scope: "示例成员A", label: "示例成员A", family: false, unowned: false },
  { scope: "示例成员B", label: "示例成员B", family: false, unowned: false },
  { scope: UNOWNED_SCOPE, label: "未归属", family: false, unowned: true },
]);
assert.deepEqual(accountScopeTabs(members, accounts.slice(0, 2), []), [
  { scope: FAMILY_SCOPE, label: "全部", family: true, unowned: false },
  { scope: "示例成员A", label: "示例成员A", family: false, unowned: false },
  { scope: "示例成员B", label: "示例成员B", family: false, unowned: false },
]);

assert.equal(resolveAccountScope("", accountScopeTabs(members, accounts, portfolios)), "");
assert.equal(resolveAccountScope("示例成员A", accountScopeTabs(members, accounts, portfolios)), "示例成员A");
assert.equal(resolveAccountScope(UNOWNED_SCOPE, accountScopeTabs(members, accounts, portfolios)), UNOWNED_SCOPE);
assert.equal(resolveAccountScope("已删除成员", accountScopeTabs(members, accounts, portfolios)), "");

assert.deepEqual(filterAccountTree(accounts, portfolios, ""), { accounts, portfolios });
// 组合归属跟随上级账户；即使组合自身 owner 不一致，也按上级归属过滤。
assert.deepEqual(filterAccountTree(accounts, portfolios, "示例成员A"), {
  accounts: [accounts[0], accounts[3]],
  portfolios: [portfolios[0]],
});
assert.deepEqual(filterAccountTree(accounts, portfolios, "示例成员B"), {
  accounts: [accounts[1]],
  portfolios: [portfolios[1]],
});
assert.deepEqual(filterAccountTree(accounts, portfolios, UNOWNED_SCOPE), {
  accounts: [accounts[2]],
  portfolios: [portfolios[2]],
});

const overviewAccounts = [
  { account_id: "acc_a", value_cents: 100 },
  { account_id: "port_a", value_cents: 20 },
  { account_id: "acc_b", value_cents: 200 },
  { account_id: "port_b", value_cents: 30 },
  { account_id: "acc_none", value_cents: 300 },
];
const scopedA = filterAccountTree(accounts, portfolios, "示例成员A");
assert.deepEqual(
  filterOverviewAccounts(overviewAccounts, scopedA.accounts, scopedA.portfolios).map((account) => account.account_id),
  ["acc_a", "port_a"],
);
assert.deepEqual(
  filterOverviewAccounts(overviewAccounts, accounts.slice(0, 2), portfolios.slice(0, 1)).map((account) => account.account_id),
  ["acc_a", "port_a", "acc_b"],
);

assert.equal(accountScopeEmptyText("", members).title, "还没有账户");
assert.equal(accountScopeEmptyText("示例成员A", members).title, "示例成员A还没有账户");
assert.equal(accountScopeEmptyText("已删除成员", members).title, "已删除成员还没有账户");
assert.equal(accountScopeEmptyText(UNOWNED_SCOPE, members).title, "没有未归属账户");

console.log("account_scope: ok");
