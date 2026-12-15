import { yuanToCents } from "./purposes.mjs";
import { UNOWNED_SCOPE } from "./overview_scope.mjs";

const manageableTypes = new Set(["fund", "mixed", "cash", "stock", "other", "liability"]);

export const defaultAccountType = "cash";

export function amountCents(amount) {
  if (!amount.trim()) return null;
  const cents = yuanToCents(amount);
  if (cents == null) throw new Error("金额须为非负数，最多两位小数");
  return cents;
}

export function accountEditValues(item) {
  if (!item) throw new Error("账户不存在");
  if (!manageableTypes.has(item.type)) {
    throw new Error(`不支持的账户类型：${item.type || "空"}`);
  }
  return {
    name: item.name || "",
    type: item.type,
    classification: item.classification || "",
    currency: item.currency || "CNY",
    owner: item.owner || "",
    isPortfolio: Boolean(item.parent_id),
  };
}

export function accountOwnerNote(item, accounts = []) {
  if (!item?.parent_id) return "";
  const parent = accounts.find((account) => account.id === item.parent_id);
  const owner = parent?.owner?.trim();
  return `归属：跟随账户（${owner || "未归属"}）`;
}

export function accountPortfolioView(account, portfolios) {
  const items = portfolios.filter((portfolio) => portfolio.parent_id === account.id);
  const count = account.child_count ?? items.length;
  return { items, count, showCount: count > 0 };
}

export function defaultAccountOwner(members = [], scope = "") {
  const names = (members || []).map((member) => member?.name).filter(Boolean);
  const target = String(scope ?? "").trim();
  if (target === UNOWNED_SCOPE) return "";
  if (target) {
    const match = names.find((name) => name.toLowerCase() === target.toLowerCase());
    if (match) return match;
  }
  return names.includes("我") ? "我" : (names[0] || "");
}

export function accountDetailChanges(item, values) {
  const name = values.name.trim();
  if (!name) throw new Error("名称不能为空");
  const changes = {};
  if (name !== item.name) changes.name = name;
  if (!item.parent_id) {
    if (item.type !== "liability" && values.type !== item.type) changes.type = values.type;
    if (values.classification !== (item.classification || "")) changes.classification = values.classification;
    const currency = values.currency.trim() || "CNY";
    if (currency !== item.currency) changes.currency = currency;
    const owner = values.owner.trim();
    if (owner !== (item.owner || "")) changes.owner = owner;
  }
  return Object.keys(changes).length ? { id: item.id, ...changes } : null;
}
