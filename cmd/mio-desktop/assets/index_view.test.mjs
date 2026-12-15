import assert from "node:assert/strict";
import test from "node:test";

import { bindIndexBoard, renderIndexBoard } from "./index_view.mjs";

function element(tag = "div") {
  const classes = new Set();
  const attrs = {};
  return {
    tag,
    children: [],
    listeners: {},
    className: "",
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
  return { key, th: element("th"), button: element("button"), mark: element("span") };
}

const board = {
  as_of: "2026-10-18",
  sources: ["妙想（虚构）"],
  rows: [
    {
      index_name: "沪深300", index_code: "000300", total_units: "12.5", target_units: "16",
      quote: { close: 4012.34, change_pct: 0.62, pe_ttm: 12.6, pb: 1.35, pe_percentile_3y: 48.2 },
      history_stats: { full_5y: true, low_5y: 3270.5, drawdown_pct: -18.4, range_position_pct: 45.1, from_low_pct: 22.68 },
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
};

function setup() {
  const nodes = {
    meta: element("span"),
    empty: element("div"),
    emptyTitle: element("strong"),
    emptyHint: element("span"),
    body: element("div"),
    rows: element("tbody"),
    sortHeaders: [
      header("name"), header("close"), header("change_pct"), header("drawdown_pct"),
      header("range_position_pct"), header("from_low_pct"), header("pe_ttm"), header("pb"),
      header("pe_percentile_3y"), header("target_units"), header("total_units"),
    ],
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
    "E大计划目标，当前降序，点击切换为升序");
  assert.equal(headerOf(nodes, "pe_percentile_3y").th.attrs["aria-sort"], "none");
  assert.equal(headerOf(nodes, "pe_percentile_3y").mark.textContent, "⇅");
  assert.equal(headerOf(nodes, "from_low_pct").button.attrs["aria-label"],
    "按近5年低点（按距近 5 年低点涨幅排序，越低越接近低点）排序");

  const first = nodes.rows.children[0];
  const nameCell = first.children[0];
  const nameLine = nameCell.children[0];
  assert.equal(nameLine.children[0].textContent, "沪深300");
  assert.equal(nameLine.children[1].textContent, "000300");
  assert.equal(nameLine.children[1].className, "index-code");
  const targetCell = cellByClass(first, "index-target-cell");
  assert.equal(targetCell.children[0].textContent, "16 份");
  assert.equal(targetCell.children[1].textContent, "长赢-150 10 份 · 长赢-S 6 份");

  const bond = nodes.rows.children[2];
  const bondNameLine = bond.children[0].children[0];
  assert.equal(bondNameLine.children.length, 1, "index without code shows no placeholder");
  const bondTarget = cellByClass(bond, "index-target-cell");
  assert.equal(bondTarget.children[0].textContent, "0 份");
  assert.equal(bondTarget.children.length, 1);
  assert.equal(textOf(cellByClass(bond, "index-low-cell")), "暂无数据");
});

test("keeps the selected sort across refresh and toggles on repeated header clicks", async () => {
  const { nodes, calls, statuses, load } = setup();
  await load();
  assert.deepEqual(calls, ["PlanService.IndexBoard"]);
  assert.deepEqual(rowNames(nodes), ["中证医疗", "沪深300", "中债1-3年国开债"]);
  assert.equal(headerOf(nodes, "pe_percentile_3y").th.attrs["aria-sort"], "ascending");
  assert.equal(headerOf(nodes, "pe_percentile_3y").mark.textContent, "▲");

  const closeButton = headerOf(nodes, "close").button;
  closeButton.listeners.click();
  assert.deepEqual(rowNames(nodes), ["中债1-3年国开债", "沪深300", "中证医疗"]);
  assert.equal(headerOf(nodes, "close").th.attrs["aria-sort"], "ascending");
  assert.equal(headerOf(nodes, "close").mark.textContent, "▲");

  closeButton.listeners.click();
  assert.deepEqual(rowNames(nodes), ["中证医疗", "沪深300", "中债1-3年国开债"]);
  assert.equal(headerOf(nodes, "close").th.attrs["aria-sort"], "descending");
  assert.equal(headerOf(nodes, "close").mark.textContent, "▼");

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

test("renders empty state and keeps header state", () => {
  const { nodes } = setup();
  renderIndexBoard({ as_of: "", sources: [], rows: [] }, nodes, { key: "total_units", direction: "asc" });
  assert.equal(nodes.empty.hidden, false);
  assert.equal(nodes.body.hidden, true);
  assert.equal(nodes.rows.children.length, 0);
  assert.match(nodes.emptyTitle.textContent, /跟踪指数/);
  assert.equal(headerOf(nodes, "total_units").th.attrs["aria-sort"], "ascending");
});
