// 收支页的纯逻辑：月份区间、汇总卡片、类别拆分、金额解析和表单校验。
// 汇总口径与后端一致：transfer 是家庭内部转账，绝不计入收入、支出和结余。
export const cashFlowDirections = [
  { value: "income", label: "收入" },
  { value: "expense", label: "支出" },
  { value: "transfer", label: "内部转账" },
];

export const directionLabels = Object.fromEntries(cashFlowDirections.map(entry => [entry.value, entry.label]));

export const cashFlowCategories = {
  income: ["工资", "奖金", "利息", "分红", "报销", "其他收入"],
  expense: ["生活", "餐饮", "交通", "居住", "医疗", "教育", "人情", "旅行", "其他支出"],
  transfer: ["内部转账"],
};

export const cashFlowRangePresets = [
  { value: "year", label: "今年" },
  { value: "last12", label: "近 12 个月" },
  { value: "all", label: "全部" },
];

const monthPattern = /^(\d{4})-(0[1-9]|1[0-2])$/;
const amountPattern = /^(\d{1,12})(?:\.(\d{1,2}))?$/;
const maxAmountCents = 1_000_000_000_000;

export function isMonth(value) {
  return monthPattern.test(String(value ?? "").trim());
}

// 日期按日历校验：JavaScript 的 Date 会把 2026-11-31 顺延到 12 月，不能直接用。
export function isDate(value) {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(String(value ?? "").trim());
  if (!match) return false;
  const [year, month, day] = [Number(match[1]), Number(match[2]), Number(match[3])];
  if (month < 1 || month > 12 || day < 1) return false;
  const days = new Date(year, month, 0).getDate();
  return day <= days;
}

// 月份按 YYYY-MM 字符串比较即可排序；delta 为负时向前推。
export function monthShift(month, delta) {
  if (!isMonth(month)) return "";
  const [year, index] = month.split("-").map(Number);
  const total = year * 12 + (index - 1) + Math.trunc(delta);
  const nextYear = Math.floor(total / 12);
  const nextMonth = total % 12 + 1;
  return `${String(nextYear).padStart(4, "0")}-${String(nextMonth).padStart(2, "0")}`;
}

export function currentMonth(now = new Date()) {
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
}

// 「今年」从 1 月到本月；「近 12 个月」含本月往前 11 个月；「全部」不加边界。
export function cashFlowRange(preset, now = new Date()) {
  const month = currentMonth(now);
  if (preset === "all") return { from_month: "", to_month: "" };
  if (preset === "last12") return { from_month: monthShift(month, -11), to_month: month };
  return { from_month: `${month.slice(0, 4)}-01`, to_month: month };
}

export function monthLabel(month) {
  if (!isMonth(month)) return "";
  const [year, index] = month.split("-");
  return `${year}年${Number(index)}月`;
}

export function cashFlowRangeLabel(from, to) {
  if (!from && !to) return "全部记录";
  if (from && to && from === to) return monthLabel(from);
  if (from && to) return `${monthLabel(from)} 至 ${monthLabel(to)}`;
  if (from) return `${monthLabel(from)} 起`;
  return `截至 ${monthLabel(to)}`;
}

export function formatMoney(cents) {
  const value = Number(cents) || 0;
  const sign = value < 0 ? "-" : "";
  const abs = Math.abs(Math.round(value));
  const yuan = Math.trunc(abs / 100).toLocaleString("zh-CN");
  const fraction = abs % 100;
  return `${sign}¥${yuan}.${String(fraction).padStart(2, "0")}`;
}

// 金额以元输入，存为整数分；允许千分位逗号，最多两位小数。
export function amountCents(text) {
  const raw = String(text ?? "").replace(/,/g, "").trim();
  const match = amountPattern.exec(raw);
  if (!match) return null;
  const cents = Number(match[1]) * 100 + Number((match[2] || "").padEnd(2, "0"));
  if (!Number.isSafeInteger(cents) || cents <= 0 || cents > maxAmountCents) return null;
  return cents;
}

export function centsToYuanText(cents) {
  const value = Math.round(Number(cents) || 0);
  return (value / 100).toFixed(2);
}

// 储蓄率 = 结余 ÷ 收入；收入为 0 时没有意义，返回 null。
export function savingsRate(incomeCents, netCents) {
  const income = Number(incomeCents) || 0;
  if (income <= 0) return null;
  const percent = ((Number(netCents) || 0) / income) * 100;
  return { percent, label: `${percent.toFixed(1)}%` };
}

export function cashFlowTotals(totals = {}) {
  const income = Number(totals.income_cents) || 0;
  const expense = Number(totals.expense_cents) || 0;
  const net = Number(totals.net_cents) || 0;
  const transfer = Number(totals.transfer_cents) || 0;
  return {
    income_cents: income,
    expense_cents: expense,
    net_cents: net,
    transfer_cents: transfer,
    entries: Number(totals.entries) || 0,
    rate: savingsRate(income, net),
  };
}

