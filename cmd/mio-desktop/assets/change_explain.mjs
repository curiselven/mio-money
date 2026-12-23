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

// 手填「转入/转出」：正数转入本账户，负数转出，留空表示没记。金额以元为单位、
// 最多两位小数。正负号由用户填写，不像现金余额那样只填绝对值。
export function transferCents(text) {
  const raw = String(text ?? "").trim();
  if (!raw) return null;
  const match = /^([+-]?)(\d+)(?:\.(\d{1,2}))?$/.exec(raw);
  if (!match) throw new Error("转入/转出须为数字，最多两位小数，转出可填负号");
  const cents = Number(match[2] + (match[3] || "").padEnd(2, "0"));
  if (!Number.isSafeInteger(cents)) throw new Error("转入/转出金额过大");
  return match[1] === "-" ? -cents : cents;
}

// 转账方向只决定措辞，金额格式由页面统一处理。
export function transferDirection(cents = 0) {
  if (cents > 0) return "转入";
  if (cents < 0) return "转出";
  return "";
}

function itemRow(item = {}) {
  const changeCents = item.change_cents ?? 0;
  const transferCents = item.transfer_cents ?? 0;
  return {
    name: item.name,
    code: item.code || "",
    quantity: quantityText(item),
    changeCents,
    changeClass: directionClass(changeCents),
    flowCents: item.estimated_flow_cents ?? null,
    priceEffectCents: item.estimated_price_effect_cents ?? null,
    transferCents,
    marketChangeCents: item.market_change_cents ?? changeCents,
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
      transferCents: account.transfer_cents ?? 0,
      marketChangeCents: account.market_change_cents ?? changeCents,
      onboarded: Boolean(account.onboarded),
      items: (account.items || []).map(itemRow),
    };
  });
}

// 弹窗顶部三段口径：总变化、转入/转出、涨跌（不含转入/转出）。
export function explanationTotals(explanation = {}) {
  const changeCents = explanation.change_cents ?? 0;
  const transferCents = explanation.transfer_cents ?? 0;
  return {
    changeCents,
    transferCents,
    marketChangeCents: explanation.market_change_cents ?? changeCents - transferCents,
  };
}

// Overview headline. The headline is the market move: money moved in or out is
// reported next to it, never inside it, so a transfer never reads as growth.
// New-account onboarding stays a separate note for the same reason.
export function netChangeSummary(overview = {}) {
  if (overview.change_cents == null) return null;
  const transferCents = overview.transfer_cents ?? 0;
  const market = overview.market_change_cents ?? null;
  const comparable = overview.comparable_change_cents ?? null;
  if (market != null) {
    return {
      cents: market,
      percent: overview.market_change_percent ?? null,
      transferCents,
      onboardingCents: overview.onboarding_cents ?? 0,
      basis: "market",
    };
  }
  if (comparable != null) {
    return {
      cents: comparable,
      percent: overview.comparable_change_percent ?? null,
      transferCents,
      onboardingCents: overview.onboarding_cents ?? 0,
      basis: "comparable",
    };
  }
  return {
    cents: overview.change_cents,
    percent: overview.change_percent ?? null,
    transferCents,
    onboardingCents: 0,
    basis: "change",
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

// Points after the first that recorded a 转入/转出, for the chart note.
export function transferPoints(points = []) {
  return (points || []).slice(1).filter((point) => (point.transfer_cents ?? 0) !== 0);
}

// The accounts whose market move is largest in absolute terms, biggest first.
// Transfers are excluded, so a paired deposit and withdrawal never shows up as
// the day's biggest mover.
export function topMovers(explanation = {}, limit = 3) {
  return (explanation.accounts || [])
    // An onboarded account's whole value is new-account money, not movement.
    .filter((account) => !account.onboarded)
    .map((account) => ({
      name: account.name,
      marketChangeCents: account.market_change_cents ?? account.change_cents ?? 0,
    }))
    .filter((account) => account.marketChangeCents !== 0)
    .sort((left, right) => {
      const byChange = Math.abs(right.marketChangeCents) - Math.abs(left.marketChangeCents);
      if (byChange !== 0) return byChange;
      const leftName = String(left.name || "");
      const rightName = String(right.name || "");
      return leftName < rightName ? -1 : leftName > rightName ? 1 : 0;
    })
    .slice(0, limit)
    .map((account) => ({ name: account.name, changeCents: account.marketChangeCents }));
}
