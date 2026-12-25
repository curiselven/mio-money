import assert from "node:assert/strict";
import { test } from "node:test";

import {
  cashFlowImportBatches, cashFlowImportSourceLabels, decodeCsvBytes, defaultImportMember,
  parseCashFlowCsv, parseCsvRows, previewCashFlowImport,
} from "./cash_flow_import.mjs";

const wechatCsv = `微信支付账单明细,,,,,,,,
微信昵称：[示例昵称],,,,,,,,
起始时间：[2026-01-01 00:00:00] 终止时间：[2026-01-31 23:59:59],,,,,,,,
导出类型：[全部],,,,,,,,
导出时间：[2026-02-01 10:00:00],,,,,,,,
,,,,,,,,
共5笔记录,,,,,,,,
收入：1笔 100.00元,,,,,,,,
支出：2笔 125.50元,,,,,,,,
中性交易：1笔 50.00元,,,,,,,,
注：虚拟数据,,,,,,,,
----------------------微信支付账单明细列表--------------------,,,,,,,,
交易时间,交易类型,交易对方,商品,收/支,金额(元),支付方式,当前状态,交易单号,商户单号,备注
2026-01-05 12:30:45,商户消费,虚构超市,"虚构商品,大包装",支出,¥12.50,零钱,支付成功,4200000000000000001,1000000001,/
2026-01-10 09:00:00,微信红包,示例好友,/,收入,¥100.00,零钱,已存入零钱,4200000000000000002,/,/
2026-01-12 18:20:00,零钱通转入,零钱通,转入零钱通,不计收支,¥50.00,零钱,支付成功,4200000000000000003,/,/
2026-01-13 08:00:00,商户消费,虚构小店,虚构商品B,支出,12.345,零钱,支付成功,4200000000000000004,/,/
2026-02-30 12:00:00,商户消费,虚构小店,虚构商品C,支出,10.00,零钱,支付成功,4200000000000000005,/,/
`;

const alipayOldCsv = `支付宝交易记录明细查询
账号:[示例账号]
---------------------------------交易记录明细列表------------------------------------
交易号,商家订单号,交易创建时间,付款时间,最近修改时间,交易来源地,类型,交易对方,商品名称,金额（元）,收/支,交易状态,服务费（元）,成功退款（元）,备注,资金状态
2026010122001000000001,SHOP123,2026-01-01 09:00:00,2026-01-01 09:00:05,2026-01-01 09:00:06,支付宝网站,即时到账交易,虚构商户,虚构商品,88.80,支出,交易成功,0.00,0.00,虚构备注,已支出
2026010222001000000002,,2026-01-02 10:00:00,,2026-01-02 10:01:00,支付宝网站,转账,示例好友,转账,50.00,不计收支,交易关闭,0.00,0.00,,等待付款
2026010322001000000003,SHOP456,2026-01-03 11:00:00,,2026-01-03 11:00:11,支付宝网站,即时到账交易,虚构公司,虚构服务,300.00,收入,交易成功,0.00,0.00,,已收入
------------------------------------------------------------------------------------
共3笔记录
`;

