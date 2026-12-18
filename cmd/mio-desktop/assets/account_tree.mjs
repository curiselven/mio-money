export function showLoanAction(account) {
  return account.type === "liability" && (account.classification !== "credit_card" || Boolean(account.loan));
}

export function accountRows(accounts, expanded) {
  const ids = new Set(accounts.map((account) => account.account_id));
  const children = new Map();
  for (const account of accounts) {
    if (!account.parent_id) continue;
    if (!children.has(account.parent_id)) children.set(account.parent_id, []);
    children.get(account.parent_id).push(account);
  }
  const rows = new Map();
  for (const account of accounts) {
    const kids = children.get(account.account_id) || [];
    const parentId = account.parent_id || "";
    const root = !parentId || !ids.has(parentId);
    const hasChildren = Boolean(account.has_children || kids.length);
    const hasDetails = Boolean((account.items || []).length) || account.cash_cents != null || Boolean(account.loan);
    const asOf = [account.as_of, ...kids.map((child) => child.as_of)]
      .filter(Boolean)
      .reduce((latest, date) => (date > latest ? date : latest), "");
    rows.set(account.account_id, {
      parentId,
      children: kids,
      root,
      totalCents: account.value_cents + kids.reduce((sum, child) => sum + child.value_cents, 0),
      totalShare: account.share_percent + kids.reduce((sum, child) => sum + child.share_percent, 0),
      totalAsOf: asOf,
      hasChildren,
      expandable: hasChildren || hasDetails,
      visible: root || expanded.has(parentId),
      detailVisible: expanded.has(account.account_id) && (root || expanded.has(parentId)),
    });
  }
  return rows;
}

export function allocationTotals(accounts) {
  const rows = accountRows(accounts, new Set());
  const totals = new Map();
  for (const account of accounts) {
    const info = rows.get(account.account_id);
    if (!info.root || account.excluded || account.type === "liability" || info.totalCents <= 0) continue;
    totals.set(account.type, (totals.get(account.type) || 0) + info.totalCents);
  }
  return totals;
}

// OverviewService supplies roots in descending tree value, then name order.
function orderedAccounts(accounts, saved = []) {
  if (!saved.length) return accounts;
  const ranks = new Map(saved.map((id, index) => [id, index]));
  return [...accounts].sort((a, b) => {
    const left = ranks.get(a.account_id) ?? Infinity;
    const right = ranks.get(b.account_id) ?? Infinity;
    if (left !== right) return left - right;
    return a.created_at_micros - b.created_at_micros;
  });
}

const groupNames = { cash: "现金", investment: "投资", other: "其他资产", liability: "负债" };

// Move to the target's index. A null result leaves the saved order untouched.
export function movedAccountOrder(accounts, sourceID, targetID) {
  const order = accounts.map(account => account.account_id);
  const from = order.indexOf(sourceID);
  const to = order.indexOf(targetID);
  if (from < 0 || to < 0 || from === to) return null;
  order.splice(from, 1);
  order.splice(to, 0, sourceID);
  return order;
}

export function accountGroupID(type) {
  return ["fund", "mixed", "stock"].includes(type) ? "investment" : type;
}

// Account rows the overview hides when "隐藏 0 元账户" is on. A root is hidden
// only when it and every child are 0, so a zero parent never hides real
// holdings; a child is hidden when its own value is 0. Hidden rows contribute
// nothing to subtotals, so totals keep their meaning.
export function hiddenZeroAccounts(accounts, rows) {
  const hidden = new Set();
  for (const account of accounts) {
    const info = rows.get(account.account_id);
    if (!info) continue;
    if (info.root) {
      const children = info.children || [];
      const childrenZero = children.every((child) => (rows.get(child.account_id)?.totalCents ?? child.value_cents) === 0);
      if (account.value_cents === 0 && info.totalCents === 0 && childrenZero) {
        hidden.add(account.account_id);
        for (const child of children) hidden.add(child.account_id);
      }
    } else if (account.value_cents === 0) {
      hidden.add(account.account_id);
    }
  }
  return hidden;
}

export function accountGroups(accounts, rows, layout, archivedRoots = []) {
  const groups = new Map(Object.entries(groupNames).map(([id, name]) =>
    [id, { id, name, accounts: [], archived: [], subtotal: 0 }]));
  for (const account of accounts) {
    const info = rows.get(account.account_id);
    if (!info.root || account.archived) continue;
    const group = groups.get(accountGroupID(account.type));
    group.accounts.push(account);
    if (!account.excluded) {
      group.subtotal += account.value_cents;
      for (const child of info.children) {
        if (!child.archived && !child.excluded) group.subtotal += child.value_cents;
      }
    }
  }
  for (const item of archivedRoots) groups.get(accountGroupID(item.type)).archived.push(item);
  const visible = [...groups.values()].filter(group => group.accounts.length || group.archived.length);
  if (layout.mode === "manual") {
    for (const group of visible) group.accounts = orderedAccounts(group.accounts, layout.order?.[group.id]);
  }
  return visible;
}
