import assert from "node:assert/strict";
import test from "node:test";

import { bindIndexBoard, renderIndexBoard } from "./index_view.mjs";
import {
  DEFAULT_INDEX_SORT as DEFAULT_SORT, INDEX_FIELD_MISSING_TITLE, INDEX_HISTORY_MISSING_TITLE,
  INDEX_NO_QUOTE_TITLE,
} from "./index_board.mjs";

function element(tag = "div") {
  const classes = new Set();
  const attrs = {};
  return {
    tag,
    children: [],
    listeners: {},
    get className() { return [...classes].join(" "); },
    set className(value) {
      classes.clear();
      for (const name of String(value).split(/\s+/)) if (name) classes.add(name);
    },
    textContent: "",
    hidden: false,
    style: {},
    dataset: {},
    attrs,
    append(...nodes) {
      this.children.push(...nodes);
    },
    replaceChildren(...nodes) {
      this.children = nodes;
    },
    setAttribute(name, value) {
      attrs[name] = value;
    },
    addEventListener(type, listener) {
      this.listeners[type] = listener;
    },
    classList: {
      add(name) { classes.add(name); },
      remove(name) { classes.delete(name); },
      toggle(name, force) {
        if (force === undefined ? !classes.has(name) : force) classes.add(name);
        else classes.delete(name);
      },
      contains(name) { return classes.has(name); },
    },
  };
}

globalThis.document = { createElement: tag => element(tag) };

function header(key) {
  return { key, th: element("th"), button: element("button"), label: element("span"), mark: element("span") };
}

const board = {
  as_of: "2026-10-18",
  sources: ["妙想（虚构）"],
  rows: [
    {
      index_name: "沪深300", index_code: "000300", total_units: "12.5", target_units: "16",
      quote: { close: 4012.34, change_pct: 0.62, pe_ttm: 12.6, pb: 1.35, pe_percentile_3y: 48.2 },
      history_stats: { full_5y: true, low_5y: 3270.5, coverage_years: 5, drawdown_pct: -18.4, range_position_pct: 45.1, from_low_pct: 22.68 },
      holdings: [
        { plan_account_id: "a", plan_name: "长赢-150", target_units: "10", total_units: "10" },
        { plan_account_id: "b", plan_name: "长赢-S", target_units: "6", total_units: "2.5" },
      ],
    },
    {
      index_name: "中证医疗", total_units: "9", target_units: "12",
      quote: { close: 8123.4, change_pct: -1.24, pe_ttm: 31.8, pb: 3.1, pe_percentile_3y: 11.7 },
      holdings: [{ plan_account_id: "a", plan_name: "长赢-150", target_units: "12", total_units: "9" }],
    },
    {
      index_name: "中债1-3年国开债", total_units: "0", target_units: "0",
      quote: { close: 101.24, change_pct: 0.03 },
      holdings: [],
    },
  ],
  unindexed: {
    item_count: 3, target_units: "6", my_units: "2", external_units: "1", total_units: "3",
    plans: [
      { plan_account_id: "a", plan_name: "长赢-150", item_count: 3, target_units: "6", total_units: "3" },
    ],
  },
};

function setup() {
  const nodes = {
    meta: element("span"),
    empty: element("div"),
    emptyTitle: element("strong"),
    emptyHint: element("span"),
    body: element("div"),
    rows: element("tbody"),
    unindexed: element("div"),
    unindexedTitle: element("strong"),
    unindexedTotals: element("span"),
    unindexedPlans: element("div"),
    unindexedCompare: element("p"),
    sortHeaders: [
      header("name"), header("close"), header("change_pct"), header("drawdown_pct"),
      header("range_position_pct"), header("from_low_pct"), header("pe_ttm"), header("pb"),
      header("pe_percentile_3y"), header("target_units"), header("total_units"),
    ],
    narrowSortKey: element("select"),
    narrowSortDir: element("button"),
  };
  const calls = [];
  const statuses = [];
  const call = async method => {
    calls.push(method);
    return board;
  };
  const load = bindIndexBoard(nodes, call, (text, kind) => statuses.push([text, kind]), error => error.message);
  return { nodes, calls, statuses, load };
}

function headerOf(nodes, key) {
  return nodes.sortHeaders.find(item => item.key === key);
}

function textOf(node) {
  return [node.textContent ?? "", ...(node.children ?? []).map(textOf)].join(" ");
}

function rowNames(nodes) {
  return nodes.rows.children.map(row => row.children[0].children[0].children[0].textContent);
}

function cellByClass(row, className) {
  return row.children.find(cell => cell.className.split(" ").includes(className));
}

