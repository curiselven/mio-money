import test from "node:test";
import assert from "node:assert/strict";
import { purposeDefinition, purposeProgressBar, purposeChangeText, accountPurposeValue, purposeAssignment } from "./purposes.mjs";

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
