// Package billimport parses WeChat, Alipay and bank CSV bill exports with the
// same rules as the desktop 导入账单 dialog (cash_flow_import.mjs) and imports
// the rows into family cash flows.
package billimport

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

const (
	// MaxAmountCents matches domain.MaxCashFlowCents, one record's ceiling.
	MaxAmountCents     = 1_000_000_000_000
	MaxCategoryRunes   = 40
	MaxNoteRunes       = 200
	MaxExternalIDRunes = 160
	sourceLabelWeChat  = "微信账单"
	sourceLabelAlipay  = "支付宝账单"
	sourceLabelBank    = "银行账单"
)

// Source identifies which export format a bill file uses.
type Source string

const (
	SourceWeChat Source = "wechat"
	SourceAlipay Source = "alipay"
	SourceBank   Source = "bank"
)

// Label is the human readable source name stored on imported cash flow rows.
func (s Source) Label() string {
	return sourceSpecs[s].label
}

// Row is one normalized bill row, ready to become a cash flow record.
type Row struct {
	Line        int
	OccurredOn  string
	Month       string
	Direction   string
	Category    string
	AmountCents int64
	Note        string
	ExternalID  string
}

// InvalidRow explains why one data row could not be imported.
type InvalidRow struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// Parsed is the outcome of parsing one bill CSV file.
type Parsed struct {
	Source             Source
	SourceLabel        string
	HeaderLine         int
	Total              int
	Rows               []Row
	SkippedNotIncluded int
	Invalid            []InvalidRow
}

type sourceSpec struct {
	label         string
	date          []string
	direction     []string
	status        []string
	amount        []string
	splitIncome   []string
	splitExpense  []string
	category      []string
	counterparty  []string
	detail        []string
	externalIDs   []string
	requiredLabel string
	markers       func(map[string]int) bool
}

func hasHeader(headers map[string]int, name string) bool {
	_, ok := headers[name]
	return ok
}

var sourceSpecs = map[Source]sourceSpec{
	SourceWeChat: {
		label:         sourceLabelWeChat,
		date:          []string{"交易时间"},
		direction:     []string{"收/支"},
		amount:        []string{"金额(元)", "金额"},
		category:      []string{"交易类型"},
		counterparty:  []string{"交易对方"},
		detail:        []string{"商品"},
		externalIDs:   []string{"交易单号", "商户单号"},
		requiredLabel: "交易时间、收/支、金额(元) 列",
		markers: func(headers map[string]int) bool {
			return hasHeader(headers, "商户单号") ||
				(hasHeader(headers, "交易类型") && (hasHeader(headers, "交易单号") ||
					hasHeader(headers, "当前状态") || hasHeader(headers, "支付方式")))
		},
	},
	SourceAlipay: {
		label:         sourceLabelAlipay,
		date:          []string{"交易时间", "付款时间", "交易创建时间"},
		direction:     []string{"收/支"},
		status:        []string{"交易状态"},
		amount:        []string{"金额", "金额(元)"},
		category:      []string{"交易分类", "类型"},
		counterparty:  []string{"交易对方"},
		detail:        []string{"商品说明", "商品名称"},
		externalIDs:   []string{"交易订单号", "交易号", "商家订单号"},
		requiredLabel: "交易时间/付款时间、收/支、金额 列",
		markers: func(headers map[string]int) bool {
			return hasHeader(headers, "交易订单号") || hasHeader(headers, "交易分类") ||
				hasHeader(headers, "对方账号") || hasHeader(headers, "商品说明") ||
				hasHeader(headers, "资金状态") || hasHeader(headers, "成功退款(元)") ||
				(hasHeader(headers, "交易号") && (hasHeader(headers, "商家订单号") ||
					hasHeader(headers, "商品名称") || hasHeader(headers, "交易创建时间") ||
					hasHeader(headers, "交易来源地")))
		},
	},
	SourceBank: {
		label:         sourceLabelBank,
		date:          []string{"交易日期", "交易时间", "记账日期", "入账日期", "日期"},
		direction:     []string{"收/支", "收支", "借贷标志", "借贷方向", "借贷", "方向"},
		amount:        []string{"交易金额", "金额", "发生额", "金额(元)"},
		splitIncome:   []string{"收入金额", "贷方金额", "存入金额"},
		splitExpense:  []string{"支出金额", "借方金额", "取出金额"},
		category:      []string{"摘要", "交易摘要"},
		counterparty:  []string{"交易对方", "对方户名", "对方名称", "对方", "收款方", "付款方"},
		detail:        []string{"摘要", "交易摘要", "用途", "备注"},
		externalIDs:   []string{"交易流水号", "流水号", "交易单号", "订单号", "交易号", "凭证号", "银行流水号"},
		requiredLabel: "日期（交易日期/交易时间/记账日期/入账日期）和金额（交易金额/金额/发生额，或收入金额/支出金额）列",
		markers:       func(map[string]int) bool { return true },
	},
}

