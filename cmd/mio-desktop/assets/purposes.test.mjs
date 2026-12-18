import test from "node:test";
import assert from "node:assert/strict";
import { purposeDefinition, purposeProgressBar, purposeChangeText, accountPurposeValue, purposeAssignment, purposeAccounts, purposeAssignOptions, purposeAssignBody, purposeAssignedText, purposeDialogTitle, purposeAssignButtonLabel, PURPOSE_ACCOUNTS_EMPTY } from "./purposes.mjs";

test("purpose editor submits a full definition in integer cents and can clear a goal", () => {
  assert.deepEqual(purposeDefinition("", " 示例旅行 ", "0.29"), {action: "create", name: "示例旅行", target_cents: 29});
  assert.deepEqual(purposeDefinition("example", "示例旅行", " "), {action: "update", purpose_id: "example", name: "示例旅行"});
  for (const amount of ["0", "-1", "1.001", "1e3", "90071992547409.92"]) {
    assert.throws(() => purposeDefinition("", "示例旅行", amount));
  }
  assert.throws(() => purposeDefinition("", " ", "10"));
});

test("goal progress keeps the actual percentage and bounds the visual bar", () => {
  assert.equal(purposeProgressBar({total_cents: 800}), null);
  for (const [percent, label, value] of [[0, "0%", 0], [61.725, "61.73%", 61.725], [150, "150%", 100], [-1, "-1%", 0]]) {
    assert.deepEqual(purposeProgressBar({target_cents: 10, percent}), {label, value});
  }
});

test("purpose review shows both goals and explains deletion", () => {
  const before = {name: "示例旅行", target_cents: 100};
  const after = {name: "示例年假"};
  const money = cents => `¥${(cents / 100).toFixed(2)}`;
  assert.equal(purposeChangeText({action: "update", before, after}, money), "示例旅行（目标 ¥1.00） → 示例年假（无目标）");
  assert.match(purposeChangeText({action: "delete", before}, money), /示例旅行.*未分类/);
  assert.equal(purposeChangeText({action: "assign", account_name: "示例账户", before, after}, money), "示例账户：示例旅行 → 示例年假");
});

// 防止把继承误认为显式分配，或在用途未改动时重复提交。
test("组合在跟随上级、显式用途与未分类之间切换", () => {
  const child = {id: "child", parent_id: "parent", purpose_id: "daily", inherits_purpose: true};
  assert.equal(accountPurposeValue(child), "inherit");
  assert.equal(purposeAssignment(child, "inherit"), null);
  assert.deepEqual(purposeAssignment(child, "daily"), {action: "assign", account_id: "child", purpose_id: "daily"});
  assert.equal(purposeAssignment(child, "unclassified").purpose_id, "unclassified");
  assert.equal(purposeAssignment({...child, inherits_purpose: false}, "inherit").purpose_id, "inherit");
});

test("用途分配列表只含生效用途相同的非归档账户，直接账户在前、组合按父账户分组", () => {
  const accounts = [
    { id: "p1", name: "B 组合", parent_id: "a1", purpose_id: "retire", inherits_purpose: true, type: "fund" },
    { id: "a1", name: "A 账户", parent_id: "", purpose_id: "retire", type: "fund", platform: "示例平台" },
    { id: "a2", name: "C 账户", parent_id: "", purpose_id: "retire", type: "cash" },
    { id: "p2", name: "D 组合", parent_id: "a1", purpose_id: "retire", type: "fund" },
    { id: "p3", name: "单独组合", parent_id: "gone", purpose_id: "retire", type: "fund" },
    { id: "a3", name: "归档账户", parent_id: "", purpose_id: "retire", archived: true, type: "cash" },
    { id: "a4", name: "别处账户", parent_id: "", purpose_id: "daily", type: "cash" },
  ];
  const rows = purposeAccounts(accounts, "retire");
  assert.deepEqual(rows.map(row => row.id), ["a1", "a2", "p1", "p2", "p3"]);
  assert.equal(rows[0].is_portfolio, false);
  assert.equal(rows[0].platform, "示例平台");
  assert.equal(rows[0].parent_context, "");
  assert.equal(rows[0].liability_note, "");
  assert.equal(rows[2].is_portfolio, true);
  assert.equal(rows[2].parent_name, "A 账户");
  assert.equal(rows[2].parent_context, "属于 A 账户");
  assert.equal(rows[2].inherits_purpose, true);
  assert.equal(rows[4].parent_context, "属于 上级账户");
  assert.deepEqual(purposeAccounts([], "retire"), []);
  assert.deepEqual(purposeAccounts(undefined, "retire"), []);
});

