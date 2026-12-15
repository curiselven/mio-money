import assert from "node:assert/strict";
import test from "node:test";
import { changeAccountRows, periodText, quantityText, statusLabel, topMovers } from "./change_explain.mjs";

// 防止未知状态漏字或把内部英文状态直接显示给用户。
test("状态显示中文标签并保留未知状态", () => {
  assert.equal(statusLabel("priced"), "份额+价格");
  assert.equal(statusLabel("new"), "新增");
  assert.equal(statusLabel("cleared"), "清仓");
  assert.equal(statusLabel("unpriced"), "无法拆分");
  assert.equal(statusLabel("other"), "other");
  assert.equal(statusLabel(""), "");
  assert.equal(statusLabel(), "");
});

// 防止日期缺失时拼出空箭头，或把区间写反。
test("期间文字使用前后两个日期", () => {
  assert.equal(periodText({ from: "2026-09-18", to: "2026-10-18" }), "2026-09-18 至 2026-10-18");
  assert.equal(periodText({ from: "2026-09-18" }), "");
  assert.equal(periodText(), "");
});

// 防止新增或清仓持仓显示成「→」或空字符串。
test("份额显示前后变化并降级为单边或占位", () => {
  assert.equal(quantityText({ from_quantity: "100", to_quantity: "110" }), "100 → 110");
  assert.equal(quantityText({ to_quantity: "2" }), "2");
  assert.equal(quantityText({ from_quantity: "5" }), "5");
  assert.equal(quantityText({ from_quantity: "", to_quantity: "" }), "—");
  assert.equal(quantityText(), "—");
});

// 防止弹窗用错字段名，或把没有估算的持仓显示成 0。
test("账户和持仓行映射为弹窗字段", () => {
  const rows = changeAccountRows({
    accounts: [
      {
        account_id: "acc_cash",
        name: "示例现金",
        type: "cash",
        change_cents: 30000,
        cash_change_cents: 20000,
        holdings_change_cents: 10000,
        items: [
          {
            name: "虚构宽基ETF",
            code: "510001",
            from_quantity: "100",
            to_quantity: "110",
            change_cents: 20000,
            estimated_flow_cents: 20000,
            estimated_price_effect_cents: 0,
            status: "priced",
          },
          { name: "虚构标的", change_cents: 2000, status: "unpriced" },
        ],
      },
    ],
  });
  assert.equal(rows.length, 1);
  assert.deepEqual(rows[0], {
    accountId: "acc_cash",
    name: "示例现金",
    type: "cash",
    changeCents: 30000,
    changeClass: "rise",
    cashChangeCents: 20000,
    holdingsChangeCents: 10000,
    items: [
      {
        name: "虚构宽基ETF",
        code: "510001",
        quantity: "100 → 110",
        changeCents: 20000,
        changeClass: "rise",
        flowCents: 20000,
        priceEffectCents: 0,
        status: "priced",
        statusLabel: "份额+价格",
      },
      {
        name: "虚构标的",
        code: "",
        quantity: "—",
        changeCents: 2000,
        changeClass: "rise",
        flowCents: null,
        priceEffectCents: null,
        status: "unpriced",
        statusLabel: "无法拆分",
      },
    ],
  });
});

// 防止空解释抛错或返回未定义。
test("空解释返回空账户列表", () => {
  assert.deepEqual(changeAccountRows(), []);
  assert.deepEqual(changeAccountRows({ accounts: [] }), []);
});

// 防止主要变动按正负号排序而不是按绝对金额，或把零变动列进来。
test("主要变动按绝对金额取前几名并跳过零变动", () => {
  const explanation = {
    accounts: [
      { name: "小跌", change_cents: -50000 },
      { name: "大涨", change_cents: 120000 },
      { name: "不动", change_cents: 0 },
      { name: "中涨", change_cents: 80000 },
      { name: "微涨", change_cents: 1000 },
    ],
  };
  assert.deepEqual(topMovers(explanation, 3), [
    { name: "大涨", changeCents: 120000 },
    { name: "中涨", changeCents: 80000 },
    { name: "小跌", changeCents: -50000 },
  ]);
  assert.deepEqual(topMovers({ accounts: [] }), []);
});

// 防止同额时顺序不稳定，导致每次打开弹窗的主要变动不同。
test("同额主要变动按名称排序", () => {
  assert.deepEqual(topMovers({
    accounts: [
      { name: "同额B", change_cents: 10000 },
      { name: "同额A", change_cents: 10000 },
    ],
  }), [
    { name: "同额A", changeCents: 10000 },
    { name: "同额B", changeCents: 10000 },
  ]);
});

console.log("change_explain: ok");
