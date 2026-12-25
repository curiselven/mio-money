package billimport

import (
	"encoding/base64"
	"strings"
	"testing"
)

const wechatCSV = `微信支付账单明细,,,,,,,,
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
`

const alipayOldCSV = `支付宝交易记录明细查询
账号:[示例账号]
---------------------------------交易记录明细列表------------------------------------
交易号,商家订单号,交易创建时间,付款时间,最近修改时间,交易来源地,类型,交易对方,商品名称,金额（元）,收/支,交易状态,服务费（元）,成功退款（元）,备注,资金状态
2026010122001000000001,SHOP123,2026-01-01 09:00:00,2026-01-01 09:00:05,2026-01-01 09:00:06,支付宝网站,即时到账交易,虚构商户,虚构商品,88.80,支出,交易成功,0.00,0.00,虚构备注,已支出
2026010222001000000002,,2026-01-02 10:00:00,,2026-01-02 10:01:00,支付宝网站,转账,示例好友,转账,50.00,不计收支,交易关闭,0.00,0.00,,等待付款
2026010322001000000003,SHOP456,2026-01-03 11:00:00,,2026-01-03 11:00:11,支付宝网站,即时到账交易,虚构公司,虚构服务,300.00,收入,交易成功,0.00,0.00,,已收入
------------------------------------------------------------------------------------
共3笔记录
`

// 这段 GBK 字节由 Python 以 gb18030 编码生成，模拟支付宝导出的 GBK CSV。
const alipayNewGbkBase64 = "1qe4trGmvbvS17zHwrzD98+4sunRrwrVy7rFOlvKvsD91cu6xV0KLS0tLS0tLS0tLS0tLS0tLS0tLS0tLS0tLS0tLS0tLS0tvbvS17zHwrzD98+4wdCx7S0tLS0tLS0tLS0tLS0tLS0tLS0tLS0tLS0tLS0tLS0tLQq9u9LXyrG85Cy9u9LXt9bA4Cy9u9LXttS3vSy21Le91cu6xSzJzMa3y7XD9yzK1S/Wpyy98LbuLMrVL7i2v+63vcq9LL270tfXtMysLL270te2qbWlusUsycy80raptaW6xSyxuNeiCjIwMjYtMDEtMDggMDg6MTU6MDAsss3S+8PAyrMs0Om5ubLNzPwscmVzdCoqKkBleGFtcGxlLmNvbSzQ6bm5zNeyzSzWp7P2LDM1LjgwLNPgtu6xpiy9u9LXs8m5piwyMDI2MDEwODIyMDAxMDAwMDAwMDAxLDIwMjYwMTA4MDAwMDEsCjIwMjYtMDEtMDkgMTA6MDA6MDAs16rVy7rssPwsyr7A/brD09EsZnJpZW5kKioqQGV4YW1wbGUuY29tLNeq1csssru8xsrV1qcsMjAwLjAwLNPgtu4svbvS17PJuaYsMjAyNjAxMDkyMjAwMTAwMDAwMDAwMiwsCjIwMjYtMDEtMTUgMjA6MDA6MDAsuaTXysrVyOss0Om5ubmry74sY29ycCoqKkBleGFtcGxlLmNvbSzQ6bm51MLQvSzK1cjrLDEwMDAwLjAwLNPgtu6xpiy9u9LXs8m5piwyMDI2MDExNTIyMDAxMDAwMDAwMDAzLCwK"

func TestParseWeChatCSV(t *testing.T) {
	parsed, err := Parse(wechatCSV, "")
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Source != SourceWeChat || parsed.SourceLabel != "微信账单" || parsed.HeaderLine != 13 ||
		parsed.Total != 5 || parsed.SkippedNotIncluded != 1 || len(parsed.Invalid) != 2 || len(parsed.Rows) != 2 {
		t.Fatalf("parsed = %+v", parsed)
	}
	expense, income := parsed.Rows[0], parsed.Rows[1]
	if expense.Line != 14 || expense.OccurredOn != "2026-01-05" || expense.Month != "2026-01" ||
		expense.Direction != "expense" || expense.Category != "商户消费" || expense.AmountCents != 1250 ||
		expense.Note != "虚构超市 虚构商品,大包装" || expense.ExternalID != "wechat:4200000000000000001" {
		t.Fatalf("expense = %+v", expense)
	}
	if income.OccurredOn != "2026-01-10" || income.Direction != "income" || income.Category != "微信红包" ||
		income.AmountCents != 10000 || income.Note != "示例好友" || income.ExternalID != "wechat:4200000000000000002" {
		t.Fatalf("income = %+v", income)
	}
	if parsed.Invalid[0].Line != 17 || !strings.Contains(parsed.Invalid[0].Reason, "金额") ||
		parsed.Invalid[1].Line != 18 || !strings.Contains(parsed.Invalid[1].Reason, "日期") {
		t.Fatalf("invalid = %+v", parsed.Invalid)
	}
}

