import assert from "node:assert/strict";
import { test } from "node:test";

import {
  DEFAULT_INDEX_SORT, INDEX_MISSING_TEXT, INDEX_SORT_COLUMNS, formatIndexNumber,
  indexBoardEmpty, indexBoardMeta, indexChange, indexDrawdown, indexFromLow, indexHistoryCoverage,
  indexHistoryCoverageTag, indexHoldingTotal, indexLowZone, indexPercentile, indexPlanBreakdown,
  indexRangePosition, indexSortHeaders, indexSortValue, indexTargetTotal, indexTotalIsZero,
  nextIndexSort, normalizeIndexSort, sortIndexRows,
} from "./index_board.mjs";

test("formats quote numbers and falls back to the muted dash", () => {
  assert.equal(formatIndexNumber(4012.34), "4,012.34");
  assert.equal(formatIndexNumber(12.6, 2), "12.60");
  assert.equal(formatIndexNumber(1.35, 2), "1.35");
  assert.equal(formatIndexNumber(null), INDEX_MISSING_TEXT);
  assert.equal(formatIndexNumber(undefined), INDEX_MISSING_TEXT);
  assert.equal(formatIndexNumber("not a number"), INDEX_MISSING_TEXT);
  assert.equal(formatIndexNumber(0), "0.00");
  assert.equal(INDEX_MISSING_TEXT, "—");
});

test("colours daily change by sign and keeps the sign in the text", () => {
  assert.deepEqual(indexChange(-0.17), { kind: "down", className: "fall", text: "-0.17%" });
  assert.deepEqual(indexChange(1.2), { kind: "up", className: "rise", text: "+1.20%" });
  assert.equal(indexChange(0).kind, "even");
  assert.equal(indexChange(0).className, "");
  assert.equal(indexChange(null).kind, "none");
  assert.equal(indexChange(null).className, "");
  assert.equal(indexChange(null).text, INDEX_MISSING_TEXT);
});

test("clamps the percentile bar but keeps the real value", () => {
  assert.deepEqual(indexPercentile(23.4), { value: 23.4, width: 23.4, label: "23.4%" });
  assert.equal(indexPercentile(-5).width, 0);
  assert.equal(indexPercentile(140).width, 100);
  assert.equal(indexPercentile(140).value, 140);
  assert.deepEqual(indexPercentile(null), { value: null, width: 0, label: INDEX_MISSING_TEXT });
  assert.deepEqual(indexPercentile(""), { value: null, width: 0, label: INDEX_MISSING_TEXT });
});

