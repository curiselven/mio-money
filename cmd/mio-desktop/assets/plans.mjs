import { yuanToCents } from "./purposes.mjs";

// 份最多两位小数；用百分之一份（hundredths）做整数运算，避免浮点累积误差。
const unitsPattern = /^(\d{1,12})(?:\.(\d{1,2}))?$/;
const signedPattern = /^(-?)(\d{1,12})(?:\.(\d{1,2}))?$/;

export function unitsHundredths(text) {
  const match = unitsPattern.exec(String(text ?? "").trim());
  if (!match) return null;
  return Number(match[1]) * 100 + Number((match[2] || "").padEnd(2, "0"));
}

// 差额可以为负（超出目标），输入框份数则不允许负值。
export function signedHundredths(text) {
  const match = signedPattern.exec(String(text ?? "").trim());
  if (!match) return null;
  const value = Number(match[2]) * 100 + Number((match[3] || "").padEnd(2, "0"));
  return match[1] ? -value : value;
}

export function formatHundredths(hundredths) {
  const value = Math.round(Number(hundredths) || 0);
  const sign = value < 0 ? "-" : "";
  const abs = Math.abs(value);
  const whole = Math.trunc(abs / 100);
  const fraction = abs % 100;
  if (!fraction) return sign + String(whole);
  return `${sign}${whole}.${String(fraction).padStart(2, "0").replace(/0$/, "")}`;
}

export function formatUnits(text) {
  const value = unitsHundredths(text);
  return value == null ? "—" : formatHundredths(value);
}

// 差额 = 目标 − 合计；正数还差，负数已超出。
export function gapState(text) {
  const gap = signedHundredths(text);
  if (gap == null) return { kind: "even", label: "—" };
  if (gap > 0) return { kind: "missing", label: `还差 ${formatHundredths(gap)} 份` };
  if (gap < 0) return { kind: "over", label: `超出 ${formatHundredths(-gap)} 份` };
  return { kind: "even", label: "已达标" };
}

// 完成度保留真实百分比；进度条只用于显示，封顶 100。
export function completion(totalText, targetText) {
  const total = unitsHundredths(totalText);
  const target = unitsHundredths(targetText);
  if (target == null || target === 0) return null;
  const percent = ((total ?? 0) / target) * 100;
  return { percent, value: Math.min(100, Math.max(0, percent)) };
}

// 品种对比默认按当前持仓金额（最新已确认快照的市值）从大到小；没有持仓或金额
// 不为正的排最后，同金额按基金代码排。后端 get_plan_progress 用同一规则。
export function sortPlanItems(items) {
  const hasAmount = item => item?.in_snapshot === true &&
    Number.isFinite(item.market_value_cents) && item.market_value_cents > 0;
  return [...(items || [])].sort((a, b) => {
    const hasA = hasAmount(a);
    const hasB = hasAmount(b);
    if (hasA !== hasB) return hasA ? -1 : 1;
    const amountA = hasA ? a.market_value_cents : 0;
    const amountB = hasB ? b.market_value_cents : 0;
    if (amountA !== amountB) return amountB - amountA;
    const codeA = String(a.code ?? "");
    const codeB = String(b.code ?? "");
    return codeA < codeB ? -1 : codeA > codeB ? 1 : 0;
  });
}

// 保存条按字段汇总未保存改动。
export function planChangeSummary(changes) {
  const list = [...(changes || [])];
  if (!list.length) return "";
  const counts = { target: 0, units: 0, link: 0 };
  for (const change of list) {
    if (change?.kind in counts) counts[change.kind] += 1;
  }
  const parts = [];
  if (counts.target) parts.push(`目标份数 ${counts.target} 处`);
  if (counts.units) parts.push(`且慢份数 ${counts.units} 处`);
  if (counts.link) parts.push(`外部份数 ${counts.link} 处`);
  return `有 ${list.length} 处未保存改动${parts.length ? `（${parts.join("，")}）` : ""}`;
}

// 统一保存时的校验：目标份数和外部份数不能为空，且慢份数留空按 0。
export function planChangeValue(kind, raw) {
  const text = String(raw ?? "").trim();
  if (kind === "units") return unitsInput(text || "0");
  return unitsInput(text);
}

// 找到一笔外部持仓在指定计划品种上的那条关联。
export function planLinkFor(links, planAccountID, planCode) {
  return (links || []).find(link =>
    link.plan_account_id === planAccountID && link.plan_code === planCode) ?? null;
}

// 新增拆分时预填建议值减去这只持仓已关联的份数，避免直接把整个市值再算一遍。
export function remainingUnits(suggestedText, linkedText) {
  const suggested = unitsHundredths(suggestedText);
  if (suggested == null) return "0";
  const linked = unitsHundredths(linkedText) ?? 0;
  return formatHundredths(Math.max(0, suggested - linked));
}

export function linkedPlanLabel(link) {
  const plan = link?.plan_name || link?.plan_account_id || "";
  const item = link?.item_name || link?.plan_code || "";
  return `${plan} ${item} ${formatUnits(link?.units)} 份`;
}

// 基准份数可留空，表示这个长赢账户没有总份数上限。
export function planAccountInput(baseUnits, unitYuan) {
  const text = String(baseUnits ?? "").trim();
  let base = "";
  if (text !== "") {
    const hundredths = unitsHundredths(text);
    if (hundredths == null || hundredths <= 0) {
      throw new Error("基准份数须为正数，最多两位小数；不需要总份数上限时留空");
    }
    base = formatHundredths(hundredths);
  }
  const cents = yuanToCents(unitYuan);
  if (cents == null || cents <= 0) throw new Error("每份金额须为正数，最多两位小数");
  return { base_units: base, unit_cents: cents };
}

export function unitsInput(text) {
  const units = unitsHundredths(text);
  if (units == null) throw new Error("份数须为非负小数，最多两位小数");
  return formatHundredths(units);
}

// 可以选择标记为长赢计划账户的现有账户：活跃、非负债、没有组合、尚未标记。
// 标记第一个账户后，其余账户必须继续留在可选列表里。
export function eligiblePlanAccounts(plans, tree) {
  const marked = new Set((plans || []).map(plan => plan.account_id));
  return [...(tree?.accounts || []), ...(tree?.portfolios || [])].filter(account =>
    !account.archived && account.type !== "liability" && !account.has_children && !marked.has(account.id));
}

// 页面状态：没有计划账户时默认展开选择表单；已有计划账户时由「添加计划账户」
// 按钮展开，不能因为标记成功过一次就再也找不到入口。
export function planSetupState(plans, tree, setupOpen) {
  const hasPlans = (plans || []).length > 0;
  const options = eligiblePlanAccounts(plans, tree);
  return {
    hasPlans,
    visible: !hasPlans || Boolean(setupOpen),
    showAddButton: hasPlans,
    canSubmit: options.length > 0,
    options,
  };
}

export function sameCodeCandidates(candidates, code) {
  const wanted = String(code ?? "").trim();
  return (candidates || []).filter(candidate => String(candidate.code).trim() === wanted);
}

// 首次关联时的建议值：成本优先，否则按当前市值 ÷ 每份金额。主人确认的份数
// 才是合计口径，建议值只用于预填。
export function suggestedUnits(marketValueCents, unitCents, costCents = null) {
  if (!Number.isFinite(unitCents) || unitCents <= 0) return "0";
  const basis = Number.isFinite(costCents) && costCents > 0 ? costCents : marketValueCents;
  if (!Number.isFinite(basis) || basis <= 0) return "0";
  return formatHundredths(Math.round((basis / unitCents) * 100));
}