func TestParseAlipayNewGBKExport(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString(alipayNewGbkBase64)
	if err != nil {
		t.Fatal(err)
	}
	text, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "支付宝交易记录明细查询") {
		t.Fatalf("decoded = %q", text)
	}
	parsed, err := Parse(text, "")
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Source != SourceAlipay || parsed.SourceLabel != "支付宝账单" || parsed.HeaderLine != 4 ||
		parsed.Total != 3 || parsed.SkippedNotIncluded != 1 || len(parsed.Invalid) != 0 || len(parsed.Rows) != 2 {
		t.Fatalf("parsed = %+v", parsed)
	}
	expense, income := parsed.Rows[0], parsed.Rows[1]
	if expense.OccurredOn != "2026-01-08" || expense.Direction != "expense" || expense.Category != "餐饮美食" ||
		expense.AmountCents != 3580 || expense.Note != "虚构餐厅 虚构套餐" ||
		expense.ExternalID != "alipay:2026010822001000000001" {
		t.Fatalf("expense = %+v", expense)
	}
	if income.OccurredOn != "2026-01-15" || income.Direction != "income" || income.Category != "工资收入" ||
		income.AmountCents != 1_000_000 || income.Note != "虚构公司 虚构月薪" ||
		income.ExternalID != "alipay:2026011522001000000003" {
		t.Fatalf("income = %+v", income)
	}
}

func TestParseAlipayOldHeader(t *testing.T) {
	parsed, err := Parse(alipayOldCSV, "")
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Source != SourceAlipay || parsed.HeaderLine != 4 || parsed.Total != 3 ||
		parsed.SkippedNotIncluded != 1 || len(parsed.Invalid) != 0 || len(parsed.Rows) != 2 {
		t.Fatalf("parsed = %+v", parsed)
	}
	expense, income := parsed.Rows[0], parsed.Rows[1]
	if expense.Line != 5 || expense.OccurredOn != "2026-01-01" || expense.Direction != "expense" ||
		expense.Category != "即时到账交易" || expense.AmountCents != 8880 ||
		expense.Note != "虚构商户 虚构商品" || expense.ExternalID != "alipay:2026010122001000000001" {
		t.Fatalf("expense = %+v", expense)
	}
	if income.Line != 7 || income.OccurredOn != "2026-01-03" || income.Direction != "income" ||
		income.AmountCents != 30000 || income.Note != "虚构公司 虚构服务" ||
		income.ExternalID != "alipay:2026010322001000000003" {
		t.Fatalf("income = %+v", income)
	}
}

// 支付宝「交易关闭 / 已关闭」的订单没有真实发生收支：收/支 为支出或收入时跳过，
// 与「不计收支」同属跳过；其他方向和其他来源保持原有行为。
const alipayClosedCSV = `支付宝交易记录明细查询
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
`