// 支付宝「交易关闭 / 已关闭」的订单没有真实发生收支：收/支 为支出或收入时跳过，
// 与「不计收支」同属跳过；其他方向和其他来源保持原有行为。
const alipayClosedCsv = `支付宝交易记录明细查询
账号:[示例账号]
---------------------------------交易记录明细列表------------------------------------
交易号,商家订单号,交易创建时间,付款时间,最近修改时间,交易来源地,类型,交易对方,商品名称,金额（元）,收/支,交易状态,服务费（元）,成功退款（元）,备注,资金状态
2026010122001000000011,SHOP201,2026-01-01 09:00:00,,2026-01-01 09:01:00,支付宝网站,即时到账交易,虚构铁路,虚构车票,553.00,支出,交易关闭,0.00,0.00,,等待付款
2026010222001000000012,,2026-01-02 10:00:00,,2026-01-02 10:01:00,支付宝网站,转账,示例好友,虚构退款,120.00,收入,交易关闭,0.00,0.00,,等待付款
2026010322001000000013,SHOP203,2026-01-03 11:00:00,,2026-01-03 11:01:00,支付宝网站,即时到账交易,虚构打车,虚构行程,28.50,支出,已关闭,0.00,0.00,,等待付款
2026010422001000000014,SHOP204,2026-01-04 12:00:00,,2026-01-04 12:01:00,支付宝网站,即时到账交易,虚构单车,虚构骑行,abc,支出,交易关闭,0.00,0.00,,等待付款
2026010522001000000015,SHOP205,2026-01-05 13:00:00,,2026-01-05 13:01:00,支付宝网站,即时到账交易,虚构超市,虚构商品,66.60,支出,交易成功,0.00,0.00,,已支出
2026010622001000000016,,2026-01-06 14:00:00,,2026-01-06 14:01:00,支付宝网站,转账,示例好友,转账,50.00,不计收支,交易关闭,0.00,0.00,,等待付款
2026010722001000000017,SHOP207,2026-01-07 15:00:00,,2026-01-07 15:01:00,支付宝网站,即时到账交易,虚构公司,虚构报销,300.00,收入,交易成功,0.00,0.00,,已收入
2026010822001000000018,SHOP208,2026-01-08 16:00:00,,2026-01-08 16:01:00,支付宝网站,即时到账交易,虚构商户,虚构商品,20.00,,交易关闭,0.00,0.00,,等待付款
2026010922001000000019,SHOP209,2026-01-09 17:00:00,,2026-01-09 17:01:00,支付宝网站,即时到账交易,虚构商户,虚构退款,20.00,收入,退款成功,0.00,0.00,,已收入
------------------------------------------------------------------------------------
共9笔记录
`;

// 这段 GBK 字节由 Python 以 gb18030 编码生成，模拟支付宝导出的 GBK CSV；
// 测试先经 decodeCsvBytes 回退解码，再验证新版表头解析。
const alipayNewGbkBase64 = "1qe4trGmvbvS17zHwrzD98+4sunRrwrVy7rFOlvKvsD91cu6xV0KLS0tLS0tLS0tLS0tLS0tLS0tLS0tLS0tLS0tLS0tLS0tvbvS17zHwrzD98+4wdCx7S0tLS0tLS0tLS0tLS0tLS0tLS0tLS0tLS0tLS0tLS0tLQq9u9LXyrG85Cy9u9LXt9bA4Cy9u9LXttS3vSy21Le91cu6xSzJzMa3y7XD9yzK1S/Wpyy98LbuLMrVL7i2v+63vcq9LL270tfXtMysLL270te2qbWlusUsycy80raptaW6xSyxuNeiCjIwMjYtMDEtMDggMDg6MTU6MDAsss3S+8PAyrMs0Om5ubLNzPwscmVzdCoqKkBleGFtcGxlLmNvbSzQ6bm5zNeyzSzWp7P2LDM1LjgwLNPgtu6xpiy9u9LXs8m5piwyMDI2MDEwODIyMDAxMDAwMDAwMDAxLDIwMjYwMTA4MDAwMDEsCjIwMjYtMDEtMDkgMTA6MDA6MDAs16rVy7rssPwsyr7A/brD09EsZnJpZW5kKioqQGV4YW1wbGUuY29tLNeq1csssru8xsrV1qcsMjAwLjAwLNPgtu4svbvS17PJuaYsMjAyNjAxMDkyMjAwMTAwMDAwMDAwMiwsCjIwMjYtMDEtMTUgMjA6MDA6MDAsuaTXysrVyOss0Om5ubmry74sY29ycCoqKkBleGFtcGxlLmNvbSzQ6bm51MLQvSzK1cjrLDEwMDAwLjAwLNPgtu6xpiy9u9LXs8m5piwyMDI2MDExNTIyMDAxMDAwMDAwMDAzLCwK";