var bankDirectionTokens = map[string][]string{
	"expense": {"支出", "借", "借方", "借记", "借(支出)", "出", "D", "DR"},
	"income":  {"收入", "贷", "贷方", "贷记", "贷(收入)", "入", "C", "CR"},
	"skip":    {"不计收支", "中性交易"},
}

// Decode decodes a bill file: strict UTF-8 first, GBK (GB18030, matching the
// browser TextDecoder("gbk")) when the bytes are not valid UTF-8.
func Decode(data []byte) (string, error) {
	if len(data) == 0 {
		return "", nil
	}
	if utf8.Valid(data) {
		return strings.TrimPrefix(string(data), "\uFEFF"), nil
	}
	decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data)
	if err != nil {
		return "", fmt.Errorf("账单文件编码无法识别（需要 UTF-8 或 GBK）：%v", err)
	}
	return strings.TrimPrefix(string(decoded), "\uFEFF"), nil
}

// ParseBytes decodes and parses one bill file. source may be "", "auto",
// "wechat", "alipay" or "bank".
func ParseBytes(data []byte, source string) (*Parsed, error) {
	text, err := Decode(data)
	if err != nil {
		return nil, err
	}
	return Parse(text, source)
}

type csvRow struct {
	line  int
	cells []string
}

func parseCSVRows(text string) []csvRow {
	source := strings.TrimPrefix(text, "\uFEFF")
	runes := []rune(source)
	rows := []csvRow{}
	cells := []string{}
	var field strings.Builder
	inQuotes := false
	line := 1
	recordLine := 1
	finish := func() {
		cells = append(cells, field.String())
		rows = append(rows, csvRow{line: recordLine, cells: cells})
		cells = []string{}
		field.Reset()
	}
	for i := 0; i < len(runes); i++ {
		ch := runes[i]
		if inQuotes {
			if ch == '"' {
				if i+1 < len(runes) && runes[i+1] == '"' {
					field.WriteRune('"')
					i++
				} else {
					inQuotes = false
				}
			} else {
				if ch == '\n' {
					line++
				}
				field.WriteRune(ch)
			}
			continue
		}
		if ch == '"' && field.Len() == 0 {
			inQuotes = true
			continue
		}
		if ch == ',' {
			cells = append(cells, field.String())
			field.Reset()
			continue
		}
		if ch == '\r' || ch == '\n' {
			if ch == '\r' && i+1 < len(runes) && runes[i+1] == '\n' {
				i++
			}
			finish()
			line++
			recordLine = line
			continue
		}
		field.WriteRune(ch)
	}
	if field.Len() > 0 || len(cells) > 0 {
		finish()
	}
	return rows
}

