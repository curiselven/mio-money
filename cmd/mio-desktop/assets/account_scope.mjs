import { FAMILY_SCOPE, UNOWNED_SCOPE, scopeMatchesOwner, scopeTabs } from "./overview_scope.mjs";

export const ACCOUNT_ALL_LABEL = "全部";

function effectiveOwner(item, accountsByID) {
  if (item?.parent_id) {
    const parent = accountsByID.get(item.parent_id);
    if (parent) return parent.owner || "";
  }
  return item?.owner || "";
}

export function accountHasUnowned(accounts = [], portfolios = []) {
  const accountsByID = new Map((accounts || []).map((account) => [account.id, account]));
  return [...(accounts || []), ...(portfolios || [])]
    .some((item) => !String(effectiveOwner(item, accountsByID)).trim());
}

export function accountScopeTabs(members = [], accounts = [], portfolios = []) {
  const list = [...(members || [])];
  const unownedKnown = list.some((member) => member.unowned || member.scope === UNOWNED_SCOPE);
  if (!unownedKnown && accountHasUnowned(accounts, portfolios)) {
    list.push({ name: "未归属", scope: UNOWNED_SCOPE, unowned: true });
  }
  return scopeTabs(list, ACCOUNT_ALL_LABEL);
}

export function resolveAccountScope(scope, tabs = []) {
  if (!scope) return FAMILY_SCOPE;
  return (tabs || []).some((tab) => tab.scope === scope) ? scope : FAMILY_SCOPE;
}

export function filterAccountTree(accounts = [], portfolios = [], scope = "") {
  if (!scope) return { accounts: [...(accounts || [])], portfolios: [...(portfolios || [])] };
  const accountsByID = new Map((accounts || []).map((account) => [account.id, account]));
  const matches = (item) => scopeMatchesOwner(scope, effectiveOwner(item, accountsByID));
  return {
    accounts: (accounts || []).filter(matches),
    portfolios: (portfolios || []).filter(matches),
  };
}

export function filterOverviewAccounts(overviewAccounts = [], accounts = [], portfolios = []) {
  const ids = new Set([...(accounts || []), ...(portfolios || [])].map((item) => item.id));
  return (overviewAccounts || []).filter((account) => ids.has(account.account_id));
}

export function accountScopeEmptyText(scope, members = []) {
  if (!scope) {
    return {
      title: "还没有账户",
      body: "点上方「新建账户」开始，再添加组合。",
    };
  }
  if (scope === UNOWNED_SCOPE) {
    return {
      title: "没有未归属账户",
      body: "所有账户都已归属成员。切换回「全部」查看所有账户。",
    };
  }
  const member = (members || []).find((item) => (item.scope || item.name) === scope);
  const name = member?.name || scope;
  return {
    title: `${name}还没有账户`,
    body: "点「新建账户」时归属成员已默认选中该成员，保存后会显示在这里。",
  };
}
