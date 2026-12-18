// 指数页只做展示：行情由 Agent 采集后经 MCP 写入，排序由前端按当前表头选择
// 对后端返回的 rows 排序（默认 3 年 PE 百分位升序，与后端一致），这里只负责
// 把可空的数字变成主人能读的文字、进度条和排序结果。
import { changeDirectionClass } from "./direction.mjs";

const numberFormats = new Map();

function formatter(digits) {
  if (!numberFormats.has(digits)) {
    numberFormats.set(digits, new Intl.NumberFormat("zh-CN", {
      minimumFractionDigits: digits,
      maximumFractionDigits: digits,
    }));
  }
  return numberFormats.get(digits);
}

function finiteNumber(value) {
  if (value == null || (typeof value === "string" && !value.trim())) return null;
  const number = typeof value === "number" ? value : Number(value);
  return Number.isFinite(number) ? number : null;
}

// 表格里缺数据统一显示「—」，完整说明放在单元格的 title 和 aria-label 上，
// 避免一屏「暂无数据」刷屏。
export const INDEX_MISSING_TEXT = "—";

// 有行情但某个格子为空：数据源没有提供该字段，不是在等同步。
export const INDEX_FIELD_MISSING_TITLE = "暂无数据（数据源未提供该字段）";
// 有行情但还没有历史日线：等 Agent 每日同步，不是数据源缺字段。
export const INDEX_HISTORY_MISSING_TITLE = "暂无数据（历史日线还没同步）";
// 整行没有行情时名称旁的小标签说明：克制、不报警，说清原因和影响范围。
export const INDEX_NO_QUOTE_LABEL = "暂无行情";
export const INDEX_NO_QUOTE_TITLE =
  "暂无行情：行情由 Agent 每日同步写入；数据源暂未覆盖的指数会一直为空；不影响目标份数和持有份数。";

export function indexNumberMissing(value) {
  return finiteNumber(value) == null;
}

// 行有没有行情只有这一个判断，弱化行、标签、meta 计数和缺格说明共用。
export function indexRowHasQuote(row) {
  return Boolean(row?.quote);
}

// 「—」的 title：没有行情的行统一「暂无数据」；有行情时区分是数据源没给
// 这个字段，还是历史日线还没同步。
export function indexMissingTitle(row, source) {
  if (!indexRowHasQuote(row)) return "暂无数据";
  if (source === "history" && !row?.history_stats) return INDEX_HISTORY_MISSING_TITLE;
  return INDEX_FIELD_MISSING_TITLE;
}

export function formatIndexNumber(value, digits = 2) {
  const number = finiteNumber(value);
  if (number == null) return INDEX_MISSING_TEXT;
  return formatter(digits).format(number);
}

// 涨跌颜色跟随全局涨跌颜色设置，正负号始终保留。
export function indexChange(value) {
  const number = finiteNumber(value);
  if (number == null) return { kind: "none", className: "", text: INDEX_MISSING_TEXT };
  if (number === 0) return { kind: "even", className: "", text: "0.00%" };
  const kind = number > 0 ? "up" : "down";
  return { kind, className: changeDirectionClass(kind), text: `${number > 0 ? "+" : ""}${number.toFixed(2)}%` };
}

// 3 年 PE 百分位：0–100，进度条只用于显示，越界值夹到两端。
export function indexPercentile(value) {
  const number = finiteNumber(value);
  if (number == null) return { value: null, width: 0, label: INDEX_MISSING_TEXT };
  const clamped = Math.min(100, Math.max(0, number));
  return { value: number, width: clamped, label: `${number.toFixed(1)}%` };
}

// 近 5 年回撤：当前点位相对近 5 年最高收盘的跌幅，0 到负数；接近或处于新高显示 0.00%。
export function indexDrawdown(value) {
  const number = finiteNumber(value);
  if (number == null) return { value: null, text: INDEX_MISSING_TEXT };
  const rounded = Math.round(Math.min(0, number) * 100) / 100;
  const normalized = rounded === 0 ? 0 : rounded;
  return { value: normalized, text: `${normalized === 0 ? "" : "-"}${Math.abs(normalized).toFixed(2)}%` };
}

