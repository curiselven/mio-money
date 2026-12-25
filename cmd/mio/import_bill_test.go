package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/billimport"
	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

// 防止 --import-bill 的 JSON 摘要缺字段、dry-run 写入或重复导入重复入库。
func TestWriteImportBillPrintsJSONSummary(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "import-bill.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.AddFamilyMember(ctx, "示例成员A"); err != nil {
		t.Fatal(err)
	}
	svc := domain.NewService(st, 0)
	csvPath := filepath.Join(t.TempDir(), "wechat.csv")
	if err := os.WriteFile(csvPath, []byte(`交易时间,交易类型,交易对方,商品,收/支,金额(元),交易单号
2026-01-05 12:30:45,商户消费,虚构超市,虚构商品,支出,¥12.50,42001
2026-01-06 09:00:00,微信红包,示例好友,/,收入,¥100.00,42002
`), 0o600); err != nil {
		t.Fatal(err)
	}

	var dryOut bytes.Buffer
	if err := writeImportBill(ctx, svc, billimport.ImportOptions{
		Path: csvPath, Member: "示例成员A", DryRun: true,
	}, &dryOut); err != nil {
		t.Fatal(err)
	}
	var dry billimport.ImportSummary
	if err := json.Unmarshal(dryOut.Bytes(), &dry); err != nil {
		t.Fatal(err)
	}
	if !dry.DryRun || dry.Source != "wechat" || dry.Imported != 0 || dry.WouldImport == nil || *dry.WouldImport != 2 ||
		!strings.Contains(dryOut.String(), `"would_import": 2`) {
		t.Fatalf("dry = %s", dryOut.String())
	}

	var out bytes.Buffer
	if err := writeImportBill(ctx, svc, billimport.ImportOptions{Path: csvPath, Member: "示例成员A"}, &out); err != nil {
		t.Fatal(err)
	}
	var first billimport.ImportSummary
	if err := json.Unmarshal(out.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	if first.Imported != 2 || first.SkippedDuplicate != 0 || first.WouldImport != nil ||
		!strings.Contains(out.String(), `"imported": 2`) {
		t.Fatalf("first = %s", out.String())
	}

	var againOut bytes.Buffer
	if err := writeImportBill(ctx, svc, billimport.ImportOptions{Path: csvPath, Member: "示例成员A"}, &againOut); err != nil {
		t.Fatal(err)
	}
	var again billimport.ImportSummary
	if err := json.Unmarshal(againOut.Bytes(), &again); err != nil {
		t.Fatal(err)
	}
	if again.Imported != 0 || again.SkippedDuplicate != 2 {
		t.Fatalf("again = %s", againOut.String())
	}

	if err := writeImportBill(ctx, svc, billimport.ImportOptions{Path: csvPath, Member: "不存在成员"}, &out); err == nil ||
		!strings.Contains(err.Error(), "不存在") {
		t.Fatalf("missing member error = %v", err)
	}
}