test("breaks holdings down per plan, skips zero plans and keeps the total 份", () => {
  const row = {
    total_units: "10",
    holdings: [
      { plan_account_id: "a", plan_name: "虚构长赢-150", total_units: "8" },
      { plan_account_id: "b", plan_name: "虚构长赢-S", total_units: "2" },
      { plan_account_id: "c", plan_name: "虚构长赢-0", total_units: "0" },
      { plan_account_id: "d", plan_name: "虚构长赢-空", total_units: "" },
    ],
  };
  assert.deepEqual(indexPlanBreakdown(row, "total_units"), [
    { name: "虚构长赢-150", units: "8" },
    { name: "虚构长赢-S", units: "2" },
  ]);
  assert.equal(indexHoldingTotal(row), "10 份");
  assert.equal(indexHoldingTotal({ total_units: "" }), "0 份");
  assert.deepEqual(indexPlanBreakdown({ holdings: [] }, "total_units"), []);
  assert.deepEqual(indexPlanBreakdown({ holdings: [{ plan_account_id: "a", total_units: "1" }] }, "total_units"),
    [{ name: "a", units: "1" }]);
  assert.deepEqual(indexPlanBreakdown({ holdings: [{ plan_account_id: "a", total_units: "0" }] }, "total_units"), []);
  assert.deepEqual(indexPlanBreakdown({}, "total_units"), []);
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

test("formats five-year drawdown from zero to negative", () => {
  assert.deepEqual(indexDrawdown(-18.4), { value: -18.4, text: "-18.40%" });
  assert.deepEqual(indexDrawdown(0), { value: 0, text: "0.00%" });
  assert.deepEqual(indexDrawdown(3.2), { value: 0, text: "0.00%" });
  assert.deepEqual(indexDrawdown(-0.004), { value: 0, text: "0.00%" });
  assert.deepEqual(indexDrawdown(null), { value: null, text: INDEX_MISSING_TEXT });
  assert.deepEqual(indexDrawdown(undefined), { value: null, text: INDEX_MISSING_TEXT });
  assert.deepEqual(indexDrawdown(""), { value: null, text: INDEX_MISSING_TEXT });
  assert.deepEqual(indexDrawdown("bad"), { value: null, text: INDEX_MISSING_TEXT });
});

test("range position reuses the percentile meter and clamps bounds", () => {
  assert.deepEqual(indexRangePosition(63.2), { value: 63.2, width: 63.2, label: "63.2%" });
  assert.deepEqual(indexRangePosition(0), { value: 0, width: 0, label: "0.0%" });
  assert.deepEqual(indexRangePosition(100), { value: 100, width: 100, label: "100.0%" });
  assert.equal(indexRangePosition(-5).width, 0);
  assert.equal(indexRangePosition(140).width, 100);
  assert.deepEqual(indexRangePosition(null), { value: null, width: 0, label: INDEX_MISSING_TEXT });
});

test("formats distance above the low and the low-zone tag", () => {
  assert.equal(indexFromLow(29.4), "距低点 +29.40%");
  assert.equal(indexFromLow(0), "距低点 +0.00%");
  assert.equal(indexFromLow(-1.2), "距低点 -1.20%");
  assert.equal(indexFromLow(null), "距低点 —");
  assert.equal(indexFromLow(""), "距低点 —");
  assert.equal(indexFromLow(undefined), "距低点 —");
  assert.equal(indexLowZone({ near_low: true }), "低点区域");
  assert.equal(indexLowZone({ near_low: false }), "");
  assert.equal(indexLowZone(null), "");
  assert.equal(indexLowZone(undefined), "");
});

test("notes partial history coverage only when the window is short", () => {
  assert.equal(indexHistoryCoverage({ full_5y: false, coverage_years: 2.34 }), "基于 2.3 年历史");
  assert.equal(indexHistoryCoverage({ full_5y: false, coverage_years: 0 }), "基于 0.0 年历史");
  assert.equal(indexHistoryCoverage({ full_5y: true, coverage_years: 5 }), "");
  assert.equal(indexHistoryCoverage({ full_5y: false }), "");
  assert.equal(indexHistoryCoverage(null), "");
  assert.equal(indexHistoryCoverageTag({ full_5y: false, coverage_years: 2.38 }), "2.4 年历史");
  assert.equal(indexHistoryCoverageTag({ full_5y: true, coverage_years: 5 }), "");
  assert.equal(indexHistoryCoverageTag({ full_5y: false }), "");
  assert.equal(indexHistoryCoverageTag(null), "");
});

test("formats E 大 plan target total and per-plan breakdown", () => {
  const row = {
    target_units: "16",
    holdings: [
      { plan_account_id: "a", plan_name: "长赢-150", target_units: "10" },
      { plan_account_id: "b", plan_name: "长赢-S", target_units: "6" },
      { plan_account_id: "c", plan_name: "长赢-0", target_units: "0" },
      { plan_account_id: "d", target_units: "" },
    ],
  };
  assert.equal(indexTargetTotal(row), "16 份");
  assert.deepEqual(indexPlanBreakdown(row, "target_units"), [
    { name: "长赢-150", units: "10" },
    { name: "长赢-S", units: "6" },
  ]);
  assert.equal(indexTargetTotal({ target_units: "0" }), "0 份");
  assert.deepEqual(indexPlanBreakdown({ holdings: [{ plan_account_id: "a", target_units: "0" }] }, "target_units"), []);
  assert.equal(indexTargetTotal({}), "0 份");
  assert.deepEqual(indexPlanBreakdown({}, "target_units"), []);
  assert.deepEqual(indexPlanBreakdown({ holdings: [{ plan_account_id: "legacy", target_units: "2.5" }] }, "target_units"),
    [{ name: "legacy", units: "2.5" }]);
  assert.equal(indexTotalIsZero("0 份"), true);
  assert.equal(indexTotalIsZero(""), true);
  assert.equal(indexTotalIsZero("0.0 份"), true);
  assert.equal(indexTotalIsZero("1 份"), false);
  assert.equal(indexTotalIsZero("0.5 份"), false);
});

test("toggles sort direction on the same header and starts new columns ascending", () => {
  assert.deepEqual(DEFAULT_INDEX_SORT, { key: "pe_percentile_3y", direction: "asc" });
  assert.ok(Object.hasOwn(INDEX_SORT_COLUMNS, "name"));
  assert.ok(Object.hasOwn(INDEX_SORT_COLUMNS, "target_units"));
  assert.deepEqual(nextIndexSort(DEFAULT_INDEX_SORT, "pe_percentile_3y"), { key: "pe_percentile_3y", direction: "desc" });
  assert.deepEqual(nextIndexSort({ key: "pe_percentile_3y", direction: "desc" }, "pe_percentile_3y"), { key: "pe_percentile_3y", direction: "asc" });
  assert.deepEqual(nextIndexSort(DEFAULT_INDEX_SORT, "close"), { key: "close", direction: "asc" });
  assert.deepEqual(nextIndexSort({ key: "close", direction: "desc" }, "pe_ttm"), { key: "pe_ttm", direction: "asc" });
  assert.deepEqual(normalizeIndexSort({ key: "unknown", direction: "desc" }), { key: "pe_percentile_3y", direction: "desc" });
  assert.deepEqual(nextIndexSort({ key: "close", direction: "desc" }, "unknown"), { key: "close", direction: "desc" });
});

function sampleRows() {
  return [
    {
      index_name: "沪深300", total_units: "12.5", target_units: "16",
      quote: { close: 4012.34, change_pct: 0.62, pe_ttm: 12.6, pb: 1.35, pe_percentile_3y: 48.2 },
      history_stats: { drawdown_pct: -18.4, range_position_pct: 45.1, from_low_pct: 22.68 },
      holdings: [
        { plan_account_id: "a", plan_name: "长赢-150", target_units: "10" },
        { plan_account_id: "b", plan_name: "长赢-S", target_units: "6" },
      ],
    },
    {
      index_name: "中证医疗", total_units: "9", target_units: "12",
      quote: { close: 8123.4, change_pct: -1.24, pe_ttm: 31.8, pb: 3.1, pe_percentile_3y: 11.7 },
      history_stats: { drawdown_pct: -42.47, range_position_pct: 15.19, from_low_pct: 15.23 },
      holdings: [{ plan_account_id: "a", plan_name: "长赢-150", target_units: "12" }],
    },
    {
      index_name: "中证红利", total_units: "100", target_units: "2",
      quote: { close: 5123.4, change_pct: -0.17, pe_ttm: 7.4, pb: 0.82, pe_percentile_3y: 48.2 },
      history_stats: { drawdown_pct: -8.19, range_position_pct: 41.4, from_low_pct: 6.74 },
      holdings: [{ plan_account_id: "b", plan_name: "长赢-S", target_units: "2" }],
    },
    {
      index_name: "中债1-3年国开债", total_units: "0", target_units: "0",
      quote: { close: 101.24, change_pct: 0.03 },
      holdings: [{ plan_account_id: "a", plan_name: "长赢-150", target_units: "0" }],
    },
    {
      index_name: "原油", total_units: "0", target_units: "",
      quote: null,
      holdings: [{ plan_account_id: "a", plan_name: "长赢-150", target_units: "0" }],
    },
    {
      index_name: "黄金", total_units: "", target_units: "6",
      quote: { close: null, pe_ttm: "", pe_percentile_3y: undefined },
      history_stats: { drawdown_pct: null, range_position_pct: "", from_low_pct: null },
      holdings: [{ plan_account_id: "b", plan_name: "长赢-S", target_units: "6" }],
    },
  ];
}

function namesFor(rows, sort) {
  return sortIndexRows(rows, sort).map(row => row.index_name);
}

test("default sort matches backend percentile ascending then name, missing last", () => {
  const rows = sampleRows();
  assert.deepEqual(namesFor(rows), ["中证医疗", "中证红利", "沪深300", "中债1-3年国开债", "原油", "黄金"]);
  assert.deepEqual(rows.map(row => row.index_name), sampleRows().map(row => row.index_name));
  assert.deepEqual(sortIndexRows([], DEFAULT_INDEX_SORT), []);
  assert.deepEqual(sortIndexRows(undefined, DEFAULT_INDEX_SORT), []);
});

test("missing values stay last in both ascending and descending order", () => {
  const rows = sampleRows();
  assert.deepEqual(namesFor(rows, { key: "close", direction: "asc" }),
    ["中债1-3年国开债", "沪深300", "中证红利", "中证医疗", "原油", "黄金"]);
  assert.deepEqual(namesFor(rows, { key: "close", direction: "desc" }),
    ["中证医疗", "中证红利", "沪深300", "中债1-3年国开债", "原油", "黄金"]);
  assert.deepEqual(namesFor(rows, { key: "pe_ttm", direction: "asc" }),
    ["中证红利", "沪深300", "中证医疗", "中债1-3年国开债", "原油", "黄金"]);
  assert.deepEqual(namesFor(rows, { key: "pe_ttm", direction: "desc" }),
    ["中证医疗", "沪深300", "中证红利", "中债1-3年国开债", "原油", "黄金"]);
  for (const key of ["change_pct", "pb", "pe_percentile_3y", "drawdown_pct", "range_position_pct", "from_low_pct", "total_units", "target_units"]) {
    for (const direction of ["asc", "desc"]) {
      const ordered = sortIndexRows(rows, { key, direction });
      const firstMissing = ordered.findIndex(row => indexSortValue(row, key) == null);
      assert.notEqual(firstMissing, -1, `${key} ${direction} should have a missing row`);
      assert.ok(ordered.slice(firstMissing).every(row => indexSortValue(row, key) == null),
        `${key} ${direction} keeps missing rows last`);
    }
  }
});

test("sorts drawdown as negative numbers and range position numerically", () => {
  const rows = sampleRows();
  assert.deepEqual(namesFor(rows, { key: "drawdown_pct", direction: "asc" }).slice(0, 3),
    ["中证医疗", "沪深300", "中证红利"]);
  assert.deepEqual(namesFor(rows, { key: "drawdown_pct", direction: "desc" }).slice(0, 3),
    ["中证红利", "沪深300", "中证医疗"]);
  assert.deepEqual(namesFor(rows, { key: "range_position_pct", direction: "asc" }).slice(0, 3),
    ["中证医疗", "中证红利", "沪深300"]);
  assert.deepEqual(namesFor(rows, { key: "range_position_pct", direction: "desc" }).slice(0, 3),
    ["沪深300", "中证红利", "中证医疗"]);
});

test("sorts the low column by from_low_pct, closest to the low first ascending", () => {
  const rows = sampleRows();
  assert.deepEqual(namesFor(rows, { key: "from_low_pct", direction: "asc" }),
    ["中证红利", "中证医疗", "沪深300", "中债1-3年国开债", "原油", "黄金"]);
  assert.deepEqual(namesFor(rows, { key: "from_low_pct", direction: "desc" }),
    ["沪深300", "中证医疗", "中证红利", "中债1-3年国开债", "原油", "黄金"]);
});

test("sorts holdings and E 大 targets as numbers and breaks ties by backend order", () => {
  const rows = sampleRows();
  assert.deepEqual(namesFor(rows, { key: "total_units", direction: "asc" }).slice(0, 3),
    ["中债1-3年国开债", "原油", "中证医疗"]);
  assert.deepEqual(namesFor(rows, { key: "total_units", direction: "desc" }).slice(0, 4),
    ["中证红利", "沪深300", "中证医疗", "中债1-3年国开债"]);
  assert.deepEqual(namesFor(rows, { key: "total_units", direction: "desc" }).slice(-2),
    ["原油", "黄金"]);
  assert.deepEqual(namesFor(rows, { key: "target_units", direction: "asc" }),
    ["中债1-3年国开债", "中证红利", "黄金", "中证医疗", "沪深300", "原油"]);
  assert.deepEqual(namesFor(rows, { key: "target_units", direction: "desc" }),
    ["沪深300", "中证医疗", "黄金", "中证红利", "中债1-3年国开债", "原油"]);
  const tied = [
    { index_name: "B", quote: { close: 10, pe_percentile_3y: 20 } },
    { index_name: "A", quote: { close: 10, pe_percentile_3y: 20 } },
    { index_name: "C", quote: { close: 10, pe_percentile_3y: 5 } },
  ];
  assert.deepEqual(namesFor(tied, { key: "close", direction: "desc" }), ["C", "A", "B"]);
  assert.deepEqual(namesFor(rows, { key: "name", direction: "asc" }).slice(0, 1), ["中债1-3年国开债"]);
});

test("header short labels and titles describe each sortable column", () => {
  assert.equal(INDEX_SORT_COLUMNS.close.short, "点位");
  assert.equal(INDEX_SORT_COLUMNS.from_low_pct.short, "低点");
  assert.equal(INDEX_SORT_COLUMNS.drawdown_pct.short, "回撤");
  assert.equal(INDEX_SORT_COLUMNS.range_position_pct.short, "区间位置");
  assert.equal(INDEX_SORT_COLUMNS.target_units.short, "E大目标");
  const headers = indexSortHeaders(DEFAULT_INDEX_SORT);
  assert.equal(headers.drawdown_pct.title, "当前点位距近 5 年最高收盘的跌幅");
  assert.equal(headers.close.title, "最新点位");
});

test("describes header sort state for aria-sort, indicators and labels", () => {
  const headers = indexSortHeaders(DEFAULT_INDEX_SORT);
  assert.equal(headers.pe_percentile_3y.ariaSort, "ascending");
  assert.equal(headers.pe_percentile_3y.indicator, "▲");
  assert.match(headers.pe_percentile_3y.ariaLabel, /当前升序.*切换为降序/);
  assert.equal(headers.close.ariaSort, "none");
  assert.equal(headers.close.indicator, "⇅");
  assert.match(headers.from_low_pct.ariaLabel, /越低越接近低点/);
  const desc = indexSortHeaders({ key: "from_low_pct", direction: "desc" });
  assert.equal(desc.from_low_pct.ariaSort, "descending");
  assert.equal(desc.from_low_pct.indicator, "▼");
  assert.match(desc.from_low_pct.ariaLabel, /当前降序.*切换为升序/);
  const target = indexSortHeaders({ key: "target_units", direction: "asc" });
  assert.equal(target.target_units.ariaSort, "ascending");
  assert.match(target.target_units.ariaLabel, /E大计划目标/);
});