// 近 5 年区间位置：0–100，进度条与 3 年 PE 百分位共用样式，越界值夹到两端。
export function indexRangePosition(value) {
  return indexPercentile(value);
}

// 距近 5 年低点的涨幅，始终保留正号；最低为 0 且当前更高时后端不返回该值。
export function indexFromLow(value) {
  const number = finiteNumber(value);
  if (number == null) return "距低点 —";
  const sign = number >= 0 ? "+" : "";
  return `距低点 ${sign}${number.toFixed(2)}%`;
}

// 历史不足 5 年时说明实际覆盖年数；满 5 年不额外提示。
export function indexHistoryCoverage(stats) {
  if (!stats || stats.full_5y) return "";
  const years = finiteNumber(stats.coverage_years);
  if (years == null) return "";
  return `基于 ${years.toFixed(1)} 年历史`;
}

// 低点列的空间只够一个短标签，完整说法留给 title。
export function indexHistoryCoverageTag(stats) {
  const years = finiteNumber(stats?.coverage_years);
  if (!indexHistoryCoverage(stats) || years == null) return "";
  return `${years.toFixed(1)} 年历史`;
}

// 低点区域标签：后端按距近 5 年最低收盘 ≤10% 判定，前端只负责展示。
export function indexLowZone(stats) {
  return stats?.near_low ? "低点区域" : "";
}

// 计划明细：按计划拆开合计份数，只保留非 0 的份数，0 份计划不进明细。
// 合计口径沿用后端 index_groups（我的持有含外部关联份数）。
export function indexPlanBreakdown(row, field) {
  return (row?.holdings || [])
    .map(holding => {
      const units = String(holding?.[field] ?? "").trim();
      const number = finiteNumber(units);
      if (!units || number === 0) return null;
      return { name: holding.plan_name || holding.plan_account_id, units };
    })
    .filter(Boolean);
}

export function indexHoldingTotal(row) {
  const total = String(row?.total_units ?? "").trim();
  return total ? `${total} 份` : "0 份";
}

// E 大计划目标份数：合计取每行 target_units，按计划拆分只列目标份数非 0 的计划。
export function indexTargetTotal(row) {
  const total = String(row?.target_units ?? "").trim();
  return total ? `${total} 份` : "0 份";
}

// 合计为 0 时明细全部隐去，只留灰色的「0 份」。
export function indexTotalIsZero(total) {
  const number = finiteNumber(String(total ?? "").replace("份", "").trim());
  return number == null || number === 0;
}

// 表头脚注：数据来源与数据日期取最新一条行情；有行没有行情时追加数量，
// 让「—」不至于看起来像整页没数据。没有映射时先提示去登记指数，有映射但
// 还没有任何行情时说明等 Agent 同步。
export function indexBoardMeta(board) {
  const rows = board?.rows || [];
  const asOf = String(board?.as_of ?? "").trim();
  const sources = (board?.sources || []).map(source => String(source ?? "").trim()).filter(Boolean);
  if (!rows.length) return "计划里还没有跟踪指数";
  if (!asOf || !sources.length) return "还没有行情数据，Agent 同步后自动显示";
  const base = `数据来源：${sources.join("、")} · 截至 ${asOf}`;
  const missing = rows.filter(row => !indexRowHasQuote(row)).length;
  return missing ? `${base} · ${missing} 个暂无行情` : base;
}

// 份数合计在百分之一上取整相加，避免浮点尾数把 83.8 + 31.2 显示成 115.00000000000001。
function unitsHundredths(value) {
  const number = finiteNumber(value);
  return number == null ? 0 : Math.round(number * 100);
}

function formatHundredths(hundredths) {
  const rounded = Math.round(hundredths);
  const sign = rounded < 0 ? "-" : "";
  const abs = Math.abs(rounded);
  const whole = Math.floor(abs / 100);
  const fraction = abs % 100;
  if (!fraction) return `${sign}${whole}`;
  return `${sign}${whole}.${String(fraction).padStart(2, "0").replace(/0+$/, "")}`;
}

function sumIndexUnits(values) {
  return (values || []).reduce((sum, value) => sum + unitsHundredths(value), 0);
}

