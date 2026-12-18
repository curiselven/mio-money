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
      onboarded: Boolean(account.onboarded),
      items: (account.items || []).map(itemRow),
    };
  });
}

// Overview headline. When the backend supplies a comparable change, use it as
// the headline and keep new-account onboarding as a separate note, so a
// backfilled account never reads as growth.
export function netChangeSummary(overview = {}) {
  if (overview.change_cents == null) return null;
  const comparable = overview.comparable_change_cents ?? null;
  if (comparable != null) {
    return {
      cents: comparable,
      percent: overview.comparable_change_percent ?? null,
      onboardingCents: overview.onboarding_cents ?? 0,
      comparable: true,
    };
  }
  return {
    cents: overview.change_cents,
    percent: overview.change_percent ?? null,
    onboardingCents: 0,
    comparable: false,
  };
}

// Dates offered by the change dialog selectors, oldest first.
export function historyDates(points = []) {
  return [...new Set((points || []).map((point) => point.as_of).filter(Boolean))];
}

export function defaultChangeRange(points = []) {
  const dates = historyDates(points);
  if (dates.length < 2) return null;
  return { from: dates[dates.length - 2], to: dates[dates.length - 1] };
}

// Keep from strictly before to after either selector changes.
export function normalizeChangeRange(dates = [], from, to) {
  const list = [...new Set((dates || []).filter(Boolean))];
  if (list.length < 2) return null;
  let f = list.includes(from) ? from : list[list.length - 2];
  let t = list.includes(to) ? to : list[list.length - 1];
  if (f >= t) {
    const index = list.indexOf(t);
    if (index > 0) {
      f = list[index - 1];
    } else {
      f = list[0];
      t = list[1];
    }
  }
  return { from: f, to: t };
}

// New-account note for the dialog; null when the range has no onboarding.
export function onboardingExplanation(explanation = {}) {
  const cents = explanation.onboarding_cents ?? 0;
  if (!cents) return null;
  return {
    cents,
    comparableCents: explanation.comparable_change_cents ?? (explanation.change_cents ?? 0) - cents,
  };
}

// Points after the first that carry new-account onboarding, for the chart
// marker and tooltip. The first point is the baseline, not a jump.
export function onboardingPoints(points = []) {
  return (points || []).slice(1).filter((point) => (point.onboarding_cents ?? 0) !== 0);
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
