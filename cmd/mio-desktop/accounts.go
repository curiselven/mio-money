package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

type AccountService struct {
	svc *domain.Service
	st  *store.Store
}

type AccountManageItem struct {
	PurposeID        string             `json:"purpose_id"`
	InheritsPurpose  bool               `json:"inherits_purpose,omitempty"`
	Classification   string             `json:"classification,omitempty"`
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	Platform         string             `json:"platform,omitempty"`
	Type             domain.AccountType `json:"type"`
	Currency         string             `json:"currency"`
	Owner            string             `json:"owner,omitempty"`
	ParentID         string             `json:"parent_id,omitempty"`
	Archived         bool               `json:"archived"`
	HasSnapshots     bool               `json:"has_snapshots"`
	HasChildren      bool               `json:"has_children"`
	ChildCount       int                `json:"child_count"`
	LatestValueCents *int64             `json:"latest_value_cents,omitempty"`
	LatestAsOf       string             `json:"latest_as_of,omitempty"`
	CanUpdateAmount  bool               `json:"can_update_amount"`
}

type AccountTree struct {
	Purposes   []domain.Purpose    `json:"purposes"`
	Accounts   []AccountManageItem `json:"accounts"`
	Portfolios []AccountManageItem `json:"portfolios"`
	Owners     []string            `json:"owners"`
	Members    []FamilyMemberItem  `json:"members"`
}

type FamilyMemberItem struct {
	domain.FamilyMember
	AccountCount int `json:"account_count"`
}

type AccountFormInput struct {
	Classification *string            `json:"classification,omitempty"`
	ID             string             `json:"id,omitempty"`
	Name           string             `json:"name"`
	Platform       string             `json:"platform,omitempty"`
	Type           domain.AccountType `json:"type,omitempty"`
	Currency       string             `json:"currency,omitempty"`
	Owner          *string            `json:"owner,omitempty"`
	Archived       *bool              `json:"archived,omitempty"`
}

type PortfolioFormInput struct {
	ID       string `json:"id,omitempty"`
	ParentID string `json:"parent_id,omitempty"`
	Name     string `json:"name"`
	Archived *bool  `json:"archived,omitempty"`
}

func NewAccountService(svc *domain.Service, st *store.Store) *AccountService {
	return &AccountService{svc: svc, st: st}
}

// updateAmountBlocked explains why an account cannot take a cash-only amount
// update, or returns "" when it can. List and UpdateBalance share this rule so
// the row action and the service guard never disagree.
func updateAmountBlocked(account *domain.Account, hasChildren, hasLoanPlan, hasItems bool) string {
	switch {
	case account.Archived:
		return "账户已归档，请先恢复后再更新金额"
	case account.Type == domain.AccountFund || account.Type == domain.AccountStock || account.Type == domain.AccountMixed:
		return "投资类账户请用导入或持仓记录更新"
	case hasChildren:
		return "该账户下有组合，请更新具体组合"
	case hasLoanPlan:
		return "该账户有贷款计划，请用贷款页更新"
	case hasItems:
		return "该账户有持仓明细，请用完整快照更新"
	}
	return ""
}

