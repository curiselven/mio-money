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

// 长赢品种的固定类别顺序，编号与后端、迁移 0020 一致。
export const planCategories = [
  { value: 1, label: "现金" },
  { value: 2, label: "A 股" },
  { value: 3, label: "境内债券" },
  { value: 4, label: "海外新兴市场股票" },
  { value: 5, label: "海外债券" },
  { value: 6, label: "海外成熟市场股票" },
  { value: 7, label: "原油" },
  { value: 8, label: "黄金" },
];

// 未分类（0）排在固定类别之后，仍然可选。
export function planCategoryOptions() {
  return [{ value: 0, label: "未分类" }, ...planCategories];
}

export function planCategoryLabel(category) {
  return planCategories.find(entry => entry.value === Number(category))?.label ?? "未分类";
}

function categoryRank(category) {
  const value = Number(category);
  return Number.isInteger(value) && value >= 1 && value <= planCategories.length
    ? value
    : planCategories.length + 1;
}

// 按类别 1→8 分组，未分类最后；组内目标份数从大到小，目标相同再按合计份数、
// 再按基金代码。后端 get_plan_progress 用同一规则，分组函数只负责展示和合计。
export function groupPlanItems(items) {
  const sorted = [...(items || [])].sort((a, b) => {
    const rankA = categoryRank(a?.category);
    const rankB = categoryRank(b?.category);
    if (rankA !== rankB) return rankA - rankB;
    return comparePlanItems(a, b);
  });
  const groups = [];
  for (const item of sorted) {
    const category = categoryRank(item?.category) <= planCategories.length
      ? Number(item.category)
      : 0;
    let group = groups[groups.length - 1];
    if (!group || group.category !== category) {
      group = {
        category, name: category ? planCategoryLabel(category) : "未分类",
        items: [], targetHundredths: 0, totalHundredths: 0,
      };
      groups.push(group);
    }
    group.items.push(item);
    group.targetHundredths += unitsHundredths(item?.target_units) ?? 0;
    group.totalHundredths += unitsHundredths(item?.total_units) ?? 0;
  }
  return groups.map(group => ({
    category: group.category,
    name: group.name,
    items: group.items,
    target_units: formatHundredths(group.targetHundredths),
    total_units: formatHundredths(group.totalHundredths),
  }));
}

function comparePlanItems(a, b) {
  const targetA = unitsHundredths(a?.target_units) ?? 0;
  const targetB = unitsHundredths(b?.target_units) ?? 0;
  if (targetA !== targetB) return targetB - targetA;
  const totalA = unitsHundredths(a?.total_units) ?? 0;
  const totalB = unitsHundredths(b?.total_units) ?? 0;
  if (totalA !== totalB) return totalB - totalA;
  const codeA = String(a?.code ?? "");
  const codeB = String(b?.code ?? "");
  return codeA < codeB ? -1 : codeA > codeB ? 1 : 0;
}

export function planIndexLabel(indexName) {
  const name = String(indexName ?? "").trim();
  return name || "无指数（主动/未登记）";
}

// 指数下拉选项：无指数 + 所有计划里正在使用的指数名称。
export function planIndexOptions(plans, current) {
  const names = new Set();
  const add = value => {
    const name = String(value ?? "").trim();
    if (name) names.add(name);
  };
  const collect = plan => {
    for (const item of plan?.items || []) add(item?.index_name);
    for (const group of plan?.index_groups || []) add(group?.index_name);
  };
  for (const plan of plans || []) collect(plan);
  collect(current);
  const sorted = [...names].sort((a, b) => (a < b ? -1 : a > b ? 1 : 0));
  return [{ value: "", label: "无指数" }, ...sorted.map(name => ({ value: name, label: name }))];
}