test("wechat CSV detects the header after preamble and maps rows", () => {
  const parsed = parseCashFlowCsv(wechatCsv);
  assert.equal(parsed.source, "wechat");
  assert.equal(parsed.source_label, cashFlowImportSourceLabels.wechat);
  assert.equal(parsed.header_line, 13);
  assert.equal(parsed.total, 5);
  assert.equal(parsed.skipped_not_included, 1);
  assert.equal(parsed.invalid.length, 2);
  assert.equal(parsed.rows.length, 2);

  const [expense, income] = parsed.rows;
  assert.equal(expense.line, 14);
  assert.equal(expense.occurred_on, "2026-01-05");
  assert.equal(expense.month, "2026-01");
  assert.equal(expense.direction, "expense");
  assert.equal(expense.category, "商户消费");
  assert.equal(expense.amount_cents, 1250);
  assert.equal(expense.note, "虚构超市 虚构商品,大包装");
  assert.equal(expense.external_id, "wechat:4200000000000000001");

  assert.equal(income.occurred_on, "2026-01-10");
  assert.equal(income.direction, "income");
  assert.equal(income.category, "微信红包");
  assert.equal(income.amount_cents, 10000);
  assert.equal(income.note, "示例好友");
  assert.equal(income.external_id, "wechat:4200000000000000002");

  assert.equal(parsed.invalid[0].line, 17);
  assert.match(parsed.invalid[0].reason, /金额/);
  assert.equal(parsed.invalid[1].line, 18);
  assert.match(parsed.invalid[1].reason, /日期/);
});

test("alipay new GBK export decodes and parses", () => {
  const text = decodeCsvBytes(new Uint8Array(Buffer.from(alipayNewGbkBase64, "base64")));
  assert.match(text, /支付宝交易记录明细查询/);
  const parsed = parseCashFlowCsv(text);
  assert.equal(parsed.source, "alipay");
  assert.equal(parsed.source_label, "支付宝账单");
  assert.equal(parsed.header_line, 4);
  assert.equal(parsed.total, 3);
  assert.equal(parsed.skipped_not_included, 1);
  assert.equal(parsed.invalid.length, 0);
  assert.equal(parsed.rows.length, 2);

  const [expense, income] = parsed.rows;
  assert.equal(expense.occurred_on, "2026-01-08");
  assert.equal(expense.direction, "expense");
  assert.equal(expense.category, "餐饮美食");
  assert.equal(expense.amount_cents, 3580);
  assert.equal(expense.note, "虚构餐厅 虚构套餐");
  assert.equal(expense.external_id, "alipay:2026010822001000000001");

  assert.equal(income.occurred_on, "2026-01-15");
  assert.equal(income.direction, "income");
  assert.equal(income.category, "工资收入");
  assert.equal(income.amount_cents, 1_000_000);
  assert.equal(income.note, "虚构公司 虚构月薪");
  assert.equal(income.external_id, "alipay:2026011522001000000003");
});

test("alipay old header maps 类型/商品名称 and falls back to create time", () => {
  const parsed = parseCashFlowCsv(alipayOldCsv);
  assert.equal(parsed.source, "alipay");
  assert.equal(parsed.header_line, 4);
  assert.equal(parsed.total, 3);
  assert.equal(parsed.skipped_not_included, 1);
  assert.equal(parsed.invalid.length, 0);
  assert.equal(parsed.rows.length, 2);

  const [expense, income] = parsed.rows;
  assert.equal(expense.line, 5);
  assert.equal(expense.occurred_on, "2026-01-01");
  assert.equal(expense.direction, "expense");
  assert.equal(expense.category, "即时到账交易");
  assert.equal(expense.amount_cents, 8880);
  assert.equal(expense.note, "虚构商户 虚构商品");
  assert.equal(expense.external_id, "alipay:2026010122001000000001");

  assert.equal(income.line, 7);
  assert.equal(income.occurred_on, "2026-01-03");
  assert.equal(income.direction, "income");
  assert.equal(income.amount_cents, 30000);
  assert.equal(income.note, "虚构公司 虚构服务");
  assert.equal(income.external_id, "alipay:2026010322001000000003");
});

test("alipay 交易关闭/已关闭 rows with 支出 or 收入 are skipped, not invalid", () => {
  const parsed = parseCashFlowCsv(alipayClosedCsv);
  assert.equal(parsed.source, "alipay");
  assert.equal(parsed.header_line, 4);
  assert.equal(parsed.total, 9);
  assert.equal(parsed.skipped_not_included, 5);
  assert.equal(parsed.invalid.length, 1);
  assert.equal(parsed.invalid[0].line, 12);
  assert.match(parsed.invalid[0].reason, /方向无法识别/);
  assert.equal(parsed.rows.length, 3);

  const [expense, firstIncome, secondIncome] = parsed.rows;
  assert.equal(expense.line, 9);
  assert.equal(expense.occurred_on, "2026-01-05");
  assert.equal(expense.direction, "expense");
  assert.equal(expense.amount_cents, 6660);
  assert.equal(expense.note, "虚构超市 虚构商品");
  assert.equal(expense.external_id, "alipay:2026010522001000000015");

  assert.equal(firstIncome.line, 11);
  assert.equal(firstIncome.direction, "income");
  assert.equal(firstIncome.amount_cents, 30000);
  assert.equal(firstIncome.external_id, "alipay:2026010722001000000017");

  assert.equal(secondIncome.line, 13);
  assert.equal(secondIncome.direction, "income");
  assert.equal(secondIncome.amount_cents, 2000);
  assert.equal(secondIncome.external_id, "alipay:2026010922001000000019");
});

