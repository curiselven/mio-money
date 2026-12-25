// 账单导入的纯逻辑：浏览器端解码、CSV 解析、微信/支付宝/银行表头识别、
// 方向/金额/日期/类别/备注归一化，以及与已导入记录去重后的预览汇总。
// 面板只负责文件选择、渲染和调用后端，所有规则都放在这里便于 node 测试。
import { isDate } from "./cash_flows.mjs";

const maxAmountCents = 1_000_000_000_000;
const maxCategoryRunes = 40;
const maxNoteRunes = 200;
const maxExternalIDRunes = 160;

export const cashFlowImportSourceLabels = {
  wechat: "微信账单",
  alipay: "支付宝账单",
  bank: "银行账单",
};

const bankDirectionTokens = {
  expense: ["支出", "借", "借方", "借记", "借(支出)", "出", "D", "DR"],
  income: ["收入", "贷", "贷方", "贷记", "贷(收入)", "入", "C", "CR"],
  skip: ["不计收支", "中性交易"],
};

const sourceSpecs = {
  wechat: {
    label: cashFlowImportSourceLabels.wechat,
    date: ["交易时间"],
    direction: ["收/支"],
    status: [],
    amount: ["金额(元)", "金额"],
    splitIncome: [],
    splitExpense: [],
    category: ["交易类型"],
    counterparty: ["交易对方"],
    detail: ["商品"],
    externalIds: ["交易单号", "商户单号"],
    requiredLabel: "交易时间、收/支、金额(元) 列",
    markers: headers => headers.has("商户单号")
      || (headers.has("交易类型") && (headers.has("交易单号") || headers.has("当前状态") || headers.has("支付方式"))),
  },
  alipay: {
    label: cashFlowImportSourceLabels.alipay,
    date: ["交易时间", "付款时间", "交易创建时间"],
    direction: ["收/支"],
    status: ["交易状态"],
    amount: ["金额", "金额(元)"],
    splitIncome: [],
    splitExpense: [],
    category: ["交易分类", "类型"],
    counterparty: ["交易对方"],
    detail: ["商品说明", "商品名称"],
    externalIds: ["交易订单号", "交易号", "商家订单号"],
    requiredLabel: "交易时间/付款时间、收/支、金额 列",
    markers: headers => headers.has("交易订单号") || headers.has("交易分类")
      || headers.has("对方账号") || headers.has("商品说明") || headers.has("资金状态")
      || headers.has("成功退款(元)")
      || (headers.has("交易号") && (headers.has("商家订单号") || headers.has("商品名称")
        || headers.has("交易创建时间") || headers.has("交易来源地"))),
  },
  bank: {
    label: cashFlowImportSourceLabels.bank,
    date: ["交易日期", "交易时间", "记账日期", "入账日期", "日期"],
    direction: ["收/支", "收支", "借贷标志", "借贷方向", "借贷", "方向"],
    status: [],
    amount: ["交易金额", "金额", "发生额", "金额(元)"],
    splitIncome: ["收入金额", "贷方金额", "存入金额"],
    splitExpense: ["支出金额", "借方金额", "取出金额"],
    category: ["摘要", "交易摘要"],
    counterparty: ["交易对方", "对方户名", "对方名称", "对方", "收款方", "付款方"],
    detail: ["摘要", "交易摘要", "用途", "备注"],
    externalIds: ["交易流水号", "流水号", "交易单号", "订单号", "交易号", "凭证号", "银行流水号"],
    requiredLabel: "日期（交易日期/交易时间/记账日期/入账日期）和金额（交易金额/金额/发生额，或收入金额/支出金额）列",
    markers: () => true,
  },
};

export function decodeCsvBytes(buffer) {
  const bytes = buffer instanceof Uint8Array ? buffer : new Uint8Array(buffer);
  if (bytes.length === 0) return "";
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    return new TextDecoder("gbk").decode(bytes);
  }
}

