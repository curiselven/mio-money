package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

// 防止 --recurring-sync 的摘要字段缺失或生成结果和 JSON 不一致。
func TestWriteRecurringSyncPrintsJSONSummary(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "recurring-cli.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetConfirmLargeChanges(ctx, false); err != nil {
		t.Fatal(err)
	}
	svc := domain.NewService(st, 0.2)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例公积金", Type: domain.AccountCash})
	if err != nil {
		t.Fatal(err)
	}
	cash := int64(100_000)
	if _, err := svc.Submit(ctx, domain.SubmitInput{
		AccountID: account.ID, AsOf: "2026-11-01", Source: domain.SourceManual, CashCents: &cash,
	}); err != nil {
		t.Fatal(err)
	}
	plan, err := svc.CreateRecurringPlan(ctx, domain.CreateRecurringPlanInput{
		Name: "公积金缴存", Kind: domain.PlanKindDeposit, ToAccountID: account.ID,
		AmountCents: 425_000, DayOfMonth: 22, StartMonth: "2026-12",
	})
	if err != nil {
		t.Fatal(err)
	}
	var first bytes.Buffer
	if err := writeRecurringSync(ctx, svc, "2026-12-22", &first); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(first.String(), `"generated": 1`) || !strings.Contains(first.String(), `"plan_id": "`+plan.ID+`"`) ||
		!strings.Contains(first.String(), `"status": "confirmed"`) || !strings.Contains(first.String(), `"snapshot_id": "snp_`) {
		t.Fatalf("first summary = %s", first.String())
	}
	var parsed domain.RecurringSyncResult
	if err := json.Unmarshal(first.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.AsOf != "2026-12-22" || parsed.Generated != 1 || parsed.Confirmed != 1 || len(parsed.Items) != 1 ||
		parsed.Items[0].Month != "2026-12" || parsed.Items[0].AsOf != "2026-12-22" || parsed.Items[0].AmountCents != 425_000 {
		t.Fatalf("parsed summary = %+v", parsed)
	}
	var second bytes.Buffer
	if err := writeRecurringSync(ctx, svc, "2026-12-22", &second); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(second.String(), `"generated": 0`) || !strings.Contains(second.String(), `"items": []`) {
		t.Fatalf("second summary = %s", second.String())
	}
}