func cellText(value string) string {
	value = strings.ReplaceAll(value, "\uFEFF", "")
	value = strings.ReplaceAll(value, "\x00", "")
	var b strings.Builder
	inBreak := false
	for _, r := range value {
		if r == '\r' || r == '\n' || r == '\t' {
			if !inBreak {
				b.WriteByte(' ')
				inBreak = true
			}
			continue
		}
		inBreak = false
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func optionalText(value string) string {
	text := cellText(value)
	if text == "/" {
		return ""
	}
	return text
}

func truncateRunes(text string, max int) string {
	runes := []rune(text)
	if len(runes) > max {
		return string(runes[:max])
	}
	return text
}

func normalizeHeader(value string) string {
	text := cellText(value)
	text = strings.ReplaceAll(text, "（", "(")
	text = strings.ReplaceAll(text, "）", ")")
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, text)
}

func headerIndexMap(cells []string) map[string]int {
	headers := map[string]int{}
	for index, cell := range cells {
		name := normalizeHeader(cell)
		if name == "" {
			continue
		}
		if _, ok := headers[name]; !ok {
			headers[name] = index
		}
	}
	return headers
}

func columnIndex(headers map[string]int, aliases []string) int {
	for _, alias := range aliases {
		if index, ok := headers[alias]; ok {
			return index
		}
	}
	return -1
}

func columnIndexes(headers map[string]int, aliases []string) []int {
	out := []int{}
	for _, alias := range aliases {
		index, ok := headers[alias]
		if !ok {
			continue
		}
		seen := false
		for _, existing := range out {
			if existing == index {
				seen = true
				break
			}
		}
		if !seen {
			out = append(out, index)
		}
	}
	return out
}

func requiredHeaders(source Source, headers map[string]int) bool {
	spec := sourceSpecs[source]
	if columnIndex(headers, spec.date) < 0 {
		return false
	}
	if source == SourceBank {
		return columnIndex(headers, spec.amount) >= 0 ||
			columnIndex(headers, spec.splitIncome) >= 0 ||
			columnIndex(headers, spec.splitExpense) >= 0
	}
	return columnIndex(headers, spec.direction) >= 0 && columnIndex(headers, spec.amount) >= 0
}

func looksLikeBank(headers map[string]int) bool {
	for _, name := range []string{
		"交易日期", "记账日期", "入账日期", "借贷标志", "借贷方向", "借贷", "收入金额", "支出金额",
		"贷方金额", "借方金额", "存入金额", "取出金额", "摘要", "交易摘要", "对方户名", "对方名称",
		"发生额", "交易流水号", "流水号", "凭证号",
	} {
		if hasHeader(headers, name) {
			return true
		}
	}
	return false
}

type detectResult struct {
	source Source
	err    string
}

func detectSource(headers map[string]int) detectResult {
	wechatMarked := sourceSpecs[SourceWeChat].markers(headers)
	alipayMarked := sourceSpecs[SourceAlipay].markers(headers)
	if wechatMarked && requiredHeaders(SourceWeChat, headers) {
		return detectResult{source: SourceWeChat}
	}
	if alipayMarked && requiredHeaders(SourceAlipay, headers) {
		return detectResult{source: SourceAlipay}
	}
	if requiredHeaders(SourceBank, headers) && ((!wechatMarked && !alipayMarked) || looksLikeBank(headers)) {
		return detectResult{source: SourceBank}
	}
	if wechatMarked {
		return detectResult{err: fmt.Sprintf("微信账单表头缺少必需列（%s）", sourceSpecs[SourceWeChat].requiredLabel)}
	}
	if alipayMarked {
		return detectResult{err: fmt.Sprintf("支付宝账单表头缺少必需列（%s）", sourceSpecs[SourceAlipay].requiredLabel)}
	}
	return detectResult{}
}

type columnSet struct {
	date         []int
	direction    []int
	status       []int
	amount       []int
	splitIncome  []int
	splitExpense []int
	category     []int
	counterparty []int
	detail       []int
	external     []int
}

type foundHeader struct {
	row     csvRow
	index   int
	headers map[string]int
	source  Source
}

func findHeader(rows []csvRow, wanted Source) (*foundHeader, error) {
	markerError := ""
	for index, row := range rows {
		headers := headerIndexMap(row.cells)
		if len(headers) == 0 {
			continue
		}
		if wanted != "" {
			if requiredHeaders(wanted, headers) {
				return &foundHeader{row: row, index: index, headers: headers, source: wanted}, nil
			}
			continue
		}
		detected := detectSource(headers)
		if detected.err != "" {
			if markerError == "" {
				markerError = detected.err
			}
			continue
		}
		if detected.source != "" {
			return &foundHeader{row: row, index: index, headers: headers, source: detected.source}, nil
		}
	}
	if wanted != "" {
		spec := sourceSpecs[wanted]
		return nil, fmt.Errorf("未找到%s表头（需要 %s）", spec.label, spec.requiredLabel)
	}
	if markerError != "" {
		return nil, fmt.Errorf("%s", markerError)
	}
	return nil, fmt.Errorf("无法识别账单格式：未找到微信、支付宝或银行账单的表头，请确认文件是导出的 CSV 账单")
}

func cellAt(cells []string, index int) string {
	if index < 0 || index >= len(cells) {
		return ""
	}
	return cells[index]
}

func firstRaw(cells []string, indexes []int) string {
	for _, index := range indexes {
		if text := cellText(cellAt(cells, index)); text != "" {
			return text
		}
	}
	return ""
}

func firstOptional(cells []string, indexes []int) string {
	for _, index := range indexes {
		if text := optionalText(cellAt(cells, index)); text != "" {
			return text
		}
	}
	return ""
}

func isBlankRow(cells []string) bool {
	for _, cell := range cells {
		if cellText(cell) != "" {
			return false
		}
	}
	return true
}

var (
	footerDashPattern  = regexp.MustCompile(`^[-—–=_*]{5,}$`)
	footerCountPattern = regexp.MustCompile(`^共\s*[0-9]+\s*笔`)
	footerTotalPattern = regexp.MustCompile(`^(收入|支出|中性交易|收入合计|支出合计)[:：]`)
)

func isFooterRow(cells []string) bool {
	values := []string{}
	for _, cell := range cells {
		if text := cellText(cell); text != "" {
			values = append(values, text)
		}
	}
	if len(values) != 1 {
		return false
	}
	text := values[0]
	return footerDashPattern.MatchString(text) ||
		footerCountPattern.MatchString(text) ||
		footerTotalPattern.MatchString(text)
}

var (
	separatedDatePattern = regexp.MustCompile(`^([0-9]{4})[-/.]([0-9]{1,2})[-/.]([0-9]{1,2})([ T].*)?$`)
	compactDatePattern   = regexp.MustCompile(`^([0-9]{4})([0-9]{2})([0-9]{2})([0-9]{6})?$`)
	compactDateTime      = regexp.MustCompile(`^([0-9]{4})([0-9]{2})([0-9]{2})[ T][0-9]{6}$`)
)

func isDate(value string) bool {
	value = strings.TrimSpace(value)
	if len(value) != 10 || value[4] != '-' || value[7] != '-' {
		return false
	}
	for i, ch := range value {
		if i == 4 || i == 7 {
			continue
		}
		if ch < '0' || ch > '9' {
			return false
		}
	}
	year, _ := strconv.Atoi(value[:4])
	month, _ := strconv.Atoi(value[5:7])
	day, _ := strconv.Atoi(value[8:10])
	if month < 1 || month > 12 || day < 1 {
		return false
	}
	// JavaScript Date(year, month, 0) maps years 0-99 to 1900+year.
	if year < 100 {
		year += 1900
	}
	return day <= daysInMonth(year, month)
}

func daysInMonth(year, month int) int {
	switch month {
	case 4, 6, 9, 11:
		return 30
	case 2:
		if year%4 == 0 && (year%100 != 0 || year%400 == 0) {
			return 29
		}
		return 28
	}
	return 31
}

func normalizeImportDate(value string) string {
	raw := cellText(value)
	if raw == "" {
		return ""
	}
	if match := separatedDatePattern.FindStringSubmatch(raw); match != nil {
		month, _ := strconv.Atoi(match[2])
		day, _ := strconv.Atoi(match[3])
		iso := fmt.Sprintf("%s-%02d-%02d", match[1], month, day)
		if isDate(iso) {
			return iso
		}
		return ""
	}
	match := compactDatePattern.FindStringSubmatch(raw)
	if match == nil {
		match = compactDateTime.FindStringSubmatch(raw)
	}
	if match != nil {
		iso := match[1] + "-" + match[2] + "-" + match[3]
		if isDate(iso) {
			return iso
		}
	}
	return ""
}

type amountState int

const (
	amountEmpty amountState = iota
	amountZero
	amountInvalid
	amountValue
)

type amountResult struct {
	state  amountState
	cents  int64
	sign   int
	reason string
}

var amountPattern = regexp.MustCompile(`^([+-])?([0-9]{1,12})(\.([0-9]{1,2}))?$`)

func analyzeAmount(raw string) amountResult {
	shown := cellText(raw)
	if shown == "" {
		return amountResult{state: amountEmpty}
	}
	var cleaned strings.Builder
	for _, r := range shown {
		switch {
		case r == '¥' || r == '￥' || r == ',' || r == '，' || unicode.IsSpace(r):
		case r == '－':
			cleaned.WriteByte('-')
		case r == '＋':
			cleaned.WriteByte('+')
		default:
			cleaned.WriteRune(r)
		}
	}
	match := amountPattern.FindStringSubmatch(cleaned.String())
	if match == nil {
		return amountResult{state: amountInvalid, reason: fmt.Sprintf("金额无法解析：%s", shown)}
	}
	whole, err := strconv.ParseInt(match[2], 10, 64)
	if err != nil {
		return amountResult{state: amountInvalid, reason: fmt.Sprintf("金额无法解析：%s", shown)}
	}
	frac := match[4]
	for len(frac) < 2 {
		frac += "0"
	}
	fraction, _ := strconv.ParseInt(frac, 10, 64)
	cents := whole*100 + fraction
	if cents == 0 {
		return amountResult{state: amountZero}
	}
	if cents > MaxAmountCents {
		return amountResult{state: amountInvalid, reason: "金额超过上限"}
	}
	sign := 1
	if match[1] == "-" {
		sign = -1
	}
	return amountResult{state: amountValue, cents: cents, sign: sign}
}

func mapBankDirection(value string) string {
	text := cellText(value)
	text = strings.ReplaceAll(text, "（", "(")
	text = strings.ReplaceAll(text, "）", ")")
	text = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, text)
	text = strings.ToUpper(text)
	if text == "" {
		return ""
	}
	for _, direction := range []string{"skip", "expense", "income"} {
		for _, token := range bankDirectionTokens[direction] {
			if text == token {
				return direction
			}
		}
	}
	return ""
}