export function parseCsvRows(text) {
  const source = String(text ?? "").replace(/^\uFEFF/, "");
  const rows = [];
  let cells = [];
  let field = "";
  let inQuotes = false;
  let line = 1;
  let recordLine = 1;
  const finish = () => {
    cells.push(field);
    rows.push({ line: recordLine, cells });
    cells = [];
    field = "";
  };
  for (let i = 0; i < source.length; i += 1) {
    const ch = source[i];
    if (inQuotes) {
      if (ch === '"') {
        if (source[i + 1] === '"') {
          field += '"';
          i += 1;
        } else {
          inQuotes = false;
        }
      } else {
        if (ch === "\n") line += 1;
        field += ch;
      }
      continue;
    }
    if (ch === '"' && field === "") {
      inQuotes = true;
      continue;
    }
    if (ch === ",") {
      cells.push(field);
      field = "";
      continue;
    }
    if (ch === "\r" || ch === "\n") {
      if (ch === "\r" && source[i + 1] === "\n") i += 1;
      finish();
      line += 1;
      recordLine = line;
      continue;
    }
    field += ch;
  }
  if (field !== "" || cells.length > 0) finish();
  return rows;
}

function cellText(value) {
  return String(value ?? "")
    .replace(/\uFEFF/g, "")
    .replace(/\u0000/g, "")
    .replace(/[\r\n\t]+/g, " ")
    .trim();
}

function optionalText(value) {
  const text = cellText(value);
  return text === "/" ? "" : text;
}

function runeLength(text) {
  return Array.from(String(text ?? "")).length;
}

function truncateRunes(text, max) {
  const chars = Array.from(String(text ?? ""));
  return chars.length > max ? chars.slice(0, max).join("") : String(text ?? "");
}

function normalizeHeader(value) {
  return cellText(value).replace(/（/g, "(").replace(/）/g, ")").replace(/\s+/g, "");
}

function headerIndexMap(cells) {
  const map = new Map();
  cells.forEach((cell, index) => {
    const name = normalizeHeader(cell);
    if (name && !map.has(name)) map.set(name, index);
  });
  return map;
}

function columnIndex(headers, aliases) {
  for (const alias of aliases) {
    if (headers.has(alias)) return headers.get(alias);
  }
  return -1;
}

function columnIndexes(headers, aliases) {
  const out = [];
  for (const alias of aliases) {
    const index = headers.get(alias);
    if (index !== undefined && !out.includes(index)) out.push(index);
  }
  return out;
}

function requiredHeaders(source, headers) {
  const spec = sourceSpecs[source];
  if (columnIndex(headers, spec.date) < 0) return false;
  if (source === "bank") {
    return columnIndex(headers, spec.amount) >= 0
      || columnIndex(headers, spec.splitIncome) >= 0
      || columnIndex(headers, spec.splitExpense) >= 0;
  }
  return columnIndex(headers, spec.direction) >= 0 && columnIndex(headers, spec.amount) >= 0;
}

function looksLikeBank(headers) {
  return ["交易日期", "记账日期", "入账日期", "借贷标志", "借贷方向", "借贷", "收入金额", "支出金额",
    "贷方金额", "借方金额", "存入金额", "取出金额", "摘要", "交易摘要", "对方户名", "对方名称",
    "发生额", "交易流水号", "流水号", "凭证号"].some(name => headers.has(name));
}

function detectSource(headers) {
  const wechatMarked = sourceSpecs.wechat.markers(headers);
  const alipayMarked = sourceSpecs.alipay.markers(headers);
  if (wechatMarked && requiredHeaders("wechat", headers)) return { source: "wechat" };
  if (alipayMarked && requiredHeaders("alipay", headers)) return { source: "alipay" };
  if (requiredHeaders("bank", headers) && ((!wechatMarked && !alipayMarked) || looksLikeBank(headers))) {
    return { source: "bank" };
  }
  if (wechatMarked) {
    return { error: `微信账单表头缺少必需列（${sourceSpecs.wechat.requiredLabel}）` };
  }
  if (alipayMarked) {
    return { error: `支付宝账单表头缺少必需列（${sourceSpecs.alipay.requiredLabel}）` };
  }
  return {};
}

function findHeader(rows, wanted) {
  let markerError = "";
  for (const row of rows) {
    const headers = headerIndexMap(row.cells);
    if (headers.size === 0) continue;
    if (wanted !== "auto") {
      if (requiredHeaders(wanted, headers)) return { row, headers, source: wanted };
      continue;
    }
    const detected = detectSource(headers);
    if (detected.error) {
      if (!markerError) markerError = detected.error;
      continue;
    }
    if (detected.source) return { row, headers, source: detected.source };
  }
  if (wanted !== "auto") {
    const spec = sourceSpecs[wanted];
    throw new Error(`未找到${spec.label}表头（需要 ${spec.requiredLabel}）`);
  }
  if (markerError) throw new Error(markerError);
  throw new Error("无法识别账单格式：未找到微信、支付宝或银行账单的表头，请确认文件是导出的 CSV 账单");
}

