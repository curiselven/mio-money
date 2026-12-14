import assert from "node:assert/strict";
import { test } from "node:test";

import {
  completion, eligiblePlanAccounts, externalColumns, formatHundredths, formatUnits,
  gapState, planAccountInput, planSetupState, sameCodeCandidates, sortPlanItems,
  suggestedUnits, unitsHundredths, unitsInput,
} from "./plans.mjs";

test("parses and formats 份 with at most two decimals", () => {
  assert.equal(unitsHundredths("8.50"), 850);
  assert.equal(unitsHundredths("8.5"), 850);
  assert.equal(unitsHundredths("0"), 0);
  assert.equal(unitsHundredths("1.234"), null);
  assert.equal(unitsHundredths("-1"), null);
  assert.equal(unitsHundredths(""), null);
  assert.equal(formatUnits("8.50"), "8.5");
  assert.equal(formatUnits("0.00"), "0");
  assert.equal(formatUnits("20"), "20");
  assert.equal(formatUnits("--"), "—");
});

test("formats signed hundredths without float drift", () => {
  assert.equal(formatHundredths(1030), "10.3");
  assert.equal(formatHundredths(-250), "-2.5");
  assert.equal(formatHundredths(0), "0");
});

test("gap labels distinguish shortfall, excess and a met target", () => {
  assert.deepEqual(gapState("10.3"), { kind: "missing", label: "还差 10.3 份" });
  assert.deepEqual(gapState("-2.5"), { kind: "over", label: "超出 2.5 份" });
  assert.deepEqual(gapState("0"), { kind: "even", label: "已达标" });
});

test("completion keeps the actual percent and clamps the bar", () => {
  const partial = completion("9.7", "20");
  assert.ok(Math.abs(partial.percent - 48.5) < 1e-9);
  assert.ok(Math.abs(partial.value - 48.5) < 1e-9);
  const over = completion("30", "20");
  assert.ok(Math.abs(over.percent - 150) < 1e-9);
  assert.equal(over.value, 100);
  assert.equal(completion("0", "0"), null);
});

test("sorts by the largest shortfall first", () => {
  const sorted = sortPlanItems([
    { code: "000001", target_units: "20", gap_units: "10.3" },
    { code: "000002", target_units: "12", gap_units: "12" },
    { code: "000003", target_units: "8", gap_units: "-1" },
  ]);
  assert.deepEqual(sorted.map(item => item.code), ["000002", "000001", "000003"]);
});

test("plan account settings normalize base 份 and 每份金额", () => {
  assert.deepEqual(planAccountInput("150", "1000"), {
    base_units: "150", unit_cents: 100000,
  });
  assert.deepEqual(planAccountInput("", "1000"), {
    base_units: "", unit_cents: 100000,
  });
  assert.deepEqual(planAccountInput("  ", "1000"), {
    base_units: "", unit_cents: 100000,
  });
  assert.equal(unitsInput("3.50"), "3.5");
  assert.throws(() => unitsInput("-1"), /份数/);
  assert.throws(() => planAccountInput("0", "1000"), /基准份数/);
  assert.throws(() => planAccountInput("150", "0"), /每份金额/);
});

test("matches candidates by code and suggests units from cost before market value", () => {
  const candidates = [
    { account_id: "acc_a", code: "000001" },
    { account_id: "acc_b", code: "000002" },
    { account_id: "acc_c", code: " 000001 " },
  ];
  assert.deepEqual(sameCodeCandidates(candidates, "000001").map(item => item.account_id), ["acc_a", "acc_c"]);
  assert.equal(suggestedUnits(150000, 100000), "1.5");
  assert.equal(suggestedUnits(150000, 100000, 120000), "1.2");
  assert.equal(suggestedUnits(12345, 100000), "0.12");
  assert.equal(suggestedUnits(0, 100000), "0");
  assert.equal(suggestedUnits(100000, 0), "0");
});

test("builds one external column per linked account, sorted by name", () => {
  const columns = externalColumns({
    items: [
      { external: [{ account_id: "acc_x", account_name: "虚构雪球" }] },
      { external: [{ account_id: "acc_a", account_name: "虚构支付宝" }, { account_id: "acc_x", account_name: "虚构雪球" }] },
      { external: [] },
    ],
  });
  assert.deepEqual(columns.map(column => column.account_id).sort(), ["acc_a", "acc_x"]);
  assert.deepEqual(externalColumns({ items: [] }), []);
});

test("marking one plan account keeps the other accounts available", () => {
  const tree = {
    accounts: [
      { id: "acc_150", name: "虚构长赢-150", type: "fund", has_children: false },
      { id: "acc_s", name: "虚构长赢-S", type: "fund", has_children: false },
      { id: "acc_liability", name: "虚构负债", type: "liability", has_children: false },
      { id: "acc_parent", name: "虚构且慢父账户", type: "fund", has_children: true },
      { id: "acc_archived", name: "虚构旧账户", type: "fund", archived: true },
    ],
    portfolios: [],
  };
  const firstRound = planSetupState([], tree, false);
  assert.equal(firstRound.visible, true);
  assert.equal(firstRound.showAddButton, false);
  assert.deepEqual(firstRound.options.map(account => account.id), ["acc_150", "acc_s"]);

  // 标记第一个账户后，第二个账户仍在可选列表里；入口也仍然存在。
  const oneMarked = [{ account_id: "acc_150", name: "虚构长赢-150" }];
  assert.deepEqual(eligiblePlanAccounts(oneMarked, tree).map(account => account.id), ["acc_s"]);
  const collapsed = planSetupState(oneMarked, tree, false);
  assert.equal(collapsed.visible, false);
  assert.equal(collapsed.showAddButton, true);
  const reopened = planSetupState(oneMarked, tree, true);
  assert.equal(reopened.visible, true);
  assert.equal(reopened.canSubmit, true);
  assert.deepEqual(reopened.options.map(account => account.id), ["acc_s"]);

  // 两个都标记后没有可选项，但「添加计划账户」入口不能消失。
  const bothMarked = [...oneMarked, { account_id: "acc_s", name: "虚构长赢-S" }];
  const finished = planSetupState(bothMarked, tree, true);
  assert.equal(finished.visible, true);
  assert.equal(finished.showAddButton, true);
  assert.equal(finished.canSubmit, false);
  assert.deepEqual(finished.options, []);
});
