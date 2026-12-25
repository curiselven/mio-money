package mcp_test

import (
	"context"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/curiselven/mio-money/internal/domain"
	mioserver "github.com/curiselven/mio-money/internal/mcp"
	"github.com/curiselven/mio-money/internal/store"
)

// 防止 MCP 周期计划工具漏字段、跑不出到期快照、重复生成、撤销/跳过失效或只读服务暴露写工具。
func TestMCPRecurringPlansRoundTripAndReadOnlyGating(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:mcp_recurring_plans?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetConfirmLargeChanges(ctx, false); err != nil {
		t.Fatal(err)
	}
	svc := domain.NewService(st, 0.2)
	server := mioserver.NewServer(svc, st)
	serverTransport, clientTransport := sdk.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	session, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	now := time.Now()
	currentMonth := now.Format("2006-01")
	baseDate := now.AddDate(0, -1, 0).Format("2006-01") + "-01"

	var bank, fund, target domain.Account
	call(t, session, "upsert_account", map[string]any{"name": "示例招行", "type": "cash"}, &bank)
	call(t, session, "upsert_account", map[string]any{"name": "示例公积金", "type": "cash"}, &fund)
	call(t, session, "upsert_account", map[string]any{"name": "示例稳钱", "type": "cash"}, &target)
	for _, account := range []domain.Account{bank, fund, target} {
		call(t, session, "submit_snapshot", map[string]any{
			"account_id": account.ID, "as_of": baseDate, "source": "mcp", "cash_cents": 5_000_000, "items": []any{},
		}, &domain.SubmitResult{})
	}

	var deposit domain.RecurringPlan
	call(t, session, "create_recurring_plan", map[string]any{
		"name": "公积金缴存", "kind": "deposit", "to_account_id": fund.ID,
		"amount_cents": 425_000, "day_of_month": 1, "start_month": currentMonth, "note": "每月缴存",
	}, &deposit)
	if deposit.ID == "" || deposit.Kind != domain.PlanKindDeposit || deposit.ToAccountName != "示例公积金" ||
		deposit.FromAccountID != "" || !deposit.Active || deposit.AmountCents != 425_000 ||
		deposit.DayOfMonth != 1 || deposit.StartMonth != currentMonth || deposit.Note != "每月缴存" {
		t.Fatalf("deposit plan = %+v", deposit)
	}
	var transfer domain.RecurringPlan
	call(t, session, "create_recurring_plan", map[string]any{
		"name": "稳钱定投", "kind": "transfer", "from_account_id": bank.ID, "to_account_id": target.ID,
		"amount_cents": 200_000, "day_of_month": 1, "start_month": currentMonth,
	}, &transfer)
	if transfer.ID == "" || transfer.Kind != domain.PlanKindTransfer || transfer.FromAccountName != "示例招行" ||
		transfer.ToAccountName != "示例稳钱" || transfer.FromAccountID != bank.ID {
		t.Fatalf("transfer plan = %+v", transfer)
	}
	newAmount := int64(250_000)
	var updated domain.RecurringPlan
	call(t, session, "update_recurring_plan", map[string]any{
		"plan_id": transfer.ID, "amount_cents": newAmount, "note": "调高",
	}, &updated)
	if updated.AmountCents != newAmount || updated.Note != "调高" || updated.Name != "稳钱定投" {
		t.Fatalf("updated plan = %+v", updated)
	}

	var syncResult domain.RecurringSyncResult
	call(t, session, "run_due_recurring_plans", map[string]any{}, &syncResult)
	if syncResult.AsOf != now.Format("2006-01-02") || syncResult.Generated != 2 || syncResult.Confirmed != 2 ||
		syncResult.Pending != 0 || len(syncResult.Items) != 2 {
		t.Fatalf("sync result = %+v", syncResult)
	}
	again := domain.RecurringSyncResult{}
	call(t, session, "run_due_recurring_plans", map[string]any{}, &again)
	if again.Generated != 0 || len(again.Items) != 0 {
		t.Fatalf("second sync = %+v", again)
	}

	var plans mioserver.ListRecurringPlansOutput
	call(t, session, "list_recurring_plans", map[string]any{}, &plans)
	if len(plans.Plans) != 2 {
		t.Fatalf("plans = %+v", plans)
	}
	for _, plan := range plans.Plans {
		if plan.LastRunStatus != domain.RunConfirmed || plan.LastRunMonth != currentMonth || plan.LastRunAsOf != currentMonth+"-01" {
			t.Fatalf("plan last run = %+v", plan)
		}
	}
	var runs mioserver.ListRecurringRunsOutput
	call(t, session, "list_recurring_runs", map[string]any{"limit": 10}, &runs)
	if len(runs.Runs) != 2 {
		t.Fatalf("runs = %+v", runs)
	}
	var depositRun domain.RecurringRun
	for _, run := range runs.Runs {
		if run.PlanID == deposit.ID {
			depositRun = run
		}
	}
	if depositRun.ID == "" || depositRun.Kind != domain.PlanKindDeposit || depositRun.SnapshotID == "" ||
		depositRun.TransferID != "" || depositRun.Status != domain.RunConfirmed || depositRun.Month != currentMonth {
		t.Fatalf("deposit run = %+v", depositRun)
	}
	var undone domain.RecurringRun
	call(t, session, "undo_recurring_run", map[string]any{"run_id": depositRun.ID}, &undone)
	if undone.Status != domain.RunUndone {
		t.Fatalf("undone = %+v", undone)
	}
	call(t, session, "list_recurring_runs", map[string]any{"plan_id": deposit.ID}, &runs)
	if len(runs.Runs) != 1 || runs.Runs[0].Status != domain.RunUndone {
		t.Fatalf("runs after undo = %+v", runs)
	}

	var skippedPlan domain.RecurringPlan
	call(t, session, "create_recurring_plan", map[string]any{
		"name": "本月跳过", "kind": "deposit", "to_account_id": fund.ID,
		"amount_cents": 1_000, "day_of_month": 1, "start_month": currentMonth,
	}, &skippedPlan)
	var skipped domain.RecurringRun
	call(t, session, "skip_recurring_month", map[string]any{"plan_id": skippedPlan.ID}, &skipped)
	if skipped.Status != domain.RunSkipped || skipped.Month != currentMonth || skipped.PlanID != skippedPlan.ID {
		t.Fatalf("skipped run = %+v", skipped)
	}
	third := domain.RecurringSyncResult{}
	call(t, session, "run_due_recurring_plans", map[string]any{}, &third)
	if third.Generated != 0 || third.Skipped != 0 || len(third.Items) != 0 {
		t.Fatalf("third sync = %+v", third)
	}

	var deleted mioserver.DeleteRecurringPlanOutput
	call(t, session, "delete_recurring_plan", map[string]any{"plan_id": skippedPlan.ID}, &deleted)
	if deleted.ID != skippedPlan.ID || !deleted.Deleted {
		t.Fatalf("deleted = %+v", deleted)
	}
	call(t, session, "list_recurring_plans", map[string]any{}, &plans)
	if len(plans.Plans) != 2 {
		t.Fatalf("plans after delete = %+v", plans)
	}
	call(t, session, "list_recurring_runs", map[string]any{"plan_id": skippedPlan.ID}, &runs)
	if len(runs.Runs) != 1 || runs.Runs[0].PlanName != "本月跳过" || runs.Runs[0].Status != domain.RunSkipped {
		t.Fatalf("runs after plan delete = %+v", runs)
	}

	for _, tc := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"same account", map[string]any{"name": "坏计划", "kind": "transfer", "from_account_id": bank.ID, "to_account_id": bank.ID, "amount_cents": 100, "day_of_month": 1, "start_month": currentMonth}, "不能相同"},
		{"deposit with from", map[string]any{"name": "坏计划", "kind": "deposit", "from_account_id": bank.ID, "to_account_id": fund.ID, "amount_cents": 100, "day_of_month": 1, "start_month": currentMonth}, "from_account_id"},
		{"zero amount", map[string]any{"name": "坏计划", "kind": "deposit", "to_account_id": fund.ID, "amount_cents": 0, "day_of_month": 1, "start_month": currentMonth}, "金额"},
		{"day 29", map[string]any{"name": "坏计划", "kind": "deposit", "to_account_id": fund.ID, "amount_cents": 100, "day_of_month": 29, "start_month": currentMonth}, "每月日"},
	} {
		result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "create_recurring_plan", Arguments: tc.args})
		if err != nil {
			t.Fatal(err)
		}
		if !result.IsError {
			t.Fatalf("%s must fail over MCP", tc.name)
		}
	}

	for _, tc := range []struct{ recurring, want bool }{{false, false}, {true, true}} {
		readOnly := mioserver.NewReadOnlyServer(domain.NewService(st, 0), st, nil, true, true, true, true, true, tc.recurring)
		c, d := sdk.NewInMemoryTransports()
		if _, err := readOnly.Connect(ctx, c, nil); err != nil {
			t.Fatal(err)
		}
		readSession, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, d, nil)
		if err != nil {
			t.Fatal(err)
		}
		tools, err := readSession.ListTools(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]bool{}
		for _, tool := range tools.Tools {
			names[tool.Name] = true
		}
		if names["list_recurring_plans"] != tc.want || names["list_recurring_runs"] != tc.want ||
			names["create_recurring_plan"] || names["update_recurring_plan"] || names["delete_recurring_plan"] ||
			names["run_due_recurring_plans"] || names["undo_recurring_run"] || names["skip_recurring_month"] {
			t.Fatalf("recurring=%v tools = %v", tc.recurring, names)
		}
		if tc.want {
			var rows mioserver.ListRecurringPlansOutput
			call(t, readSession, "list_recurring_plans", map[string]any{}, &rows)
			if len(rows.Plans) != 2 {
				t.Fatalf("read-only plans = %+v", rows)
			}
			var readRuns mioserver.ListRecurringRunsOutput
			call(t, readSession, "list_recurring_runs", map[string]any{"limit": 1}, &readRuns)
			if len(readRuns.Runs) != 1 || readRuns.Runs[0].Status == "" {
				t.Fatalf("read-only runs = %+v", readRuns)
			}
		}
		readSession.Close()
	}
}

// 防止只读服务在迁移 0031 之前的库上暴露周期工具。
func TestMCPRecurringReadOnlyGatedBySchema(t *testing.T) {
	st, err := store.Open("file:mcp_recurring_schema?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	server := mioserver.NewReadOnlyServer(domain.NewService(st, 0), st, nil, true, true, true, true, true, false)
	c, d := sdk.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), c, nil); err != nil {
		t.Fatal(err)
	}
	session, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).Connect(context.Background(), d, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if strings.HasPrefix(tool.Name, "list_recurring") || strings.Contains(tool.Name, "recurring_plan") {
			t.Fatalf("old schema exposed recurring tool %s", tool.Name)
		}
	}
}