// 未设指数的品种对账：这些品种没有跟踪指数，不进上面的排序表，但计入
// 长赢份数页合计。block 为 null 时页面不显示这一块。
export function indexBoardUnindexed(board) {
  const unindexed = board?.unindexed;
  const count = finiteNumber(unindexed?.item_count) || 0;
  if (!unindexed || count <= 0) return null;
  const rows = Array.isArray(board?.rows) ? board.rows : [];
  const tableTarget = sumIndexUnits(rows.map(row => row?.target_units));
  const tableHolding = sumIndexUnits(rows.map(row => row?.total_units));
  const unindexedTarget = unitsHundredths(unindexed.target_units);
  const unindexedHolding = unitsHundredths(unindexed.total_units);
  const plans = (Array.isArray(unindexed.plans) ? unindexed.plans : []).map(plan => {
    const name = String(plan?.plan_name ?? "").trim() || String(plan?.plan_account_id ?? "").trim();
    const planCount = finiteNumber(plan?.item_count) || 0;
    const target = formatHundredths(unitsHundredths(plan?.target_units));
    const holding = formatHundredths(unitsHundredths(plan?.total_units));
    return {
      text: `${name} 目标 ${target} 份 / 持有 ${holding} 份`,
      title: `${name} 共 ${planCount} 个未设指数的品种`,
    };
  });
  return {
    count,
    title: `未设指数的品种（${count} 个）`,
    totals: `E大目标 ${formatHundredths(unindexedTarget)} 份 · 我的持有 ${formatHundredths(unindexedHolding)} 份`,
    plans,
    compare: `两页合计：E大目标 ${formatHundredths(tableTarget + unindexedTarget)} 份（上表 ${formatHundredths(tableTarget)} 份 + 未设指数 ${formatHundredths(unindexedTarget)} 份）；我的持有 ${formatHundredths(tableHolding + unindexedHolding)} 份（上表 ${formatHundredths(tableHolding)} 份 + 未设指数 ${formatHundredths(unindexedHolding)} 份）`,
  };
}

// 计划里没有任何跟踪指数时才显示空状态；有映射但没行情时仍然列出每行。
export function indexBoardEmpty(board) {
  if ((board?.rows || []).length) return "";
  return {
    title: "计划里还没有跟踪指数",
    hint: "在「长赢份数」里给品种登记跟踪指数后，这里会按指数列出点位、估值和持有份数。",
  };
}

// 可排序列。from_low_pct 按距近 5 年低点的涨幅排，越低越接近低点；target_units
// 是 E 大计划目标份数合计，total_units 是我的持有份数合计。name 可选。
// label 用于 aria-label 和口径说明，short 是表头可见的简短文字。
export const INDEX_SORT_COLUMNS = Object.freeze({
  name: Object.freeze({ label: "指数", short: "指数" }),
  close: Object.freeze({ label: "最新点位", short: "点位" }),
  change_pct: Object.freeze({ label: "日涨跌", short: "日涨跌" }),
  drawdown_pct: Object.freeze({ label: "近5年回撤", short: "回撤", description: "当前点位距近 5 年最高收盘的跌幅" }),
  range_position_pct: Object.freeze({ label: "近5年区间位置", short: "区间位置", description: "当前点位在近 5 年最低到最高收盘之间的位置" }),
  from_low_pct: Object.freeze({ label: "近5年低点", short: "低点", description: "按距近 5 年低点涨幅排序，越低越接近低点" }),
  pe_ttm: Object.freeze({ label: "PE(TTM)", short: "PE(TTM)" }),
  pb: Object.freeze({ label: "PB", short: "PB" }),
  pe_percentile_3y: Object.freeze({ label: "3年PE百分位", short: "3年PE百分位", description: "当前市盈率在近 3 年历史中的百分位" }),
  target_units: Object.freeze({ label: "E大计划目标", short: "E大目标", description: "各长赢计划 E 大配置的目标份数合计" }),
  total_units: Object.freeze({ label: "我的持有", short: "我的持有", description: "我的持有份数合计，含外部关联份数" }),
});

export const DEFAULT_INDEX_SORT = Object.freeze({ key: "pe_percentile_3y", direction: "asc" });

export function normalizeIndexSort(sort) {
  const key = sort && Object.hasOwn(INDEX_SORT_COLUMNS, sort.key) ? sort.key : DEFAULT_INDEX_SORT.key;
  const direction = sort?.direction === "desc" ? "desc" : "asc";
  return { key, direction };
}