test("交易状态 only changes Alipay behaviour", () => {
  const bank = parseCashFlowCsv(`交易日期,交易金额,收/支,交易对方,摘要,交易状态,交易流水号
2026-07-01,-88.00,支出,虚构商户,消费,交易关闭,BK202607010001
2026-07-02,12.00,收入,虚构商户,退款,已关闭,BK202607020001
`);
  assert.equal(bank.source, "bank");
  assert.equal(bank.total, 2);
  assert.equal(bank.skipped_not_included, 0);
  assert.equal(bank.rows.length, 2);
  assert.equal(bank.rows[0].direction, "expense");
  assert.equal(bank.rows[0].amount_cents, 8800);
  assert.equal(bank.rows[1].direction, "income");
  assert.equal(bank.rows[1].amount_cents, 1200);

  const wechat = parseCashFlowCsv(`交易时间,交易类型,交易对方,商品,收/支,金额(元),交易状态,商户单号
2026-08-01 10:00:00,商户消费,虚构超市,虚构商品,支出,12.50,交易关闭,1000000009
`);
  assert.equal(wechat.source, "wechat");
  assert.equal(wechat.skipped_not_included, 0);
  assert.equal(wechat.rows.length, 1);
  assert.equal(wechat.rows[0].direction, "expense");
  assert.equal(wechat.rows[0].amount_cents, 1250);
});

test("bank CSV maps direction from 收/支, 借贷标志, sign and split columns", () => {
  const withDirection = parseCashFlowCsv(`交易日期,交易金额,收/支,交易对方,摘要,备注,交易流水号
2026-02-01,-128.50,支出,虚构超市,消费,虚构备注,BK202602010001
2026-02-02,"5,000.00",收入,虚构公司,工资,虚构月薪,BK202602020001
2026-02-03,-200.00,不计收支,示例转账,转账,内部,BK202602030001
2026-02-04,abc,支出,虚构,消费,,BK202602040001
`);
  assert.equal(withDirection.source, "bank");
  assert.equal(withDirection.source_label, "银行账单");
  assert.equal(withDirection.total, 4);
  assert.equal(withDirection.skipped_not_included, 1);
  assert.equal(withDirection.invalid.length, 1);
  assert.equal(withDirection.invalid[0].line, 5);
  assert.match(withDirection.invalid[0].reason, /金额/);
  assert.equal(withDirection.rows.length, 2);
  assert.equal(withDirection.rows[0].occurred_on, "2026-02-01");
  assert.equal(withDirection.rows[0].direction, "expense");
  assert.equal(withDirection.rows[0].amount_cents, 12850);
  assert.equal(withDirection.rows[0].category, "消费");
  assert.equal(withDirection.rows[0].note, "虚构超市 消费");
  assert.equal(withDirection.rows[0].external_id, "bank:BK202602010001");
  assert.equal(withDirection.rows[1].direction, "income");
  assert.equal(withDirection.rows[1].amount_cents, 500000);
  assert.equal(withDirection.rows[1].category, "工资");

  const debitCredit = parseCashFlowCsv(`记账日期,交易金额,借贷标志,对方户名,摘要,备注
2026-03-01,-45.60,借,虚构小店,餐饮,午饭
2026-03-02,1000.00,贷,虚构公司,工资,
`);
  assert.equal(debitCredit.source, "bank");
  assert.equal(debitCredit.rows.length, 2);
  assert.equal(debitCredit.rows[0].direction, "expense");
  assert.equal(debitCredit.rows[0].amount_cents, 4560);
  assert.equal(debitCredit.rows[0].note, "虚构小店 餐饮");
  assert.equal(debitCredit.rows[0].external_id, "");
  assert.equal(debitCredit.rows[1].direction, "income");
  assert.equal(debitCredit.rows[1].amount_cents, 100000);

  const signed = parseCashFlowCsv(`交易日期,金额,对方名称,摘要,用途
2026-04-01,-30.00,虚构小店,餐饮,
2026-04-02,200.00,虚构小店,退款,退款
`);
  assert.equal(signed.source, "bank");
  assert.equal(signed.rows[0].direction, "expense");
  assert.equal(signed.rows[0].amount_cents, 3000);
  assert.equal(signed.rows[1].direction, "income");
  assert.equal(signed.rows[1].amount_cents, 20000);

  const split = parseCashFlowCsv(`交易日期,收入金额,支出金额,对方名称,摘要,备注
2026-05-01,0.00,99.90,虚构商店,购物,
2026-05-02,200.00,0.00,虚构公司,报销,虚构报销
2026-05-03,10.00,20.00,虚构某,冲突,
`);
  assert.equal(split.rows.length, 2);
  assert.equal(split.rows[0].direction, "expense");
  assert.equal(split.rows[0].amount_cents, 9990);
  assert.equal(split.rows[1].direction, "income");
  assert.equal(split.rows[1].amount_cents, 20000);
  assert.equal(split.invalid.length, 1);
  assert.match(split.invalid[0].reason, /同时有收入和支出金额/);
});

