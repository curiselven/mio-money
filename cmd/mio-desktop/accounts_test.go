package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

func boolp(value bool) *bool { return &value }

func ownerp(value string) *string { return &value }

func TestAccountServiceTreeRenameAndArchive(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "mio.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := domain.NewService(st, 0.2)
	accounts := NewAccountService(svc, st)

	top, err := accounts.SaveAccount(AccountFormInput{
		Name: "示例账户", Platform: "示例平台", Type: domain.AccountFund,
		Currency: "CNY", Owner: ownerp("示例成员A"),
	})
	if err != nil {
		t.Fatal(err)
	}
	portfolio, err := accounts.SavePortfolio(PortfolioFormInput{ParentID: top.ID, Name: "示例组合"})
	if err != nil {
		t.Fatal(err)
	}
	tree, err := accounts.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Accounts) != 1 || len(tree.Portfolios) != 1 || len(tree.Owners) != 1 || tree.Owners[0] != "示例成员A" {
		t.Fatalf("tree = %+v", tree)
	}
	if tree.Portfolios[0].Owner != "示例成员A" || tree.Portfolios[0].Currency != "CNY" || tree.Portfolios[0].Type != domain.AccountFund {
		t.Fatalf("portfolio inheritance = %+v", tree.Portfolios[0])
	}

	if _, err := accounts.SaveAccount(AccountFormInput{ID: top.ID, Name: "改名账户"}); err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.SavePortfolio(PortfolioFormInput{ID: portfolio.ID, Name: "改名组合"}); err != nil {
		t.Fatal(err)
	}
	tree, err = accounts.List()
	if err != nil || tree.Accounts[0].Name != "改名账户" || tree.Portfolios[0].Name != "改名组合" {
		t.Fatalf("rename = %+v, err=%v", tree, err)
	}
	if tree.Accounts[0].Platform != "示例平台" {
		t.Fatalf("rename cleared platform: %+v", tree.Accounts[0])
	}
	storedPortfolio, err := st.GetAccount(context.Background(), portfolio.ID)
	if err != nil || tree.Accounts[0].Owner != "示例成员A" || storedPortfolio.Owner != "示例成员A" {
		t.Fatalf("rename cleared owner: tree=%+v portfolio=%+v err=%v", tree.Accounts[0], storedPortfolio, err)
	}

	empty, err := accounts.SaveAccount(AccountFormInput{Name: "空账户", Type: domain.AccountCash})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.SaveAccount(AccountFormInput{ID: empty.ID, Archived: boolp(true)}); err != nil {
		t.Fatalf("archive empty: %v", err)
	}
	if _, err := accounts.SaveAccount(AccountFormInput{ID: top.ID, Archived: boolp(true)}); err == nil {
		t.Fatal("account with portfolio was archived")
	}

	result, err := svc.Submit(context.Background(), domain.SubmitInput{
		AccountID: portfolio.ID, AsOf: "2026-11-17", Source: domain.SourceMCP,
		Items: []domain.Item{{Name: "示例基金", Code: "000001", Quantity: "1", MarketValueCents: 100}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != domain.StatusConfirmed {
		t.Fatalf("快照状态 %s", result.Status)
	}
	if _, err := accounts.SavePortfolio(PortfolioFormInput{ID: portfolio.ID, Archived: boolp(true)}); err == nil {
		t.Fatal("portfolio with snapshot was archived")
	}
}

func newAccountTest(t *testing.T) *AccountService {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "fictional.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return NewAccountService(domain.NewService(st, 0.2), st)
}

// 防止创建信用卡时丢失负债分类，或被要求先设置贷款计划。
func TestCreateCreditCardLiability(t *testing.T) {
	accounts := newAccountTest(t)
	card := domain.ClassificationCreditCard
	account, err := accounts.SaveAccount(AccountFormInput{Name: "示例信用卡", Type: domain.AccountLiability, Classification: &card})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := accounts.st.GetAccount(t.Context(), account.ID)
	if err != nil || stored.Type != domain.AccountLiability || stored.Classification != card {
		t.Fatalf("信用卡建档结果 %+v，错误 %v", stored, err)
	}
	if has, err := accounts.st.HasAnySnapshot(t.Context(), account.ID); err != nil || has {
		t.Fatalf("未填欠款时已有快照 %v，错误 %v", has, err)
	}
}

// 防止开放负债选项时一并放行未知账户类型。
func TestAccountRejectsUnknownType(t *testing.T) {
	accounts := newAccountTest(t)
	if _, err := accounts.SaveAccount(AccountFormInput{Name: "示例账户", Type: "unknown"}); err == nil {
		t.Fatal("非法类型被接受")
	}
}

// 防止绕过弹窗把已有负债改成资产，即使它没有分类或快照。
func TestAccountRejectsLiabilityTypeChange(t *testing.T) {
	accounts := newAccountTest(t)
	account, err := accounts.SaveAccount(AccountFormInput{Name: "示例负债", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.SaveAccount(AccountFormInput{ID: account.ID, Type: domain.AccountCash}); err == nil {
		t.Fatal("已有负债被改成现金")
	}
	stored, err := accounts.st.GetAccount(t.Context(), account.ID)
	if err != nil || stored.Type != domain.AccountLiability {
		t.Fatalf("拒绝修改后的账户 %+v，错误 %v", stored, err)
	}
}

// 防止初始金额符号颠倒、负数被接受、绕过确认开关，或在重试时重复记账。
func TestOpeningBalanceFollowsConfirmationPolicy(t *testing.T) {
	for _, status := range []domain.SnapshotStatus{domain.StatusConfirmed, domain.StatusPending} {
		t.Run(string(status), func(t *testing.T) {
			accounts := newAccountTest(t)
			if status == domain.StatusPending {
				if err := accounts.st.SetConfirmLargeChanges(t.Context(), true); err != nil {
					t.Fatal(err)
				}
			}
			liability, err := accounts.SaveAccount(AccountFormInput{Name: "示例负债", Type: domain.AccountLiability})
			if err != nil {
				t.Fatal(err)
			}
			cash, err := accounts.SaveAccount(AccountFormInput{Name: "示例现金", Type: domain.AccountCash})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := accounts.SubmitOpeningBalance(liability.ID, -1); err == nil || !strings.Contains(err.Error(), "请填写非负金额") {
				t.Fatalf("负数金额错误 %v", err)
			}
			liabilityResult, err := accounts.SubmitOpeningBalance(liability.ID, 12345)
			if err != nil {
				t.Fatal(err)
			}
			liabilitySnapshot, err := accounts.st.GetSnapshot(t.Context(), liabilityResult.SnapshotID)
			if err != nil || liabilitySnapshot.AccountID != liability.ID || liabilitySnapshot.Status != status ||
				liabilitySnapshot.TotalCents() != -12345 || liabilitySnapshot.Source != domain.SourceManual ||
				liabilitySnapshot.SourceNote != "新建账户时填写的金额" {
				t.Fatalf("负债初始金额 %+v，错误 %v", liabilitySnapshot, err)
			}
			cashResult, err := accounts.SubmitOpeningBalance(cash.ID, 12345)
			if err != nil {
				t.Fatal(err)
			}
			cashSnapshot, err := accounts.st.GetSnapshot(t.Context(), cashResult.SnapshotID)
			if err != nil || cashSnapshot.TotalCents() != 12345 {
				t.Fatalf("现金初始金额 %+v，错误 %v", cashSnapshot, err)
			}
			if _, err := accounts.SubmitOpeningBalance(liability.ID, 12345); err == nil || !strings.Contains(err.Error(), "该账户已有快照") {
				t.Fatalf("重复提交初始金额错误 %v", err)
			}
		})
	}
}

func updateBalanceError(t *testing.T, accounts *AccountService, accountID string, cents int64, asOf, want string) {
	t.Helper()
	if _, err := accounts.UpdateBalance(accountID, cents, 0, asOf); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("UpdateBalance(%s, %d, %s) 错误 %v，期望包含 %q", accountID, cents, asOf, err, want)
	}
}

// 防止负债符号颠倒、同日更新被拒，或更新绕过确认开关。
func TestUpdateBalanceWritesSignedSnapshots(t *testing.T) {
	accounts := newAccountTest(t)
	today := time.Now().Format(time.DateOnly)
	cash, err := accounts.SaveAccount(AccountFormInput{Name: "示例现金", Type: domain.AccountCash})
	if err != nil {
		t.Fatal(err)
	}
	submitCashConfirmed(t, accounts.svc, cash.ID, "2020-01-01", 5_000)
	result, err := accounts.UpdateBalance(cash.ID, 12_345, 0, today)
	if err != nil || result.Status != domain.StatusConfirmed {
		t.Fatalf("现金更新结果 %+v，错误 %v", result, err)
	}
	snapshot, err := accounts.st.GetSnapshot(t.Context(), result.SnapshotID)
	if err != nil || snapshot.TotalCents() != 12_345 || snapshot.AsOf != today ||
		snapshot.Source != domain.SourceManual || snapshot.SourceNote != "桌面端更新金额" {
		t.Fatalf("现金金额快照 %+v，错误 %v", snapshot, err)
	}
	if _, err := accounts.UpdateBalance(cash.ID, 20_000, 0, today); err != nil {
		t.Fatalf("同日更新被拒：%v", err)
	}

	liability, err := accounts.SaveAccount(AccountFormInput{Name: "示例负债", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	liabilityResult, err := accounts.UpdateBalance(liability.ID, 700, 0, today)
	if err != nil {
		t.Fatal(err)
	}
	liabilitySnapshot, err := accounts.st.GetSnapshot(t.Context(), liabilityResult.SnapshotID)
	if err != nil || liabilitySnapshot.TotalCents() != -700 {
		t.Fatalf("负债金额快照 %+v，错误 %v", liabilitySnapshot, err)
	}
}

// 防止不合格账户从行内更新拿到快照，或错误信息与行内按钮的禁用理由不一致。
func TestUpdateBalanceRejectsIneligibleUpdates(t *testing.T) {
	today := time.Now().Format(time.DateOnly)
	tomorrow := time.Now().AddDate(0, 0, 1).Format(time.DateOnly)

	t.Run("负数金额", func(t *testing.T) {
		accounts := newAccountTest(t)
		cash, err := accounts.SaveAccount(AccountFormInput{Name: "示例现金", Type: domain.AccountCash})
		if err != nil {
			t.Fatal(err)
		}
		updateBalanceError(t, accounts, cash.ID, -1, today, "请填写非负金额")
	})
	t.Run("投资类账户", func(t *testing.T) {
		accounts := newAccountTest(t)
		fund, err := accounts.SaveAccount(AccountFormInput{Name: "示例基金", Type: domain.AccountFund})
		if err != nil {
			t.Fatal(err)
		}
		updateBalanceError(t, accounts, fund.ID, 100, today, "投资类账户请用导入或持仓记录更新")
	})
	t.Run("有组合的账户", func(t *testing.T) {
		accounts := newAccountTest(t)
		parent, err := accounts.SaveAccount(AccountFormInput{Name: "示例上级账户", Type: domain.AccountCash})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := accounts.SavePortfolio(PortfolioFormInput{ParentID: parent.ID, Name: "示例组合"}); err != nil {
			t.Fatal(err)
		}
		updateBalanceError(t, accounts, parent.ID, 100, today, "该账户下有组合，请更新具体组合")
	})
	t.Run("已归档账户", func(t *testing.T) {
		accounts := newAccountTest(t)
		archived, err := accounts.SaveAccount(AccountFormInput{
			Name: "示例归档账户", Type: domain.AccountOther, Archived: boolp(true),
		})
		if err != nil {
			t.Fatal(err)
		}
		updateBalanceError(t, accounts, archived.ID, 100, today, "账户已归档，请先恢复后再更新金额")
	})
	t.Run("有持仓明细的账户", func(t *testing.T) {
		accounts := newAccountTest(t)
		cash, err := accounts.SaveAccount(AccountFormInput{Name: "示例现金", Type: domain.AccountCash})
		if err != nil {
			t.Fatal(err)
		}
		submitConfirmed(t, accounts.svc, cash.ID, "2020-01-01", 100)
		updateBalanceError(t, accounts, cash.ID, 100, today, "该账户有持仓明细，请用完整快照更新")
	})
	t.Run("有贷款计划的负债", func(t *testing.T) {
		accounts := newAccountTest(t)
		liability, err := accounts.SaveAccount(AccountFormInput{Name: "示例房贷", Type: domain.AccountLiability})
		if err != nil {
			t.Fatal(err)
		}
		if err := accounts.st.UpsertLoan(t.Context(), &domain.LoanTerms{
			AccountID: liability.ID, AnchorDate: "2020-01-01", AnchorPrincipalCents: 100_000,
			AnnualRate: "3.10", Method: domain.LoanInterestOnly, PaymentDay: 8, RemainingPeriods: 12,
		}); err != nil {
			t.Fatal(err)
		}
		updateBalanceError(t, accounts, liability.ID, 100, today, "该账户有贷款计划，请用贷款页更新")
	})
	t.Run("有贷款历史的负债", func(t *testing.T) {
		accounts := newAccountTest(t)
		liability, err := accounts.SaveAccount(AccountFormInput{Name: "示例历史房贷", Type: domain.AccountLiability})
		if err != nil {
			t.Fatal(err)
		}
		if err := accounts.st.UpsertLoanHistory(t.Context(), &domain.LoanHistory{
			AccountID: liability.ID, OriginalPrincipalCents: 100_000,
			FirstPaymentDate: "2020-01-31", TotalPeriods: 12,
			Method: domain.LoanInterestOnly, DayCount: domain.Act365, InitialAnnualRate: "3.10",
		}); err != nil {
			t.Fatal(err)
		}
		updateBalanceError(t, accounts, liability.ID, 100, today, "该账户有贷款计划，请用贷款页更新")
	})
	t.Run("未来日期", func(t *testing.T) {
		accounts := newAccountTest(t)
		cash, err := accounts.SaveAccount(AccountFormInput{Name: "示例现金", Type: domain.AccountCash})
		if err != nil {
			t.Fatal(err)
		}
		updateBalanceError(t, accounts, cash.ID, 100, tomorrow, "日期不能晚于今天")
	})
	t.Run("早于最近快照", func(t *testing.T) {
		accounts := newAccountTest(t)
		cash, err := accounts.SaveAccount(AccountFormInput{Name: "示例现金", Type: domain.AccountCash})
		if err != nil {
			t.Fatal(err)
		}
		submitCashConfirmed(t, accounts.svc, cash.ID, "2020-01-02", 5_000)
		updateBalanceError(t, accounts, cash.ID, 100, "2020-01-01", "日期不能早于最近快照 2020-01-02")
	})
	t.Run("非法日期", func(t *testing.T) {
		accounts := newAccountTest(t)
		cash, err := accounts.SaveAccount(AccountFormInput{Name: "示例现金", Type: domain.AccountCash})
		if err != nil {
			t.Fatal(err)
		}
		updateBalanceError(t, accounts, cash.ID, 100, "2020-1-2", "请填写有效日期")
	})
}

// 防止开启确认后桌面更新直接生效。
func TestUpdateBalanceFollowsConfirmationPolicy(t *testing.T) {
	accounts := newAccountTest(t)
	if err := accounts.st.SetConfirmLargeChanges(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	cash, err := accounts.SaveAccount(AccountFormInput{Name: "示例现金", Type: domain.AccountCash})
	if err != nil {
		t.Fatal(err)
	}
	result, err := accounts.UpdateBalance(cash.ID, 100, 0, time.Now().Format(time.DateOnly))
	if err != nil || result.Status != domain.StatusPending {
		t.Fatalf("更新结果 %+v，错误 %v", result, err)
	}
	snapshot, err := accounts.st.GetSnapshot(t.Context(), result.SnapshotID)
	if err != nil || snapshot.Status != domain.StatusPending {
		t.Fatalf("更新快照 %+v，错误 %v", snapshot, err)
	}
}

// 防止行内按钮出现在投资类、有组合、有持仓、有贷款计划或已归档的账户上。
func TestAccountListMarksAmountUpdatable(t *testing.T) {
	accounts := newAccountTest(t)
	create := func(name string, accountType domain.AccountType, archived bool) *domain.Account {
		t.Helper()
		account, err := accounts.SaveAccount(AccountFormInput{
			Name: name, Type: accountType, Archived: boolp(archived),
		})
		if err != nil {
			t.Fatal(err)
		}
		return account
	}
	want := map[string]bool{}

	for _, accountType := range []domain.AccountType{domain.AccountCash, domain.AccountOther, domain.AccountLiability} {
		account := create("示例"+string(accountType), accountType, false)
		want[account.ID] = true
	}
	for _, accountType := range []domain.AccountType{domain.AccountFund, domain.AccountStock, domain.AccountMixed} {
		account := create("示例"+string(accountType), accountType, false)
		want[account.ID] = false
	}
	archived := create("示例归档", domain.AccountOther, true)
	want[archived.ID] = false

	parent, err := accounts.SaveAccount(AccountFormInput{Name: "示例上级", Type: domain.AccountCash})
	if err != nil {
		t.Fatal(err)
	}
	want[parent.ID] = false
	cashPortfolio, err := accounts.SavePortfolio(PortfolioFormInput{ParentID: parent.ID, Name: "示例现金组合"})
	if err != nil {
		t.Fatal(err)
	}
	want[cashPortfolio.ID] = true

	fundParent, err := accounts.SaveAccount(AccountFormInput{Name: "示例基金上级", Type: domain.AccountFund})
	if err != nil {
		t.Fatal(err)
	}
	want[fundParent.ID] = false
	investmentPortfolio, err := accounts.SavePortfolio(PortfolioFormInput{ParentID: fundParent.ID, Name: "示例基金组合"})
	if err != nil {
		t.Fatal(err)
	}
	want[investmentPortfolio.ID] = false

	itemAccount, err := accounts.SaveAccount(AccountFormInput{Name: "示例持仓现金", Type: domain.AccountCash})
	if err != nil {
		t.Fatal(err)
	}
	submitConfirmed(t, accounts.svc, itemAccount.ID, "2020-01-01", 100)
	want[itemAccount.ID] = false

	loanAccount, err := accounts.SaveAccount(AccountFormInput{Name: "示例贷款负债", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	if err := accounts.st.UpsertLoan(t.Context(), &domain.LoanTerms{
		AccountID: loanAccount.ID, AnchorDate: "2020-01-01", AnchorPrincipalCents: 100_000,
		AnnualRate: "3.10", Method: domain.LoanInterestOnly, PaymentDay: 8, RemainingPeriods: 12,
	}); err != nil {
		t.Fatal(err)
	}
	want[loanAccount.ID] = false

	historyAccount, err := accounts.SaveAccount(AccountFormInput{Name: "示例历史贷款负债", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	if err := accounts.st.UpsertLoanHistory(t.Context(), &domain.LoanHistory{
		AccountID: historyAccount.ID, OriginalPrincipalCents: 100_000,
		FirstPaymentDate: "2020-01-31", TotalPeriods: 12,
		Method: domain.LoanInterestOnly, DayCount: domain.Act365, InitialAnnualRate: "3.10",
	}); err != nil {
		t.Fatal(err)
	}
	want[historyAccount.ID] = false

	tree, err := accounts.List()
	if err != nil {
		t.Fatal(err)
	}
	items := map[string]AccountManageItem{}
	for _, item := range tree.Accounts {
		items[item.ID] = item
	}
	for _, item := range tree.Portfolios {
		items[item.ID] = item
	}
	for id, expected := range want {
		item, ok := items[id]
		if !ok {
			t.Fatalf("账户列表缺少 %s", id)
		}
		if item.CanUpdateAmount != expected {
			t.Fatalf("账户 %s（%s）CanUpdateAmount = %v，期望 %v", item.Name, item.Type, item.CanUpdateAmount, expected)
		}
	}
}

func TestPortfolioOwnerFollowsParent(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "mio.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := domain.NewService(st, 0.2)
	accounts := NewAccountService(svc, st)

	top, err := accounts.SaveAccount(AccountFormInput{Name: "示例账户", Type: domain.AccountFund, Owner: ownerp("示例成员A")})
	if err != nil {
		t.Fatal(err)
	}
	portfolio, err := accounts.SavePortfolio(PortfolioFormInput{ParentID: top.ID, Name: "示例组合"})
	if err != nil {
		t.Fatal(err)
	}
	explicit, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{
		Name: "示例组合二", ParentID: top.ID, Owner: ownerp("示例成员B"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if portfolio.Owner != "示例成员A" || explicit.Owner != "示例成员A" {
		t.Fatalf("portfolio create owner = %q / %q", portfolio.Owner, explicit.Owner)
	}

	stored, err := st.GetAccount(ctx, portfolio.ID)
	if err != nil {
		t.Fatal(err)
	}
	stored.Owner = ""
	if err := st.UpsertAccount(ctx, stored); err != nil {
		t.Fatal(err)
	}
	summaries, err := svc.ListAccounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, account := range summaries {
		if account.ID == portfolio.ID && account.Owner != "示例成员A" {
			t.Fatalf("read effective owner = %q", account.Owner)
		}
	}
	tree, err := accounts.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range tree.Portfolios {
		if item.Owner != "示例成员A" {
			t.Fatalf("tree portfolio owner = %+v", item)
		}
	}

	if _, err := accounts.SaveAccount(AccountFormInput{ID: top.ID, Name: "改名账户"}); err != nil {
		t.Fatal(err)
	}
	storedTop, err := st.GetAccount(ctx, top.ID)
	if err != nil || storedTop.Name != "改名账户" || storedTop.Owner != "示例成员A" {
		t.Fatalf("rename top = %+v, err=%v", storedTop, err)
	}

	if _, err := accounts.SaveAccount(AccountFormInput{ID: top.ID, Owner: ownerp("示例成员B")}); err != nil {
		t.Fatal(err)
	}
	for _, account := range mustListAccounts(t, st) {
		if account.ParentID == top.ID && account.Owner != "示例成员B" {
			t.Fatalf("cascade owner = %+v", account)
		}
	}

	if _, err := accounts.SaveAccount(AccountFormInput{ID: top.ID, Owner: ownerp("")}); err != nil {
		t.Fatal(err)
	}
	for _, account := range mustListAccounts(t, st) {
		if account.ParentID == top.ID && account.Owner != "" {
			t.Fatalf("clear owner = %+v", account)
		}
	}
	tree, err = accounts.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range tree.Portfolios {
		if item.Owner != "" {
			t.Fatalf("tree cleared owner = %+v", item)
		}
	}
}

func mustListAccounts(t *testing.T, st *store.Store) []domain.Account {
	t.Helper()
	accounts, err := st.ListAccounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return accounts
}

// 防止编辑既有房贷的分类时丢失负债类型。
func TestAccountServiceEditsAllManagedTypes(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "mio.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := domain.NewService(st, 0.2)
	accounts := NewAccountService(svc, st)
	for _, accountType := range []domain.AccountType{
		domain.AccountFund, domain.AccountMixed, domain.AccountCash, domain.AccountStock, domain.AccountOther,
	} {
		account, err := accounts.SaveAccount(AccountFormInput{
			Name: "示例" + string(accountType), Type: accountType, Currency: "CNY", Owner: ownerp("示例成员A"),
		})
		if err != nil {
			t.Fatalf("%s create: %v", accountType, err)
		}
		updated, err := accounts.SaveAccount(AccountFormInput{ID: account.ID, Name: "改名" + string(accountType)})
		if err != nil || updated.Name != "改名"+string(accountType) || updated.Type != accountType {
			t.Fatalf("%s edit = %+v, err=%v", accountType, updated, err)
		}
	}
	liability, err := svc.UpsertAccount(context.Background(), domain.UpsertAccountInput{
		Name: "示例房贷", Type: domain.AccountLiability,
	})
	if err != nil {
		t.Fatal(err)
	}
	tree, err := accounts.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range tree.Accounts {
		if item.ID == liability.ID {
			classification := domain.ClassificationRealEstate
			got, err := accounts.SaveAccount(AccountFormInput{ID: item.ID, Classification: &classification})
			if err != nil || got.Type != domain.AccountLiability || got.Classification != classification {
				t.Fatalf("编辑房贷分类: %+v, %v", got, err)
			}
			return
		}
	}
	t.Fatal("找不到待分类的负债账户")
}

func TestAccountServiceListSummarizesLatestSnapshots(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "mio.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := domain.NewService(st, 0.2)
	accounts := NewAccountService(svc, st)

	top, err := accounts.SaveAccount(AccountFormInput{Name: "示例账户", Type: domain.AccountFund, Owner: ownerp("示例成员A")})
	if err != nil {
		t.Fatal(err)
	}
	first, err := accounts.SavePortfolio(PortfolioFormInput{ParentID: top.ID, Name: "示例组合一"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := accounts.SavePortfolio(PortfolioFormInput{ParentID: top.ID, Name: "示例组合二"})
	if err != nil {
		t.Fatal(err)
	}
	empty, err := accounts.SaveAccount(AccountFormInput{Name: "空账户", Type: domain.AccountCash})
	if err != nil {
		t.Fatal(err)
	}
	submitConfirmed(t, svc, first.ID, "2026-10-01", 120_000)
	submitConfirmed(t, svc, second.ID, "2026-10-18", 80_000)

	tree, err := accounts.List()
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]AccountManageItem{}
	for _, item := range tree.Accounts {
		byID[item.ID] = item
	}
	for _, item := range tree.Portfolios {
		byID[item.ID] = item
	}
	parent := byID[top.ID]
	if parent.ChildCount != 2 || parent.LatestValueCents == nil || *parent.LatestValueCents != 200_000 ||
		parent.LatestAsOf != "2026-10-18" {
		t.Fatalf("parent summary = %+v", parent)
	}
	if firstItem := byID[first.ID]; firstItem.LatestValueCents == nil ||
		*firstItem.LatestValueCents != 120_000 || firstItem.LatestAsOf != "2026-10-01" {
		t.Fatalf("first portfolio summary = %+v", firstItem)
	}
	if secondItem := byID[second.ID]; secondItem.LatestValueCents == nil ||
		*secondItem.LatestValueCents != 80_000 || secondItem.LatestAsOf != "2026-10-18" {
		t.Fatalf("second portfolio summary = %+v", secondItem)
	}
	if emptyItem := byID[empty.ID]; emptyItem.LatestValueCents != nil || emptyItem.LatestAsOf != "" {
		t.Fatalf("empty account summary = %+v", emptyItem)
	}
}

// 防止用途提交后提前改变标签，或确认后组合仍显示旧的继承用途。
func TestAccountTreeReflectsConfirmedPurpose(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "fictional.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetConfirmLargeChanges(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	svc := domain.NewService(st, 0.2)
	accounts := NewAccountService(svc, st)
	parent, err := accounts.SaveAccount(AccountFormInput{Name: "示例账户", Type: domain.AccountStock})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.SavePortfolio(PortfolioFormInput{Name: "示例组合", ParentID: parent.ID}); err != nil {
		t.Fatal(err)
	}
	purposes := PurposeService{svc}
	change, err := purposes.Submit(domain.PurposeChangeInput{Action: "assign", AccountID: parent.ID, PurposeID: "education"})
	if err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		tree, err := accounts.List()
		if err != nil {
			t.Fatal(err)
		}
		if len(tree.Purposes) == 0 || tree.Accounts[0].PurposeID != want || tree.Portfolios[0].PurposeID != want || !tree.Portfolios[0].InheritsPurpose {
			t.Fatalf("账户与组合用途 %+v", tree)
		}
	}
	check(domain.UnclassifiedID)
	if err := purposes.Confirm(change.ID); err != nil {
		t.Fatal(err)
	}
	check("education")
}

func TestAccountServiceFamilyMembers(t *testing.T) {
	accounts := newAccountTest(t)
	tree, err := accounts.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Members) != 1 || tree.Members[0].Name != "我" {
		t.Fatalf("initial members = %+v", tree.Members)
	}
	member, err := accounts.AddFamilyMember("示例成员A")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.SaveAccount(AccountFormInput{
		Name: "示例账户", Type: domain.AccountFund, Owner: ownerp("示例成员A"),
	}); err != nil {
		t.Fatal(err)
	}
	tree, err = accounts.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Members) != 2 || tree.Members[1].Name != "示例成员A" || tree.Members[1].AccountCount != 1 {
		t.Fatalf("members = %+v", tree.Members)
	}
	if err := accounts.DeleteFamilyMember(member.ID); err == nil || !strings.Contains(err.Error(), "账户") {
		t.Fatalf("delete member with accounts = %v", err)
	}
	if _, err := accounts.RenameFamilyMember(member.ID, "示例成员C"); err != nil {
		t.Fatal(err)
	}
	tree, err = accounts.List()
	if err != nil {
		t.Fatal(err)
	}
	if tree.Members[1].Name != "示例成员C" || tree.Accounts[0].Owner != "示例成员C" {
		t.Fatalf("renamed member = %+v / %+v", tree.Members[1], tree.Accounts[0])
	}
	empty, err := accounts.AddFamilyMember("示例成员空")
	if err != nil {
		t.Fatal(err)
	}
	if err := accounts.DeleteFamilyMember(empty.ID); err != nil {
		t.Fatal(err)
	}
}
