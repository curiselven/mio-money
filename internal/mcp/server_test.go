package mcp_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/curiselven/mio-money/internal/domain"
	mioserver "github.com/curiselven/mio-money/internal/mcp"
	"github.com/curiselven/mio-money/internal/store"
)

// 防止 MCP 的确认状态、净资产口径或贷款读写与领域规则不一致。
func TestToolsRoundTrip(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:mcp_smoke?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.SetConfirmLargeChanges(t.Context(), true); err != nil {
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

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"submit_snapshot", "confirm_snapshot", "reject_snapshot", "undo_snapshot", "upsert_account",
		"list_accounts", "get_data_health", "get_holdings", "get_net_worth", "get_history", "explain_change", "list_pending",
		"set_loan_terms", "get_loan", "set_loan_history", "get_loan_history",
		"reconcile_loan_history", "get_purpose_progress", "submit_purpose_change", "confirm_purpose_change", "reject_purpose_change",
		"get_plan_progress", "set_plan_targets", "set_plan_units", "link_plan_holding", "set_fund_category", "set_fund_index",
		"submit_index_quotes", "get_index_quotes", "submit_index_history", "get_index_history", "set_index_code",
		"submit_cash_flows", "list_cash_flows", "get_cash_flow_summary", "update_cash_flow", "delete_cash_flow", "import_cash_flow_csv",
		"create_transfer", "list_transfers", "undo_transfer",
		"list_recurring_plans", "create_recurring_plan", "update_recurring_plan", "delete_recurring_plan",
		"run_due_recurring_plans", "list_recurring_runs", "undo_recurring_run", "skip_recurring_month",
	}
	if len(tools.Tools) != len(want) {
		t.Fatalf("got %d tools, want %d", len(tools.Tools), len(want))
	}
	names := map[string]bool{}
	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}
	for _, name := range want {
		if !names[name] {
			t.Fatalf("missing tool %s", name)
		}
	}
	for _, name := range tools.Tools {
		lower := strings.ToLower(name.Name)
		if strings.Contains(lower, "approve") || strings.Contains(lower, "override") || strings.Contains(lower, "force") {
			t.Fatalf("desktop override tool must not be exposed over MCP: %s", name.Name)
		}
	}

	var account domain.Account
	call(t, session, "upsert_account", map[string]any{"name": "示例账户", "type": "fund"}, &account)
	if account.ID == "" {
		t.Fatal("account id is empty")
	}

	var submitted domain.SubmitResult
	call(t, session, "submit_snapshot", map[string]any{
		"account_id": account.ID,
		"as_of":      "2026-11-01",
		"source":     "mcp",
		"cash_cents": 100_000,
		"items": []map[string]any{
			{"name": "示例基金", "code": "000001", "quantity": "100", "market_value_cents": 200_000},
		},
	}, &submitted)
	if submitted.Status != domain.StatusPending {
		t.Fatalf("submit = %+v", submitted)
	}

	var confirmed domain.Snapshot
	call(t, session, "confirm_snapshot", map[string]any{"snapshot_id": submitted.SnapshotID}, &confirmed)
	if confirmed.Status != domain.StatusConfirmed {
		t.Fatalf("confirm = %+v", confirmed)
	}

	var nw domain.NetWorth
	call(t, session, "get_net_worth", map[string]any{"as_of": "2026-11-01"}, &nw)
	if nw.NetCents != 300_000 {
		t.Fatalf("net worth = %+v", nw)
	}

	var change domain.ChangeExplanation
	call(t, session, "explain_change", map[string]any{"from": "2026-10-01", "to": "2026-11-01"}, &change)
	if change.ChangeCents != 300_000 || len(change.Accounts) != 1 {
		t.Fatalf("change = %+v", change)
	}
	accountChange := change.Accounts[0]
	if accountChange.CashChangeCents != 100_000 || len(accountChange.Items) != 1 ||
		accountChange.Items[0].Status != domain.ChangeNew || accountChange.Items[0].ChangeCents != 200_000 {
		t.Fatalf("change detail = %+v", accountChange)
	}

	// 长赢 plan accounts: targets and manual 份 arrive over MCP; external 份 are
	// linked from another account's confirmed holding and added separately.
	if _, err := svc.SetPlanAccount(ctx, account.ID, true, nil, nil); err != nil {
		t.Fatal(err)
	}
	external, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "虚构雪球账户", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}
	held, err := svc.Submit(ctx, domain.SubmitInput{
		AccountID: external.ID, AsOf: "2026-12-01", Source: domain.SourceMCP,
		Items: []domain.Item{{Name: "示例基金", Code: "000001", MarketValueCents: 200_000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if held.Status == domain.StatusPending {
		if _, err := svc.Confirm(ctx, held.SnapshotID); err != nil {
			t.Fatal(err)
		}
	}
	var plan domain.PlanProgress
	call(t, session, "set_plan_targets", map[string]any{
		"plan_name":  account.Name,
		"base_units": "150",
		"items":      []map[string]any{{"code": "000001", "name": "示例基金", "target_units": "10"}},
	}, &plan)
	if plan.Name != account.Name || len(plan.Items) != 1 || plan.Items[0].TargetUnits != "10" ||
		plan.BaseUnits == nil || *plan.BaseUnits != "150" || plan.Percent == nil {
		t.Fatalf("plan targets = %+v", plan)
	}
	call(t, session, "set_plan_units", map[string]any{
		"plan_name": account.Name, "code": "000001", "units": "4.5",
	}, &plan)
	if plan.Items[0].MyUnits == nil || *plan.Items[0].MyUnits != "4.5" {
		t.Fatalf("plan manual units = %+v", plan.Items[0])
	}
	call(t, session, "link_plan_holding", map[string]any{
		"plan_name": account.Name, "code": "000001", "account_id": external.ID, "units": "2",
	}, &plan)
	if plan.Items[0].ExternalUnits != "2" || plan.Items[0].TotalUnits != "6.5" || plan.Items[0].GapUnits != "3.5" {
		t.Fatalf("plan linked units = %+v", plan.Items[0])
	}
	if len(plan.Items[0].External) != 1 || plan.Items[0].External[0].LinkedTotalUnits != "2" {
		t.Fatalf("linked total = %+v", plan.Items[0].External)
	}
	// 同一笔外部持仓再拆一部分到第二个计划，不是报错；返回里带着总关联份数。
	secondPlan, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "虚构长赢-S", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanAccount(ctx, secondPlan.ID, true, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{PlanID: secondPlan.ID, Items: []domain.PlanTarget{{
		Code: "000001", Name: "示例基金", TargetUnits: "10",
	}}}); err != nil {
		t.Fatal(err)
	}
	call(t, session, "link_plan_holding", map[string]any{
		"plan_name": secondPlan.Name, "code": "000001", "account_id": external.ID, "units": "0.5",
	}, &plan)
	if plan.Items[0].ExternalUnits != "0.5" || len(plan.Items[0].External) != 1 ||
		plan.Items[0].External[0].LinkedTotalUnits != "2.5" {
		t.Fatalf("second plan link = %+v", plan.Items[0])
	}
	var planOutput mioserver.PlanProgressOutput
	call(t, session, "get_plan_progress", map[string]any{"plan_name": account.Name}, &planOutput)
	if len(planOutput.Plans) != 1 || len(planOutput.Plans[0].Items) != 1 ||
		planOutput.Plans[0].Items[0].ExternalUnits != "2" ||
		planOutput.Plans[0].Items[0].External[0].LinkedTotalUnits != "2.5" {
		t.Fatalf("plan progress = %+v", planOutput)
	}
	call(t, session, "link_plan_holding", map[string]any{
		"plan_name": account.Name, "code": "000001", "account_id": external.ID, "unlink": true,
	}, &plan)
	if plan.Items[0].ExternalUnits != "0" {
		t.Fatalf("plan unlink = %+v", plan.Items[0])
	}
	call(t, session, "get_plan_progress", map[string]any{"plan_name": secondPlan.Name}, &planOutput)
	if len(planOutput.Plans) != 1 || planOutput.Plans[0].Items[0].ExternalUnits != "0.5" {
		t.Fatalf("second plan after other unlink = %+v", planOutput)
	}
	// 空 base_units 清掉总份数上限；没有基准时不再返回完成度。
	var cleared domain.PlanProgress
	call(t, session, "set_plan_targets", map[string]any{"plan_name": account.Name, "base_units": ""}, &cleared)
	if cleared.BaseUnits != nil || cleared.Percent != nil || cleared.Items[0].Percent != nil || cleared.Items[0].GapUnits != "5.5" {
		t.Fatalf("plan base cleared = %+v", cleared)
	}

	// 类别按基金代码全局保存，get_plan_progress 返回类别；传 0 清除。
	var category domain.FundCategory
	call(t, session, "set_fund_category", map[string]any{"code": "000001", "category": 2}, &category)
	if category.Code != "000001" || category.Category != 2 {
		t.Fatalf("set_fund_category = %+v", category)
	}
	call(t, session, "get_plan_progress", map[string]any{"plan_name": secondPlan.Name}, &planOutput)
	if len(planOutput.Plans) != 1 || len(planOutput.Plans[0].Items) != 1 ||
		planOutput.Plans[0].Items[0].Category != 2 || planOutput.Plans[0].Items[0].CategoryName != "A 股" {
		t.Fatalf("plan category = %+v", planOutput)
	}
	call(t, session, "set_fund_category", map[string]any{"code": "000001", "category": 0}, &category)
	if category.Category != 0 {
		t.Fatalf("cleared category = %+v", category)
	}
	call(t, session, "get_plan_progress", map[string]any{"plan_name": secondPlan.Name}, &planOutput)
	if planOutput.Plans[0].Items[0].Category != 0 || planOutput.Plans[0].Items[0].CategoryName != "未分类" {
		t.Fatalf("unclassified plan item = %+v", planOutput.Plans[0].Items[0])
	}

	// 指数按基金代码全局保存，get_plan_progress 返回品种指数和按指数汇总；空名称清除。
	var index domain.FundIndex
	call(t, session, "set_fund_index", map[string]any{"code": "000001", "index_name": "中证医疗"}, &index)
	if index.Code != "000001" || index.IndexName != "中证医疗" {
		t.Fatalf("set_fund_index = %+v", index)
	}
	call(t, session, "get_plan_progress", map[string]any{"plan_name": secondPlan.Name}, &planOutput)
	if len(planOutput.Plans) != 1 || planOutput.Plans[0].Items[0].IndexName != "中证医疗" {
		t.Fatalf("plan index = %+v", planOutput)
	}
	var planGroups []domain.PlanIndexGroup
	for _, group := range planOutput.Plans[0].IndexGroups {
		if group.IndexName == "中证医疗" {
			planGroups = append(planGroups, group)
		}
	}
	if len(planGroups) != 1 || planGroups[0].TargetUnits != "10" || planGroups[0].TotalUnits != "0.5" ||
		planGroups[0].GapUnits != "9.5" {
		t.Fatalf("plan index groups = %+v", planOutput.Plans[0].IndexGroups)
	}
	if last := planOutput.Plans[0].IndexGroups[len(planOutput.Plans[0].IndexGroups)-1]; last.IndexName != "" {
		t.Fatalf("无指数 group is not last: %+v", planOutput.Plans[0].IndexGroups)
	}
	call(t, session, "set_fund_index", map[string]any{"code": "000001", "index_name": ""}, &index)
	if index.IndexName != "" {
		t.Fatalf("cleared index = %+v", index)
	}
	call(t, session, "get_plan_progress", map[string]any{"plan_name": secondPlan.Name}, &planOutput)
	if planOutput.Plans[0].Items[0].IndexName != "" {
		t.Fatalf("cleared plan index = %+v", planOutput.Plans[0].Items[0])
	}

	var create domain.PurposeChange
	call(t, session, "submit_purpose_change", map[string]any{"action": "create", "name": "虚构出游", "target_cents": 400000}, &create)
	if create.Status != domain.StatusPending || create.After == nil {
		t.Fatalf("create: %+v", create)
	}
	var queue mioserver.PendingOutput
	call(t, session, "list_pending", map[string]any{}, &queue)
	if len(queue.PurposeChanges) != 1 || queue.PurposeChanges[0].ID != create.ID {
		t.Fatalf("queue: %+v", queue)
	}
	var resolved domain.PurposeChange
	call(t, session, "confirm_purpose_change", map[string]any{"change_id": create.ID}, &resolved)
	if resolved.Status != domain.StatusConfirmed {
		t.Fatalf("confirm: %+v", resolved)
	}
	var assign domain.PurposeChange
	call(t, session, "submit_purpose_change", map[string]any{"action": "assign", "account_id": account.ID, "purpose_id": create.After.ID}, &assign)
	var progress mioserver.PurposeProgressOutput
	query := map[string]any{"purpose_id": create.After.ID}
	call(t, session, "get_purpose_progress", query, &progress)
	if len(progress.Purposes) != 1 || progress.Purposes[0].TotalCents != 0 {
		t.Fatalf("pending assignment changed progress: %+v", progress)
	}
	call(t, session, "confirm_purpose_change", map[string]any{"change_id": assign.ID}, &resolved)
	call(t, session, "get_purpose_progress", query, &progress)
	if got := progress.Purposes[0]; got.TotalCents != 300000 || got.Percent == nil || *got.Percent != 75 {
		t.Fatalf("progress: %+v", got)
	}
	call(t, session, "submit_purpose_change", map[string]any{"action": "delete", "purpose_id": create.After.ID}, &create)
	call(t, session, "reject_purpose_change", map[string]any{"change_id": create.ID, "reason": "虚构原因"}, &resolved)
	if resolved.Status != domain.StatusRejected {
		t.Fatalf("reject: %+v", resolved)
	}

	var liability domain.Account
	call(t, session, "upsert_account", map[string]any{"name": "示例房贷", "type": "liability"}, &liability)
	var terms domain.LoanTerms
	call(t, session, "set_loan_terms", map[string]any{
		"account_id":             liability.ID,
		"anchor_date":            "2026-01-01",
		"anchor_principal_cents": 100_000_000,
		"annual_rate":            "3.10",
		"method":                 "equal_installment",
		"payment_day":            20,
		"remaining_periods":      240,
	}, &terms)
	if terms.AccountID != liability.ID || terms.Method != domain.LoanEqualInstallment || terms.DayCount != domain.Act360 {
		t.Fatalf("terms = %+v", terms)
	}
	var loan domain.LoanView
	call(t, session, "get_loan", map[string]any{"account_id": liability.ID, "schedule": true}, &loan)
	if loan.BalanceCents <= 0 || loan.RemainingPeriods <= 0 || len(loan.Schedule) != 240 || loan.Next == nil {
		t.Fatalf("loan = %+v", loan)
	}

	var history domain.LoanHistory
	call(t, session, "set_loan_history", map[string]any{
		"account_id":               liability.ID,
		"original_principal_cents": 100_000_000,
		"disbursement_date":        "2026-01-01",
		"first_payment_date":       "2026-01-20",
		"total_periods":            12,
		"method":                   "equal_installment",
		"initial_annual_rate":      "4.90",
		"rate_changes":             []map[string]any{{"date": "2026-06-25", "annual_rate": "5.00", "principal_rule": "fixed_payment"}},
	}, &history)
	if history.DayCount != domain.Act360 || history.TotalPeriods != 12 || len(history.RateChanges) != 1 || history.DisbursementDate != "2026-01-01" ||
		history.RateChanges[0].PrincipalRule != domain.PrincipalFixedPayment {
		t.Fatalf("history = %+v", history)
	}
	var historyView domain.LoanHistoryView
	call(t, session, "get_loan_history", map[string]any{"account_id": liability.ID, "schedule": true}, &historyView)
	if len(historyView.Periods) != 12 || historyView.PaidPeriods == 0 || historyView.PaidTotalCents <= 0 {
		t.Fatalf("history view = %+v", historyView.LoanCalculation)
	}
	var sliced domain.LoanHistoryView
	call(t, session, "get_loan_history", map[string]any{"account_id": liability.ID, "from": 2, "to": 3}, &sliced)
	if len(sliced.Periods) != 2 || sliced.Periods[0].Number != 2 {
		t.Fatalf("sliced = %+v", sliced.Periods)
	}

	period := historyView.Periods[6]
	balance := period.BalanceCents
	var reconciled domain.ReconcileResult
	call(t, session, "reconcile_loan_history", map[string]any{
		"account_id": liability.ID,
		"samples": []map[string]any{{
			"date":            period.Date,
			"payment_cents":   period.PaymentCents,
			"principal_cents": period.PrincipalCents,
			"interest_cents":  period.InterestCents,
			"balance_cents":   balance,
		}},
	}, &reconciled)
	if reconciled.Matched != 1 || len(reconciled.Samples) != 1 || !reconciled.Samples[0].Matched {
		t.Fatalf("reconciled = %+v", reconciled)
	}

	// 防止设置开关变化后 MCP 仍建待确认快照或沿用桌面的净资产口径。
	if err := st.SetConfirmLargeChanges(ctx, false); err != nil {
		t.Fatal(err)
	}
	call(t, session, "submit_purpose_change", map[string]any{"action": "update", "purpose_id": "daily", "name": "虚构零用"}, &resolved)
	if resolved.Status != domain.StatusConfirmed || !strings.Contains(resolved.Message, "已直接生效") {
		t.Fatalf("direct purpose change: %+v", resolved)
	}
	call(t, session, "get_purpose_progress", map[string]any{"purpose_id": "daily"}, &progress)
	if len(progress.Purposes) != 1 || progress.Purposes[0].Name != "虚构零用" {
		t.Fatalf("updated purpose: %+v", progress)
	}
	if err := st.SetIncludeRealEstate(ctx, false); err != nil {
		t.Fatal(err)
	}
	call(t, session, "upsert_account", map[string]any{"id": liability.ID, "classification": "real_estate"}, &liability)
	call(t, session, "submit_snapshot", map[string]any{"account_id": account.ID, "as_of": "2026-11-02", "cash_cents": 1000, "items": []any{}}, &submitted)
	if submitted.Status != domain.StatusConfirmed || !strings.Contains(submitted.Message, "已直接生效") {
		t.Fatalf("直接提交 %+v", submitted)
	}
	call(t, session, "set_loan_terms", map[string]any{"account_id": liability.ID, "anchor_date": "2026-10-31", "anchor_principal_cents": 20_000_000, "annual_rate": "3.10", "method": "interest_only", "day_count": "act_365", "payment_day": 31, "remaining_periods": 12}, &terms)
	call(t, session, "get_loan", map[string]any{"account_id": liability.ID, "schedule": true}, &loan)
	if terms.DayCount != domain.Act365 || loan.Terms.DayCount != domain.Act365 || len(loan.Schedule) != 12 || loan.Schedule[0].InterestCents != 50_959 {
		t.Fatalf("锚点计息基准 %+v", loan)
	}
	call(t, session, "get_net_worth", map[string]any{"as_of": "2026-11-30"}, &nw)
	if nw.AssetsCents != 1000 || nw.LiabilitiesCents != 20_000_000 {
		t.Fatalf("默认口径 %+v", nw)
	}
	call(t, session, "get_net_worth", map[string]any{"as_of": "2026-11-30", "exclude_real_estate": true}, &nw)
	if nw.NetCents != 1000 || len(nw.ByAccount) != 1 {
		t.Fatalf("排除房贷 %+v", nw)
	}
	call(t, session, "set_loan_history", map[string]any{"account_id": liability.ID, "first_payment_date": "2026-01-31", "original_principal_cents": 20_000_000, "initial_annual_rate": "3.10", "method": "interest_only", "day_count": "act_365", "total_periods": 2}, &history)
	call(t, session, "get_loan_history", map[string]any{"account_id": liability.ID, "schedule": true}, &historyView)
	if history.DayCount != domain.Act365 || historyView.History.DayCount != domain.Act365 || len(historyView.Periods) != 2 || historyView.Periods[0].InterestCents != 52_658 || historyView.Periods[0].PrincipalCents != 0 || historyView.Periods[1].BalanceCents != 0 {
		t.Fatalf("先息后本计划 %+v", historyView.Periods)
	}

}

func call(t *testing.T, session *sdk.ClientSession, name string, args map[string]any, out any) {
	t.Helper()
	result, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if result.IsError {
		t.Fatalf("%s: %+v", name, result.Content)
	}
	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatalf("%s: %v (raw %s)", name, err, raw)
	}
}

func TestMCPRejectsDesktopOnlySources(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:mcp_sources?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := domain.NewService(st, 0.2)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例账户", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}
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

	for _, source := range []string{"efund_import", "loan_schedule"} {
		result, err := session.CallTool(ctx, &sdk.CallToolParams{
			Name: "submit_snapshot",
			Arguments: map[string]any{
				"account_id": account.ID,
				"as_of":      "2026-11-17",
				"source":     source,
				"items":      []map[string]any{{"name": "示例基金", "market_value_cents": 100}},
			},
		})
		if err != nil {
			t.Fatalf("source %s error = %v", source, err)
		}
		if result == nil || !result.IsError {
			t.Fatalf("source %s was accepted: %+v", source, result)
		}
	}
}

func TestMCPUpsertPortfolioFollowsParent(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open("file:mcp_portfolio?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	server := mioserver.NewServer(domain.NewService(st, 0.2), st)
	serverTransport, clientTransport := sdk.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	session, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	var parent domain.Account
	call(t, session, "upsert_account", map[string]any{
		"name": "示例账户", "type": "stock", "currency": "USD",
	}, &parent)
	var child domain.Account
	call(t, session, "upsert_account", map[string]any{
		"name": "示例组合", "parent_id": parent.ID, "type": "fund", "currency": "CNY",
	}, &child)
	if child.Type != domain.AccountStock || child.Currency != "USD" {
		t.Fatalf("mcp portfolio create = %s/%s", child.Type, child.Currency)
	}
	var ignored domain.Account
	call(t, session, "upsert_account", map[string]any{
		"id": child.ID, "type": "cash", "currency": "EUR",
	}, &ignored)
	if ignored.Type != domain.AccountStock || ignored.Currency != "USD" {
		t.Fatalf("mcp portfolio update = %s/%s", ignored.Type, ignored.Currency)
	}
	call(t, session, "upsert_account", map[string]any{
		"id": parent.ID, "type": "mixed", "currency": "EUR",
	}, &parent)
	var list mioserver.ListAccountsOutput
	call(t, session, "list_accounts", map[string]any{}, &list)
	for _, account := range list.Accounts {
		if account.ID != child.ID {
			continue
		}
		if account.Type != domain.AccountMixed || account.Currency != "EUR" {
			t.Fatalf("mcp portfolio after parent change = %s/%s", account.Type, account.Currency)
		}
		return
	}
	t.Fatal("portfolio missing from list_accounts")
}
