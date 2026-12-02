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
  return item.inherits_purpose ? "inherit" : item.purpose_id;
}

export function purposeAssignment(item, selected) {
  if (selected === accountPurposeValue(item)) return null;
  return { action: "assign", account_id: item.id, purpose_id: selected };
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