func importCategory(raw string) string {
	text := optionalText(raw)
	if text == "" || utf8.RuneCountInString(text) > MaxCategoryRunes {
		return "其他"
	}
	return text
}

func importNote(counterparty, detail string) string {
	parts := []string{}
	for _, value := range []string{counterparty, detail} {
		text := optionalText(value)
		if text == "" {
			continue
		}
		duplicate := false
		for _, part := range parts {
			if part == text {
				duplicate = true
				break
			}
		}
		if !duplicate {
			parts = append(parts, text)
		}
	}
	return truncateRunes(strings.Join(parts, " "), MaxNoteRunes)
}

func importExternalID(source Source, raw string) string {
	value := optionalText(raw)
	if value == "" {
		return ""
	}
	return truncateRunes(string(source)+":"+value, MaxExternalIDRunes)
}

func buildRow(source Source, cols columnSet, cells []string, occurredOn, direction string, amountCents int64) Row {
	return Row{
		OccurredOn:  occurredOn,
		Month:       occurredOn[:7],
		Direction:   direction,
		Category:    importCategory(firstOptional(cells, cols.category)),
		AmountCents: amountCents,
		Note:        importNote(firstOptional(cells, cols.counterparty), firstOptional(cells, cols.detail)),
		ExternalID:  importExternalID(source, firstOptional(cells, cols.external)),
	}
}

