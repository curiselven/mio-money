import assert from "node:assert/strict";
import test from "node:test";
import { itemPnl, accountPnl, quantityLabel } from "./holdings_pnl.mjs";

// 防止把有成本的盈利持仓算成未填成本。
test("盈利持仓返回正浮动盈亏和收益率", () => {
  const pnl = itemPnl({ market_value_cents: 120000, cost_cents: 100000 });
  assert.deepEqual(pnl, { hasCost: true, marketCents: 120000, costCents: 100000, pnlCents: 20000, percent: 20 });
});

// 防止亏损被取成绝对值或丢失负号。
test("亏损持仓返回负浮动盈亏和负收益率", () => {
  const pnl = itemPnl({ market_value_cents: 80000, cost_cents: 100000 });
  assert.equal(pnl.pnlCents, -20000);
  assert.equal(pnl.percent, -20);
});

// 防止成本为零时显示无穷大或把持仓当成没有成本。
test("成本为零显示金额但不显示收益率", () => {
  const pnl = itemPnl({ market_value_cents: 50000, cost_cents: 0 });
  assert.equal(pnl.hasCost, true);
  assert.equal(pnl.costCents, 0);
  assert.equal(pnl.pnlCents, 50000);
  assert.equal(pnl.percent, null);
});

// 防止 omitempty 去掉的 cost_cents 被当成 0 或抛出异常。
test("缺少成本或显式 null 都表示没有成本", () => {
  for (const item of [{ market_value_cents: 50000 }, { market_value_cents: 50000, cost_cents: null }]) {
    const pnl = itemPnl(item);
    assert.equal(pnl.hasCost, false);
    assert.equal(pnl.marketCents, 50000);
    assert.equal(pnl.costCents, null);
    assert.equal(pnl.pnlCents, null);
    assert.equal(pnl.percent, null);
  }
});

// 防止汇总把未填成本的持仓市值混进成本口径，或漏报缺成本数量。
test("账户汇总只计有成本的持仓并报告缺失数量", () => {
  const items = [
    { market_value_cents: 120000, cost_cents: 100000 },
    { market_value_cents: 80000, cost_cents: 100000 },
    { market_value_cents: 50000 },
  ];
  const total = accountPnl(items);
  assert.deepEqual(total, {
    marketCents: 200000,
    costCents: 200000,
    pnlCents: 0,
    percent: 0,
    counted: 2,
    missing: 1,
  });
});

// 防止全部缺成本时汇总显示 0 收益率而不是没有收益率。
test("全部缺成本的账户只报告缺失数量", () => {
  const total = accountPnl([{ market_value_cents: 30000 }, { market_value_cents: 40000, cost_cents: null }]);
  assert.equal(total.counted, 0);
  assert.equal(total.missing, 2);
  assert.equal(total.pnlCents, 0);
  assert.equal(total.percent, null);
});

// 防止成本合计为零时账户收益率变成无穷大。
test("成本合计为零时账户不显示收益率", () => {
  const total = accountPnl([
    { market_value_cents: 30000, cost_cents: 0 },
    { market_value_cents: 20000, cost_cents: 0 },
  ]);
  assert.equal(total.counted, 2);
  assert.equal(total.costCents, 0);
  assert.equal(total.pnlCents, 50000);
  assert.equal(total.percent, null);
});

// 防止空账户或没有 items 的账户抛错。
test("空账户汇总为零且没有收益率", () => {
  assert.deepEqual(accountPnl(), { marketCents: 0, costCents: 0, pnlCents: 0, percent: null, counted: 0, missing: 0 });
  assert.deepEqual(accountPnl([]), { marketCents: 0, costCents: 0, pnlCents: 0, percent: null, counted: 0, missing: 0 });
});

// 防止份额经过浮点转换丢精度，或长整数看起来难读。
test("份额按千位分组且保留存储的小数位", () => {
  assert.equal(quantityLabel("4200"), "4,200 份");
  assert.equal(quantityLabel("32000.50"), "32,000.50 份");
  assert.equal(quantityLabel("1000000"), "1,000,000 份");
  assert.equal(quantityLabel(""), "");
});

console.log("holdings_pnl: ok");