test("preview deduplicates order ids and no-id tuples, including the second import", () => {
  const parsed = parseCashFlowCsv(wechatCsv);
  const first = previewCashFlowImport(parsed, { member: "示例成员A", existing: [] });
  assert.equal(first.total, 5);
  assert.equal(first.importable_count, 2);
  assert.equal(first.income_count, 1);
  assert.equal(first.income_cents, 10000);
  assert.equal(first.expense_count, 1);
  assert.equal(first.expense_cents, 1250);
  assert.equal(first.duplicates, 0);
  assert.equal(first.not_included, 1);
  assert.equal(first.skipped_total, 3);
  assert.equal(first.preview_rows.length, 2);
  assert.equal(first.importable[0].member, "示例成员A");

  const second = previewCashFlowImport(parsed, {
    member: "示例成员A", existing: first.importable,
  });
  assert.equal(second.importable_count, 0);
  assert.equal(second.duplicates, 2);
  assert.equal(second.skipped_total, 5);
  assert.equal(second.income_cents, 0);

  // 同一单号但方向或金额不同（退款）不与原交易冲突。
  const refund = previewCashFlowImport(parseCashFlowCsv(wechatCsv), {
    member: "示例成员A",
    existing: [{
      occurred_on: "2026-01-05", member: "示例成员A", direction: "expense", category: "商户消费",
      amount_cents: 1250, note: "虚构超市 虚构商品,大包装", external_id: "wechat:4200000000000000001",
    }],
  });
  assert.equal(refund.duplicates, 1);
  assert.equal(refund.importable_count, 1);

  const bank = parseCashFlowCsv(`交易日期,金额,对方名称,摘要
2026-04-01,-30.00,虚构小店,餐饮
2026-04-02,200.00,虚构小店,退款
`);
  const memberA = previewCashFlowImport(bank, {
    member: "示例成员A",
    existing: [{
      occurred_on: "2026-04-01", member: "示例成员A", direction: "expense", category: "餐饮",
      amount_cents: 3000, note: "虚构小店 餐饮",
    }],
  });
  assert.equal(memberA.duplicates, 1);
  assert.equal(memberA.importable_count, 1);
  const memberB = previewCashFlowImport(bank, { member: "示例成员B", existing: [] });
  assert.equal(memberB.duplicates, 0);
  assert.equal(memberB.importable_count, 2);
  assert.equal(memberB.importable[0].member, "示例成员B");
});

test("preview counts duplicate rows inside one file", () => {
  const parsed = parseCashFlowCsv(`交易日期,金额,对方名称,摘要
2026-04-01,-30.00,虚构小店,餐饮
2026-04-01,-30.00,虚构小店,餐饮
`);
  const preview = previewCashFlowImport(parsed, { member: "示例成员A", existing: [] });
  assert.equal(preview.importable_count, 1);
  assert.equal(preview.duplicates, 1);
  assert.equal(preview.skipped_total, 1);
});