func (s *AccountService) List() (*AccountTree, error) {
	ctx := context.Background()
	accounts, err := s.svc.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	holdings, err := s.svc.Holdings(ctx, "")
	if err != nil {
		return nil, err
	}
	latest := make(map[string]domain.Holdings, len(holdings))
	for _, holding := range holdings {
		latest[holding.AccountID] = holding
	}
	loans, err := s.st.ListLoans(ctx)
	if err != nil {
		return nil, err
	}
	loanAccounts := make(map[string]bool, len(loans))
	for _, loan := range loans {
		loanAccounts[loan.AccountID] = true
	}
	histories, err := s.st.ListLoanHistories(ctx)
	if err != nil {
		return nil, err
	}
	for _, history := range histories {
		loanAccounts[history.AccountID] = true
	}
	childCounts := map[string]int{}
	for _, account := range accounts {
		if account.ParentID != "" {
			childCounts[account.ParentID]++
		}
	}
	owners := map[string]bool{}
	out := &AccountTree{Accounts: []AccountManageItem{}, Portfolios: []AccountManageItem{}, Owners: []string{}, Members: []FamilyMemberItem{}}
	out.Purposes, err = s.st.ListPurposes(ctx)
	if err != nil {
		return nil, err
	}
	members, err := s.st.ListFamilyMembers(ctx)
	if err != nil {
		return nil, err
	}
	for _, account := range accounts {
		if account.Owner != "" {
			owners[account.Owner] = true
		}
		hasSnapshots, err := s.st.HasAnySnapshot(ctx, account.ID)
		if err != nil {
			return nil, err
		}
		hasChildren, err := s.st.HasChildren(ctx, account.ID)
		if err != nil {
			return nil, err
		}
		hasItems := false
		if holding, ok := latest[account.ID]; ok {
			hasItems = len(holding.Items) > 0
		}
		item := AccountManageItem{
			PurposeID: account.PurposeID, InheritsPurpose: account.InheritsPurpose,
			Classification: account.Classification, ID: account.ID, Name: account.Name, Platform: account.Platform,
			Type: account.Type, Currency: account.Currency, Owner: account.Owner,
			ParentID: account.ParentID, Archived: account.Archived,
			HasSnapshots: hasSnapshots, HasChildren: hasChildren,
			ChildCount:      childCounts[account.ID],
			CanUpdateAmount: updateAmountBlocked(&account.Account, hasChildren, loanAccounts[account.ID], hasItems) == "",
		}
		if holding, ok := latest[account.ID]; ok {
			value := holding.TotalCents
			item.LatestValueCents = &value
			item.LatestAsOf = holding.AsOf
		}
		if account.ParentID == "" {
			out.Accounts = append(out.Accounts, item)
		} else {
			out.Portfolios = append(out.Portfolios, item)
		}
	}
	for i := range out.Accounts {
		var total int64
		hasValue := false
		asOf := ""
		if out.Accounts[i].LatestValueCents != nil {
			total = *out.Accounts[i].LatestValueCents
			hasValue = true
			asOf = out.Accounts[i].LatestAsOf
		}
		for _, portfolio := range out.Portfolios {
			if portfolio.ParentID != out.Accounts[i].ID || portfolio.LatestValueCents == nil {
				continue
			}
			total += *portfolio.LatestValueCents
			hasValue = true
			if portfolio.LatestAsOf > asOf {
				asOf = portfolio.LatestAsOf
			}
		}
		if hasValue {
			out.Accounts[i].LatestValueCents = &total
			out.Accounts[i].LatestAsOf = asOf
		}
	}
	for owner := range owners {
		out.Owners = append(out.Owners, owner)
	}
	sort.Slice(out.Owners, func(i, j int) bool { return out.Owners[i] < out.Owners[j] })
	for _, member := range members {
		count := 0
		for _, account := range accounts {
			if strings.EqualFold(strings.TrimSpace(account.Owner), strings.TrimSpace(member.Name)) {
				count++
			}
		}
		out.Members = append(out.Members, FamilyMemberItem{FamilyMember: member, AccountCount: count})
	}
	sort.Slice(out.Accounts, func(i, j int) bool { return out.Accounts[i].Name < out.Accounts[j].Name })
	sort.Slice(out.Portfolios, func(i, j int) bool { return out.Portfolios[i].Name < out.Portfolios[j].Name })
	return out, nil
}

func (s *AccountService) AddFamilyMember(name string) (*domain.FamilyMember, error) {
	return s.st.AddFamilyMember(context.Background(), name)
}

func (s *AccountService) RenameFamilyMember(id, name string) (*domain.FamilyMember, error) {
	return s.st.RenameFamilyMember(context.Background(), id, name)
}

func (s *AccountService) DeleteFamilyMember(id string) error {
	return s.st.DeleteFamilyMember(context.Background(), id)
}

