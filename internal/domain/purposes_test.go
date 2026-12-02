package domain_test

import (
	"testing"

	"github.com/curiselven/mio-money/internal/domain"
)

func submitChange(t *testing.T, svc *domain.Service, in domain.PurposeChangeInput) *domain.PurposeChange {
	t.Helper()
	c, err := svc.SubmitPurposeChange(t.Context(), in)
	if err != nil || c.Status != domain.StatusPending {
		t.Fatalf("submit %+v: %+v, %v", in, c, err)
	}
	return c
}

func confirmChange(t *testing.T, svc *domain.Service, c *domain.PurposeChange) {
	t.Helper()
	if got, err := svc.ConfirmPurposeChange(t.Context(), c.ID); err != nil || got.Status != domain.StatusConfirmed {
		t.Fatalf("confirm %+v: %+v, %v", c, got, err)
	}
}

// 防止关闭确认后账户用途仍进队列、标签未更新，或之前待确认的变更被一起放行。
func TestPurposeAssignmentAppliesDirectlyWhenConfirmationDisabled(t *testing.T) {
	ctx := t.Context()
	svc, st := newTestServiceAndStore(t)
	pending := submitChange(t, svc, domain.PurposeChangeInput{Action: "create", Name: "虚构储备"})
	if err := st.SetConfirmLargeChanges(ctx, false); err != nil {
		t.Fatal(err)
	}
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "虚构储蓄账户", Type: domain.AccountCash})
	if err != nil {
		t.Fatal(err)
	}
	change, err := svc.SubmitPurposeChange(ctx, domain.PurposeChangeInput{Action: "assign", AccountID: account.ID, PurposeID: "daily"})
	if err != nil || change.Status != domain.StatusConfirmed || change.Message != "用途变更已直接生效" {
		t.Fatalf("direct assignment: %+v, %v", change, err)
	}
	got, err := st.GetAccount(ctx, account.ID)
	if err != nil || got.PurposeID != "daily" {
		t.Fatalf("account purpose: %+v, %v", got, err)
	}
	queue, err := svc.PendingPurposeChanges(ctx)
	if err != nil || len(queue) != 1 || queue[0].ID != pending.ID {
		t.Fatalf("pending changes: %+v, %v", queue, err)
	}
	confirmChange(t, svc, pending)
}