func TestParseAlipayClosedStatusSkipsRows(t *testing.T) {
	parsed, err := Parse(alipayClosedCSV, "")
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Source != SourceAlipay || parsed.HeaderLine != 4 || parsed.Total != 9 ||
		parsed.SkippedNotIncluded != 5 || len(parsed.Invalid) != 1 || len(parsed.Rows) != 3 {
		t.Fatalf("parsed = %+v", parsed)
	}
	if parsed.Invalid[0].Line != 12 || !strings.Contains(parsed.Invalid[0].Reason, "方向无法识别") {
		t.Fatalf("invalid = %+v", parsed.Invalid)
	}
	expense, firstIncome, secondIncome := parsed.Rows[0], parsed.Rows[1], parsed.Rows[2]
	if expense.Line != 9 || expense.OccurredOn != "2026-01-05" || expense.Direction != "expense" ||
		expense.AmountCents != 6660 || expense.Note != "虚构超市 虚构商品" ||
		expense.ExternalID != "alipay:2026010522001000000015" {
		t.Fatalf("expense = %+v", expense)
	}
	if firstIncome.Line != 11 || firstIncome.Direction != "income" || firstIncome.AmountCents != 30000 ||
		firstIncome.ExternalID != "alipay:2026010722001000000017" {
		t.Fatalf("firstIncome = %+v", firstIncome)
	}
	if secondIncome.Line != 13 || secondIncome.Direction != "income" || secondIncome.AmountCents != 2000 ||
		secondIncome.ExternalID != "alipay:2026010922001000000019" {
		t.Fatalf("secondIncome = %+v", secondIncome)
	}
}

func TestParseClosedStatusOnlyAffectsAlipay(t *testing.T) {
	bank, err := Parse(`交易日期,交易金额,收/支,交易对方,摘要,交易状态,交易流水号
2026-07-01,-88.00,支出,虚构商户,消费,交易关闭,BK202607010001
2026-07-02,12.00,收入,虚构商户,退款,已关闭,BK202607020001
`, "")
	if err != nil {
		t.Fatal(err)
	}
	if bank.Source != SourceBank || bank.Total != 2 || bank.SkippedNotIncluded != 0 || len(bank.Rows) != 2 ||
		bank.Rows[0].Direction != "expense" || bank.Rows[0].AmountCents != 8800 ||
		bank.Rows[1].Direction != "income" || bank.Rows[1].AmountCents != 1200 {
		t.Fatalf("bank = %+v", bank)
	}

	wechat, err := Parse(`交易时间,交易类型,交易对方,商品,收/支,金额(元),交易状态,商户单号
2026-08-01 10:00:00,商户消费,虚构超市,虚构商品,支出,12.50,交易关闭,1000000009
`, "")
	if err != nil {
		t.Fatal(err)
	}
	if wechat.Source != SourceWeChat || wechat.SkippedNotIncluded != 0 || len(wechat.Rows) != 1 ||
		wechat.Rows[0].Direction != "expense" || wechat.Rows[0].AmountCents != 1250 {
		t.Fatalf("wechat = %+v", wechat)
	}
}

