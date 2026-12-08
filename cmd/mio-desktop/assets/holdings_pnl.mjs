export function quantityLabel(quantity) {
  if (!quantity) return "";
  const [whole, fraction] = String(quantity).split(".");
  const grouped = whole.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  return `${fraction == null ? grouped : `${grouped}.${fraction}`} 份`;
}

// 浮动盈亏 = 市值 - 成本。成本可选：null 或缺失都表示没有成本。
export function itemPnl(item = {}) {
  const hasCost = item.cost_cents != null;
  const marketCents = item.market_value_cents ?? 0;
  const costCents = hasCost ? item.cost_cents : null;
  const pnlCents = hasCost ? marketCents - costCents : null;
  const percent = hasCost && costCents > 0 ? (pnlCents / costCents) * 100 : null;
  return { hasCost, marketCents, costCents, pnlCents, percent };
}

// 账户汇总只计有成本的持仓；未填成本的数量单独报告。
export function accountPnl(items = []) {
  let marketCents = 0;
  let costCents = 0;
  let pnlCents = 0;
  let counted = 0;
  let missing = 0;
  for (const item of items) {
    const pnl = itemPnl(item);
    if (!pnl.hasCost) {
      missing += 1;
      continue;
    }
    counted += 1;
    marketCents += pnl.marketCents;
    costCents += pnl.costCents;
    pnlCents += pnl.pnlCents;
  }
  const percent = counted > 0 && costCents > 0 ? (pnlCents / costCents) * 100 : null;
  return { marketCents, costCents, pnlCents, percent, counted, missing };
}
