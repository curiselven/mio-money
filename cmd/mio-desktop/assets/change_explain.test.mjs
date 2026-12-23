import assert from "node:assert/strict";
import test from "node:test";
import { changeAccountRows, periodText, quantityText, statusLabel, topMovers, netChangeSummary, historyDates, defaultChangeRange, normalizeChangeRange, onboardingExplanation, onboardingPoints, transferPoints, explanationTotals, transferCents, transferDirection } from "./change_explain.mjs";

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
    transferCents: 0,
    marketChangeCents: 30000,
    onboarded: false,
    items: [
      {
        name: "虚构宽基ETF",
        code: "510001",
        quantity: "100 → 110",
        changeCents: 20000,
        changeClass: "rise",
        flowCents: 20000,
        priceEffectCents: 0,
        transferCents: 0,
        marketChangeCents: 20000,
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
        transferCents: 0,
        marketChangeCents: 2000,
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

// 防止新账户入账被当成当天主要变动，或转入抵掉涨跌后仍占前排。
test("主要变动排除新账户入账并只算涨跌（不含转入）", () => {
  assert.deepEqual(topMovers({
    accounts: [
      { name: "新账户", change_cents: 900000, onboarded: true },
      { name: "转入账户", change_cents: 500000, market_change_cents: 0 },
      { name: "真实涨", change_cents: 30000, market_change_cents: 30000 },
      { name: "真实跌", change_cents: -10000, market_change_cents: -10000 },
    ],
  }, 3), [
    { name: "真实涨", changeCents: 30000 },
    { name: "真实跌", changeCents: -10000 },
  ]);
});

console.log("change_explain: ok");

// 防止补录新账户的金额继续出现在总览涨幅里，或把转入算成当天涨跌。
test("总览标题用涨跌（不含转入）并单列转入和新账户入账", () => {
  // 涨跌优先取 market_change_cents，转入和新账户入账各自单列。
  assert.deepEqual(netChangeSummary({
    change_cents: 530000, change_percent: 5.3,
    comparable_change_cents: 30000, comparable_change_percent: 0.3,
    market_change_cents: 0, market_change_percent: 0,
    transfer_cents: 500000, onboarding_cents: 0,
  }), {
    cents: 0, percent: 0, transferCents: 500000, onboardingCents: 0, basis: "market",
  });
  // 只有同口径时退回同口径，但仍然单列转入。
  assert.deepEqual(netChangeSummary({
    change_cents: 510000, change_percent: 510,
    comparable_change_cents: 10000, comparable_change_percent: 10,
    transfer_cents: 500000, onboarding_cents: 500000,
  }), {
    cents: 10000, percent: 10, transferCents: 500000, onboardingCents: 500000, basis: "comparable",
  });
  // 只有原始变化时直接用它，不能编造涨跌。
  assert.deepEqual(netChangeSummary({ change_cents: 24000, change_percent: 1.94 }), {
    cents: 24000, percent: 1.94, transferCents: 0, onboardingCents: 0, basis: "change",
  });
  assert.equal(netChangeSummary({}), null);
});

// 防止变化解释弹窗的日期下拉乱序、默认值不是最新两点或起止日期相同。
test("变化区间下拉按历史日期升序并默认最新两点", () => {
  const points = [
    { as_of: "2026-01-01" }, { as_of: "2026-02-01" }, { as_of: "2026-03-01" }, { as_of: "2026-03-01" },
  ];
  assert.deepEqual(historyDates(points), ["2026-01-01", "2026-02-01", "2026-03-01"]);
  assert.deepEqual(defaultChangeRange(points), { from: "2026-02-01", to: "2026-03-01" });
  assert.equal(defaultChangeRange([{ as_of: "2026-01-01" }]), null);
  assert.deepEqual(normalizeChangeRange(["2026-01-01", "2026-02-01", "2026-03-01"], "2026-02-01", "2026-01-01"), {
    from: "2026-01-01", to: "2026-02-01",
  });
  assert.deepEqual(normalizeChangeRange(["2026-01-01", "2026-02-01", "2026-03-01"], "2026-03-01", "2026-03-01"), {
    from: "2026-02-01", to: "2026-03-01",
  });
});

// 防止区间内有新账户入账时弹窗不注明，或图表标注漏点。
test("变化解释和走势点标出新账户入账", () => {
  assert.deepEqual(onboardingExplanation({ change_cents: 510000, onboarding_cents: 500000, comparable_change_cents: 10000 }), {
    cents: 500000, comparableCents: 10000,
  });
  assert.equal(onboardingExplanation({ change_cents: 24000 }), null);
  const points = [
    { as_of: "2026-12-01", value_cents: 100, onboarding_cents: 100 },
    { as_of: "2026-12-02", value_cents: 200 },
    { as_of: "2026-12-15", value_cents: 300, onboarding_cents: 120 },
  ];
  assert.deepEqual(onboardingPoints(points).map((point) => point.as_of), ["2026-12-15"]);
});