func (s *AccountService) SaveAccount(in AccountFormInput) (*domain.Account, error) {
	ctx := context.Background()
	if (in.ID == "" || in.Type != "") && !in.Type.Valid() {
		return nil, errors.New("请选择有效的账户类型")
	}
	if in.ID != "" && in.Type != "" {
		account, err := s.st.GetAccount(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		if account.Type != in.Type && (account.Type == domain.AccountLiability || in.Type == domain.AccountLiability) {
			return nil, errors.New("已有账户不能在资产与负债之间转换")
		}
	}
	return s.svc.UpsertAccount(ctx, domain.UpsertAccountInput{
		ID: in.ID, Name: in.Name, Platform: in.Platform, Type: in.Type,
		Currency: in.Currency, Owner: in.Owner, Archived: in.Archived, Classification: in.Classification,
	})
}

func (s *AccountService) submitCashSnapshot(account *domain.Account, amountCents, transferCents int64, asOf, note string) (*domain.SubmitResult, error) {
	balance := amountCents
	if account.Type == domain.AccountLiability {
		balance = -amountCents
	}
	return s.svc.Submit(context.Background(), domain.SubmitInput{
		AccountID: account.ID, AsOf: asOf,
		Source: domain.SourceManual, SourceNote: note, CashCents: &balance,
		TransferCents: transferCents,
	})
}

func (s *AccountService) SubmitOpeningBalance(accountID string, amountCents int64) (*domain.SubmitResult, error) {
	ctx := context.Background()
	account, err := s.st.GetAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if amountCents < 0 {
		return nil, errors.New("请填写非负金额")
	}
	if has, err := s.st.HasAnySnapshot(ctx, accountID); err != nil {
		return nil, err
	} else if has {
		return nil, errors.New("该账户已有快照，请核对当前金额")
	}
	return s.submitCashSnapshot(account, amountCents, 0, time.Now().Format(time.DateOnly), "新建账户时填写的金额")
}

// UpdateBalance writes a cash-only snapshot. transferCents is optional and
// signed: positive means money came into the account since its previous
// snapshot, negative means money left it, and 0 means nothing was recorded.
func (s *AccountService) UpdateBalance(accountID string, amountCents, transferCents int64, asOf string) (*domain.SubmitResult, error) {
	ctx := context.Background()
	account, err := s.st.GetAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}
	hasChildren, err := s.st.HasChildren(ctx, accountID)
	if err != nil {
		return nil, err
	}
	loan, err := s.st.GetLoan(ctx, accountID)
	if err != nil {
		return nil, err
	}
	history, err := s.st.GetLoanHistory(ctx, accountID)
	if err != nil {
		return nil, err
	}
	latest, err := s.st.LastConfirmedBefore(ctx, accountID, "")
	if err != nil {
		return nil, err
	}
	hasItems := latest != nil && len(latest.Items) > 0
	if reason := updateAmountBlocked(account, hasChildren, loan != nil || history != nil, hasItems); reason != "" {
		return nil, errors.New(reason)
	}
	if amountCents < 0 {
		return nil, errors.New("请填写非负金额")
	}
	parsed, err := time.Parse(time.DateOnly, asOf)
	if err != nil || parsed.Format(time.DateOnly) != asOf {
		return nil, errors.New("请填写有效日期（YYYY-MM-DD）")
	}
	today := time.Now().Format(time.DateOnly)
	if asOf > today {
		return nil, errors.New("日期不能晚于今天")
	}
	if latest != nil && asOf < latest.AsOf {
		return nil, fmt.Errorf("日期不能早于最近快照 %s", latest.AsOf)
	}
	return s.submitCashSnapshot(account, amountCents, transferCents, asOf, "桌面端更新金额")
}

func (s *AccountService) SavePortfolio(in PortfolioFormInput) (*domain.Account, error) {
	ctx := context.Background()
	if in.ID == "" {
		if in.ParentID == "" {
			return nil, errors.New("组合必须属于一个顶层账户")
		}
		return s.svc.UpsertAccount(ctx, domain.UpsertAccountInput{
			Name: in.Name, ParentID: in.ParentID,
		})
	}
	account, err := s.st.GetAccount(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	if account.ParentID == "" {
		return nil, errors.New("该账户不是组合")
	}
	return s.svc.UpsertAccount(ctx, domain.UpsertAccountInput{
		ID: in.ID, Name: in.Name, Archived: in.Archived,
	})
}
