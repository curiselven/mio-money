import { directionClass } from "./direction.mjs";

const statusLabels = { priced: "份额+价格", new: "新增", cleared: "清仓", unpriced: "无法拆分" };

export function statusLabel(status) {
  return statusLabels[status] || status || "";
}

export function periodText(explanation = {}) {
  if (!explanation.from || !explanation.to) return "";
  return `${explanation.from} 至 ${explanation.to}`;
}

export function quantityText(line = {}) {
  const from = line.from_quantity || "";
  const to = line.to_quantity || "";
  if (from && to) return `${from} → ${to}`;
  return to || from || "—";
}

function itemRow(item = {}) {
  const changeCents = item.change_cents ?? 0;
  return {
    name: item.name,
    code: item.code || "",
    quantity: quantityText(item),
    changeCents,
    changeClass: directionClass(changeCents),
    flowCents: item.estimated_flow_cents ?? null,
    priceEffectCents: item.estimated_price_effect_cents ?? null,
    status: item.status,
    statusLabel: statusLabel(item.status),
  };
}

// Server order is already absolute-change descending; keep it and only map
// snake_case fields into the names the dialog uses.
export function changeAccountRows(explanation = {}) {
  return (explanation.accounts || []).map((account) => {
    const changeCents = account.change_cents ?? 0;
    return {
      accountId: account.account_id,
      name: account.name,
      type: account.type,
      changeCents,
      changeClass: directionClass(changeCents),
      cashChangeCents: account.cash_change_cents ?? 0,
      holdingsChangeCents: account.holdings_change_cents ?? 0,
      items: (account.items || []).map(itemRow),
    };
  });
}

// The accounts with the largest absolute movement, biggest first.
export function topMovers(explanation = {}, limit = 3) {
  return (explanation.accounts || [])
    .filter((account) => (account.change_cents ?? 0) !== 0)
    .sort((left, right) => {
      const byChange = Math.abs(right.change_cents) - Math.abs(left.change_cents);
      if (byChange !== 0) return byChange;
      const leftName = String(left.name || "");
      const rightName = String(right.name || "");
      return leftName < rightName ? -1 : leftName > rightName ? 1 : 0;
    })
    .slice(0, limit)
    .map((account) => ({ name: account.name, changeCents: account.change_cents ?? 0 }));
}
