// Default matches domain.DefaultStaleAfterDays; the overview also sends its
// own stale_after_days, so the two must stay in step.
export const DEFAULT_STALE_AFTER_DAYS = 14;

// Calendar-date helpers for the overview staleness badge. Dates are parsed
// from YYYY-MM-DD into local midnight, never through a UTC offset.
function parseDate(value) {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value || "");
  if (!match) return null;
  const year = Number(match[1]);
  const month = Number(match[2]) - 1;
  const day = Number(match[3]);
  const date = new Date(year, month, day);
  if (date.getFullYear() !== year || date.getMonth() !== month || date.getDate() !== day) {
    return null;
  }
  return date;
}

export function daysBetween(asOf, today) {
  const from = parseDate(asOf);
  const to = parseDate(today);
  if (!from || !to) return null;
  return Math.round((to.getTime() - from.getTime()) / 86400000);
}

export function staleStatus(asOf, today, threshold) {
  const days = daysBetween(asOf, today);
  if (days == null) return "missing";
  return days > threshold ? "stale" : "fresh";
}

// Rows comes from accountRows in account_tree.mjs: a root's totalAsOf is the
// latest date in its whole tree, so a stale child alone does not stale the root.
export function staleAccounts(accounts, rows, today, threshold) {
  const statuses = new Map();
  let count = 0;
  for (const account of accounts) {
    const info = rows.get(account.account_id);
    const asOf = info?.root ? info.totalAsOf : account.as_of;
    const status = staleStatus(asOf, today, threshold);
    statuses.set(account.account_id, status);
    if (status === "stale" && info?.root) count += 1;
  }
  return { count, statuses };
}