function summarizeIndexGroup(indexName, items, summary) {
  if (summary) {
    return {
      index_name: indexName,
      label: planIndexLabel(indexName),
      target_units: String(summary.target_units ?? "0"),
      my_units: String(summary.my_units ?? "0"),
      external_units: String(summary.external_units ?? "0"),
      total_units: String(summary.total_units ?? "0"),
      gap_units: String(summary.gap_units ?? "0"),
      market_value_cents: Number(summary.market_value_cents) || 0,
      percent: Number.isFinite(summary.percent) ? summary.percent : null,
    };
  }
  let target = 0;
  let my = 0;
  let external = 0;
  let marketValueCents = 0;
  for (const item of items) {
    target += unitsHundredths(item?.target_units) ?? 0;
    my += unitsHundredths(item?.my_units) ?? 0;
    external += unitsHundredths(item?.external_units) ?? 0;
    marketValueCents += Number(item?.market_value_cents) || 0;
  }
  const total = my + external;
  return {
    index_name: indexName,
    label: planIndexLabel(indexName),
    target_units: formatHundredths(target),
    my_units: formatHundredths(my),
    external_units: formatHundredths(external),
    total_units: formatHundredths(total),
    gap_units: formatHundredths(target - total),
    market_value_cents: marketValueCents,
    percent: target ? (total / target) * 100 : null,
  };
}

// 按指数归并品种：组顺序和组汇总优先采用后端 index_groups，前端只把品种
// 挂到对应 index_name 下；空名称（无指数）始终排在最后。没有后端汇总时
// 按品种逐项合计，便于测试和旧数据降级。
export function groupPlanItemsByIndex(items, indexGroups = []) {
  const byIndex = new Map();
  for (const item of items || []) {
    const indexName = String(item?.index_name ?? "").trim();
    if (!byIndex.has(indexName)) byIndex.set(indexName, []);
    byIndex.get(indexName).push(item);
  }
  const summaryByIndex = new Map();
  for (const group of indexGroups || []) {
    const indexName = String(group?.index_name ?? "").trim();
    if (!summaryByIndex.has(indexName)) summaryByIndex.set(indexName, group);
  }
  const build = indexName => {
    const groupItems = [...(byIndex.get(indexName) || [])].sort(comparePlanItems);
    return { ...summarizeIndexGroup(indexName, groupItems, summaryByIndex.get(indexName)), items: groupItems };
  };
  const ordered = [];
  const seen = new Set();
  for (const group of indexGroups || []) {
    const indexName = String(group?.index_name ?? "").trim();
    if (seen.has(indexName) || !byIndex.has(indexName)) continue;
    seen.add(indexName);
    ordered.push(build(indexName));
  }
  const remaining = [...byIndex.keys()].filter(indexName => !seen.has(indexName));
  remaining.sort((a, b) => {
    if ((a === "") !== (b === "")) return a === "" ? 1 : -1;
    const groupA = summarizeIndexGroup(a, byIndex.get(a));
    const groupB = summarizeIndexGroup(b, byIndex.get(b));
    const targetA = unitsHundredths(groupA.target_units) ?? 0;
    const targetB = unitsHundredths(groupB.target_units) ?? 0;
    if (targetA !== targetB) return targetB - targetA;
    const totalA = unitsHundredths(groupA.total_units) ?? 0;
    const totalB = unitsHundredths(groupB.total_units) ?? 0;
    if (totalA !== totalB) return totalB - totalA;
    return a < b ? -1 : a > b ? 1 : 0;
  });
  for (const indexName of remaining) ordered.push(build(indexName));
  return ordered;
}

// 没有 plan_units 记录的品种按 0 显示，和已记录为 0 的品种一致；用户不改就不算改动。
export function planMyUnitsInput(item) {
  const text = String(item?.my_units ?? "").trim();
  return text === "" ? "0" : text;
}

// 只有存在 plan_units 记录（即使是 0）才显示备注和最近修改时间。
export function planMyUnitsRecorded(item) {
  return String(item?.my_units ?? "").trim() !== "";
}

export function planInputChanged(raw, original) {
  return String(raw ?? "").trim() !== String(original ?? "").trim();
}

// 类别和跟踪指数后端按基金代码全局保存，暂存键也只按代码区分，
// 同一只基金在每个计划账户 tab 里看到同一份暂存值，保存时只写一次。
export function planChangeKey(planID, kind, code, planCode = "", account = "") {
  if (kind === "category" || kind === "index") return [kind, code].join("\u0000");
  return [planID, kind, code, planCode, account].join("\u0000");
}

