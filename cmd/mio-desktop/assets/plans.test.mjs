import assert from "node:assert/strict";
import { test } from "node:test";

import {
  completion, externalColumns, formatHundredths, formatUnits, gapState,
  planAccountInput, sameCodeCandidates, sortPlanItems, suggestedUnits,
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