function firstRaw(cells, indexes) {
  for (const index of indexes) {
    const text = cellText(cells[index]);
    if (text) return text;
  }
  return "";
}

function firstOptional(cells, indexes) {
  for (const index of indexes) {
    const text = optionalText(cells[index]);
    if (text) return text;
  }
  return "";
}

function isBlankRow(cells) {
  return !cells.some(cell => cellText(cell) !== "");
}

function isFooterRow(cells) {
  const values = cells.map(cellText).filter(Boolean);
  if (values.length !== 1) return false;
  const text = values[0];
  return /^[-—–=_*]{5,}$/.test(text)
    || /^共\s*\d+\s*笔/.test(text)
    || /^(收入|支出|中性交易|收入合计|支出合计)[:：]/.test(text);
}

function normalizeImportDate(value) {
  const raw = cellText(value);
  if (!raw) return "";
  const separated = /^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})(?:[ T].*)?$/.exec(raw);
  if (separated) {
    const iso = `${separated[1]}-${String(Number(separated[2])).padStart(2, "0")}-${String(Number(separated[3])).padStart(2, "0")}`;
    return isDate(iso) ? iso : "";
  }
  const compact = /^(\d{4})(\d{2})(\d{2})(?:\d{6})?$/.exec(raw)
    || /^(\d{4})(\d{2})(\d{2})[ T]\d{6}$/.exec(raw);
  if (compact) {
    const iso = `${compact[1]}-${compact[2]}-${compact[3]}`;
    return isDate(iso) ? iso : "";
  }
  return "";
}

function analyzeAmount(raw) {
  const shown = cellText(raw);
  if (!shown) return { state: "empty" };
  const cleaned = shown
    .replace(/[¥￥,，\s]/g, "")
    .replace(/－/g, "-")
    .replace(/＋/g, "+");
  const match = /^([+-])?(\d{1,12})(?:\.(\d{1,2}))?$/.exec(cleaned);
  if (!match) return { state: "invalid", reason: `金额无法解析：${shown}` };
  const cents = Number(match[2]) * 100 + Number((match[3] || "").padEnd(2, "0"));
  if (!Number.isSafeInteger(cents)) return { state: "invalid", reason: `金额无法解析：${shown}` };
  if (cents === 0) return { state: "zero" };
  if (cents > maxAmountCents) return { state: "invalid", reason: "金额超过上限" };
  return { state: "value", cents, sign: match[1] === "-" ? -1 : 1 };
}

function mapBankDirection(value) {
  const text = cellText(value).replace(/（/g, "(").replace(/）/g, ")").replace(/\s+/g, "").toUpperCase();
  if (!text) return "";
  if (bankDirectionTokens.skip.includes(text)) return "skip";
  if (bankDirectionTokens.expense.includes(text)) return "expense";
  if (bankDirectionTokens.income.includes(text)) return "income";
  return "";
}

function importCategory(raw) {
  const text = optionalText(raw);
  if (!text || runeLength(text) > maxCategoryRunes) return "其他";
  return text;
}

function importNote(counterparty, detail) {
  const parts = [];
  for (const value of [counterparty, detail]) {
    const text = optionalText(value);
    if (text && !parts.includes(text)) parts.push(text);
  }
  return truncateRunes(parts.join(" "), maxNoteRunes);
}

function importExternalID(source, raw) {
  const value = optionalText(raw);
  if (!value) return "";
  return truncateRunes(`${source}:${value}`, maxExternalIDRunes);
}

function buildRow(source, cols, cells, { occurredOn, direction, amountCents }) {
  return {
    occurred_on: occurredOn,
    month: occurredOn.slice(0, 7),
    direction,
    category: importCategory(firstOptional(cells, cols.category)),
    amount_cents: amountCents,
    note: importNote(firstOptional(cells, cols.counterparty), firstOptional(cells, cols.detail)),
    external_id: importExternalID(source, firstOptional(cells, cols.external)),
  };
}