func TestPurposeProgress(t *testing.T) {
	ctx := t.Context()
	svc, st := newTestServiceAndStore(t)
	makeAccount := func(name, currency string, typ domain.AccountType) *domain.Account {
		t.Helper()
		a, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: name, Type: typ, Currency: currency})
		if err != nil || a.PurposeID != domain.UnclassifiedID {
			t.Fatalf("new account: %+v, %v", a, err)
		}
		return a
	}
	submit := func(a *domain.Account, date string, cash, itemValue int64, confirm bool) string {
		t.Helper()
		snap, err := svc.Submit(ctx, domain.SubmitInput{AccountID: a.ID, AsOf: date, CashCents: &cash,
			Items: []domain.Item{{Name: "示例持仓", MarketValueCents: itemValue}}})
		if err != nil {
			t.Fatal(err)
		}
		if confirm {
			if _, err := svc.ApproveAnomalous(ctx, snap.SnapshotID); err != nil {
				t.Fatal(err)
			}
		}
		return snap.SnapshotID
	}
	row := func(id string) domain.PurposeProgress {
		t.Helper()
		rows, err := svc.PurposeProgress(ctx, id)
		if err != nil || len(rows) != 1 {
			t.Fatalf("progress %s: %+v, %v", id, rows, err)
		}
		return rows[0]
	}
	a := makeAccount("虚构基金", "CNY", domain.AccountFund)
	b := makeAccount("虚构现金", "CNY", domain.AccountCash)
	usd := makeAccount("虚构外币", "USD", domain.AccountCash)
	debt := makeAccount("虚构贷款", "CNY", domain.AccountLiability)
	archived := makeAccount("虚构历史账户", "CNY", domain.AccountCash)
	submit(a, "2026-01-01", 2, 18, true)
	submit(a, "2026-02-01", 10, 90, true)
	submit(a, "2026-02-01", 20, 120, true)
	submit(a, "2026-03-01", 999, 999, false)
	rejected := submit(a, "2026-04-01", 800, 800, false)
	if _, err := svc.Reject(ctx, rejected, "虚构"); err != nil {
		t.Fatal(err)
	}
	submit(b, "2026-01-01", 60, 0, true)
	submit(usd, "2026-01-01", 900, 0, true)
	submit(debt, "2026-01-01", -1000, 0, true)
	submit(archived, "2026-01-01", 500, 0, true)
	archived.Archived = true
	if err := st.UpsertAccount(ctx, archived); err != nil {
		t.Fatal(err)
	}
	if got := row(domain.UnclassifiedID); got.TotalCents != 200 || got.Percent != nil || got.OtherTotalsCents["USD"] != 900 {
		t.Fatalf("unclassified: %+v", got)
	}

	create := submitChange(t, svc, domain.PurposeChangeInput{Action: "create", Name: " 示例旅行 ", TargetCents: int64p(100)})
	id := create.After.ID
	if _, err := svc.PurposeProgress(ctx, id); err == nil {
		t.Fatal("pending creation visible")
	}
	confirmChange(t, svc, create)
	for _, account := range []*domain.Account{a, b, usd, debt} {
		change := submitChange(t, svc, domain.PurposeChangeInput{Action: "assign", AccountID: account.ID, PurposeID: id})
		confirmChange(t, svc, change)
	}
	if got := row(id); got.Name != "示例旅行" || got.TotalCents != 200 || *got.Percent != 200 || got.OtherTotalsCents["USD"] != 900 {
		t.Fatalf("assigned: %+v", got)
	}
	// Normal account saves must preserve a confirmed purpose.
	if _, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{ID: a.ID, Name: "虚构新账户名"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Undo(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if got := row(id); got.TotalCents != 160 {
		t.Fatalf("after undo: %+v", got)
	}
	edit := submitChange(t, svc, domain.PurposeChangeInput{Action: "update", PurposeID: id, Name: "虚构旅费"})
	if got := row(id); got.Name != "示例旅行" || got.Percent == nil {
		t.Fatalf("pending edit visible: %+v", got)
	}
	confirmChange(t, svc, edit)
	if got := row(id); got.Name != "虚构旅费" || got.TargetCents != nil || got.Percent != nil || got.TotalCents != 160 {
		t.Fatalf("edit: %+v", got)
	}
	del := submitChange(t, svc, domain.PurposeChangeInput{Action: "delete", PurposeID: id})
	if _, err := svc.RejectPurposeChange(ctx, del.ID, "保留用途"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConfirmPurposeChange(ctx, del.ID); err == nil {
		t.Fatal("confirmed rejected deletion")
	}
	if got := row(id); got.TotalCents != 160 {
		t.Fatalf("rejected delete: %+v", got)
	}
	confirmChange(t, svc, submitChange(t, svc, domain.PurposeChangeInput{Action: "delete", PurposeID: id}))
	if got := row(domain.UnclassifiedID); got.TotalCents != 160 || got.OtherTotalsCents["USD"] != 900 {
		t.Fatalf("delete: %+v", got)
	}
}

func TestPurposePercentAtDisplayRoundingBoundary(t *testing.T) {
	svc := newTestService(t)
	ctx := t.Context()
	a, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "虚构验收账户", Type: domain.AccountCash})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := svc.Submit(ctx, domain.SubmitInput{AccountID: a.ID, AsOf: "2026-01-01", CashCents: int64p(12345)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Confirm(ctx, snap.SnapshotID); err != nil {
		t.Fatal(err)
	}
	confirmChange(t, svc, submitChange(t, svc, domain.PurposeChangeInput{Action: "update", PurposeID: domain.UnclassifiedID, Name: "未分类", TargetCents: int64p(20000)}))
	rows, err := svc.PurposeProgress(ctx, domain.UnclassifiedID)
	if err != nil || len(rows) != 1 || rows[0].Percent == nil || *rows[0].Percent != 61.725 {
		t.Fatalf("progress: %+v, %v", rows, err)
	}
}

func TestPurposeChangeValidationAndStalePreview(t *testing.T) {
	svc := newTestService(t)
	ctx := t.Context()
	for _, in := range []domain.PurposeChangeInput{
		{Action: "create", Name: "   "}, {Action: "create", Name: "应急金"},
		{Action: "create", Name: "虚构", TargetCents: int64p(0)}, {Action: "update", PurposeID: "daily", Name: "虚构", TargetCents: int64p(-1)},
		{Action: "delete", PurposeID: domain.UnclassifiedID}, {Action: "update", PurposeID: domain.UnclassifiedID, Name: "虚构"},
		{Action: "assign", AccountID: "missing", PurposeID: "daily"}, {Action: "delete", PurposeID: "missing"},
	} {
		if _, err := svc.SubmitPurposeChange(ctx, in); err == nil {
			t.Fatalf("accepted %+v", in)
		}
	}
	edit := func(name string) *domain.PurposeChange {
		return submitChange(t, svc, domain.PurposeChangeInput{Action: "update", PurposeID: "daily", Name: name})
	}
	first, stale := edit("示例开销"), edit("示例二")
	confirmChange(t, svc, first)
	if _, err := svc.ConfirmPurposeChange(ctx, stale.ID); err == nil {
		t.Fatal("stale preview applied")
	}
	if _, err := svc.RejectPurposeChange(ctx, first.ID, ""); err == nil {
		t.Fatal("rejected confirmed change")
	}
	pending, err := svc.PendingPurposeChanges(ctx)
	if err != nil || len(pending) != 1 || pending[0].ID != stale.ID {
		t.Fatalf("pending: %+v, %v", pending, err)
	}
	if _, err := svc.RejectPurposeChange(ctx, stale.ID, ""); err != nil {
		t.Fatal(err)
	}
}

func TestPortfolioPurposeFollowsParentUnlessExplicitlyAssigned(t *testing.T) {
	ctx := t.Context()
	svc := newTestService(t)
	parent, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例平台", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}
	assign := func(accountID, purposeID string) *domain.PurposeChange {
		t.Helper()
		return submitChange(t, svc, domain.PurposeChangeInput{Action: "assign", AccountID: accountID, PurposeID: purposeID})
	}
	confirmChange(t, svc, assign(parent.ID, "investment"))
	child, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "示例组合", ParentID: parent.ID})
	if err != nil || !child.InheritsPurpose || child.PurposeID != "investment" {
		t.Fatalf("new portfolio: %+v, %v", child, err)
	}
	snap, err := svc.Submit(ctx, domain.SubmitInput{AccountID: child.ID, AsOf: "2026-02-01", CashCents: int64p(800)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Confirm(ctx, snap.SnapshotID); err != nil {
		t.Fatal(err)
	}
	assertBalance := func(id string) {
		t.Helper()
		rows, err := svc.PurposeProgress(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		var total int64
		for _, row := range rows {
			total += row.TotalCents
			if row.ID == id && row.TotalCents != 800 {
				t.Fatalf("%s: %+v", id, row)
			}
			if row.ID != id && row.TotalCents != 0 {
				t.Fatalf("unexpected balance: %+v", row)
			}
		}
		if total != 800 {
			t.Fatalf("asset counted more or less than once: %d", total)
		}
	}
	assertBalance("investment")
	confirmChange(t, svc, assign(child.ID, domain.UnclassifiedID))
	assertBalance(domain.UnclassifiedID)
	stale := assign(child.ID, "inherit")
	confirmChange(t, svc, assign(parent.ID, "education"))
	if _, err := svc.ConfirmPurposeChange(ctx, stale.ID); err == nil {
		t.Fatal("followed parent despite changed preview")
	}
	assertBalance(domain.UnclassifiedID)
	confirmChange(t, svc, assign(child.ID, "inherit"))
	assertBalance("education")
	confirmChange(t, svc, assign(child.ID, "emergency"))
	confirmChange(t, svc, submitChange(t, svc, domain.PurposeChangeInput{Action: "delete", PurposeID: "emergency"}))
	assertBalance(domain.UnclassifiedID)
}