test("负债账户在分配列表里保留并标记不计入合计", () => {
  const rows = purposeAccounts([
    { id: "loan", name: "示例房贷", parent_id: "", purpose_id: "unclassified", type: "liability" },
    { id: "home", name: "示例房产", parent_id: "", purpose_id: "unclassified", type: "other" },
  ], "unclassified");
  assert.deepEqual(rows.map(row => row.id), ["home", "loan"]);
  assert.equal(rows[0].liability, false);
  assert.equal(rows[0].liability_note, "");
  assert.equal(rows[1].liability, true);
  assert.equal(rows[1].liability_note, "负债，不计入用途合计");
});

test("用途下拉为组合加「跟随上级账户」，继承组合当前值选中继承", () => {
  const purposes = [{ id: "retire", name: "养老" }, { id: "unclassified", name: "未分类" }];
  const child = { id: "p", parent_id: "a", purpose_id: "retire", inherits_purpose: true };
  assert.deepEqual(purposeAssignOptions(purposes, child), {
    options: [
      { value: "inherit", label: "跟随上级账户" },
      { value: "retire", label: "养老" },
      { value: "unclassified", label: "未分类" },
    ],
    value: "inherit",
  });
  const explicit = { id: "p", parent_id: "a", purpose_id: "retire", inherits_purpose: false };
  assert.deepEqual(purposeAssignOptions(purposes, explicit), {
    options: [
      { value: "inherit", label: "跟随上级账户" },
      { value: "retire", label: "养老" },
      { value: "unclassified", label: "未分类" },
    ],
    value: "retire",
  });
  const top = { id: "a", parent_id: "", purpose_id: "retire" };
  assert.deepEqual(purposeAssignOptions(purposes, top), {
    options: [
      { value: "retire", label: "养老" },
      { value: "unclassified", label: "未分类" },
    ],
    value: "retire",
  });
  // 即使用途列表遗漏未分类，当前值也不会落空。
  assert.deepEqual(purposeAssignOptions([{ id: "retire", name: "养老" }], { id: "a", parent_id: "", purpose_id: "unclassified" }), {
    options: [{ value: "retire", label: "养老" }, { value: "unclassified", label: "未分类" }],
    value: "unclassified",
  });
});

test("用途分配提交参数、提示与弹窗文案", () => {
  const purposes = [{ id: "retire", name: "养老" }, { id: "unclassified", name: "未分类" }];
  const home = { id: "home", name: "示例房产", parent_id: "", purpose_id: "unclassified" };
  assert.equal(purposeAssignBody(home, "unclassified"), null);
  assert.deepEqual(purposeAssignBody(home, "retire"), { action: "assign", account_id: "home", purpose_id: "retire" });
  assert.equal(purposeAssignedText(home, "retire", purposes), "已把 示例房产 移到 养老");
  assert.equal(purposeAssignedText(home, "unclassified", []), "已把 示例房产 移到 未分类");
  const child = { id: "p", name: "示例组合A", parent_id: "a", purpose_id: "investment", inherits_purpose: true };
  assert.equal(purposeAssignBody(child, "inherit"), null);
  assert.deepEqual(purposeAssignBody(child, "retire"), { action: "assign", account_id: "p", purpose_id: "retire" });
  assert.equal(purposeAssignedText(child, "inherit", purposes), "已把 示例组合A 改为跟随上级账户");
  assert.equal(purposeDialogTitle({ id: "retire", name: "养老" }), "养老 · 账户");
  assert.equal(purposeDialogTitle({ id: "unclassified", name: "未分类" }), "未分类 · 分配账户");
  assert.equal(purposeAssignButtonLabel({ id: "retire" }, 3), "账户（3）");
  assert.equal(purposeAssignButtonLabel({ id: "unclassified" }, 0), "分配账户（0）");
  assert.equal(PURPOSE_ACCOUNTS_EMPTY, "这个用途下还没有账户");
});
