package store

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
)

// 防止导出漏掉归档账户、待确认快照或持仓明细，或把内容、审计和凭据带出去。
func TestExportDataIncludesFinancialTablesAndOmitsExcludedOnes(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "export.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Now().UTC().Truncate(time.Second)
	mustExec := func(query string, args ...any) {
		t.Helper()
		if _, err := st.db.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	if err := st.UpsertAccount(ctx, &domain.Account{
		ID: "acc_active", Name: "虚构主账户", Platform: "broker", Type: domain.AccountFund,
		Currency: "CNY", Owner: "示例成员A", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAccount(ctx, &domain.Account{
		ID: "acc_archived", Name: "虚构旧账户", Type: domain.AccountCash,
		Currency: "CNY", Archived: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	mustExec(`INSERT INTO purposes(id, name, target_cents) VALUES ('vacation', '旅行', 500000)`)
	mustExec(`UPDATE accounts SET purpose_id = 'vacation' WHERE id = 'acc_active'`)

	cost := int64(123_400)
	if err := st.InsertSnapshot(ctx, &domain.Snapshot{
		ID: "snp_confirmed", AccountID: "acc_active", AsOf: "2026-11-01",
		Status: domain.StatusConfirmed, Source: domain.SourceMCP, SourceNote: "虚构来源",
		Currency: "CNY", CashCents: ptrInt64(50_000),
		Items: []domain.Item{
			{Name: "虚构基金", Code: "000001", Quantity: "12.345", MarketValueCents: 200_000, CostCents: &cost, Note: "底仓"},
			{Name: "虚构股票", Code: "600000", Quantity: "3", MarketValueCents: 90_000},
		},
		CreatedAt: now, ConfirmedAt: &now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertSnapshot(ctx, &domain.Snapshot{
		ID: "snp_pending", AccountID: "acc_active", AsOf: "2026-11-02",
		Status: domain.StatusPending, Source: domain.SourceScreenshot, Currency: "CNY",
		CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertSnapshot(ctx, &domain.Snapshot{
		ID: "snp_rejected", AccountID: "acc_archived", AsOf: "2026-11-03",
		Status: domain.StatusRejected, Source: domain.SourceManual, Currency: "CNY",
		CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertSnapshot(ctx, &domain.Snapshot{
		ID: "snp_confirmed_2", AccountID: "acc_archived", AsOf: "2026-11-01",
		Status: domain.StatusConfirmed, Source: domain.SourceManual, Currency: "CNY",
		CreatedAt: now, ConfirmedAt: &now,
	}); err != nil {
		t.Fatal(err)
	}
	mustExec(`INSERT INTO transfers(id, as_of, from_account_id, to_account_id, amount_cents, note, from_snapshot_id, to_snapshot_id, created_at, undone_at)
		VALUES ('trf_export', '2026-11-02', 'acc_active', 'acc_archived', 25000, '虚构内部转账', 'snp_confirmed', 'snp_confirmed_2', '2026-11-02T00:00:00Z', NULL)`)

	if err := st.UpsertLoan(ctx, &domain.LoanTerms{
		AccountID: "acc_archived", AnchorDate: "2026-10-01", AnchorPrincipalCents: 9_000_000,
		AnnualRate: "3.10", Method: domain.LoanEqualInstallment, DayCount: domain.Act365,
		PaymentDay: 10, RemainingPeriods: 24, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertLoanHistory(ctx, &domain.LoanHistory{
		AccountID: "acc_archived", OriginalPrincipalCents: 10_000_000,
		FirstPaymentDate: "2026-01-10", TotalPeriods: 36, Method: domain.LoanEqualInstallment,
		InitialAnnualRate: "3.50", RateChanges: []domain.LoanRateChange{
			{Date: "2026-11-01", AnnualRate: "3.10", PrincipalRule: domain.PrincipalFixedPayment},
		},
		Prepayments: []domain.LoanPrepayment{{Date: "2026-12-01", AmountCents: 100_000, Mode: domain.PrepayShortenPeriods}},
		CreatedAt:   now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	if err := st.UpsertPlanAccount(ctx, &domain.PlanAccount{
		AccountID: "acc_active", BaseUnits: stringPtr("150"), UnitCents: 100_000,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertPlanTarget(ctx, &domain.PlanTarget{
		AccountID: "acc_active", Code: "000001", Name: "虚构医疗",
		TargetUnits: "20", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertPlanUnit(ctx, &domain.PlanUnit{
		AccountID: "acc_active", Code: "000001", Units: "8.5", Note: "虚构对账",
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertPlanLink(ctx, &domain.PlanHoldingLink{
		ExternalAccountID: "acc_archived", Code: "000001",
		PlanAccountID: "acc_active", PlanCode: "000001",
		Units: "3.25", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertFundCategory(ctx, &domain.FundCategory{
		Code: "000001", Category: 2, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertFundIndex(ctx, &domain.FundIndex{
		Code: "000001", IndexName: "沪深300", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	close, change, pe, pb, percentile := 4012.34, -0.17, 12.6, 1.35, 23.4
	if err := st.UpsertIndexQuotes(ctx, []domain.IndexQuote{{
		IndexName: "沪深300", AsOf: "2026-11-20", Close: &close, ChangePct: &change,
		PETTM: &pe, PB: &pb, PEPercentile3Y: &percentile,
		Source: "虚构行情源", FetchedAt: now,
	}, {
		IndexName: "中债1-3年国开债", AsOf: "2026-11-20",
		Source: "虚构行情源", FetchedAt: now,
	}}); err != nil {
		t.Fatal(err)
	}

	mustExec(`INSERT INTO audit_log(action, account_id, snapshot_id, detail, created_at)
		VALUES ('confirm', 'acc_active', 'snp_confirmed', '审计哨兵', '2026-11-01T00:00:00Z')`)
	mustExec(`INSERT INTO content_changes(id, kind, path, target_status, vault, original_hash, reason, status, created_at)
		VALUES ('cc1', 'create', '内容哨兵.md', 'drafts', 'vault', 'hash', '内容哨兵', 'pending', '2026-11-01T00:00:00Z')`)
	mustExec(`INSERT INTO module_settings(id, settings) VALUES (1, '{"content":{"enabled":true},"marker":"模块哨兵"}')`)
	mustExec(`INSERT INTO purpose_changes(id, preview, status, created_at) VALUES ('pc1', '{}', 'pending', '2026-11-01T00:00:00Z')`)
	mustExec(`UPDATE preferences SET account_layout = '{"marker":"偏好哨兵"}' WHERE id = 1`)

	recurringPlan := &domain.RecurringPlan{
		ID: "rpl_export", Name: "虚构周期缴存", Kind: domain.PlanKindDeposit,
		ToAccountID: "acc_active", AmountCents: 1000, DayOfMonth: 15, StartMonth: "2026-11",
		Active: true, Note: "虚构备注", CreatedAt: now, UpdatedAt: now,
	}
	if err := st.CreateRecurringPlan(ctx, recurringPlan); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertRecurringRun(ctx, &domain.RecurringRun{
		ID: "rpr_export", PlanID: "rpl_export", PlanName: "虚构周期缴存", Kind: domain.PlanKindDeposit,
		Month: "2026-11", AsOf: "2026-11-15", AmountCents: 1000, Status: domain.RunConfirmed,
		SnapshotID: "snp_confirmed", CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	if err := st.InsertCashFlows(ctx, []domain.CashFlow{{
		ID: "cf_export", Month: "2026-11", OccurredOn: "2026-11-08", Member: "示例成员A",
		Direction: domain.CashFlowExpense, Category: "生活", AmountCents: 123_400,
		Note: "虚构支出", Source: "manual", CreatedAt: now, UpdatedAt: now,
	}}); err != nil {
		t.Fatal(err)
	}

	doc, err := st.ExportData(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Format != ExportFormat || doc.FormatVersion != ExportFormatVersion {
		t.Fatalf("format = %s/%d", doc.Format, doc.FormatVersion)
	}
	if _, err := time.Parse(time.RFC3339, doc.ExportedAt); err != nil {
		t.Fatalf("exported_at = %q: %v", doc.ExportedAt, err)
	}
	latest, err := LatestSchemaVersion()
	if err != nil || doc.SchemaVersion != latest {
		t.Fatalf("schema_version = %d, latest = %d, err = %v", doc.SchemaVersion, latest, err)
	}

	if len(doc.Accounts) != 2 {
		t.Fatalf("accounts = %+v", doc.Accounts)
	}
	var active, archived *domain.Account
	for i := range doc.Accounts {
		switch doc.Accounts[i].ID {
		case "acc_active":
			active = &doc.Accounts[i]
		case "acc_archived":
			archived = &doc.Accounts[i]
		}
	}
	if active == nil || active.PurposeID != "vacation" || active.Owner != "示例成员A" {
		t.Fatalf("active account = %+v", active)
	}
	if archived == nil || !archived.Archived {
		t.Fatalf("archived account = %+v", archived)
	}
	memberNames := make([]string, len(doc.FamilyMembers))
	for i, member := range doc.FamilyMembers {
		memberNames[i] = member.Name
	}
	if strings.Join(memberNames, ",") != "我,示例成员A" {
		t.Fatalf("family members = %+v", doc.FamilyMembers)
	}

	if len(doc.Purposes) != 7 {
		t.Fatalf("purposes = %+v", doc.Purposes)
	}
	names := make([]string, len(doc.Purposes))
	for i, purpose := range doc.Purposes {
		names[i] = purpose.Name
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "养老,子女教育,应急金,旅行,日常开销,未分类,长期投资" {
		t.Fatalf("purpose names = %v", names)
	}

	if len(doc.Snapshots) != 4 {
		t.Fatalf("snapshots = %+v", doc.Snapshots)
	}
	byID := map[string]domain.Snapshot{}
	for _, snapshot := range doc.Snapshots {
		byID[snapshot.ID] = snapshot
	}
	confirmed, ok := byID["snp_confirmed"]
	if !ok || confirmed.Status != domain.StatusConfirmed || len(confirmed.Items) != 2 {
		t.Fatalf("confirmed snapshot = %+v", confirmed)
	}
	if confirmed.Items[0].Quantity != "12.345" || confirmed.Items[0].CostCents == nil ||
		*confirmed.Items[0].CostCents != cost || confirmed.Items[0].MarketValueCents != 200_000 {
		t.Fatalf("item = %+v", confirmed.Items[0])
	}
	if byID["snp_pending"].Status != domain.StatusPending || byID["snp_pending"].Items == nil {
		t.Fatalf("pending snapshot = %+v", byID["snp_pending"])
	}
	if byID["snp_rejected"].Status != domain.StatusRejected {
		t.Fatalf("rejected snapshot = %+v", byID["snp_rejected"])
	}

	if len(doc.Loans) != 1 || doc.Loans[0].DayCount != domain.Act365 || doc.Loans[0].RemainingPeriods != 24 {
		t.Fatalf("loans = %+v", doc.Loans)
	}
	if len(doc.LoanHistories) != 1 || len(doc.LoanHistories[0].RateChanges) != 1 ||
		len(doc.LoanHistories[0].Prepayments) != 1 {
		t.Fatalf("loan histories = %+v", doc.LoanHistories)
	}
	if len(doc.PlanAccounts) != 1 || doc.PlanAccounts[0].AccountID != "acc_active" || doc.PlanAccounts[0].UnitCents != 100_000 {
		t.Fatalf("plan accounts = %+v", doc.PlanAccounts)
	}
	if len(doc.PlanTargets) != 1 || doc.PlanTargets[0].Code != "000001" || doc.PlanTargets[0].TargetUnits != "20" {
		t.Fatalf("plan targets = %+v", doc.PlanTargets)
	}
	if len(doc.PlanUnits) != 1 || doc.PlanUnits[0].Units != "8.5" || doc.PlanUnits[0].Note != "虚构对账" {
		t.Fatalf("plan units = %+v", doc.PlanUnits)
	}
	if len(doc.PlanHoldingLinks) != 1 || doc.PlanHoldingLinks[0].Units != "3.25" ||
		doc.PlanHoldingLinks[0].ExternalAccountID != "acc_archived" || doc.PlanHoldingLinks[0].PlanCode != "000001" {
		t.Fatalf("plan holding links = %+v", doc.PlanHoldingLinks)
	}
	foundCategory := false
	for _, category := range doc.PlanFundCategories {
		if category.Code == "000001" && category.Category == 2 {
			foundCategory = true
		}
	}
	if len(doc.PlanFundCategories) < 48 || !foundCategory {
		t.Fatalf("plan fund categories = %+v", doc.PlanFundCategories)
	}
	foundIndex := false
	for _, index := range doc.PlanFundIndexes {
		if index.Code == "000001" && index.IndexName == "沪深300" {
			foundIndex = true
		}
	}
	if len(doc.PlanFundIndexes) < 33 || !foundIndex {
		t.Fatalf("plan fund indexes = %+v", doc.PlanFundIndexes)
	}
	if len(doc.IndexQuotes) != 2 || doc.IndexQuotes[0].IndexName != "中债1-3年国开债" ||
		doc.IndexQuotes[0].Close != nil || doc.IndexQuotes[1].PEPercentile3Y == nil ||
		*doc.IndexQuotes[1].PEPercentile3Y != percentile || doc.IndexQuotes[1].Source != "虚构行情源" {
		t.Fatalf("index quotes = %+v", doc.IndexQuotes)
	}
	foundCode := false
	for _, code := range doc.IndexCodes {
		if code.IndexName == "沪深300" && code.Code == "000300" {
			foundCode = true
		}
	}
	if len(doc.IndexCodes) < 17 || !foundCode {
		t.Fatalf("index codes = %+v", doc.IndexCodes)
	}

	if len(doc.CashFlows) != 1 || doc.CashFlows[0].ID != "cf_export" ||
		doc.CashFlows[0].Direction != domain.CashFlowExpense || doc.CashFlows[0].AmountCents != 123_400 {
		t.Fatalf("cash flows = %+v", doc.CashFlows)
	}
	if len(doc.Transfers) != 1 || doc.Transfers[0].ID != "trf_export" ||
		doc.Transfers[0].FromAccountName != "虚构主账户" || doc.Transfers[0].ToAccountName != "虚构旧账户" ||
		doc.Transfers[0].AmountCents != 25_000 || doc.Transfers[0].Status != domain.TransferConfirmed ||
		doc.Transfers[0].FromSnapshotID != "snp_confirmed" || doc.Transfers[0].ToSnapshotID != "snp_confirmed_2" {
		t.Fatalf("transfers = %+v", doc.Transfers)
	}

	if len(doc.RecurringPlans) != 1 || doc.RecurringPlans[0].ID != "rpl_export" ||
		doc.RecurringPlans[0].ToAccountName != "虚构主账户" || doc.RecurringPlans[0].AmountCents != 1000 ||
		!doc.RecurringPlans[0].Active || doc.RecurringPlans[0].DayOfMonth != 15 {
		t.Fatalf("recurring plans = %+v", doc.RecurringPlans)
	}
	if len(doc.RecurringPlanRuns) != 1 || doc.RecurringPlanRuns[0].ID != "rpr_export" ||
		doc.RecurringPlanRuns[0].Status != domain.RunConfirmed || doc.RecurringPlanRuns[0].SnapshotID != "snp_confirmed" ||
		doc.RecurringPlanRuns[0].Month != "2026-11" || doc.RecurringPlanRuns[0].AsOf != "2026-11-15" {
		t.Fatalf("recurring runs = %+v", doc.RecurringPlanRuns)
	}

	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]json.RawMessage
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	wantKeys := []string{"accounts", "cash_flows", "exported_at", "family_members", "format", "format_version", "index_codes", "index_quotes", "loan_histories", "loans",
		"plan_accounts", "plan_fund_categories", "plan_fund_indexes", "plan_holding_links", "plan_targets",
		"plan_units", "purposes", "recurring_plan_runs", "recurring_plans", "schema_version", "snapshots", "transfers"}
	gotKeys := make([]string, 0, len(document))
	for key := range document {
		gotKeys = append(gotKeys, key)
	}
	sort.Strings(gotKeys)
	if strings.Join(gotKeys, ",") != strings.Join(wantKeys, ",") {
		t.Fatalf("top-level keys = %v", gotKeys)
	}
	for _, sentinel := range []string{"审计哨兵", "内容哨兵", "模块哨兵", "偏好哨兵", "cc1", "pc1", "audit_log", "content_changes", "module_settings", "preferences"} {
		if strings.Contains(string(data), sentinel) {
			t.Fatalf("export leaked %q", sentinel)
		}
	}
}

func ptrInt64(v int64) *int64 { return &v }

func stringPtr(v string) *string { return &v }