// 点击表头：同一列切换升/降序，换到新列从升序开始。
export function nextIndexSort(sort, key) {
  const current = normalizeIndexSort(sort);
  if (!Object.hasOwn(INDEX_SORT_COLUMNS, key)) return current;
  if (current.key === key) {
    return { key, direction: current.direction === "asc" ? "desc" : "asc" };
  }
  return { key, direction: "asc" };
}

function quoteValue(row, field) {
  if (!row?.quote) return null;
  return finiteNumber(row.quote[field]);
}

function historyValue(row, field) {
  if (!row?.history_stats) return null;
  return finiteNumber(row.history_stats[field]);
}

// 某行在排序列上的值；null 表示没有数据，无论升序降序都排最后。
export function indexSortValue(row, key) {
  switch (key) {
    case "name": {
      const name = row?.index_name;
      return typeof name === "string" && name.trim() ? name : null;
    }
    case "close": return quoteValue(row, "close");
    case "change_pct": return quoteValue(row, "change_pct");
    case "drawdown_pct": return historyValue(row, "drawdown_pct");
    case "range_position_pct": return historyValue(row, "range_position_pct");
    case "from_low_pct": return historyValue(row, "from_low_pct");
    case "pe_ttm": return quoteValue(row, "pe_ttm");
    case "pb": return quoteValue(row, "pb");
    case "pe_percentile_3y": return quoteValue(row, "pe_percentile_3y");
    case "target_units": return finiteNumber(row?.target_units);
    case "total_units": return finiteNumber(row?.total_units);
    default: return null;
  }
}

function compareText(a, b) {
  return a < b ? -1 : a > b ? 1 : 0;
}

// 与后端 IndexBoard 的默认顺序一致：3 年 PE 百分位升序、没有百分位最后、再按指数名。
function compareDefaultOrder(a, b) {
  const percentileA = indexSortValue(a, DEFAULT_INDEX_SORT.key);
  const percentileB = indexSortValue(b, DEFAULT_INDEX_SORT.key);
  if ((percentileA == null) !== (percentileB == null)) return percentileA == null ? 1 : -1;
  if (percentileA != null && percentileA !== percentileB) return percentileA - percentileB;
  return compareText(String(a?.index_name ?? ""), String(b?.index_name ?? ""));
}

function compareRows(a, b, sort) {
  const valueA = indexSortValue(a, sort.key);
  const valueB = indexSortValue(b, sort.key);
  const missingA = valueA == null;
  const missingB = valueB == null;
  if (missingA !== missingB) return missingA ? 1 : -1;
  if (missingA) return compareDefaultOrder(a, b);
  const primary = sort.key === "name"
    ? compareText(valueA, valueB)
    : (valueA === valueB ? 0 : valueA < valueB ? -1 : 1);
  if (primary === 0) return compareDefaultOrder(a, b);
  return sort.direction === "desc" ? -primary : primary;
}

// 返回新数组，不改动传入的 rows；缺失值始终排在最后，同值按后端默认顺序稳定排列。
export function sortIndexRows(rows, sort = DEFAULT_INDEX_SORT) {
  const current = normalizeIndexSort(sort);
  return [...(Array.isArray(rows) ? rows : [])].sort((a, b) => compareRows(a, b, current));
}

// 表头状态：aria-sort、视觉指示和 aria-label 都从这里出，渲染与测试共用。
export function indexSortHeaders(sort) {
  const current = normalizeIndexSort(sort);
  const headers = {};
  for (const [key, column] of Object.entries(INDEX_SORT_COLUMNS)) {
    const active = current.key === key;
    const direction = active ? current.direction : null;
    const base = column.description ? `${column.label}（${column.description}）` : column.label;
    headers[key] = {
      active,
      direction,
      short: column.short,
      title: column.description || column.label,
      ariaSort: active ? (direction === "asc" ? "ascending" : "descending") : "none",
      indicator: active ? (direction === "asc" ? "▲" : "▼") : "⇅",
      ariaLabel: active
        ? `${base}，当前${direction === "asc" ? "升序" : "降序"}，点击切换为${direction === "asc" ? "降序" : "升序"}`
        : `按${base}排序`,
    };
  }
  return headers;
}
