import assert from "node:assert/strict";
import test from "node:test";
import { prepaymentError, prepaymentFields, readPrepayments } from "./loan_form.mjs";

// 防止历史回填损失分位、交换方式或把空行写成一笔还款。
test("多笔提前还款回填再读取时保留顺序、金额和方式", () => {
  const payments = [
    { date: "2026-01-31", amount_cents: 101, mode: "reduce_payment" },
    { date: "2026-02-28", amount_cents: 12000, mode: "shorten_periods" },
  ];
  const rows = payments.map(prepaymentFields);
  assert.deepEqual(rows.map(row => row.amount), ["1.01", "120.00"]);
  assert.deepEqual(readPrepayments([rows[0], prepaymentFields(), rows[1]]), { values: payments });
  assert.deepEqual(readPrepayments([prepaymentFields()]), { values: [] });
});

// 防止部分填写的行被跳过，或超过两位小数的金额被四舍五入后保存。
test("缺少日期、金额、方式或金额格式不合法时返回中文提示", () => {
  const row = { date: "2026-02-01", amount: "12.3", mode: "shorten_periods" };
  assert.equal(readPrepayments([row]).values[0].amount_cents, 1230);
  for (const field of ["date", "amount", "mode"]) {
    assert.match(readPrepayments([{ ...row, [field]: "" }]).error, /请填写提前还款/);
  }
  for (const amount of ["1.234", "-1", "1e3"]) {
    assert.match(readPrepayments([{ ...row, amount }]).error, /最多两位小数/);
  }
});

// 防止领域校验的英文错误直接显示，或把末期还款日误提示为可选日期。
test("显示提前还款校验错误时说明准确的日期边界和金额要求", () => {
  assert.match(prepaymentError("prepayments[1].date must be between the first payment date and the last payment date"), /首期还款日当天或之后，且早于末期/);
  assert.equal(prepaymentError("prepayments[0].amount_cents must be > 0"), "提前还款金额须大于零");
  assert.match(prepaymentError('prepayments[0].mode "unknown" must be shorten_periods or reduce_payment'), /缩短期限或减少月供/);
});
