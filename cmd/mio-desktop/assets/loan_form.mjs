import { yuanToCents } from "./purposes.mjs";

export function centsToYuan(cents) {
  const abs = Math.abs(cents);
  return `${Math.trunc(abs / 100)}.${String(abs % 100).padStart(2, "0")}`;
}

export function prepaymentFields(payment = {}) {
  return {
    date: payment.date || "",
    amount: payment.amount_cents == null ? "" : centsToYuan(payment.amount_cents),
    mode: payment.mode || "",
  };
}

export function readPrepayments(rows) {
  const values = [];
  for (const { date, amount, mode } of rows) {
    if (!date && !amount.trim() && !mode) continue;
    if (!date || !amount.trim() || !mode) return { error: "请填写提前还款日期、金额并选择方式" };
    const cents = yuanToCents(amount);
    if (cents == null) return { error: "提前还款金额请用正数填写，单位为元，最多两位小数" };
    values.push({ date, amount_cents: cents, mode });
  }
  return { values };
}

export function prepaymentError(message) {
  const match = message.match(/prepayments\[\d+\]\.(date|amount_cents|mode)\b/);
  if (!match) return message;
  switch (match[1]) {
    case "amount_cents": return "提前还款金额须大于零";
    case "mode": return "请选择缩短期限或减少月供";
    case "date": return message.includes("between")
      ? "提前还款日期须在首期还款日当天或之后，且早于末期还款日"
      : "请填写有效的提前还款日期";
  }
}
