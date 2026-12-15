import assert from "node:assert/strict";
import {
  FAMILY_SCOPE, UNOWNED_SCOPE, memberBreakdownRows, memberBreakdownVisible,
  overviewEmptyText, overviewScopeTabs, resolveOverviewScope, scopeMatchesOwner, scopeTabs,
} from "./overview_scope.mjs";

const members = [
  { id: "mem_a", name: "示例成员A", scope: "示例成员A", net_cents: 100, assets_cents: 120, liabilities_cents: 20, account_count: 2 },
  { id: "mem_b", name: "示例成员B", scope: "示例成员B", net_cents: 50, assets_cents: 50, liabilities_cents: 0, account_count: 1 },
  { name: "未归属", scope: UNOWNED_SCOPE, unowned: true, net_cents: 10, assets_cents: 10, liabilities_cents: 0, account_count: 1 },
];

assert.deepEqual(overviewScopeTabs(members), [
  { scope: FAMILY_SCOPE, label: "全家", family: true, unowned: false },
  { scope: "示例成员A", label: "示例成员A", family: false, unowned: false },
  { scope: "示例成员B", label: "示例成员B", family: false, unowned: false },
  { scope: UNOWNED_SCOPE, label: "未归属", family: false, unowned: true },
]);
assert.deepEqual(overviewScopeTabs([]), [{ scope: "", label: "全家", family: true, unowned: false }]);
assert.deepEqual(scopeTabs([], "全部"), [{ scope: "", label: "全部", family: true, unowned: false }]);

assert.equal(scopeMatchesOwner("", "示例成员A"), true);
assert.equal(scopeMatchesOwner("", ""), true);
assert.equal(scopeMatchesOwner("示例成员A", " 示例成员a "), true);
assert.equal(scopeMatchesOwner("示例成员A", "示例成员B"), false);
assert.equal(scopeMatchesOwner(UNOWNED_SCOPE, ""), true);
assert.equal(scopeMatchesOwner(UNOWNED_SCOPE, "  "), true);
assert.equal(scopeMatchesOwner(UNOWNED_SCOPE, "示例成员A"), false);

assert.equal(memberBreakdownVisible([]), false);
assert.equal(memberBreakdownVisible([members[0]]), false);
assert.equal(memberBreakdownVisible([members[0], members[1]]), true);
assert.equal(memberBreakdownVisible([members[0], members[2]]), true);
assert.deepEqual(memberBreakdownRows(members), [
  { scope: "示例成员A", label: "示例成员A", unowned: false, net_cents: 100, assets_cents: 120, liabilities_cents: 20, account_count: 2 },
  { scope: "示例成员B", label: "示例成员B", unowned: false, net_cents: 50, assets_cents: 50, liabilities_cents: 0, account_count: 1 },
  { scope: UNOWNED_SCOPE, label: "未归属", unowned: true, net_cents: 10, assets_cents: 10, liabilities_cents: 0, account_count: 1 },
]);
assert.deepEqual(memberBreakdownRows([{ name: "示例成员C" }]), [
  { scope: "示例成员C", label: "示例成员C", unowned: false, net_cents: 0, assets_cents: 0, liabilities_cents: 0, account_count: 0 },
]);

assert.equal(resolveOverviewScope("", members), "");
assert.equal(resolveOverviewScope("示例成员A", members), "示例成员A");
assert.equal(resolveOverviewScope(UNOWNED_SCOPE, members), UNOWNED_SCOPE);
assert.equal(resolveOverviewScope("已删除成员", members), "");

assert.equal(overviewEmptyText("", members).title, "还没有资产数据");
assert.equal(overviewEmptyText("示例成员A", members).title, "示例成员A还没有资产数据");
assert.equal(overviewEmptyText(UNOWNED_SCOPE, members).title, "未归属还没有资产数据");

console.log("overview_scope: ok");