function parseStandardRow(source, cols, cells) {
  const directionIndex = cols.direction[0];
  const directionRaw = directionIndex === undefined ? "" : cellText(cells[directionIndex]);
  if (directionRaw === "不计收支" || directionRaw === "/") return { status: "skip" };
  const direction = directionRaw === "支出" ? "expense" : directionRaw === "收入" ? "income" : "";
  if (!direction) return { status: "invalid", reason: `方向无法识别：${directionRaw || "空"}` };

  // 支付宝「交易关闭 / 已关闭」的订单并没有真实发生收支，和「不计收支」一样跳过。
  if (source === "alipay") {
    const status = firstRaw(cells, cols.status);
    if (status === "交易关闭" || status === "已关闭") return { status: "skip" };
  }

  const dateRaw = firstRaw(cells, cols.date);
  if (!dateRaw) return { status: "invalid", reason: "日期为空" };
  const occurredOn = normalizeImportDate(dateRaw);
  if (!occurredOn) return { status: "invalid", reason: `日期无法解析：${dateRaw}` };

  const amount = analyzeAmount(firstRaw(cells, cols.amount));
  if (amount.state === "empty") return { status: "invalid", reason: "金额为空" };
  if (amount.state === "zero") return { status: "invalid", reason: "金额须大于 0" };
  if (amount.state === "invalid") return { status: "invalid", reason: amount.reason };

  return {
    status: "row",
    row: buildRow(source, cols, cells, { occurredOn, direction, amountCents: amount.cents }),
  };
}

function parseBankRow(source, cols, cells) {
  let direction = "";
  let amountCents = 0;
  let decided = false;

  if (cols.splitIncome.length > 0 || cols.splitExpense.length > 0) {
    const income = analyzeAmount(firstRaw(cells, cols.splitIncome));
    const expense = analyzeAmount(firstRaw(cells, cols.splitExpense));
    if (income.state === "invalid") return { status: "invalid", reason: income.reason };
    if (expense.state === "invalid") return { status: "invalid", reason: expense.reason };
    if (income.state === "value" && expense.state === "value") {
      return { status: "invalid", reason: "同时有收入和支出金额" };
    }
    if (income.state === "value") {
      direction = "income";
      amountCents = income.cents;
      decided = true;
    } else if (expense.state === "value") {
      direction = "expense";
      amountCents = expense.cents;
      decided = true;
    } else if (income.state === "zero" || expense.state === "zero") {
      if (cols.amount.length === 0) return { status: "invalid", reason: "金额须大于 0" };
    } else if (cols.amount.length === 0) {
      return { status: "invalid", reason: "金额为空" };
    }
  }

  let sign = 1;
  if (!decided) {
    const amount = analyzeAmount(firstRaw(cells, cols.amount));
    if (amount.state === "empty") return { status: "invalid", reason: "金额为空" };
    if (amount.state === "zero") return { status: "invalid", reason: "金额须大于 0" };
    if (amount.state === "invalid") return { status: "invalid", reason: amount.reason };
    amountCents = amount.cents;
    sign = amount.sign;
    const directionRaw = firstOptional(cells, cols.direction);
    if (directionRaw) {
      const mapped = mapBankDirection(directionRaw);
      if (mapped === "skip") return { status: "skip" };
      if (!mapped) return { status: "invalid", reason: `方向无法识别：${directionRaw}` };
      direction = mapped;
    } else {
      direction = sign < 0 ? "expense" : "income";
    }
  }

  const dateRaw = firstRaw(cells, cols.date);
  if (!dateRaw) return { status: "invalid", reason: "日期为空" };
  const occurredOn = normalizeImportDate(dateRaw);
  if (!occurredOn) return { status: "invalid", reason: `日期无法解析：${dateRaw}` };

  return {
    status: "row",
    row: buildRow(source, cols, cells, { occurredOn, direction, amountCents }),
  };
}

