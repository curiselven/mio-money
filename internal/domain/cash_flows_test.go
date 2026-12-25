package domain_test

import (
	"context"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
)

func cashFlowService(t *testing.T) *domain.Service {
	t.Helper()
	svc, st := newTestServiceAndStore(t)
	for _, name := range []string{"示例成员A", "示例成员B"} {
		if _, err := st.AddFamilyMember(t.Context(), name); err != nil {
			t.Fatal(err)
		}
	}
	return svc
}

func cashFlowInput(month, member string, direction domain.CashFlowDirection, category string, cents int64) domain.CashFlowInput {
	return domain.CashFlowInput{
		Month: month, Member: member, Direction: string(direction), Category: category, AmountCents: cents,
	}
}

// 防止非法月份、越界日期、未知方向、空类别、非正金额和不存在的成员写入。
func TestSubmitCashFlowsValidatesWholeBatch(t *testing.T) {
	svc := cashFlowService(t)
	ctx := context.Background()
	valid := cashFlowInput("2026-11", "示例成员A", domain.CashFlowExpense, "生活", 12_345)
	for _, tc := range []struct {
		name  string
		input domain.SubmitCashFlowsInput
		want  string
	}{
		{"empty source", domain.SubmitCashFlowsInput{Items: []domain.CashFlowInput{valid}}, "source"},
		{"no items", domain.SubmitCashFlowsInput{Source: "手动"}, "items"},
		{"bad month", domain.SubmitCashFlowsInput{Source: "手动", Items: []domain.CashFlowInput{
			cashFlowInput("2026-13", "示例成员A", domain.CashFlowExpense, "生活", 1)}}, "month"},
		{"short month", domain.SubmitCashFlowsInput{Source: "手动", Items: []domain.CashFlowInput{
			cashFlowInput("2026-1", "示例成员A", domain.CashFlowExpense, "生活", 1)}}, "month"},
		{"date outside month", domain.SubmitCashFlowsInput{Source: "手动", Items: []domain.CashFlowInput{
			{Month: "2026-11", OccurredOn: "2026-12-01", Member: "示例成员A", Direction: "expense", Category: "生活", AmountCents: 1}}}, "occurred_on"},
		{"bad date", domain.SubmitCashFlowsInput{Source: "手动", Items: []domain.CashFlowInput{
			{Month: "2026-11", OccurredOn: "2026/11/01", Member: "示例成员A", Direction: "expense", Category: "生活", AmountCents: 1}}}, "date"},
		{"bad direction", domain.SubmitCashFlowsInput{Source: "手动", Items: []domain.CashFlowInput{
			cashFlowInput("2026-11", "示例成员A", "saving", "生活", 1)}}, "direction"},
		{"blank category", domain.SubmitCashFlowsInput{Source: "手动", Items: []domain.CashFlowInput{
			cashFlowInput("2026-11", "示例成员A", domain.CashFlowExpense, "  ", 1)}}, "category"},
		{"zero amount", domain.SubmitCashFlowsInput{Source: "手动", Items: []domain.CashFlowInput{
			cashFlowInput("2026-11", "示例成员A", domain.CashFlowExpense, "生活", 0)}}, "amount_cents"},
		{"over cap", domain.SubmitCashFlowsInput{Source: "手动", Items: []domain.CashFlowInput{
			cashFlowInput("2026-11", "示例成员A", domain.CashFlowExpense, "生活", domain.MaxCashFlowCents+1)}}, "amount_cents"},
		{"unknown member", domain.SubmitCashFlowsInput{Source: "手动", Items: []domain.CashFlowInput{
			cashFlowInput("2026-11", "示例成员X", domain.CashFlowExpense, "生活", 1)}}, "不存在"},
		{"external id too long", domain.SubmitCashFlowsInput{Source: "手动", Items: []domain.CashFlowInput{{
			Month: "2026-11", Member: "示例成员A", Direction: "expense", Category: "生活", AmountCents: 1,
			ExternalID: strings.Repeat("x", 161)}}}, "external_id"},
		{"second item bad", domain.SubmitCashFlowsInput{Source: "手动", Items: []domain.CashFlowInput{
			valid, cashFlowInput("2026-11", "示例成员A", domain.CashFlowExpense, "生活", -1)}}, "items[1]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.SubmitCashFlows(ctx, tc.input); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
	list, err := svc.ListCashFlows(ctx, domain.CashFlowQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 0 {
		t.Fatalf("failed batches wrote rows: %+v", list.Items)
	}
}

// 核心需求：收入、支出、结余和内部转账分开算，transfer 不计入收支和结余。
func TestCashFlowSummaryKeepsTransfersOutOfIncomeAndExpense(t *testing.T) {
	svc := cashFlowService(t)
	ctx := context.Background()
	rows, err := svc.SubmitCashFlows(ctx, domain.SubmitCashFlowsInput{Source: "手动", Items: []domain.CashFlowInput{
		cashFlowInput("2026-09", "示例成员A", domain.CashFlowIncome, "工资", 2_000_000),
		cashFlowInput("2026-09", "示例成员A", domain.CashFlowExpense, "生活", 500_000),
		cashFlowInput("2026-10", "示例成员A", domain.CashFlowIncome, "工资", 2_000_000),
		cashFlowInput("2026-10", "示例成员B", domain.CashFlowExpense, "教育", 800_000),
		{Month: "2026-10", Member: "示例成员A", Direction: "transfer", Category: "内部转账", AmountCents: 500_000},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 || rows[0].ID == "" || rows[0].ID[:3] != "cf_" || rows[0].Source != "手动" {
		t.Fatalf("created = %+v", rows)
	}

	summary, err := svc.CashFlowSummary(ctx, domain.CashFlowQuery{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if summary.GroupBy != "month" || len(summary.Groups) != 2 {
		t.Fatalf("summary = %+v", summary)
	}
	sep, oct := summary.Groups[0], summary.Groups[1]
	if sep.Key != "2026-09" || sep.IncomeCents != 2_000_000 || sep.ExpenseCents != 500_000 ||
		sep.NetCents != 1_500_000 || sep.TransferCents != 0 || sep.Entries != 2 {
		t.Fatalf("sep = %+v", sep)
	}
	if oct.Key != "2026-10" || oct.IncomeCents != 2_000_000 || oct.ExpenseCents != 800_000 ||
		oct.NetCents != 1_200_000 || oct.TransferCents != 500_000 || oct.Entries != 3 {
		t.Fatalf("oct = %+v", oct)
	}
	grand := summary.Grand
	if grand.IncomeCents != 4_000_000 || grand.ExpenseCents != 1_300_000 || grand.NetCents != 2_700_000 ||
		grand.TransferCents != 500_000 || grand.Entries != 5 {
		t.Fatalf("grand = %+v", grand)
	}

	byMember, err := svc.CashFlowSummary(ctx, domain.CashFlowQuery{}, "member")
	if err != nil {
		t.Fatal(err)
	}
	if len(byMember.Groups) != 2 || byMember.Groups[0].Key != "示例成员A" ||
		byMember.Groups[0].IncomeCents != 4_000_000 || byMember.Groups[0].TransferCents != 500_000 {
		t.Fatalf("by member = %+v", byMember.Groups)
	}

	byCategory, err := svc.CashFlowSummary(ctx, domain.CashFlowQuery{}, "category")
	if err != nil {
		t.Fatal(err)
	}
	// 工资 4,000,000 的收支权重最大，排在前面；教育 800,000 与生活 500,000 随后。
	if len(byCategory.Groups) != 4 || byCategory.Groups[0].Key != "工资" || byCategory.Groups[1].Key != "教育" ||
		byCategory.Groups[2].Key != "生活" || byCategory.Groups[3].Key != "内部转账" {
		t.Fatalf("by category = %+v", byCategory.Groups)
	}
	if byCategory.Groups[3].TransferCents != 500_000 || byCategory.Groups[3].NetCents != 0 {
		t.Fatalf("transfer category = %+v", byCategory.Groups[3])
	}

	filtered, err := svc.CashFlowSummary(ctx, domain.CashFlowQuery{FromMonth: "2026-10", Member: "示例成员B"}, "month")
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Groups) != 1 || filtered.Grand.ExpenseCents != 800_000 || filtered.Grand.IncomeCents != 0 ||
		filtered.Grand.NetCents != -800_000 {
		t.Fatalf("filtered = %+v", filtered)
	}

	if _, err := svc.CashFlowSummary(ctx, domain.CashFlowQuery{}, "week"); err == nil ||
		!strings.Contains(err.Error(), "group_by") {
		t.Fatalf("bad group_by error = %v", err)
	}
	if _, err := svc.CashFlowSummary(ctx, domain.CashFlowQuery{FromMonth: "2026-10", ToMonth: "2026-09"}, ""); err == nil {
		t.Fatal("reversed range must be rejected")
	}
}

// 防止列表合计与汇总口径不一致，且成员名大小写不同不会拆开。
func TestListCashFlowsTotalsAndMemberCase(t *testing.T) {
	svc := cashFlowService(t)
	ctx := context.Background()
	if _, err := svc.SubmitCashFlows(ctx, domain.SubmitCashFlowsInput{Source: "手动", Items: []domain.CashFlowInput{
		cashFlowInput("2026-11", "示例成员A", domain.CashFlowIncome, "工资", 100_000),
		cashFlowInput("2026-11", "示例成员a", domain.CashFlowExpense, "生活", 40_000),
	}}); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListCashFlows(ctx, domain.CashFlowQuery{Member: "示例成员A"})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 2 || list.Items[1].Member != "示例成员A" {
		t.Fatalf("items = %+v", list.Items)
	}
	if list.Totals.IncomeCents != 100_000 || list.Totals.ExpenseCents != 40_000 || list.Totals.NetCents != 60_000 {
		t.Fatalf("totals = %+v", list.Totals)
	}
}

// 编辑校验同新增，找不到的 id 报明确错误。
func TestUpdateAndDeleteCashFlow(t *testing.T) {
	svc := cashFlowService(t)
	ctx := context.Background()
	created, err := svc.SubmitCashFlows(ctx, domain.SubmitCashFlowsInput{Source: "手动", Items: []domain.CashFlowInput{
		cashFlowInput("2026-11", "示例成员A", domain.CashFlowExpense, "生活", 10_000),
	}})
	if err != nil {
		t.Fatal(err)
	}
	id := created[0].ID
	updated, err := svc.UpdateCashFlow(ctx, id, domain.CashFlowInput{
		Month: "2026-12", OccurredOn: "2026-12-03", Member: "示例成员B",
		Direction: "transfer", Category: "内部转账", AmountCents: 500_000, Note: "给秋宝",
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != id || updated.Source != "手动" || updated.Month != "2026-12" ||
		updated.Direction != domain.CashFlowTransfer || updated.Note != "给秋宝" {
		t.Fatalf("updated = %+v", updated)
	}
	if _, err := svc.UpdateCashFlow(ctx, id, domain.CashFlowInput{
		Month: "2026-12", OccurredOn: "2026-11-03", Member: "示例成员B",
		Direction: "expense", Category: "生活", AmountCents: 1,
	}); err == nil || !strings.Contains(err.Error(), "occurred_on") {
		t.Fatalf("date outside month error = %v", err)
	}
	if _, err := svc.UpdateCashFlow(ctx, "cf_missing", domain.CashFlowInput{
		Month: "2026-12", Member: "示例成员B", Direction: "expense", Category: "生活", AmountCents: 1,
	}); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("missing update error = %v", err)
	}
	if err := svc.DeleteCashFlow(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteCashFlow(ctx, id); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("missing delete error = %v", err)
	}
}

// 单批上限明确拒绝。
func TestSubmitCashFlowsBatchLimit(t *testing.T) {
	svc := cashFlowService(t)
	items := make([]domain.CashFlowInput, domain.MaxCashFlowBatch+1)
	for i := range items {
		items[i] = cashFlowInput("2026-11", "示例成员A", domain.CashFlowExpense, "生活", 1)
	}
	if _, err := svc.SubmitCashFlows(context.Background(), domain.SubmitCashFlowsInput{Source: "手动", Items: items}); err == nil ||
		!strings.Contains(err.Error(), "500") {
		t.Fatalf("batch limit error = %v", err)
	}
}

// 重复导入同一批账单不再写入；有单号的行按 (单号, 方向, 金额) 判重，
// 没有单号的银行行按完整字段判重。
func TestImportCashFlowsSkipsDuplicates(t *testing.T) {
	svc := cashFlowService(t)
	ctx := context.Background()
	batch := domain.SubmitCashFlowsInput{Source: "微信账单", Items: []domain.CashFlowInput{
		{Month: "2026-11", OccurredOn: "2026-11-08", Member: "示例成员A", Direction: "expense",
			Category: "商户消费", AmountCents: 1_250, Note: "虚构超市 虚构商品", ExternalID: "wechat:42001"},
		{Month: "2026-11", OccurredOn: "2026-11-09", Member: "示例成员A", Direction: "income",
			Category: "微信红包", AmountCents: 10_000, Note: "示例好友", ExternalID: "wechat:42002"},
		{Month: "2026-11", OccurredOn: "2026-11-10", Member: "示例成员A", Direction: "expense",
			Category: "生活", AmountCents: 500, Note: "无单号"},
		{Month: "2026-11", OccurredOn: "2026-11-10", Member: "示例成员A", Direction: "expense",
			Category: "生活", AmountCents: 500, Note: "无单号"},
	}}

	first, err := svc.ImportCashFlows(ctx, batch)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Imported) != 3 || first.Duplicates != 1 {
		t.Fatalf("first import = imported %d duplicates %d", len(first.Imported), first.Duplicates)
	}
	if first.Imported[0].Source != "微信账单" || first.Imported[0].ExternalID != "wechat:42001" {
		t.Fatalf("imported row = %+v", first.Imported[0])
	}

	second, err := svc.ImportCashFlows(ctx, batch)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Imported) != 0 || second.Duplicates != 4 {
		t.Fatalf("second import = imported %d duplicates %d", len(second.Imported), second.Duplicates)
	}

	// 同一单号但方向或金额不同（退款）是另一笔，不按单号吞掉。
	refund, err := svc.ImportCashFlows(ctx, domain.SubmitCashFlowsInput{Source: "微信账单", Items: []domain.CashFlowInput{
		{Month: "2026-11", OccurredOn: "2026-11-11", Member: "示例成员A", Direction: "income",
			Category: "商户消费", AmountCents: 1_250, Note: "虚构超市 退款", ExternalID: "wechat:42001"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(refund.Imported) != 1 || refund.Duplicates != 0 {
		t.Fatalf("refund import = %+v", refund)
	}

	// 无单号行改动任一字段就是新记录。
	changed, err := svc.ImportCashFlows(ctx, domain.SubmitCashFlowsInput{Source: "银行账单", Items: []domain.CashFlowInput{
		{Month: "2026-11", OccurredOn: "2026-11-10", Member: "示例成员A", Direction: "expense",
			Category: "生活", AmountCents: 500, Note: "不同备注"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(changed.Imported) != 1 || changed.Duplicates != 0 {
		t.Fatalf("changed import = %+v", changed)
	}

	list, err := svc.ListCashFlows(ctx, domain.CashFlowQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 5 {
		t.Fatalf("stored rows = %d, want 5", len(list.Items))
	}
	externalIDs := 0
	for _, row := range list.Items {
		if row.ExternalID != "" {
			externalIDs++
		}
	}
	if externalIDs != 3 {
		t.Fatalf("external ids stored = %d, want 3", externalIDs)
	}
}

// 导入沿用整批校验：成员不存在或字段非法时一条都不写。
func TestImportCashFlowsValidatesWholeBatch(t *testing.T) {
	svc := cashFlowService(t)
	ctx := context.Background()
	_, err := svc.ImportCashFlows(ctx, domain.SubmitCashFlowsInput{Source: "微信账单", Items: []domain.CashFlowInput{
		{Month: "2026-11", OccurredOn: "2026-11-08", Member: "示例成员A", Direction: "expense",
			Category: "商户消费", AmountCents: 100, ExternalID: "wechat:1"},
		{Month: "2026-11", OccurredOn: "2026-11-08", Member: "示例成员X", Direction: "expense",
			Category: "商户消费", AmountCents: 100, ExternalID: "wechat:2"},
	}})
	if err == nil || !strings.Contains(err.Error(), "items[1]") {
		t.Fatalf("error = %v", err)
	}
	list, err := svc.ListCashFlows(ctx, domain.CashFlowQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 0 {
		t.Fatalf("failed import wrote rows: %+v", list.Items)
	}
}

// 编辑手工字段不改变导入时记录的外部单号。
func TestUpdateCashFlowPreservesExternalID(t *testing.T) {
	svc := cashFlowService(t)
	ctx := context.Background()
	result, err := svc.ImportCashFlows(ctx, domain.SubmitCashFlowsInput{Source: "微信账单", Items: []domain.CashFlowInput{{
		Month: "2026-11", OccurredOn: "2026-11-08", Member: "示例成员A", Direction: "expense",
		Category: "商户消费", AmountCents: 1_250, ExternalID: "wechat:42001",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := svc.UpdateCashFlow(ctx, result.Imported[0].ID, domain.CashFlowInput{
		Month: "2026-11", OccurredOn: "2026-11-08", Member: "示例成员A", Direction: "expense",
		Category: "餐饮", AmountCents: 1_250,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.ExternalID != "wechat:42001" || updated.Category != "餐饮" {
		t.Fatalf("updated = %+v", updated)
	}
}

// 预览与导入共用校验和去重，但预览不写入，且允许整份文件一次预览。
func TestPreviewCashFlowImportDoesNotWrite(t *testing.T) {
	svc := cashFlowService(t)
	ctx := context.Background()
	batch := domain.SubmitCashFlowsInput{Source: "微信账单", Items: []domain.CashFlowInput{
		{Month: "2026-11", OccurredOn: "2026-11-08", Member: "示例成员A", Direction: "expense",
			Category: "商户消费", AmountCents: 1_250, ExternalID: "wechat:42001"},
		{Month: "2026-11", OccurredOn: "2026-11-09", Member: "示例成员A", Direction: "income",
			Category: "微信红包", AmountCents: 10_000, ExternalID: "wechat:42002"},
		{Month: "2026-11", OccurredOn: "2026-11-10", Member: "示例成员A", Direction: "expense",
			Category: "生活", AmountCents: 500, Note: "无单号"},
		{Month: "2026-11", OccurredOn: "2026-11-10", Member: "示例成员A", Direction: "expense",
			Category: "生活", AmountCents: 500, Note: "无单号"},
	}}
	preview, err := svc.PreviewCashFlowImport(ctx, batch)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Imported) != 3 || preview.Duplicates != 1 {
		t.Fatalf("preview = imported %d duplicates %d", len(preview.Imported), preview.Duplicates)
	}
	list, err := svc.ListCashFlows(ctx, domain.CashFlowQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 0 {
		t.Fatalf("preview wrote rows: %+v", list.Items)
	}

	first, err := svc.ImportCashFlows(ctx, batch)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Imported) != len(preview.Imported) || first.Duplicates != preview.Duplicates {
		t.Fatalf("import = %+v, preview = %+v", first, preview)
	}
	second, err := svc.PreviewCashFlowImport(ctx, batch)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Imported) != 0 || second.Duplicates != 4 {
		t.Fatalf("second preview = imported %d duplicates %d", len(second.Imported), second.Duplicates)
	}

	large := make([]domain.CashFlowInput, domain.MaxCashFlowBatch+1)
	for i := range large {
		large[i] = domain.CashFlowInput{Month: "2026-11", OccurredOn: "2026-11-08", Member: "示例成员A",
			Direction: "expense", Category: "生活", AmountCents: int64(i + 1)}
	}
	largePreview, err := svc.PreviewCashFlowImport(ctx, domain.SubmitCashFlowsInput{Source: "银行账单", Items: large})
	if err != nil {
		t.Fatal(err)
	}
	if len(largePreview.Imported) != len(large) {
		t.Fatalf("large preview imported = %d", len(largePreview.Imported))
	}
	if _, err := svc.PreviewCashFlowImport(ctx, domain.SubmitCashFlowsInput{Source: "银行账单", Items: []domain.CashFlowInput{
		{Month: "2026-11", Member: "示例成员X", Direction: "expense", Category: "生活", AmountCents: 1},
	}}); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("bad member preview error = %v", err)
	}
}