test("renders sorted rows with aria-sort, indicators, codes and E 大 targets", () => {
  const { nodes } = setup();
  renderIndexBoard(board, nodes, { key: "target_units", direction: "desc" });
  assert.deepEqual(rowNames(nodes), ["沪深300", "中证医疗", "中债1-3年国开债"]);
  assert.equal(headerOf(nodes, "target_units").th.attrs["aria-sort"], "descending");
  assert.equal(headerOf(nodes, "target_units").mark.textContent, "▼");
  assert.equal(headerOf(nodes, "target_units").button.attrs["aria-label"],
    "E大计划目标（各长赢计划 E 大配置的目标份数合计），当前降序，点击切换为升序");
  assert.equal(headerOf(nodes, "pe_percentile_3y").th.attrs["aria-sort"], "none");
  assert.equal(headerOf(nodes, "pe_percentile_3y").mark.textContent, "⇅");
  assert.equal(headerOf(nodes, "close").label.textContent, "点位");
  assert.equal(headerOf(nodes, "close").button.attrs.title, "最新点位");
  assert.equal(headerOf(nodes, "drawdown_pct").label.textContent, "回撤");
  assert.equal(headerOf(nodes, "from_low_pct").button.attrs["aria-label"],
    "按近5年低点（按距近 5 年低点涨幅排序，越低越接近低点）排序");

  const first = nodes.rows.children[0];
  const nameCell = first.children[0];
  const nameLine = nameCell.children[0];
  assert.equal(nameLine.children[0].textContent, "沪深300");
  const nameMeta = nameCell.children[1];
  assert.equal(nameMeta.children[0].textContent, "000300");
  assert.equal(nameMeta.children[0].className, "index-code");
  assert.equal(nameMeta.children[1].textContent, "2 个计划在跟踪");
  const targetCell = cellByClass(first, "index-target-cell");
  assert.equal(targetCell.children[0].textContent, "16 份");
  const planList = targetCell.children[1];
  assert.equal(planList.className, "index-plan-list");
  assert.deepEqual(planList.children.map(line => line.children.map(child => child.textContent)),
    [["长赢-150", "10 份"], ["长赢-S", "6 份"]]);

  const bond = nodes.rows.children[2];
  const bondMeta = bond.children[0].children[1];
  assert.equal(bondMeta.children[0].className, "index-tracked", "index without code shows no placeholder");
  const bondTarget = cellByClass(bond, "index-target-cell");
  assert.equal(bondTarget.children[0].textContent, "0 份");
  assert.equal(bondTarget.children.length, 1, "zero total hides the per-plan breakdown");
  const lowCell = cellByClass(bond, "index-low-cell");
  assert.equal(textOf(lowCell).trim(), "—");
  assert.equal(lowCell.attrs.title, INDEX_HISTORY_MISSING_TITLE);
  assert.equal(lowCell.attrs["aria-label"], INDEX_HISTORY_MISSING_TITLE);

  // 低点列第一行点位，第二行距低点涨幅；有历史日线时不再整格「—」。
  const hsLow = cellByClass(first, "index-low-cell");
  assert.equal(hsLow.children[0].children[0].textContent, "3,270.50");
  assert.equal(hsLow.children[1].textContent, "距低点 +22.68%");
  assert.equal(cellByClass(first, "index-percentile-cell").children[0].textContent, "48.2%");

  // 窄窗口卡片用 data-label 显示字段名；宽窗口表头仍由 thead 提供。
  assert.deepEqual(first.children.map(cell => cell.dataset.label), [
    undefined, "点位", "日涨跌", "PE(TTM)", "PB", "3年PE百分位",
    "回撤", "区间位置", "低点", "E大目标", "我的持有",
  ]);
  assert.ok(cellByClass(first, "index-pe-percentile"), "PE 百分位有独立类名供卡片布局定位");
  assert.ok(cellByClass(first, "index-range-percentile"), "区间位置有独立类名供卡片布局定位");

  // 有行情的行不加弱化标记。
  assert.ok(!first.classList.contains("index-row-no-quote"));
});