export function parseCashFlowCsv(text, { source = "auto" } = {}) {
  const wanted = source && source !== "auto" ? source : "auto";
  if (wanted !== "auto" && !sourceSpecs[wanted]) throw new Error(`不支持的账单来源：${source}`);
  const rows = parseCsvRows(text);
  if (rows.length === 0) throw new Error("CSV 文件为空");

  const found = findHeader(rows, wanted);
  const spec = sourceSpecs[found.source];
  const cols = {
    date: columnIndexes(found.headers, spec.date),
    direction: columnIndexes(found.headers, spec.direction),
    status: columnIndexes(found.headers, spec.status),
    amount: columnIndexes(found.headers, spec.amount),
    splitIncome: columnIndexes(found.headers, spec.splitIncome),
    splitExpense: columnIndexes(found.headers, spec.splitExpense),
    category: columnIndexes(found.headers, spec.category),
    counterparty: columnIndexes(found.headers, spec.counterparty),
    detail: columnIndexes(found.headers, spec.detail),
    external: columnIndexes(found.headers, spec.externalIds),
  };
  const result = {
    source: found.source,
    source_label: spec.label,
    header_line: found.row.line,
    total: 0,
    rows: [],
    skipped_not_included: 0,
    invalid: [],
  };
  const headerPosition = rows.indexOf(found.row);
  for (let i = headerPosition + 1; i < rows.length; i += 1) {
    const row = rows[i];
    if (isBlankRow(row.cells)) continue;
    if (isFooterRow(row.cells)) break;
    result.total += 1;
    const parsed = found.source === "bank"
      ? parseBankRow(found.source, cols, row.cells)
      : parseStandardRow(found.source, cols, row.cells);
    if (parsed.status === "skip") {
      result.skipped_not_included += 1;
    } else if (parsed.status === "invalid") {
      result.invalid.push({ line: row.line, reason: parsed.reason });
    } else {
      result.rows.push({ line: row.line, ...parsed.row });
    }
  }
  return result;
}

function externalDedupKey(row) {
  return `id\u0000${row.external_id || ""}\u0000${row.direction || ""}\u0000${Number(row.amount_cents) || 0}`;
}

function compositeDedupKey(row) {
  return `row\u0000${row.occurred_on || ""}\u0000${Number(row.amount_cents) || 0}\u0000${row.direction || ""}`
    + `\u0000${String(row.member ?? "").trim().toLowerCase()}\u0000${row.category || ""}\u0000${row.note || ""}`;
}

export function previewCashFlowImport(parsed, { member = "", existing = [] } = {}) {
  if (!parsed) return null;
  const existingExternal = new Set();
  const existingComposite = new Set();
  for (const row of existing || []) {
    if (!row) continue;
    if (row.external_id) existingExternal.add(externalDedupKey(row));
    existingComposite.add(compositeDedupKey(row));
  }
  const seenExternal = new Set();
  const seenComposite = new Set();
  const importable = [];
  let duplicates = 0;
  for (const row of parsed.rows || []) {
    if (row.external_id) {
      const key = externalDedupKey(row);
      if (existingExternal.has(key) || seenExternal.has(key)) {
        duplicates += 1;
        continue;
      }
      seenExternal.add(key);
    } else {
      const key = compositeDedupKey({ ...row, member });
      if (existingComposite.has(key) || seenComposite.has(key)) {
        duplicates += 1;
        continue;
      }
      seenComposite.add(key);
    }
    importable.push({ ...row, member });
  }
  let incomeCount = 0;
  let incomeCents = 0;
  let expenseCount = 0;
  let expenseCents = 0;
  for (const row of importable) {
    if (row.direction === "income") {
      incomeCount += 1;
      incomeCents += row.amount_cents;
    } else if (row.direction === "expense") {
      expenseCount += 1;
      expenseCents += row.amount_cents;
    }
  }
  const invalid = parsed.invalid || [];
  return {
    source: parsed.source,
    source_label: parsed.source_label,
    header_line: parsed.header_line,
    total: parsed.total,
    member,
    importable,
    importable_count: importable.length,
    income_count: incomeCount,
    income_cents: incomeCents,
    expense_count: expenseCount,
    expense_cents: expenseCents,
    duplicates,
    not_included: parsed.skipped_not_included || 0,
    invalid,
    skipped_total: (parsed.skipped_not_included || 0) + duplicates + invalid.length,
    preview_rows: importable.slice(0, 5),
  };
}

export function cashFlowImportBatches(items = [], size = 500) {
  const step = Number.isInteger(size) && size > 0 ? size : 500;
  const batches = [];
  for (let i = 0; i < (items || []).length; i += step) {
    batches.push(items.slice(i, i + step));
  }
  return batches;
}

export function defaultImportMember(members = [], current = "") {
  const names = (members || []).map(entry => entry?.name).filter(Boolean);
  if (current && names.includes(current)) return current;
  if (names.includes("我")) return "我";
  return names[0] || "";
}
