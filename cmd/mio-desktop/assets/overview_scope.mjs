// 总览范围切换与家庭成员资产拆分的纯逻辑。
export const FAMILY_SCOPE = "";
export const UNOWNED_SCOPE = "__unowned__";

export function scopeTabs(members = [], familyLabel = "全家") {
  return [
    { scope: FAMILY_SCOPE, label: familyLabel, family: true, unowned: false },
    ...(members || []).map((member) => ({
      scope: member.scope || member.name,
      label: member.name,
      family: false,
      unowned: Boolean(member.unowned),
    })),
  ];
}

export function overviewScopeTabs(members = []) {
  return scopeTabs(members, "全家");
}

export function scopeMatchesOwner(scope, owner = "") {
  const value = String(owner ?? "").trim();
  if (scope === UNOWNED_SCOPE) return value === "";
  const target = String(scope ?? "").trim();
  if (!target) return true;
  return value.toLowerCase() === target.toLowerCase();
}

export function memberBreakdownVisible(members = []) {
  return (members || []).length > 1;
}

export function memberBreakdownRows(members = []) {
  return (members || []).map((member) => ({
    scope: member.scope || member.name,
    label: member.name,
    unowned: Boolean(member.unowned),
    net_cents: member.net_cents ?? 0,
    assets_cents: member.assets_cents ?? 0,
    liabilities_cents: member.liabilities_cents ?? 0,
    account_count: member.account_count ?? 0,
  }));
}

export function resolveOverviewScope(scope, members = []) {
  if (!scope) return FAMILY_SCOPE;
  const exists = (members || []).some((member) => (member.scope || member.name) === scope);
  return exists ? scope : FAMILY_SCOPE;
}

export function overviewEmptyText(scope, members = []) {
  if (!scope) {
    return {
      title: "还没有资产数据",
      body: "让 Agent 通过 MCP 的 submit_snapshot 写入第一份快照。默认直接生效，可在设置里开启大额变动确认。",
    };
  }
  const member = (members || []).find((item) => (item.scope || item.name) === scope);
  const name = member?.name || (scope === UNOWNED_SCOPE ? "未归属" : scope);
  return {
    title: `${name}还没有资产数据`,
    body: "在账户管理里把账户归属到该成员，或通过 MCP 写入第一份快照。",
  };
}
