import assert from "node:assert/strict";
import { test } from "node:test";

import {
  commitPlanChanges, completion, eligiblePlanAccounts, formatHundredths, formatUnits,
  groupPlanItems, groupPlanItemsByIndex, gapState, linkedPlanLabel, planAccountInput,
  planCategoryOptions, planChangeKey, planChangeSummary, planChangeValue, planChangeWrite,
  planIndexLabel,
  planIndexOptions, planInputChanged, planLinkFor, planMyUnitsInput, planMyUnitsRecorded,
  planSetupState, prunePlanChanges, remainingUnits, sameCodeCandidates, suggestedUnits,
  unitsHundredths, unitsInput,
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

test("lists categories 1→8 after 未分类", () => {
  assert.deepEqual(planCategoryOptions().map(option => option.label), [
    "未分类", "现金", "A 股", "境内债券", "海外新兴市场股票",
    "海外债券", "海外成熟市场股票", "原油", "黄金",
  ]);
});

test("groups by category 1→8, then target 份 and total 份 descending, then code", () => {
  const groups = groupPlanItems([
    { code: "000010", category: 0, target_units: "99", total_units: "99" },
    { code: "000005", category: 3, target_units: "10", total_units: "20" },
    { code: "000002", category: 2, target_units: "20", total_units: "5" },
    { code: "000001", category: 2, target_units: "20", total_units: "8" },
    { code: "000003", category: 2, target_units: "5", total_units: "50" },
    { code: "000004", category: 2, target_units: "20", total_units: "8" },
  ]);
  assert.deepEqual(groups.map(group => group.name), ["A 股", "境内债券", "未分类"]);
  assert.deepEqual(groups[0].items.map(item => item.code), ["000001", "000004", "000002", "000003"]);
  assert.equal(groups[0].target_units, "65");
  assert.equal(groups[0].total_units, "71");
  assert.equal(groups[1].target_units, "10");
  assert.equal(groups[1].total_units, "20");
  assert.equal(groups[2].target_units, "99");
  assert.equal(groups[2].total_units, "99");
});

test("shows missing my_units as 0 without counting it as a change", () => {
  const missing = { code: "000999", my_units: null };
  const recordedZero = { code: "000998", my_units: "0", my_units_note: "已对账",
    my_units_updated_at: "2026-10-17T09:00:00Z" };
  assert.equal(planMyUnitsInput(missing), "0");
  assert.equal(planMyUnitsInput(recordedZero), "0");
  assert.equal(planMyUnitsInput({ my_units: "8.50" }), "8.50");
  assert.equal(planMyUnitsRecorded(missing), false);
  assert.equal(planMyUnitsRecorded(recordedZero), true);
  assert.equal(planInputChanged(planMyUnitsInput(missing), "0"), false);
  assert.equal(planInputChanged("0", planMyUnitsInput(missing)), false);
  assert.equal(planInputChanged("0.5", planMyUnitsInput(missing)), true);
  assert.equal(planInputChanged(" 0 ", "0"), false);
});

test("summarizes and validates staged plan edits", () => {
  assert.equal(planChangeSummary([]), "");
  assert.equal(planChangeSummary([
    { kind: "target" }, { kind: "units" }, { kind: "link" },
  ]), "有 3 处未保存改动（目标份数 1 处，且慢份数 1 处，外部份数 1 处）");
  assert.equal(planChangeSummary([
    { kind: "category" }, { kind: "index" }, { kind: "category" },
  ]), "有 3 处未保存改动（类别 2 处，跟踪指数 1 处）");
  assert.equal(planChangeValue("units", ""), "0");
  assert.equal(planChangeValue("target", "3.50"), "3.5");
  assert.equal(planChangeValue("link", "1.20"), "1.2");
  assert.equal(planChangeValue("category", "6"), 6);
  assert.equal(planChangeValue("category", "0"), 0);
  assert.equal(planChangeValue("index", " 沪深300 "), "沪深300");
  assert.equal(planChangeValue("index", "  "), "");
  assert.throws(() => planChangeValue("target", ""), /份数/);
  assert.throws(() => planChangeValue("link", ""), /份数/);
  assert.throws(() => planChangeValue("category", "9"), /类别/);
  assert.throws(() => planChangeValue("category", ""), /类别/);
});

test("stages category and index changes globally by fund code", () => {
  assert.equal(planChangeKey("plan_a", "category", "000001"), planChangeKey("plan_b", "category", "000001"));
  assert.equal(planChangeKey("plan_a", "index", "000001", "", "x"), planChangeKey("plan_b", "index", "000001"));
  assert.notEqual(planChangeKey("plan_a", "category", "000001"), planChangeKey("plan_a", "index", "000001"));
  assert.notEqual(planChangeKey("plan_a", "category", "000001"), planChangeKey("plan_a", "category", "000002"));
  assert.notEqual(planChangeKey("plan_a", "target", "000001"), planChangeKey("plan_b", "target", "000001"));
  assert.notEqual(planChangeKey("plan_a", "units", "000001"), planChangeKey("plan_b", "units", "000001"));
  assert.notEqual(planChangeKey("plan_a", "link", "000001", "p", "a"),
    planChangeKey("plan_b", "link", "000001", "p", "a"));

  const staged = new Map();
  staged.set(planChangeKey("plan_a", "category", "000001"), {
    key: planChangeKey("plan_a", "category", "000001"), plan_id: "plan_a",
    kind: "category", code: "000001", raw: "3",
  });
  staged.set(planChangeKey("plan_b", "category", "000001"), {
    key: planChangeKey("plan_b", "category", "000001"), plan_id: "plan_b",
    kind: "category", code: "000001", raw: "3",
  });
  assert.equal(staged.size, 1);
});

test("commits staged edits by kind and keeps unsaved changes on failure", async () => {
  const calls = [];
  const call = async (method, ...args) => {
    calls.push([method, ...args]);
    return null;
  };
  const changes = [
    { key: "cat", plan_id: "p1", kind: "category", code: "000001", raw: "3" },
    { key: "idx", plan_id: "p1", kind: "index", code: "000001", raw: " 沪深300 " },
    { key: "unit", plan_id: "p1", kind: "units", code: "000001", raw: "2.50" },
  ];
  await commitPlanChanges(changes, change => planChangeWrite(change, call));
  assert.deepEqual(calls, [
    ["PlanService.SetCategory", "000001", 3],
    ["PlanService.SetIndex", "000001", "沪深300"],
    ["PlanService.SetUnits", "p1", "000001", "2.5", ""],
  ]);

  const written = [];
  const result = await commitPlanChanges(changes, async change => {
    written.push(change.key);
    if (change.key === "idx") throw new Error("网络失败");
  });
  assert.deepEqual(written, ["cat", "idx"]);
  assert.deepEqual(result.saved.map(change => change.key), ["cat"]);
  assert.equal(result.failure.message, "网络失败");
  assert.equal(result.failed.key, "idx");
  assert.deepEqual(result.remaining.map(change => change.key), ["idx", "unit"]);
  assert.deepEqual(result.errors, []);

  let wrote = false;
  const invalid = await commitPlanChanges([
    { key: "cat", plan_id: "p1", kind: "category", code: "000001", raw: "3" },
    { key: "unit", plan_id: "p1", kind: "units", code: "000002", raw: "bad" },
  ], async () => { wrote = true; });
  assert.equal(wrote, false);
  assert.deepEqual(invalid.saved, []);
  assert.deepEqual(invalid.remaining.map(change => change.key), ["cat", "unit"]);
  assert.equal(invalid.errors.length, 1);
  assert.equal(invalid.errors[0].key, "unit");
  assert.match(invalid.errors[0].message, /份数/);
});

test("prunes stale staged edits after fresh plan data arrives", () => {
  const plans = [{
    account_id: "p1",
    items: [{
      code: "000001", target_units: "5", category: 2, index_name: "沪深300",
      my_units: null, external: [{ account_id: "a1", code: "000009", plan_code: "000001", units: "1" }],
    }],
  }];
  const kept = prunePlanChanges([
    { key: "same-cat", plan_id: "p2", kind: "category", code: "000001", raw: "2" },
    { key: "diff-cat", plan_id: "p2", kind: "category", code: "000001", raw: "3" },
    { key: "same-index", plan_id: "p1", kind: "index", code: "000001", raw: " 沪深300 " },
    { key: "diff-units", plan_id: "p1", kind: "units", code: "000001", raw: "0.5" },
    { key: "same-units", plan_id: "p1", kind: "units", code: "000001", raw: "0" },
    { key: "same-link", plan_id: "p1", kind: "link", code: "000009", plan_code: "000001",
      account: "a1", raw: "1" },
    { key: "missing-item", plan_id: "p1", kind: "target", code: "999999", raw: "1" },
  ], plans);
  assert.deepEqual(kept.map(change => change.key), ["diff-cat", "diff-units", "missing-item"]);
});

test("finds an existing link and prefills only the unlinked remainder", () => {
  const links = [
    { plan_account_id: "plan_150", plan_name: "长赢-150", plan_code: "000001", item_name: "虚构医疗", units: "1.2" },
    { plan_account_id: "plan_s", plan_name: "长赢-S", plan_code: "510002", item_name: "虚构红利", units: "0.8" },
  ];
  assert.equal(planLinkFor(links, "plan_150", "000001")?.units, "1.2");
  assert.equal(planLinkFor(links, "plan_150", "510002"), null);
  assert.equal(remainingUnits("1.5", "1.2"), "0.3");
  assert.equal(remainingUnits("1.5", "2"), "0");
  assert.equal(remainingUnits("1.5", ""), "1.5");
  assert.equal(remainingUnits("", "1"), "0");
  assert.equal(linkedPlanLabel(links[0]), "长赢-150 虚构医疗 1.2 份");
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

test("merges funds tracking the same index and keeps 无指数 last", () => {
  const items = [
    { code: "000001", name: "虚构沪深300A", index_name: "沪深300", target_units: "20", my_units: "8.5",
      external_units: "3.25", total_units: "11.75", gap_units: "8.25", market_value_cents: 100000 },
    { code: "000004", name: "虚构沪深300B", index_name: "沪深300", target_units: "5", my_units: "1",
      external_units: "0.75", total_units: "1.75", gap_units: "3.25", market_value_cents: 50000 },
    { code: "000003", name: "虚构稳健债券", index_name: "", target_units: "10", my_units: "2.5",
      external_units: "0", total_units: "2.5", gap_units: "7.5", market_value_cents: 80000 },
    { code: "000006", name: "虚构未登记", target_units: "1", my_units: "0.5",
      external_units: "0", total_units: "0.5", gap_units: "0.5", market_value_cents: 0 },
  ];
  const indexGroups = [
    { index_name: "沪深300", target_units: "25", my_units: "9.5", external_units: "4",
      total_units: "13.5", gap_units: "11.5", market_value_cents: 150000, percent: 54 },
    { index_name: "", target_units: "11", my_units: "3", external_units: "0",
      total_units: "3", gap_units: "8", market_value_cents: 80000 },
  ];
  const groups = groupPlanItemsByIndex(items, indexGroups);
  assert.deepEqual(groups.map(group => group.index_name), ["沪深300", ""]);
  assert.equal(groups[0].label, "沪深300");
  assert.deepEqual(groups[0].items.map(item => item.code), ["000001", "000004"]);
  assert.equal(groups[0].target_units, "25");
  assert.equal(groups[0].my_units, "9.5");
  assert.equal(groups[0].external_units, "4");
  assert.equal(groups[0].total_units, "13.5");
  assert.equal(groups[0].gap_units, "11.5");
  assert.equal(groups[0].market_value_cents, 150000);
  assert.equal(groups[0].percent, 54);
  assert.equal(groups[1].label, "无指数（主动/未登记）");
  assert.deepEqual(groups[1].items.map(item => item.code), ["000003", "000006"]);
  assert.equal(groups[1].percent, null);
});

test("computes index roll-ups from items when backend groups are absent", () => {
  const groups = groupPlanItemsByIndex([
    { code: "000001", index_name: "中证500", target_units: "0", my_units: "2", external_units: "0",
      total_units: "2", gap_units: "-2", market_value_cents: 1000 },
    { code: "000002", index_name: "沪深300", target_units: "10", my_units: "1.1", external_units: "2.2",
      total_units: "3.3", gap_units: "6.7", market_value_cents: 50000 },
    { code: "000003", index_name: "", target_units: "99", my_units: "1", external_units: "0",
      total_units: "1", gap_units: "98", market_value_cents: 0 },
  ]);
  assert.deepEqual(groups.map(group => group.index_name), ["沪深300", "中证500", ""]);
  assert.equal(groups[0].total_units, "3.3");
  assert.ok(Math.abs(groups[0].percent - 33) < 1e-9);
  assert.equal(groups[1].percent, null);
  assert.equal(groups[1].gap_units, "-2");
  assert.equal(groups[2].label, "无指数（主动/未登记）");
  assert.equal(groups[2].target_units, "99");
});

test("index options list distinct names in use plus 无指数", () => {
  const plans = [
    { items: [{ index_name: "沪深300" }, { index_name: "中证500" }, { index_name: "" }],
      index_groups: [{ index_name: "沪深300" }, { index_name: "中证500" }, { index_name: "" }] },
    { items: [{ index_name: "中证500" }, { index_name: "恒生科技" }], index_groups: [] },
  ];
  const options = planIndexOptions(plans, plans[0]);
  assert.deepEqual(options.map(option => option.value), ["", "中证500", "恒生科技", "沪深300"]);
  assert.deepEqual(options.map(option => option.label), ["无指数", "中证500", "恒生科技", "沪深300"]);
  assert.equal(planIndexLabel(" 沪深300 "), "沪深300");
  assert.equal(planIndexLabel(""), "无指数（主动/未登记）");
});
