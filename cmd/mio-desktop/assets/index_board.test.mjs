import assert from "node:assert/strict";
import { test } from "node:test";

import {
  formatIndexNumber, indexBoardEmpty, indexBoardMeta, indexChange, indexHoldingTotal,
  indexHoldingsLabel, indexPercentile,
} from "./index_board.mjs";

test("formats quote numbers and falls back to 暂无数据", () => {
  assert.equal(formatIndexNumber(4012.34), "4,012.34");
  assert.equal(formatIndexNumber(12.6, 2), "12.60");
  assert.equal(formatIndexNumber(1.35, 2), "1.35");
  assert.equal(formatIndexNumber(null), "暂无数据");
  assert.equal(formatIndexNumber(undefined), "暂无数据");
  assert.equal(formatIndexNumber("not a number"), "暂无数据");
  assert.equal(formatIndexNumber(0), "0.00");
});

test("colours daily change by sign and keeps the sign in the text", () => {
  assert.deepEqual(indexChange(-0.17), { kind: "down", className: "fall", text: "-0.17%" });
  assert.deepEqual(indexChange(1.2), { kind: "up", className: "rise", text: "+1.20%" });
  assert.equal(indexChange(0).kind, "even");
  assert.equal(indexChange(0).className, "");
  assert.equal(indexChange(null).kind, "none");
  assert.equal(indexChange(null).className, "");
  assert.equal(indexChange(null).text, "暂无数据");
});

test("clamps the percentile bar but keeps the real value", () => {
  assert.deepEqual(indexPercentile(23.4), { value: 23.4, width: 23.4, label: "23.4%" });
  assert.equal(indexPercentile(-5).width, 0);
  assert.equal(indexPercentile(140).width, 100);
  assert.equal(indexPercentile(140).value, 140);
  assert.deepEqual(indexPercentile(null), { value: null, width: 0, label: "暂无数据" });
  assert.deepEqual(indexPercentile(""), { value: null, width: 0, label: "暂无数据" });
});

test("lists holdings per plan and the total 份", () => {
  const row = {
    total_units: "10",
    holdings: [
      { plan_account_id: "a", plan_name: "虚构长赢-150", total_units: "8" },
      { plan_account_id: "b", plan_name: "虚构长赢-S", total_units: "2" },
    ],
  };
  assert.equal(indexHoldingsLabel(row), "虚构长赢-150 8 份 · 虚构长赢-S 2 份");
  assert.equal(indexHoldingTotal(row), "10 份");
  assert.equal(indexHoldingsLabel({ holdings: [] }), "未持有");
  assert.equal(indexHoldingTotal({ total_units: "" }), "0 份");
  assert.equal(indexHoldingsLabel({ holdings: [{ plan_account_id: "a", total_units: "1" }] }), "a 1 份");
});

test("states source and data date, or that no quote has synced yet", () => {
  assert.equal(
    indexBoardMeta({ as_of: "2026-12-15", sources: ["妙想（东方财富）"], rows: [{ index_name: "沪深300" }] }),
    "数据来源：妙想（东方财富） · 截至 2026-12-15",
  );
  assert.equal(
    indexBoardMeta({ as_of: "2026-12-15", sources: ["甲", "乙"], rows: [{ index_name: "沪深300" }] }),
    "数据来源：甲、乙 · 截至 2026-12-15",
  );
  assert.match(indexBoardMeta({ rows: [] }), /还没有跟踪指数/);
  assert.match(indexBoardMeta({ rows: [{ index_name: "沪深300" }], sources: [] }), /还没有行情数据/);
  assert.match(indexBoardMeta({ rows: [{ index_name: "沪深300" }] }), /还没有行情数据/);
});

test("empty state only appears without rows", () => {
  assert.equal(indexBoardEmpty({ rows: [{ index_name: "沪深300" }] }), "");
  assert.match(indexBoardEmpty({ rows: [] }).hint, /跟踪指数/);
});