test("keeps the selected sort across refresh and toggles on repeated header clicks", async () => {
  const { nodes, calls, statuses, load } = setup();
  await load();
  assert.deepEqual(calls, ["PlanService.IndexBoard"]);
  assert.deepEqual(rowNames(nodes), ["中证医疗", "沪深300", "中债1-3年国开债"]);
  assert.equal(headerOf(nodes, "pe_percentile_3y").th.attrs["aria-sort"], "ascending");
  assert.equal(headerOf(nodes, "pe_percentile_3y").mark.textContent, "▲");
  assert.equal(nodes.narrowSortKey.value, "pe_percentile_3y");
  assert.equal(nodes.narrowSortDir.textContent, "升序 ▲");

  const closeButton = headerOf(nodes, "close").button;
  closeButton.listeners.click();
  assert.deepEqual(rowNames(nodes), ["中债1-3年国开债", "沪深300", "中证医疗"]);
  assert.equal(headerOf(nodes, "close").th.attrs["aria-sort"], "ascending");
  assert.equal(headerOf(nodes, "close").mark.textContent, "▲");
  assert.equal(nodes.narrowSortKey.value, "close");
  assert.equal(nodes.narrowSortDir.textContent, "升序 ▲");

  closeButton.listeners.click();
  assert.deepEqual(rowNames(nodes), ["中证医疗", "沪深300", "中债1-3年国开债"]);
  assert.equal(headerOf(nodes, "close").th.attrs["aria-sort"], "descending");
  assert.equal(headerOf(nodes, "close").mark.textContent, "▼");
  assert.equal(nodes.narrowSortDir.textContent, "降序 ▼");

  await load();
  assert.equal(calls.length, 2);
  assert.deepEqual(rowNames(nodes), ["中证医疗", "沪深300", "中债1-3年国开债"]);
  assert.equal(headerOf(nodes, "close").th.attrs["aria-sort"], "descending");

  headerOf(nodes, "from_low_pct").button.listeners.click();
  assert.deepEqual(rowNames(nodes), ["沪深300", "中证医疗", "中债1-3年国开债"]);
  assert.equal(headerOf(nodes, "from_low_pct").th.attrs["aria-sort"], "ascending");

  headerOf(nodes, "total_units").button.listeners.click();
  headerOf(nodes, "total_units").button.listeners.click();
  assert.deepEqual(rowNames(nodes), ["沪深300", "中证医疗", "中债1-3年国开债"]);
  assert.equal(headerOf(nodes, "total_units").th.attrs["aria-sort"], "descending");
  assert.deepEqual(statuses, []);
});

test("drives the narrow sort select and direction button with the same sort state", async () => {
  const { nodes, load } = setup();
  await load();
  assert.equal(nodes.narrowSortDir.attrs["aria-label"], "当前升序，点击切换为降序");

  nodes.narrowSortKey.value = "close";
  nodes.narrowSortKey.listeners.change();
  assert.deepEqual(rowNames(nodes), ["中债1-3年国开债", "沪深300", "中证医疗"]);
  assert.equal(headerOf(nodes, "close").th.attrs["aria-sort"], "ascending");
  assert.equal(headerOf(nodes, "pe_percentile_3y").th.attrs["aria-sort"], "none");
  assert.equal(nodes.narrowSortDir.textContent, "升序 ▲");

  nodes.narrowSortDir.listeners.click();
  assert.deepEqual(rowNames(nodes), ["中证医疗", "沪深300", "中债1-3年国开债"]);
  assert.equal(headerOf(nodes, "close").th.attrs["aria-sort"], "descending");
  assert.equal(nodes.narrowSortDir.textContent, "降序 ▼");
  assert.equal(nodes.narrowSortDir.attrs["aria-label"], "当前降序，点击切换为升序");

  // 同列再次触发 change 不翻转方向；换列从升序开始，与点击表头一致。
  nodes.narrowSortKey.listeners.change();
  assert.equal(headerOf(nodes, "close").th.attrs["aria-sort"], "descending");
  nodes.narrowSortKey.value = "name";
  nodes.narrowSortKey.listeners.change();
  assert.deepEqual(rowNames(nodes), ["中债1-3年国开债", "中证医疗", "沪深300"]);
  assert.equal(headerOf(nodes, "name").th.attrs["aria-sort"], "ascending");
  assert.equal(nodes.narrowSortDir.textContent, "升序 ▲");
});

test("weakens a row without any quote but keeps it visible", () => {
  const { nodes } = setup();
  renderIndexBoard({
    as_of: "", sources: [], rows: [{ index_name: "原油", total_units: "0", target_units: "", quote: null, holdings: [] }],
  }, nodes, DEFAULT_SORT);
  assert.equal(nodes.rows.children.length, 1);
  const row = nodes.rows.children[0];
  assert.ok(row.classList.contains("index-row-no-quote"));
  assert.equal(row.children[0].children[0].children[0].textContent, "原油");
  const closeCell = cellByClass(row, "index-close-cell");
  assert.equal(closeCell.textContent, "—");
  assert.equal(closeCell.attrs.title, "暂无数据");
  assert.equal(nodes.unindexed.hidden, true);
});