// 保存条按字段汇总未保存改动。
export function planChangeSummary(changes) {
  const list = [...(changes || [])];
  if (!list.length) return "";
  const counts = { target: 0, units: 0, link: 0, category: 0, index: 0 };
  for (const change of list) {
    if (change?.kind in counts) counts[change.kind] += 1;
  }
  const parts = [];
  if (counts.target) parts.push(`目标份数 ${counts.target} 处`);
  if (counts.units) parts.push(`且慢份数 ${counts.units} 处`);
  if (counts.link) parts.push(`外部份数 ${counts.link} 处`);
  if (counts.category) parts.push(`类别 ${counts.category} 处`);
  if (counts.index) parts.push(`跟踪指数 ${counts.index} 处`);
  return `有 ${list.length} 处未保存改动${parts.length ? `（${parts.join("，")}）` : ""}`;
}

// 统一保存时的校验：目标份数和外部份数不能为空，且慢份数留空按 0。
// 类别按后端同一范围校验，指数只接收名称字符串（空字符串表示无指数）。
export function planChangeValue(kind, raw) {
  if (kind === "category") {
    const text = String(raw ?? "").trim();
    const value = Number(text);
    if (text === "" || !Number.isInteger(value) || value < 0 || value > planCategories.length) {
      throw new Error(`类别须为 0（未分类）或 1-${planCategories.length}`);
    }
    return value;
  }
  if (kind === "index") return String(raw ?? "").trim();
  const text = String(raw ?? "").trim();
  if (kind === "units") return unitsInput(text || "0");
  return unitsInput(text);
}

// 一次保存的结果：先校验全部改动，再逐项写入。校验失败时不写任何一项；
// 写入失败时停在第一项，已成功的条目在 saved，其余仍留在 remaining。
export async function commitPlanChanges(changes, write) {
  const list = [...(changes || [])];
  const prepared = [];
  const errors = [];
  for (const change of list) {
    try {
      prepared.push({ change, write: { ...change, value: planChangeValue(change.kind, change.raw) } });
    } catch (error) {
      errors.push({ key: change.key, change, message: error.message });
    }
  }
  if (errors.length) {
    return { saved: [], remaining: list, errors, failure: null, failed: null };
  }
  const saved = [];
  let failure = null;
  let failed = null;
  for (const entry of prepared) {
    try {
      await write(entry.write);
      saved.push(entry.change);
    } catch (error) {
      failure = error;
      failed = entry.change;
      break;
    }
  }
  const savedSet = new Set(saved);
  return {
    saved,
    remaining: list.filter(change => !savedSet.has(change)),
    errors: [],
    failure,
    failed,
  };
}

// 保存时按改动类型调用现有 PlanService 接口。
export function planChangeWrite(change, call) {
  switch (change.kind) {
    case "target":
      return call("PlanService.SetTarget", change.plan_id, change.code, change.name, change.value);
    case "link":
      return call("PlanService.SetLinkUnits", change.plan_id, change.plan_code,
        change.account, change.code, change.value);
    case "category":
      return call("PlanService.SetCategory", change.code, change.value);
    case "index":
      return call("PlanService.SetIndex", change.code, change.value);
    default:
      return call("PlanService.SetUnits", change.plan_id, change.code, change.value, "");
  }
}

// 保存成功后重新拉取数据，把已经和最新原值一致的暂存条目丢掉。
// 例如类别按代码全局生效，另一个计划里同一代码的旧暂存值应随之消失。
export function prunePlanChanges(changes, plans) {
  const originalFor = change => {
    if (change.kind === "category" || change.kind === "index") {
      for (const plan of plans || []) {
        const item = (plan.items || []).find(entry => entry.code === change.code);
        if (!item) continue;
        return change.kind === "category"
          ? String(item.category ?? 0).trim()
          : String(item.index_name ?? "").trim();
      }
      return null;
    }
    const plan = (plans || []).find(entry => entry.account_id === change.plan_id);
    if (!plan) return null;
    if (change.kind === "link") {
      for (const item of plan.items || []) {
        const holding = (item.external || []).find(entry =>
          entry.account_id === change.account && entry.code === change.code &&
          (entry.plan_code || item.code) === change.plan_code);
        if (holding) return String(holding.units ?? "").trim();
      }
      return null;
    }
    const item = (plan.items || []).find(entry => entry.code === change.code);
    if (!item) return null;
    switch (change.kind) {
      case "target": return String(item.target_units ?? "").trim();
      case "units": return planMyUnitsInput(item);
      default: return null;
    }
  };
  return (changes || []).filter(change => {
    const original = originalFor(change);
    if (original == null) return true;
    return planInputChanged(change.raw, original);
  });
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