type rowStatus int

const (
	rowOK rowStatus = iota
	rowSkip
	rowInvalid
)

type rowResult struct {
	status rowStatus
	row    Row
	reason string
}

func invalidRow(reason string) rowResult {
	return rowResult{status: rowInvalid, reason: reason}
}

func parseStandardRow(source Source, cols columnSet, cells []string) rowResult {
	directionRaw := ""
	if len(cols.direction) > 0 {
		directionRaw = cellText(cellAt(cells, cols.direction[0]))
	}
	if directionRaw == "不计收支" || directionRaw == "/" {
		return rowResult{status: rowSkip}
	}
	direction := ""
	switch directionRaw {
	case "支出":
		direction = "expense"
	case "收入":
		direction = "income"
	}
	if direction == "" {
		shown := directionRaw
		if shown == "" {
			shown = "空"
		}
		return invalidRow(fmt.Sprintf("方向无法识别：%s", shown))
	}

	// 支付宝「交易关闭 / 已关闭」的订单并没有真实发生收支，和「不计收支」一样跳过。
	if source == SourceAlipay {
		switch firstRaw(cells, cols.status) {
		case "交易关闭", "已关闭":
			return rowResult{status: rowSkip}
		}
	}

	dateRaw := firstRaw(cells, cols.date)
	if dateRaw == "" {
		return invalidRow("日期为空")
	}
	occurredOn := normalizeImportDate(dateRaw)
	if occurredOn == "" {
		return invalidRow(fmt.Sprintf("日期无法解析：%s", dateRaw))
	}

	amount := analyzeAmount(firstRaw(cells, cols.amount))
	switch amount.state {
	case amountEmpty:
		return invalidRow("金额为空")
	case amountZero:
		return invalidRow("金额须大于 0")
	case amountInvalid:
		return invalidRow(amount.reason)
	}

	return rowResult{status: rowOK, row: buildRow(source, cols, cells, occurredOn, direction, amount.cents)}
}

