// 指数页只做展示：行情由 Agent 采集后经 MCP 写入，排序由后端按 3 年 PE 百分位
// 完成，这里只负责把可空的数字变成主人能读的文字和进度条。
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

// 缺失的行情显示「暂无数据」，和表格里的「—」区分开：前者是采集不到，后者是
// 这一项本来就没有。
export function formatIndexNumber(value, digits = 2) {
  const number = finiteNumber(value);
  if (number == null) return "暂无数据";
  return formatter(digits).format(number);
}

// 涨跌颜色跟随全局涨跌颜色设置，正负号始终保留。
export function indexChange(value) {
  const number = finiteNumber(value);
  if (number == null) return { kind: "none", className: "", text: "暂无数据" };
  if (number === 0) return { kind: "even", className: "", text: "0.00%" };
  const kind = number > 0 ? "up" : "down";
  return { kind, className: changeDirectionClass(kind), text: `${number > 0 ? "+" : ""}${number.toFixed(2)}%` };
}

// 3 年 PE 百分位：0–100，进度条只用于显示，越界值夹到两端。
export function indexPercentile(value) {
  const number = finiteNumber(value);
  if (number == null) return { value: null, width: 0, label: "暂无数据" };
  const clamped = Math.min(100, Math.max(0, number));
  return { value: number, width: clamped, label: `${number.toFixed(1)}%` };
}

// 近 5 年回撤：当前点位相对近 5 年最高收盘的跌幅，0 到负数；接近或处于新高显示 0.00%。
export function indexDrawdown(value) {
  const number = finiteNumber(value);
  if (number == null) return { value: null, text: "暂无数据" };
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

// 低点区域标签：后端按距近 5 年最低收盘 ≤10% 判定，前端只负责展示。
export function indexLowZone(stats) {
  return stats?.near_low ? "低点区域" : "";
}

// 持有按计划分列，合计沿用后端 index_groups 的口径（含外部关联份数）。
export function indexHoldingsLabel(row) {
  const holdings = (row?.holdings || [])
    .map(holding => `${holding.plan_name || holding.plan_account_id} ${holding.total_units} 份`)
    .filter(label => label.trim());
  return holdings.length ? holdings.join(" · ") : "未持有";
}

export function indexHoldingTotal(row) {
  const total = String(row?.total_units ?? "").trim();
  return total ? `${total} 份` : "0 份";
}

// 表头脚注：数据来源与数据日期取最新一条行情。没有映射时先提示去登记指数，
// 有映射但没有行情时说明等 Agent 同步。
export function indexBoardMeta(board) {
  const asOf = String(board?.as_of ?? "").trim();
  const sources = (board?.sources || []).map(source => String(source ?? "").trim()).filter(Boolean);
  if (!(board?.rows || []).length) return "计划里还没有跟踪指数";
  if (!asOf || !sources.length) return "还没有行情数据，Agent 同步后自动显示";
  return `数据来源：${sources.join("、")} · 截至 ${asOf}`;
}

// 计划里没有任何跟踪指数时才显示空状态；有映射但没行情时仍然列出每行。
export function indexBoardEmpty(board) {
  if ((board?.rows || []).length) return "";
  return {
    title: "计划里还没有跟踪指数",
    hint: "在「长赢份数」里给品种登记跟踪指数后，这里会按指数列出点位、估值和持有份数。",
  };
}