// 顶部核心卡片：收入、支出、结余、内部转账。方向用中性语义色，不借用涨跌色。
export function cashFlowCards(totals = {}) {
  const value = cashFlowTotals(totals);
  return [
    { key: "income", label: "收入", cents: value.income_cents, tone: "income",
      note: `${value.entries} 条记录` },
    { key: "expense", label: "支出", cents: value.expense_cents, tone: "expense",
      note: value.income_cents > 0 ? `占收入 ${((value.expense_cents / value.income_cents) * 100).toFixed(1)}%` : "" },
    { key: "net", label: "结余", cents: value.net_cents, tone: value.net_cents < 0 ? "negative" : "net",
      note: value.rate ? `储蓄率 ${value.rate.label}` : "收入为 0，暂无储蓄率" },
    { key: "transfer", label: "内部转账", cents: value.transfer_cents, tone: "transfer",
      note: "不计入收支和结余" },
  ];
}

// 汇总组按月份升序返回，页面上最新月份在上。
export function monthSummaryRows(groups = []) {
  return [...(groups || [])]
    .filter(group => isMonth(group?.key))
    .sort((a, b) => (a.key < b.key ? 1 : a.key > b.key ? -1 : 0))
    .map(group => ({
      key: group.key,
      label: monthLabel(group.key),
      income_cents: Number(group.income_cents) || 0,
      expense_cents: Number(group.expense_cents) || 0,
      net_cents: Number(group.net_cents) || 0,
      transfer_cents: Number(group.transfer_cents) || 0,
      entries: Number(group.entries) || 0,
    }));
}

// 类别拆分直接由当前明细计算，和明细、卡片用同一批记录，避免口径分叉。
export function categoryBreakdown(items = [], direction) {
  const buckets = new Map();
  for (const item of items || []) {
    if (!item || item.direction !== direction) continue;
    const category = String(item.category ?? "").trim() || "未分类";
    const bucket = buckets.get(category) || { category, cents: 0, entries: 0 };
    bucket.cents += Number(item.amount_cents) || 0;
    bucket.entries += 1;
    buckets.set(category, bucket);
  }
  const rows = [...buckets.values()].sort((a, b) => b.cents - a.cents || a.category.localeCompare(b.category, "zh-CN"));
  const total = rows.reduce((sum, row) => sum + row.cents, 0);
  return rows.map(row => ({
    ...row,
    percent: total > 0 ? (row.cents / total) * 100 : 0,
    width: total > 0 ? Math.max(2, (row.cents / total) * 100) : 0,
  }));
}

export function cashFlowMemberOptions(members = []) {
  return [
    { value: "", label: "全部成员" },
    ...(members || []).map(member => ({ value: member.name, label: member.name })),
  ];
}

export function directionLabel(value) {
  return directionLabels[value] || value || "";
}

// 表单校验：错误按字段返回，页面就近显示，不弹 alert。
export function cashFlowFormErrors(values = {}) {
  const errors = {};
  const month = String(values.month ?? "").trim();
  if (!month) errors.month = "请选择月份";
  else if (!isMonth(month)) errors.month = "月份格式为 YYYY-MM";
  const occurredOn = String(values.occurred_on ?? "").trim();
  if (occurredOn) {
    if (!isDate(occurredOn)) {
      errors.occurred_on = "日期格式为 YYYY-MM-DD";
    } else if (month && occurredOn.slice(0, 7) !== month) {
      errors.occurred_on = "日期必须属于所选月份";
    }
  }
  if (!String(values.member ?? "").trim()) errors.member = "请选择成员";
  if (!cashFlowDirections.some(entry => entry.value === values.direction)) errors.direction = "请选择方向";
  if (!String(values.category ?? "").trim()) errors.category = "请填写类别";
  if (amountCents(values.amount) == null) errors.amount = "金额须为正数，最多两位小数";
  return errors;
}

export function cashFlowFormInput(values = {}, id = "") {
  const errors = cashFlowFormErrors(values);
  const first = Object.keys(errors)[0];
  if (first) throw new Error(errors[first]);
  const input = {
    month: String(values.month).trim(),
    member: String(values.member).trim(),
    direction: values.direction,
    category: String(values.category).trim(),
    amount_cents: amountCents(values.amount),
  };
  const occurredOn = String(values.occurred_on ?? "").trim();
  if (occurredOn) input.occurred_on = occurredOn;
  const note = String(values.note ?? "").trim();
  if (note) input.note = note;
  if (id) input.id = id;
  return input;
}

// 明细行的方向只影响文字色，不影响金额正负：支出同样显示正数金额。
export function cashFlowRow(item) {
  return {
    id: item?.id || "",
    month: item?.month || "",
    month_label: monthLabel(item?.month),
    occurred_on: item?.occurred_on || "",
    member: item?.member || "",
    direction: item?.direction || "",
    direction_label: directionLabel(item?.direction),
    category: item?.category || "",
    amount_cents: Number(item?.amount_cents) || 0,
    amount_text: formatMoney(Number(item?.amount_cents) || 0),
    note: item?.note || "",
    source: item?.source || "",
  };
}
