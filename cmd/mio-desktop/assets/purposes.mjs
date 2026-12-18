export function yuanToCents(text) {
  const match = /^(\d+)(?:\.(\d{1,2}))?$/.exec(String(text).trim());
  if (!match) return null;
  const cents = Number(match[1] + (match[2] || "").padEnd(2, "0"));
  return Number.isSafeInteger(cents) ? cents : null;
}

export function purposeDefinition(id, name, target) {
  name = name.trim();
  if (!name) throw new Error("请输入用途名称");
  const input = id ? { action: "update", purpose_id: id, name } : { action: "create", name };
  if (target.trim()) {
    const cents = yuanToCents(target);
    if (cents == null || cents <= 0) throw new Error("目标须为正数，最多两位小数，或留空");
    input.target_cents = cents;
  }
  return input;
}

export function accountPurposeValue(item) {
  return item.inherits_purpose ? "inherit" : item.purpose_id || "unclassified";
}

export function purposeAssignment(item, selected) {
  if (selected === accountPurposeValue(item)) return null;
  return { action: "assign", account_id: item.id, purpose_id: selected };
}

export const PURPOSE_ACCOUNTS_EMPTY = "这个用途下还没有账户";

function byPurposeAccountName(a, b) {
  const order = String(a?.name || "").localeCompare(String(b?.name || ""), "zh-CN");
  if (order !== 0) return order;
  return String(a?.id || "").localeCompare(String(b?.id || ""));
}

export function purposeAccounts(accounts, purposeId) {
  const all = Array.isArray(accounts) ? accounts.filter(Boolean) : [];
  const byID = new Map(all.filter(item => item.id).map(item => [item.id, item]));
  const active = all
    .filter(item => !item.archived && item.purpose_id === purposeId)
    .sort(byPurposeAccountName);
  const direct = active.filter(item => !item.parent_id);
  const groups = new Map();
  for (const item of active.filter(item => item.parent_id)) {
    if (!groups.has(item.parent_id)) groups.set(item.parent_id, []);
    groups.get(item.parent_id).push(item);
  }
  const ordered = [];
  const add = item => {
    const parent = item.parent_id ? byID.get(item.parent_id) : null;
    ordered.push({
      ...item,
      is_portfolio: Boolean(item.parent_id),
      parent_name: parent?.name || "",
      parent_context: item.parent_id ? `属于 ${parent?.name || "上级账户"}` : "",
      liability: item.type === "liability",
      liability_note: item.type === "liability" ? "负债，不计入用途合计" : "",
    });
  };
  for (const item of direct) add(item);
  const directOrder = new Map(direct.map((item, index) => [item.id, index]));
  const groupsInOrder = [...groups.entries()].sort(([aID], [bID]) => {
    const aIndex = directOrder.get(aID);
    const bIndex = directOrder.get(bID);
    if (aIndex != null || bIndex != null) return (aIndex ?? Infinity) - (bIndex ?? Infinity);
    return String(byID.get(aID)?.name || "").localeCompare(String(byID.get(bID)?.name || ""), "zh-CN")
      || String(aID).localeCompare(String(bID));
  });
  for (const [, children] of groupsInOrder) {
    for (const child of children.sort(byPurposeAccountName)) add(child);
  }
  return ordered;
}

export function purposeAssignOptions(purposes, account) {
  const options = (Array.isArray(purposes) ? purposes : []).map(p => ({ value: p.id, label: p.name }));
  const value = accountPurposeValue(account || {});
  if (account?.parent_id) options.unshift({ value: "inherit", label: "跟随上级账户" });
  if (value && !options.some(option => option.value === value)) {
    const label = value === "inherit" ? "跟随上级账户" : value === "unclassified" ? "未分类" : value;
    options.push({ value, label });
  }
  return { options, value };
}

export function purposeAssignBody(account, selected) {
  return purposeAssignment(account, selected);
}

export function purposeAssignedText(account, selected, purposes) {
  const name = account?.name || "账户";
  if (selected === "inherit") return `已把 ${name} 改为跟随上级账户`;
  const target = (Array.isArray(purposes) ? purposes : []).find(p => p.id === selected);
  const label = target?.name || (selected === "unclassified" ? "未分类" : selected);
  return `已把 ${name} 移到 ${label}`;
}

export function purposeDialogTitle(purpose) {
  if (!purpose) return "账户";
  return purpose.id === "unclassified" ? "未分类 · 分配账户" : `${purpose.name} · 账户`;
}

export function purposeAssignButtonLabel(purpose, count) {
  const n = Number.isFinite(count) ? count : 0;
  return purpose?.id === "unclassified" ? `分配账户（${n}）` : `账户（${n}）`;
}

export function purposeChangeText(change, money) {
  const describe = p => `${p.name}（${p.target_cents == null ? "无目标" : "目标 " + money(p.target_cents)}）`;
  switch (change.action) {
    case "create": return `新建用途 · ${describe(change.after)}`;
    case "update": return `${describe(change.before)} → ${describe(change.after)}`;
    case "delete": return `删除用途「${change.before.name}」，原属账户将归入未分类。`;
    case "assign": {
      const label = (p, inherit) => inherit ? `跟随账户（${p.name}）` : p.name;
      return `${change.account_name}：${label(change.before, change.was_inherited)} → ${label(change.after, change.inherit)}`;
    }
  }
}

export function purposeProgressBar(purpose) {
  if (purpose.target_cents == null) return null;
  return {
    label: `${purpose.percent.toLocaleString("zh-CN", { maximumFractionDigits: 2 })}%`,
    value: Math.min(100, Math.max(0, purpose.percent)),
  };
}
