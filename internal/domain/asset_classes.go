package domain

import (
	"context"
	"sort"
	"strings"
)

// AssetClassItem is one account or holding line inside a category. Cash lines
// use the account name and leave Code empty.
type AssetClassItem struct {
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
	Name        string `json:"name"`
	Code        string `json:"code,omitempty"`
	AmountCents int64  `json:"amount_cents"`
}

// AssetClass is one of the fixed long-win categories with its positive total
// and detail lines. Categories without a positive total are not returned.
type AssetClass struct {
	Category    int              `json:"category"`
	Name        string           `json:"name"`
	AmountCents int64            `json:"amount_cents"`
	Items       []AssetClassItem `json:"items"`
}

// AssetClassBreakdown groups every non-property, non-liability asset into the
// owner's eight long-win categories. TotalCents is the sum of the returned
// classes, so the frontend can use it as the single percentage denominator.
type AssetClassBreakdown struct {
	TotalCents int64        `json:"total_cents"`
	Classes    []AssetClass `json:"classes"`
}

// AssetClassBreakdown reads the latest confirmed snapshot of every unarchived
// cash, stock and fund account. Property, liability, other and mixed accounts
// stay out, and a global fund_categories row wins over the name and code rules.
func (s *Service) AssetClassBreakdown(ctx context.Context) (*AssetClassBreakdown, error) {
	return s.AssetClassBreakdownInScope(ctx, MemberScope{})
}

func (s *Service) AssetClassBreakdownInScope(ctx context.Context, scope MemberScope) (*AssetClassBreakdown, error) {
	accounts, err := s.repo.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	holdings, err := s.HoldingsInScope(ctx, "", scope)
	if err != nil {
		return nil, err
	}
	categories, err := s.repo.ListFundCategories(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]Account, len(accounts))
	for _, account := range accounts {
		byID[account.ID] = account
	}
	categoryByCode := make(map[string]int, len(categories))
	for _, category := range categories {
		categoryByCode[category.Code] = category.Category
	}

	classes := map[int]*AssetClass{}
	for _, holding := range holdings {
		account, ok := byID[holding.AccountID]
		if !ok || !assetClassAccount(account, byID) {
			continue
		}
		// A cash account is a wallet as a whole, and a fund account without
		// holdings (盈米宝) is one too.
		if account.Type == AccountCash || account.Type == AccountFund && len(holding.Items) == 0 {
			addAssetClassItem(classes, 1, AssetClassItem{
				AccountID:   account.ID,
				AccountName: account.Name,
				Name:        account.Name,
				AmountCents: holding.TotalCents,
			})
			continue
		}
		if holding.CashCents != nil {
			addAssetClassItem(classes, 1, AssetClassItem{
				AccountID:   account.ID,
				AccountName: account.Name,
				Name:        account.Name,
				AmountCents: *holding.CashCents,
			})
		}
		for _, item := range holding.Items {
			category := assetClassForItem(item, categoryByCode)
			addAssetClassItem(classes, category, AssetClassItem{
				AccountID:   account.ID,
				AccountName: account.Name,
				Name:        strings.TrimSpace(item.Name),
				Code:        strings.TrimSpace(item.Code),
				AmountCents: item.MarketValueCents,
			})
		}
	}

	out := &AssetClassBreakdown{Classes: []AssetClass{}}
	for category := 1; category <= len(planCategoryNames); category++ {
		class := classes[category]
		if class == nil || class.AmountCents <= 0 {
			continue
		}
		sort.SliceStable(class.Items, func(i, j int) bool {
			left, right := class.Items[i], class.Items[j]
			if left.AmountCents != right.AmountCents {
				return left.AmountCents > right.AmountCents
			}
			if left.AccountName != right.AccountName {
				return left.AccountName < right.AccountName
			}
			if left.Name != right.Name {
				return left.Name < right.Name
			}
			return left.Code < right.Code
		})
		out.TotalCents += class.AmountCents
		out.Classes = append(out.Classes, *class)
	}
	return out, nil
}

// assetClassAccount keeps unarchived cash, stock and fund accounts. Children
// follow an archived parent, and classification is already inherited by
// ListAccounts.
func assetClassAccount(account Account, byID map[string]Account) bool {
	if account.Archived {
		return false
	}
	switch account.Type {
	case AccountCash, AccountStock, AccountFund:
	default:
		return false
	}
	if account.Classification == ClassificationRealEstate {
		return false
	}
	parent, ok := byID[account.ParentID]
	if !ok {
		return true
	}
	return !parent.Archived && parent.Classification != ClassificationRealEstate
}

func addAssetClassItem(classes map[int]*AssetClass, category int, item AssetClassItem) {
	if category < 1 || category > len(planCategoryNames) || item.AmountCents <= 0 {
		return
	}
	class := classes[category]
	if class == nil {
		class = &AssetClass{Category: category, Name: planCategoryName(category)}
		classes[category] = class
	}
	class.AmountCents += item.AmountCents
	class.Items = append(class.Items, item)
}

// assetClassForItem prefers the global fund_categories row, then falls back to
// the fund name, then treats any remaining named or coded holding as A 股.
func assetClassForItem(item Item, categoryByCode map[string]int) int {
	code := strings.TrimSpace(item.Code)
	name := strings.TrimSpace(item.Name)
	if category, ok := categoryByCode[code]; ok {
		return category
	}
	if category := assetClassForName(name); category != 0 {
		return category
	}
	if name != "" || code != "" {
		return 2
	}
	return 0
}

// assetClassForName checks bond and cash patterns before equity patterns,
// because names such as 全球债 and 恒生科技 QDII contain broader keywords.
func assetClassForName(name string) int {
	if name == "" {
		return 0
	}
	upper := strings.ToUpper(name)
	switch {
	case containsAny(name, "货币", "钱袋子", "现金", "活期"):
		return 1
	case strings.Contains(name, "黄金"):
		return 8
	case strings.Contains(name, "原油"):
		return 7
	}
	if strings.Contains(name, "债") {
		if containsAny(name, "美元", "美债", "美国", "全球", "海外", "国际") || strings.Contains(upper, "QDII") {
			return 5
		}
		return 3
	}
	switch {
	case containsAny(name, "恒生", "恒指", "中证海外", "中国互联网", "新兴市场"):
		return 4
	case containsAny(name, "纳斯达克", "纳指", "标普", "全球", "美国") || strings.Contains(upper, "QDII"):
		return 6
	}
	return 0
}

func containsAny(value string, parts ...string) bool {
	for _, part := range parts {
		if strings.Contains(value, part) {
			return true
		}
	}
	return false
}