func TestParseBankCSV(t *testing.T) {
	withDirection, err := Parse(`交易日期,交易金额,收/支,交易对方,摘要,备注,交易流水号
2026-02-01,-128.50,支出,虚构超市,消费,虚构备注,BK202602010001
2026-02-02,"5,000.00",收入,虚构公司,工资,虚构月薪,BK202602020001
2026-02-03,-200.00,不计收支,示例转账,转账,内部,BK202602030001
2026-02-04,abc,支出,虚构,消费,,BK202602040001
`, "")
	if err != nil {
		t.Fatal(err)
	}
	if withDirection.Source != SourceBank || withDirection.SourceLabel != "银行账单" ||
		withDirection.Total != 4 || withDirection.SkippedNotIncluded != 1 ||
		len(withDirection.Invalid) != 1 || withDirection.Invalid[0].Line != 5 ||
		!strings.Contains(withDirection.Invalid[0].Reason, "金额") || len(withDirection.Rows) != 2 {
		t.Fatalf("withDirection = %+v", withDirection)
	}
	first, second := withDirection.Rows[0], withDirection.Rows[1]
	if first.OccurredOn != "2026-02-01" || first.Direction != "expense" || first.AmountCents != 12850 ||
		first.Category != "消费" || first.Note != "虚构超市 消费" || first.ExternalID != "bank:BK202602010001" {
		t.Fatalf("first = %+v", first)
	}
	if second.Direction != "income" || second.AmountCents != 500000 || second.Category != "工资" {
		t.Fatalf("second = %+v", second)
	}

	debitCredit, err := Parse(`记账日期,交易金额,借贷标志,对方户名,摘要,备注
2026-03-01,-45.60,借,虚构小店,餐饮,午饭
2026-03-02,1000.00,贷,虚构公司,工资,
`, "")
	if err != nil {
		t.Fatal(err)
	}
	if debitCredit.Source != SourceBank || len(debitCredit.Rows) != 2 ||
		debitCredit.Rows[0].Direction != "expense" || debitCredit.Rows[0].AmountCents != 4560 ||
		debitCredit.Rows[0].Note != "虚构小店 餐饮" || debitCredit.Rows[0].ExternalID != "" ||
		debitCredit.Rows[1].Direction != "income" || debitCredit.Rows[1].AmountCents != 100000 {
		t.Fatalf("debitCredit = %+v", debitCredit)
	}

	signed, err := Parse(`交易日期,金额,对方名称,摘要,用途
2026-04-01,-30.00,虚构小店,餐饮,
2026-04-02,200.00,虚构小店,退款,退款
`, "")
	if err != nil {
		t.Fatal(err)
	}
	if signed.Source != SourceBank || signed.Rows[0].Direction != "expense" || signed.Rows[0].AmountCents != 3000 ||
		signed.Rows[1].Direction != "income" || signed.Rows[1].AmountCents != 20000 {
		t.Fatalf("signed = %+v", signed)
	}

	split, err := Parse(`交易日期,收入金额,支出金额,对方名称,摘要,备注
2026-05-01,0.00,99.90,虚构商店,购物,
2026-05-02,200.00,0.00,虚构公司,报销,虚构报销
2026-05-03,10.00,20.00,虚构某,冲突,
`, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(split.Rows) != 2 || split.Rows[0].Direction != "expense" || split.Rows[0].AmountCents != 9990 ||
		split.Rows[1].Direction != "income" || split.Rows[1].AmountCents != 20000 ||
		len(split.Invalid) != 1 || !strings.Contains(split.Invalid[0].Reason, "同时有收入和支出金额") {
		t.Fatalf("split = %+v", split)
	}
}

func TestParseCSVQuotedRows(t *testing.T) {
	rows := parseCSVRows("a,b,c\r\n\"x, y\",\"say \"\"hi\"\"\",\"line1\nline2\"\r\nlast,row,3")
	if len(rows) != 3 || rows[0].line != 1 || rows[1].line != 2 || rows[2].line != 4 {
		t.Fatalf("rows = %+v", rows)
	}
	want := [][]string{{"a", "b", "c"}, {"x, y", `say "hi"`, "line1\nline2"}, {"last", "row", "3"}}
	for i, cells := range want {
		if strings.Join(rows[i].cells, "|") != strings.Join(cells, "|") {
			t.Fatalf("row %d cells = %q, want %q", i, rows[i].cells, cells)
		}
	}
}

func TestDecodePrefersUTF8AndFallsBackToGBK(t *testing.T) {
	text, err := Decode(append([]byte{0xEF, 0xBB, 0xBF}, []byte("交易时间,收/支,金额\n2026-01-01 10:00:00,支出,1.00\n")...))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "交易时间,收/支,金额") || strings.HasPrefix(text, "\uFEFF") {
		t.Fatalf("utf8 text = %q", text)
	}
	data, err := base64.StdEncoding.DecodeString(alipayNewGbkBase64)
	if err != nil {
		t.Fatal(err)
	}
	gbk, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gbk, "支付宝交易记录明细查询") {
		t.Fatalf("gbk text = %q", gbk)
	}
}

func TestParseErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		text   string
		source string
		want   string
	}{
		{"empty", "", "", "CSV 文件为空"},
		{"unrecognized", "姓名,年龄\n虚构,18\n", "", "无法识别账单格式"},
		{"mismatched source", alipayOldCSV, "wechat", "未找到微信账单表头"},
		{"missing required columns", "交易时间,交易类型,当前状态,金额(元)\n2026-01-01,消费,成功,1.00\n", "", "微信账单表头缺少必需列"},
		{"unsupported source", wechatCSV, "other", "不支持的账单来源"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.text, tc.source)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestParseExplicitBankWithoutDirection(t *testing.T) {
	parsed, err := Parse(`日期,发生额,对方,摘要
20260105,-12.30,虚构商店,购物
2026/1/6,88.00,虚构公司,报销
`, "bank")
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Source != SourceBank || len(parsed.Rows) != 2 {
		t.Fatalf("parsed = %+v", parsed)
	}
	if parsed.Rows[0].OccurredOn != "2026-01-05" || parsed.Rows[0].Direction != "expense" || parsed.Rows[0].AmountCents != 1230 ||
		parsed.Rows[1].OccurredOn != "2026-01-06" || parsed.Rows[1].Direction != "income" || parsed.Rows[1].AmountCents != 8800 {
		t.Fatalf("rows = %+v", parsed.Rows)
	}
}

func TestParseTruncatesLongCategoryAndNote(t *testing.T) {
	longCategory := strings.Repeat("类", 41)
	longDetail := strings.Repeat("商", 250)
	parsed, err := Parse("交易日期,金额,对方名称,摘要\n2026-04-01,-30.00,虚构小店,"+longCategory+"\n2026-04-02,-30.00,虚构小店,"+longDetail+"\n", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Rows) != 2 {
		t.Fatalf("rows = %+v", parsed.Rows)
	}
	if parsed.Rows[0].Category != "其他" || len([]rune(parsed.Rows[0].Note)) != 46 {
		t.Fatalf("row 0 = %+v", parsed.Rows[0])
	}
	if parsed.Rows[1].Category != "其他" || len([]rune(parsed.Rows[1].Note)) != 200 {
		t.Fatalf("row 1 = %+v", parsed.Rows[1])
	}
}

func TestParseBankWithTransactionTypeIsNotWeChat(t *testing.T) {
	parsed, err := Parse(`交易日期,交易时间,交易类型,交易金额,收/支,交易对方,交易单号,摘要
2026-06-01,10:00:00,消费,12.00,支出,虚构超市,BK0001,购物
`, "")
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Source != SourceBank || len(parsed.Rows) != 1 ||
		parsed.Rows[0].Direction != "expense" || parsed.Rows[0].Category != "购物" ||
		parsed.Rows[0].ExternalID != "bank:BK0001" {
		t.Fatalf("parsed = %+v", parsed)
	}
}

func TestNormalizeImportDateFormats(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"2026-01-05 12:30:45", "2026-01-05"},
		{"2026/1/6", "2026-01-06"},
		{"2026.01.07", "2026-01-07"},
		{"2026-1-8T09:00:00", "2026-01-08"},
		{"20260109", "2026-01-09"},
		{"20260109235959", "2026-01-09"},
		{"20260109 235959", "2026-01-09"},
		{"2026-02-30", ""},
		{"not-a-date", ""},
		{"", ""},
	} {
		if got := normalizeImportDate(tc.raw); got != tc.want {
			t.Errorf("normalizeImportDate(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestAnalyzeAmountFormats(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		state amountState
		cents int64
		sign  int
	}{
		{"¥12.50", amountValue, 1250, 1},
		{"￥1,234.56", amountValue, 123456, 1},
		{"5,000.00", amountValue, 500000, 1},
		{"－30.00", amountValue, 3000, -1},
		{"＋8", amountValue, 800, 1},
		{"0.00", amountZero, 0, 0},
		{"12.345", amountInvalid, 0, 0},
		{"abc", amountInvalid, 0, 0},
		{"", amountEmpty, 0, 0},
	} {
		got := analyzeAmount(tc.raw)
		if got.state != tc.state || got.cents != tc.cents || (tc.state == amountValue && got.sign != tc.sign) {
			t.Errorf("analyzeAmount(%q) = %+v", tc.raw, got)
		}
	}
}

func TestParseBytesInvalidTextFailsClearly(t *testing.T) {
	if _, err := ParseBytes([]byte{}, ""); err == nil || !strings.Contains(err.Error(), "CSV 文件为空") {
		t.Fatalf("empty err = %v", err)
	}
	// 非文本字节按 GB18030 替换为 U+FFFD（与浏览器 TextDecoder("gbk") 一致），
	// 随后无法识别表头，给出明确的中文错误。
	if _, err := ParseBytes([]byte{0xff, 0xfe, 0x00, 0x01}, ""); err == nil || !strings.Contains(err.Error(), "无法识别账单格式") {
		t.Fatalf("invalid text err = %v", err)
	}
}