func parseBankRow(source Source, cols columnSet, cells []string) rowResult {
	direction := ""
	var amountCents int64
	decided := false

	if len(cols.splitIncome) > 0 || len(cols.splitExpense) > 0 {
		income := analyzeAmount(firstRaw(cells, cols.splitIncome))
		expense := analyzeAmount(firstRaw(cells, cols.splitExpense))
		if income.state == amountInvalid {
			return invalidRow(income.reason)
		}
		if expense.state == amountInvalid {
			return invalidRow(expense.reason)
		}
		if income.state == amountValue && expense.state == amountValue {
			return invalidRow("同时有收入和支出金额")
		}
		if income.state == amountValue {
			direction = "income"
			amountCents = income.cents
			decided = true
		} else if expense.state == amountValue {
			direction = "expense"
			amountCents = expense.cents
			decided = true
		} else if income.state == amountZero || expense.state == amountZero {
			if len(cols.amount) == 0 {
				return invalidRow("金额须大于 0")
			}
		} else if len(cols.amount) == 0 {
			return invalidRow("金额为空")
		}
	}

	sign := 1
	if !decided {
		amount := analyzeAmount(firstRaw(cells, cols.amount))
		switch amount.state {
		case amountEmpty:
			return invalidRow("金额为空")
		case amountZero:
			return invalidRow("金额须大于 0")
		case amountInvalid:
			return invalidRow(amount.reason)
		}
		amountCents = amount.cents
		sign = amount.sign
		directionRaw := firstOptional(cells, cols.direction)
		if directionRaw != "" {
			mapped := mapBankDirection(directionRaw)
			if mapped == "skip" {
				return rowResult{status: rowSkip}
			}
			if mapped == "" {
				return invalidRow(fmt.Sprintf("方向无法识别：%s", directionRaw))
			}
			direction = mapped
		} else if sign < 0 {
			direction = "expense"
		} else {
			direction = "income"
		}
	}

	dateRaw := firstRaw(cells, cols.date)
	if dateRaw == "" {
		return invalidRow("日期为空")
	}
	occurredOn := normalizeImportDate(dateRaw)
	if occurredOn == "" {
		return invalidRow(fmt.Sprintf("日期无法解析：%s", dateRaw))
	}

	return rowResult{status: rowOK, row: buildRow(source, cols, cells, occurredOn, direction, amountCents)}
}

// Parse parses decoded CSV bill text. source may be "", "auto", "wechat",
// "alipay" or "bank"; empty and "auto" detect the format from the header.
func Parse(text, source string) (*Parsed, error) {
	wanted := Source("")
	switch strings.TrimSpace(source) {
	case "", "auto":
	default:
		candidate := Source(strings.TrimSpace(source))
		if _, ok := sourceSpecs[candidate]; !ok {
			return nil, fmt.Errorf("不支持的账单来源：%s", strings.TrimSpace(source))
		}
		wanted = candidate
	}

	rows := parseCSVRows(text)
	if len(rows) == 0 {
		return nil, fmt.Errorf("CSV 文件为空")
	}

	found, err := findHeader(rows, wanted)
	if err != nil {
		return nil, err
	}
	spec := sourceSpecs[found.source]
	cols := columnSet{
		date:         columnIndexes(found.headers, spec.date),
		direction:    columnIndexes(found.headers, spec.direction),
		status:       columnIndexes(found.headers, spec.status),
		amount:       columnIndexes(found.headers, spec.amount),
		splitIncome:  columnIndexes(found.headers, spec.splitIncome),
		splitExpense: columnIndexes(found.headers, spec.splitExpense),
		category:     columnIndexes(found.headers, spec.category),
		counterparty: columnIndexes(found.headers, spec.counterparty),
		detail:       columnIndexes(found.headers, spec.detail),
		external:     columnIndexes(found.headers, spec.externalIDs),
	}
	result := &Parsed{
		Source:      found.source,
		SourceLabel: spec.label,
		HeaderLine:  found.row.line,
		Rows:        []Row{},
		Invalid:     []InvalidRow{},
	}
	for i := found.index + 1; i < len(rows); i++ {
		row := rows[i]
		if isBlankRow(row.cells) {
			continue
		}
		if isFooterRow(row.cells) {
			break
		}
		result.Total++
		var parsed rowResult
		if found.source == SourceBank {
			parsed = parseBankRow(found.source, cols, row.cells)
		} else {
			parsed = parseStandardRow(found.source, cols, row.cells)
		}
		switch parsed.status {
		case rowSkip:
			result.SkippedNotIncluded++
		case rowInvalid:
			result.Invalid = append(result.Invalid, InvalidRow{Line: row.line, Reason: parsed.reason})
		default:
			parsed.row.Line = row.line
			result.Rows = append(result.Rows, parsed.row)
		}
	}
	return result, nil
}
