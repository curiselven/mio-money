package billimport

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

func billService(t *testing.T, members ...string) (*domain.Service, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "bill.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	for _, name := range members {
		if _, err := st.AddFamilyMember(t.Context(), name); err != nil {
			t.Fatal(err)
		}
	}
	return domain.NewService(st, 0), st
}

func writeBillFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestImportFileDryRunImportAndRepeat(t *testing.T) {
	ctx := context.Background()
	svc, st := billService(t, "示例成员A")
	path := writeBillFile(t, "wechat.csv", wechatCSV)

	dry, err := ImportFile(ctx, svc, ImportOptions{Path: path, Member: "示例成员A", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if dry.Source != "wechat" || dry.SourceLabel != "微信账单" || dry.Path != path ||
		dry.Member != "示例成员A" || !dry.DryRun || dry.HeaderLine != 13 ||
		dry.RowsTotal != 5 || dry.Imported != 0 || dry.WouldImport == nil || *dry.WouldImport != 2 ||
		dry.SkippedDuplicate != 0 || dry.SkippedExcluded != 1 || dry.SkippedInvalid != 2 ||
		len(dry.InvalidExamples) != 2 || dry.InvalidExamples[0].Line != 17 ||
		!strings.Contains(dry.InvalidExamples[0].Reason, "金额") || dry.InvalidExamples[1].Line != 18 ||
		!strings.Contains(dry.InvalidExamples[1].Reason, "日期") {
		t.Fatalf("dry = %+v", dry)
	}
	if len(dry.Months) != 1 || dry.Months[0] != "2026-01" {
		t.Fatalf("months = %v", dry.Months)
	}
	if len(dry.Sample) != 2 || dry.Sample[0].OccurredOn != "2026-01-05" || dry.Sample[0].Direction != "expense" ||
		dry.Sample[0].Category != "商户消费" || dry.Sample[0].AmountCents != 1250 ||
		dry.Sample[0].Note != "虚构超市 虚构商品,大包装" ||
		dry.Sample[0].ExternalID != "wechat:4200000000000000001" ||
		dry.Sample[1].Direction != "income" || dry.Sample[1].AmountCents != 10000 {
		t.Fatalf("sample = %+v", dry.Sample)
	}
	rows, err := st.ListCashFlows(ctx, domain.CashFlowQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("dry run wrote rows: %+v", rows)
	}

	first, err := ImportFile(ctx, svc, ImportOptions{Path: path, Member: "示例成员A"})
	if err != nil {
		t.Fatal(err)
	}
	if first.DryRun || first.Imported != 2 || first.WouldImport != nil || first.SkippedDuplicate != 0 ||
		first.SkippedExcluded != 1 || first.SkippedInvalid != 2 || len(first.Sample) != 2 {
		t.Fatalf("first = %+v", first)
	}
	rows, err = st.ListCashFlows(ctx, domain.CashFlowQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	for _, row := range rows {
		if row.Source != "微信账单" || row.Member != "示例成员A" || row.ExternalID == "" {
			t.Fatalf("stored row = %+v", row)
		}
	}

	second, err := ImportFile(ctx, svc, ImportOptions{Path: path, Member: "示例成员A"})
	if err != nil {
		t.Fatal(err)
	}
	if second.Imported != 0 || second.SkippedDuplicate != 2 || len(second.Sample) != 0 {
		t.Fatalf("second = %+v", second)
	}
	rows, err = st.ListCashFlows(ctx, domain.CashFlowQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("second import wrote rows: %+v", rows)
	}
}

func TestImportFileBankCompositeDedup(t *testing.T) {
	ctx := context.Background()
	svc, st := billService(t, "示例成员A", "示例成员B")
	path := writeBillFile(t, "bank.csv", `交易日期,金额,对方名称,摘要
2026-04-01,-30.00,虚构小店,餐饮
2026-04-01,-30.00,虚构小店,餐饮
`)

	first, err := ImportFile(ctx, svc, ImportOptions{Path: path, Member: "示例成员A"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Imported != 1 || first.SkippedDuplicate != 1 || len(first.Sample) != 1 ||
		first.Sample[0].ExternalID != "" {
		t.Fatalf("first = %+v", first)
	}
	second, err := ImportFile(ctx, svc, ImportOptions{Path: path, Member: "示例成员A"})
	if err != nil {
		t.Fatal(err)
	}
	if second.Imported != 0 || second.SkippedDuplicate != 2 {
		t.Fatalf("second = %+v", second)
	}
	// 复合键包含成员，另一位成员导入同一份无单号账单不算重复（同文件内仍去重）。
	other, err := ImportFile(ctx, svc, ImportOptions{Path: path, Member: "示例成员B", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if other.WouldImport == nil || *other.WouldImport != 1 || other.SkippedDuplicate != 1 {
		t.Fatalf("other = %+v", other)
	}
	otherImport, err := ImportFile(ctx, svc, ImportOptions{Path: path, Member: "示例成员B"})
	if err != nil {
		t.Fatal(err)
	}
	if otherImport.Imported != 1 || otherImport.SkippedDuplicate != 1 {
		t.Fatalf("otherImport = %+v", otherImport)
	}
	rows, err := st.ListCashFlows(ctx, domain.CashFlowQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestImportFileExternalKeyRefundIsNotDuplicate(t *testing.T) {
	ctx := context.Background()
	svc, _ := billService(t, "示例成员A")
	if _, err := svc.SubmitCashFlows(ctx, domain.SubmitCashFlowsInput{Source: "微信账单", Items: []domain.CashFlowInput{{
		Month: "2026-01", OccurredOn: "2026-01-05", Member: "示例成员A", Direction: "expense",
		Category: "商户消费", AmountCents: 1250, Note: "虚构超市 虚构商品,大包装",
		ExternalID: "wechat:4200000000000000001",
	}}}); err != nil {
		t.Fatal(err)
	}
	path := writeBillFile(t, "wechat.csv", wechatCSV)
	dry, err := ImportFile(ctx, svc, ImportOptions{Path: path, Member: "示例成员A", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if dry.WouldImport == nil || *dry.WouldImport != 1 || dry.SkippedDuplicate != 1 {
		t.Fatalf("dry = %+v", dry)
	}
	if len(dry.Sample) != 1 || dry.Sample[0].Direction != "income" || dry.Sample[0].AmountCents != 10000 {
		t.Fatalf("sample = %+v", dry.Sample)
	}
}

func TestImportFileGBKAndExplicitSource(t *testing.T) {
	ctx := context.Background()
	svc, _ := billService(t, "示例成员A")
	data, err := base64.StdEncoding.DecodeString(alipayNewGbkBase64)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "alipay-gbk.csv")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	dry, err := ImportFile(ctx, svc, ImportOptions{Path: path, Member: "示例成员A", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if dry.Source != "alipay" || dry.RowsTotal != 3 || dry.SkippedExcluded != 1 || dry.SkippedInvalid != 0 ||
		dry.WouldImport == nil || *dry.WouldImport != 2 || len(dry.Months) != 1 || dry.Months[0] != "2026-01" {
		t.Fatalf("dry = %+v", dry)
	}
	forced, err := ImportFile(ctx, svc, ImportOptions{Path: path, Member: "示例成员A", Source: "alipay", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if forced.Source != "alipay" || forced.WouldImport == nil || *forced.WouldImport != 2 {
		t.Fatalf("forced = %+v", forced)
	}
	// 指定的来源与表头不匹配时明确报错（旧版支付宝表头没有交易时间列）。
	oldPath := writeBillFile(t, "alipay-old.csv", alipayOldCSV)
	if _, err := ImportFile(ctx, svc, ImportOptions{Path: oldPath, Member: "示例成员A", Source: "wechat"}); err == nil ||
		!strings.Contains(err.Error(), "未找到微信账单表头") {
		t.Fatalf("mismatched source error = %v", err)
	}
}

func TestImportFileBatchesOver500(t *testing.T) {
	ctx := context.Background()
	svc, st := billService(t, "示例成员A")
	var b strings.Builder
	b.WriteString("交易日期,金额,对方名称,摘要,交易流水号\n")
	for i := 1; i <= 502; i++ {
		id := fmt.Sprintf("BK%04d", i)
		if i == 501 {
			id = "BK0001"
		}
		fmt.Fprintf(&b, "2026-01-01,-1.00,虚构小店,餐饮,%s\n", id)
	}
	path := writeBillFile(t, "large.csv", b.String())
	summary, err := ImportFile(ctx, svc, ImportOptions{Path: path, Member: "示例成员A"})
	if err != nil {
		t.Fatal(err)
	}
	if summary.RowsTotal != 502 || summary.Imported != 501 || summary.SkippedDuplicate != 1 ||
		len(summary.Sample) != 5 || summary.SkippedInvalid != 0 {
		t.Fatalf("summary = %+v", summary)
	}
	rows, err := st.ListCashFlows(ctx, domain.CashFlowQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 501 {
		t.Fatalf("stored rows = %d, want 501", len(rows))
	}
	again, err := ImportFile(ctx, svc, ImportOptions{Path: path, Member: "示例成员A"})
	if err != nil {
		t.Fatal(err)
	}
	if again.Imported != 0 || again.SkippedDuplicate != 502 {
		t.Fatalf("again = %+v", again)
	}
}

func TestImportFileErrors(t *testing.T) {
	ctx := context.Background()
	svc, _ := billService(t, "示例成员A")
	valid := writeBillFile(t, "valid.csv", wechatCSV)
	empty := writeBillFile(t, "empty.csv", "")
	unknown := writeBillFile(t, "unknown.csv", "姓名,年龄\n虚构,18\n")

	for _, tc := range []struct {
		name string
		opts ImportOptions
		want string
	}{
		{"empty path", ImportOptions{Member: "示例成员A"}, "path 不能为空"},
		{"relative path", ImportOptions{Path: "relative.csv", Member: "示例成员A"}, "绝对路径"},
		{"missing file", ImportOptions{Path: filepath.Join(t.TempDir(), "missing.csv"), Member: "示例成员A"}, "账单文件不存在"},
		{"directory", ImportOptions{Path: t.TempDir(), Member: "示例成员A"}, "读取账单文件失败"},
		{"empty file", ImportOptions{Path: empty, Member: "示例成员A"}, "CSV 文件为空"},
		{"unrecognized", ImportOptions{Path: unknown, Member: "示例成员A"}, "无法识别账单格式"},
		{"missing member", ImportOptions{Path: valid, Member: "不存在成员"}, "不存在"},
		{"empty member", ImportOptions{Path: valid, Member: ""}, "member 不能为空"},
		{"bad source", ImportOptions{Path: valid, Member: "示例成员A", Source: "other"}, "不支持的账单来源"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ImportFile(ctx, svc, tc.opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}