test("shows the unindexed reconciliation under the table and hides it when empty", () => {
  const { nodes } = setup();
  renderIndexBoard(board, nodes, DEFAULT_SORT);
  assert.equal(nodes.unindexed.hidden, false);
  assert.equal(nodes.unindexedTitle.textContent, "未设指数的品种（3 个）");
  assert.equal(nodes.unindexedTotals.textContent, "E大目标 6 份 · 我的持有 3 份");
  assert.deepEqual(nodes.unindexedPlans.children.map(item => item.textContent),
    ["长赢-150 目标 6 份 / 持有 3 份"]);
  assert.match(nodes.unindexedPlans.children[0].attrs.title, /长赢-150 共 3 个未设指数的品种/);
  assert.equal(nodes.unindexedCompare.textContent,
    "两页合计：E大目标 34 份（上表 28 份 + 未设指数 6 份）；我的持有 24.5 份（上表 21.5 份 + 未设指数 3 份）");
  assert.equal(nodes.rows.children.length, 3, "unindexed funds never enter the sort table");

  renderIndexBoard({ as_of: "", sources: [], rows: [] }, nodes, DEFAULT_SORT);
  assert.equal(nodes.unindexed.hidden, true);
  assert.equal(nodes.unindexedTitle.textContent, "");
  assert.equal(nodes.unindexedPlans.children.length, 0);
});

test("labels a row without any quote and explains missing cells by reason", () => {
  const { nodes } = setup();
  renderIndexBoard({
    as_of: "2026-12-15", sources: ["妙想（虚构）"],
    rows: [
      {
        index_name: "标普500", total_units: "0", target_units: "1",
        quote: { close: 6984.58, change_pct: -1.15, pe_ttm: 22.29, pb: 4.95 },
        holdings: [{ plan_account_id: "a", plan_name: "长赢-150", target_units: "1", total_units: "0" }],
      },
      {
        index_name: "中债7-10年国开债", total_units: "0", target_units: "2",
        quote: null,
        holdings: [{ plan_account_id: "a", plan_name: "长赢-150", target_units: "2", total_units: "0" }],
      },
    ],
  }, nodes, DEFAULT_SORT);
  assert.equal(nodes.meta.textContent, "数据来源：妙想（虚构） · 截至 2026-12-15 · 1 个暂无行情");

  const rowByName = name => nodes.rows.children.find(row => row.children[0].children[0].children[0].textContent === name);
  const sp500 = rowByName("标普500");
  const bond = rowByName("中债7-10年国开债");
  assert.ok(!sp500.classList.contains("index-row-no-quote"));
  assert.equal(sp500.children[0].children[1].children[0].className, "index-tracked",
    "a quoted row keeps only the tracked count in its meta line");
  const pePercentile = sp500.children[5];
  assert.equal(pePercentile.textContent, "—");
  assert.equal(pePercentile.attrs.title, INDEX_FIELD_MISSING_TITLE);
  assert.equal(pePercentile.attrs["aria-label"], INDEX_FIELD_MISSING_TITLE);
  assert.equal(sp500.children[7].attrs.title, INDEX_HISTORY_MISSING_TITLE);
  assert.equal(sp500.children[8].attrs.title, INDEX_HISTORY_MISSING_TITLE);

  assert.ok(bond.classList.contains("index-row-no-quote"));
  const bondMeta = bond.children[0].children[1];
  const tag = bondMeta.children[0];
  assert.equal(tag.className, "index-no-quote-tag");
  assert.equal(tag.textContent, "暂无行情");
  assert.equal(tag.attrs.title, INDEX_NO_QUOTE_TITLE);
  assert.equal(tag.attrs["aria-label"], INDEX_NO_QUOTE_TITLE);
  assert.equal(bond.children[1].attrs.title, "暂无数据");
  assert.equal(bond.children[1].attrs["aria-label"], "暂无数据");
});

test("renders empty state and keeps header state", () => {
  const { nodes } = setup();
  renderIndexBoard({ as_of: "", sources: [], rows: [] }, nodes, { key: "total_units", direction: "asc" });
  assert.equal(nodes.empty.hidden, false);
  assert.equal(nodes.body.hidden, true);
  assert.equal(nodes.rows.children.length, 0);
  assert.match(nodes.emptyTitle.textContent, /跟踪指数/);
  assert.equal(headerOf(nodes, "total_units").th.attrs["aria-sort"], "ascending");
});