test("CSV rows handle quoted commas, escaped quotes and multiline fields", () => {
  const rows = parseCsvRows('a,b,c\r\n"x, y","say ""hi""","line1\nline2"\r\nlast,row,3');
  assert.deepEqual(rows.map(row => row.line), [1, 2, 4]);
  assert.deepEqual(rows[0].cells, ["a", "b", "c"]);
  assert.deepEqual(rows[1].cells, ["x, y", 'say "hi"', "line1\nline2"]);
  assert.deepEqual(rows[2].cells, ["last", "row", "3"]);
});

test("decodeCsvBytes prefers UTF-8 and falls back to GBK", () => {
  const text = decodeCsvBytes(new TextEncoder().encode("﻿交易时间,收/支,金额\n2026-01-01 10:00:00,支出,1.00\n"));
  assert.match(text, /交易时间,收\/支,金额/);
  const gbk = decodeCsvBytes(new Uint8Array(Buffer.from(alipayNewGbkBase64, "base64")));
  assert.match(gbk, /支付宝交易记录明细查询/);
});

test("unrecognized or mismatched files fail with a clear error", () => {
  assert.throws(() => parseCashFlowCsv(""), /CSV 文件为空/);
  assert.throws(() => parseCashFlowCsv("姓名,年龄\n虚构,18\n"), /无法识别账单格式/);
  assert.throws(() => parseCashFlowCsv(alipayOldCsv, { source: "wechat" }), /未找到微信账单表头/);
  assert.throws(() => parseCashFlowCsv("交易时间,交易类型,当前状态,金额(元)\n2026-01-01,消费,成功,1.00\n"), /微信账单表头缺少必需列/);
  assert.throws(() => parseCashFlowCsv(wechatCsv, { source: "other" }), /不支持的账单来源/);
});

test("explicit bank source accepts a header without a direction column", () => {
  const parsed = parseCashFlowCsv(`日期,发生额,对方,摘要
20260105,-12.30,虚构商店,购物
2026/1/6,88.00,虚构公司,报销
`, { source: "bank" });
  assert.equal(parsed.source, "bank");
  assert.deepEqual(parsed.rows.map(row => [row.occurred_on, row.direction, row.amount_cents]), [
    ["2026-01-05", "expense", 1230],
    ["2026-01-06", "income", 8800],
  ]);
});

test("long category falls back to 其他 and long note truncates to 200 runes", () => {
  const longCategory = "类".repeat(41);
  const longDetail = "商".repeat(250);
  const parsed = parseCashFlowCsv(`交易日期,金额,对方名称,摘要
2026-04-01,-30.00,虚构小店,${longCategory}
2026-04-02,-30.00,虚构小店,${longDetail}
`);
  assert.equal(parsed.rows.length, 2);
  assert.equal(parsed.rows[0].category, "其他");
  assert.equal(Array.from(parsed.rows[0].note).length, 46);
  assert.equal(parsed.rows[1].category, "其他");
  assert.equal(Array.from(parsed.rows[1].note).length, 200);
});

test("import batches split at 500 rows and default member prefers filter then 我", () => {
  const items = Array.from({ length: 1201 }, (_, index) => index);
  const batches = cashFlowImportBatches(items, 500);
  assert.deepEqual(batches.map(batch => batch.length), [500, 500, 201]);
  assert.equal(batches[0][0], 0);
  assert.equal(batches[2][200], 1200);
  assert.deepEqual(cashFlowImportBatches([], 500), []);

  const members = [{ name: "示例成员A" }, { name: "我" }];
  assert.equal(defaultImportMember(members, "示例成员A"), "示例成员A");
  assert.equal(defaultImportMember(members, ""), "我");
  assert.equal(defaultImportMember(members, "不存在"), "我");
  assert.equal(defaultImportMember([{ name: "示例成员B" }], ""), "示例成员B");
  assert.equal(defaultImportMember([], ""), "");
});

test("bank file with 交易类型 and 交易单号 is not misread as WeChat", () => {
  const parsed = parseCashFlowCsv(`交易日期,交易时间,交易类型,交易金额,收/支,交易对方,交易单号,摘要
2026-06-01,10:00:00,消费,12.00,支出,虚构超市,BK0001,购物
`);
  assert.equal(parsed.source, "bank");
  assert.equal(parsed.rows.length, 1);
  assert.equal(parsed.rows[0].direction, "expense");
  assert.equal(parsed.rows[0].category, "购物");
  assert.equal(parsed.rows[0].external_id, "bank:BK0001");
});
