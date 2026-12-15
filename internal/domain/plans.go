package domain

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// A plan account is an existing holding account such as 长赢-150 or 长赢-S that
// the owner marked as a 长赢 plan. One 份 is a monetary unit (unit_cents,
// default ¥1000). Targets, the owner's manually counted 且慢 份 and linked
// external 份 all live outside snapshots, keyed by account and fund code, so a
// nightly snapshot cannot erase them.
type PlanAccount struct {
	AccountID string    `json:"account_id"`
	BaseUnits *string   `json:"base_units"`
	UnitCents int64     `json:"unit_cents"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// PlanTarget is the E-大 target 份 for one fund inside one plan account.
type PlanTarget struct {
	AccountID   string    `json:"account_id"`
	Code        string    `json:"code"`
	Name        string    `json:"name,omitempty"`
	TargetUnits string    `json:"target_units"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// PlanUnit is the owner's latest manual 份 count inside the plan account.
type PlanUnit struct {
	AccountID string    `json:"account_id"`
	Code      string    `json:"code"`
	Units     string    `json:"units"`
	Note      string    `json:"note,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// PlanHoldingLink maps part of one external account holding, matched by account
// and fund code, to a fund in a plan account. A holding can have several links
// to different plan funds; Units is the owner-declared principal 份 invested in
// this one.
type PlanHoldingLink struct {
	ExternalAccountID string    `json:"external_account_id"`
	Code              string    `json:"code"`
	PlanAccountID     string    `json:"plan_account_id"`
	PlanCode          string    `json:"plan_code"`
	Units             string    `json:"units"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// FundCategory assigns one fund code to a fixed category. It is global by code:
// both plan accounts and every external holding see the same classification.
type FundCategory struct {
	Code      string    `json:"code"`
	Category  int       `json:"category"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// FundIndex records the index one fund code tracks. It is global by code; no
// row means the fund has no tracked index.
type FundIndex struct {
	Code      string    `json:"code"`
	IndexName string    `json:"index_name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PlanExternalHolding struct {
	AccountID        string `json:"account_id"`
	AccountName      string `json:"account_name"`
	AccountArchived  bool   `json:"account_archived,omitempty"`
	Code             string `json:"code"`
	PlanCode         string `json:"plan_code"`
	Name             string `json:"name,omitempty"`
	AsOf             string `json:"as_of,omitempty"`
	MarketValueCents int64  `json:"market_value_cents"`
	CostCents        *int64 `json:"cost_cents,omitempty"`
	Units            string `json:"units"`
	// LinkedTotalUnits sums this external holding's 份 across every plan fund
	// it is linked to, so the owner can see the whole contribution at a glance.
	LinkedTotalUnits string `json:"linked_total_units"`
	SuggestedUnits   string `json:"suggested_units"`
	SuggestedBasis   string `json:"suggested_basis,omitempty"`
	Missing          bool   `json:"missing,omitempty"`
}

type PlanItemProgress struct {
	Code             string                `json:"code"`
	Name             string                `json:"name"`
	Category         int                   `json:"category"`
	CategoryName     string                `json:"category_name"`
	IndexName        string                `json:"index_name"`
	TargetUnits      string                `json:"target_units"`
	MyUnits          *string               `json:"my_units"`
	MyUnitsNote      string                `json:"my_units_note,omitempty"`
	MyUnitsUpdatedAt *time.Time            `json:"my_units_updated_at,omitempty"`
	ExternalUnits    string                `json:"external_units"`
	TotalUnits       string                `json:"total_units"`
	GapUnits         string                `json:"gap_units"`
	Percent          *float64              `json:"percent,omitempty"`
	InSnapshot       bool                  `json:"in_snapshot"`
	Quantity         string                `json:"quantity,omitempty"`
	MarketValueCents int64                 `json:"market_value_cents"`
	CostCents        *int64                `json:"cost_cents,omitempty"`
	External         []PlanExternalHolding `json:"external,omitempty"`
}

// PlanIndexGroup rolls up every item tracking one index. An empty IndexName is
// the 无指数 group, which is always present and ordered last.
type PlanIndexGroup struct {
	IndexName        string   `json:"index_name"`
	TargetUnits      string   `json:"target_units"`
	MyUnits          string   `json:"my_units"`
	ExternalUnits    string   `json:"external_units"`
	TotalUnits       string   `json:"total_units"`
	GapUnits         string   `json:"gap_units"`
	MarketValueCents int64    `json:"market_value_cents"`
	Percent          *float64 `json:"percent,omitempty"`
}

// PlanProgress is one plan account with its live comparison table.
type PlanProgress struct {
	PlanAccount
	Name            string             `json:"name"`
	AccountArchived bool               `json:"account_archived,omitempty"`
	Items           []PlanItemProgress `json:"items"`
	IndexGroups     []PlanIndexGroup   `json:"index_groups"`
	TargetUnits     string             `json:"target_units"`
	MyUnits         string             `json:"my_units"`
	ExternalUnits   string             `json:"external_units"`
	TotalUnits      string             `json:"total_units"`
	GapUnits        string             `json:"gap_units"`
	Percent         *float64           `json:"percent,omitempty"`
}

// PlanAccountBrief is the lightweight plan summary the overview uses for
// inline 份 editing on holdings rows.
type PlanAccountBrief struct {
	BaseUnits *string           `json:"base_units"`
	UnitCents int64             `json:"unit_cents"`
	Targets   map[string]string `json:"targets"`
	Units     map[string]string `json:"units"`
}

// PlanHoldingLinkSummary is one existing plan-fund link of a candidate holding.
type PlanHoldingLinkSummary struct {
	PlanAccountID string `json:"plan_account_id"`
	PlanName      string `json:"plan_name"`
	PlanCode      string `json:"plan_code"`
	ItemName      string `json:"item_name,omitempty"`
	Units         string `json:"units"`
}

// PlanHoldingCandidate is an external holding the desktop can link. It carries
// every existing link and their total so another split can be added without
// double counting.
type PlanHoldingCandidate struct {
	AccountID        string                   `json:"account_id"`
	AccountName      string                   `json:"account_name"`
	Code             string                   `json:"code"`
	Name             string                   `json:"name"`
	AsOf             string                   `json:"as_of"`
	MarketValueCents int64                    `json:"market_value_cents"`
	CostCents        *int64                   `json:"cost_cents,omitempty"`
	LinkedUnits      string                   `json:"linked_units"`
	Links            []PlanHoldingLinkSummary `json:"links,omitempty"`
}

type SetPlanTargetsInput struct {
	PlanID   string `json:"plan_id,omitempty"`
	PlanName string `json:"plan_name,omitempty"`
	// BaseUnits is nil when the caller does not change the setting. A pointer
	// to an empty string clears it.
	BaseUnits *string      `json:"base_units,omitempty"`
	UnitCents *int64       `json:"unit_cents,omitempty"`
	Items     []PlanTarget `json:"items,omitempty"`
}

const (
	defaultUnitCents  = int64(100000)
	maxPlanNameRunes  = 60
	maxUnitNoteRunes  = 500
	maxFundIndexRunes = 60
)

// planCategoryNames is the fixed owner-defined order. The slice index plus one
// is the stored category number.
var planCategoryNames = [...]string{
	"现金", "A 股", "境内债券", "海外新兴市场股票",
	"海外债券", "海外成熟市场股票", "原油", "黄金",
}

const unclassifiedCategoryName = "未分类"

func planCategoryName(category int) string {
	if category >= 1 && category <= len(planCategoryNames) {
		return planCategoryNames[category-1]
	}
	return unclassifiedCategoryName
}

// categorySortRank puts the eight known categories first, unclassified last.
func categorySortRank(category int) int {
	if category >= 1 && category <= len(planCategoryNames) {
		return category
	}
	return len(planCategoryNames) + 1
}

var (
	unitPattern     = regexp.MustCompile(`^\d{1,12}(?:\.\d{1,2})?$`)
	fundCodePattern = regexp.MustCompile(`^[0-9A-Za-z._-]{1,32}$`)
)

func validateFundCode(value string) (string, error) {
	code := strings.TrimSpace(value)
	if !fundCodePattern.MatchString(code) {
		return "", errors.New("基金代码须为 1-32 位字母、数字、点、下划线或连字符")
	}
	return code, nil
}

// resolvePlanCode defaults the plan fund code to the external holding's code.
func resolvePlanCode(planCode, fundCode string) (string, error) {
	target := strings.TrimSpace(planCode)
	if target == "" {
		target = fundCode
	}
	return validateFundCode(target)
}

// validateOptionalName allows an empty fund name; display falls back to the
// snapshot name or the code.
func validateOptionalName(value string) (string, error) {
	name := strings.TrimSpace(value)
	if strings.ContainsRune(name, '\x00') || utf8.RuneCountInString(name) > maxPlanNameRunes {
		return "", fmt.Errorf("品种名称最多 %d 个字且不含无效字符", maxPlanNameRunes)
	}
	return name, nil
}

// validateUnits accepts a non-negative decimal with at most two places and
// returns it canonically (3.50 becomes 3.5).
func validateUnits(value string, allowZero bool) (string, error) {
	unit := strings.TrimSpace(value)
	if !unitPattern.MatchString(unit) {
		return "", errors.New("份数须为非负小数，最多两位小数")
	}
	rat, ok := new(big.Rat).SetString(unit)
	if !ok {
		return "", errors.New("份数格式不正确")
	}
	if !allowZero && rat.Sign() == 0 {
		return "", errors.New("份数须大于零")
	}
	return formatUnits(rat), nil
}

func validateNote(value string) (string, error) {
	note := strings.TrimSpace(value)
	if strings.ContainsRune(note, '\x00') || utf8.RuneCountInString(note) > maxUnitNoteRunes {
		return "", fmt.Errorf("备注最多 %d 个字且不含无效字符", maxUnitNoteRunes)
	}
	return note, nil
}

// validateIndexName trims the index name; an empty value means 无指数.
func validateIndexName(value string) (string, error) {
	name := strings.TrimSpace(value)
	if strings.ContainsRune(name, '\x00') || utf8.RuneCountInString(name) > maxFundIndexRunes {
		return "", fmt.Errorf("指数名称最多 %d 个字且不含无效字符", maxFundIndexRunes)
	}
	return name, nil
}

// normalizeBaseUnits returns nil for an empty value, which means the plan
// account has no total 份 limit.
func normalizeBaseUnits(value string) (*string, error) {
	text := strings.TrimSpace(value)
	if text == "" {
		return nil, nil
	}
	clean, err := validateUnits(text, false)
	if err != nil {
		return nil, err
	}
	return &clean, nil
}

func sameOptionalString(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// ratOf parses a stored/computed decimal and allows negatives. Invalid input
// degrades to zero so one corrupt cell cannot blank the whole page.
func ratOf(value string) *big.Rat {
	rat, ok := new(big.Rat).SetString(strings.TrimSpace(value))
	if !ok {
		return new(big.Rat)
	}
	return rat
}

// storedUnits parses quantities that are never negative.
func storedUnits(value string) *big.Rat {
	rat := ratOf(value)
	if rat.Sign() < 0 {
		return new(big.Rat)
	}
	return rat
}

// formatUnits renders a quantity with at most two decimals, rounding half away
// from zero and trimming trailing zeros.
func formatUnits(rat *big.Rat) string {
	if rat == nil {
		return "0"
	}
	scaled := new(big.Rat).Mul(rat, big.NewRat(100, 1))
	num := new(big.Int).Set(scaled.Num())
	den := scaled.Denom()
	quotient, remainder := new(big.Int), new(big.Int)
	quotient.QuoRem(num, den, remainder)
	if new(big.Int).Lsh(remainder.Abs(remainder), 1).Cmp(den) >= 0 {
		if num.Sign() < 0 {
			quotient.Sub(quotient, big.NewInt(1))
		} else {
			quotient.Add(quotient, big.NewInt(1))
		}
	}
	negative := quotient.Sign() < 0
	quotient.Abs(quotient)
	digits := quotient.String()
	for len(digits) < 3 {
		digits = "0" + digits
	}
	whole, fraction := digits[:len(digits)-2], digits[len(digits)-2:]
	out := whole
	if fraction != "00" {
		out += "." + strings.TrimRight(fraction, "0")
	}
	if negative && out != "0" {
		out = "-" + out
	}
	return out
}

func percentOf(total, target *big.Rat) *float64 {
	if target.Sign() == 0 {
		return nil
	}
	value, _ := new(big.Rat).Quo(total, target).Float64()
	percent := value * 100
	return &percent
}

func suggestUnits(marketValueCents int64, costCents *int64, unitCents int64) (string, string) {
	if unitCents <= 0 {
		return "0", ""
	}
	if costCents != nil && *costCents > 0 {
		return formatUnits(new(big.Rat).SetFrac64(*costCents, unitCents)), "cost"
	}
	if marketValueCents > 0 {
		return formatUnits(new(big.Rat).SetFrac64(marketValueCents, unitCents)), "market_value"
	}
	return "0", ""
}

func usablePlanAccount(account Account, byID map[string]Account) bool {
	if account.Archived {
		return false
	}
	if account.ParentID != "" {
		if parent, ok := byID[account.ParentID]; ok && parent.Archived {
			return false
		}
	}
	return true
}

func holdingKey(accountID, code string) string { return accountID + "\x00" + code }

type planContext struct {
	accounts       map[string]Account
	snapshots      map[string]*Snapshot
	planList       []PlanAccount
	plans          map[string]PlanAccount
	targets        map[string]map[string]PlanTarget
	units          map[string]map[string]PlanUnit
	links          map[string][]PlanHoldingLink
	linksByHolding map[string][]PlanHoldingLink
	linkTotals     map[string]*big.Rat
	categories     map[string]int
	indexes        map[string]string
}

func (s *Service) loadPlanContext(ctx context.Context) (*planContext, error) {
	accounts, err := s.repo.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	snapshots, err := s.repo.LatestConfirmedPerAccount(ctx, "")
	if err != nil {
		return nil, err
	}
	planList, err := s.repo.ListPlanAccounts(ctx)
	if err != nil {
		return nil, err
	}
	targets, err := s.repo.ListPlanTargets(ctx, "")
	if err != nil {
		return nil, err
	}
	units, err := s.repo.ListPlanUnits(ctx, "")
	if err != nil {
		return nil, err
	}
	links, err := s.repo.ListPlanLinks(ctx, "")
	if err != nil {
		return nil, err
	}
	categories, err := s.repo.ListFundCategories(ctx)
	if err != nil {
		return nil, err
	}
	indexes, err := s.repo.ListFundIndexes(ctx)
	if err != nil {
		return nil, err
	}
	pc := &planContext{
		accounts:       make(map[string]Account, len(accounts)),
		snapshots:      make(map[string]*Snapshot, len(snapshots)),
		planList:       planList,
		plans:          make(map[string]PlanAccount, len(planList)),
		targets:        make(map[string]map[string]PlanTarget),
		units:          make(map[string]map[string]PlanUnit),
		links:          make(map[string][]PlanHoldingLink),
		linksByHolding: make(map[string][]PlanHoldingLink, len(links)),
		linkTotals:     make(map[string]*big.Rat, len(links)),
		categories:     make(map[string]int, len(categories)),
		indexes:        make(map[string]string, len(indexes)),
	}
	for _, account := range accounts {
		pc.accounts[account.ID] = account
	}
	for _, snapshot := range snapshots {
		if snapshot != nil {
			pc.snapshots[snapshot.AccountID] = snapshot
		}
	}
	for _, plan := range planList {
		pc.plans[plan.AccountID] = plan
	}
	for _, target := range targets {
		if pc.targets[target.AccountID] == nil {
			pc.targets[target.AccountID] = make(map[string]PlanTarget)
		}
		pc.targets[target.AccountID][target.Code] = target
	}
	for _, unit := range units {
		if pc.units[unit.AccountID] == nil {
			pc.units[unit.AccountID] = make(map[string]PlanUnit)
		}
		pc.units[unit.AccountID][unit.Code] = unit
	}
	for _, link := range links {
		pc.links[link.PlanAccountID] = append(pc.links[link.PlanAccountID], link)
		key := holdingKey(link.ExternalAccountID, link.Code)
		pc.linksByHolding[key] = append(pc.linksByHolding[key], link)
		if pc.linkTotals[key] == nil {
			pc.linkTotals[key] = new(big.Rat)
		}
		pc.linkTotals[key].Add(pc.linkTotals[key], storedUnits(link.Units))
	}
	for _, category := range categories {
		pc.categories[category.Code] = category.Category
	}
	for _, index := range indexes {
		pc.indexes[index.Code] = index.IndexName
	}
	return pc, nil
}

func (pc *planContext) externalHolding(link PlanHoldingLink, unitCents int64) PlanExternalHolding {
	holding := PlanExternalHolding{
		AccountID:        link.ExternalAccountID,
		Code:             link.Code,
		PlanCode:         link.PlanCode,
		Units:            formatUnits(storedUnits(link.Units)),
		LinkedTotalUnits: formatUnits(pc.linkTotals[holdingKey(link.ExternalAccountID, link.Code)]),
		Missing:          true,
	}
	account, known := pc.accounts[link.ExternalAccountID]
	if known {
		holding.AccountName = account.Name
		holding.AccountArchived = !usablePlanAccount(account, pc.accounts)
	}
	snapshot := pc.snapshots[link.ExternalAccountID]
	if !known || holding.AccountArchived || snapshot == nil {
		return holding
	}
	holding.AsOf = snapshot.AsOf
	for _, snapshotItem := range snapshot.Items {
		if snapshotItem.Code != link.Code {
			continue
		}
		holding.Name = snapshotItem.Name
		holding.MarketValueCents = snapshotItem.MarketValueCents
		holding.CostCents = snapshotItem.CostCents
		holding.Missing = false
		holding.SuggestedUnits, holding.SuggestedBasis = suggestUnits(
			snapshotItem.MarketValueCents, snapshotItem.CostCents, unitCents)
		break
	}
	return holding
}

func buildPlanProgress(plan PlanAccount, account Account, pc *planContext) PlanProgress {
	hasBaseline := plan.BaseUnits != nil
	progress := PlanProgress{
		PlanAccount:     plan,
		Name:            account.Name,
		AccountArchived: !usablePlanAccount(account, pc.accounts),
		Items:           []PlanItemProgress{},
		IndexGroups:     []PlanIndexGroup{},
	}
	snapshotItems := map[string]Item{}
	if snapshot := pc.snapshots[plan.AccountID]; snapshot != nil {
		for _, item := range snapshot.Items {
			code := strings.TrimSpace(item.Code)
			if code == "" {
				continue
			}
			if _, ok := snapshotItems[code]; !ok {
				snapshotItems[code] = item
			}
		}
	}
	targets := pc.targets[plan.AccountID]
	units := pc.units[plan.AccountID]
	linksByCode := make(map[string][]PlanHoldingLink)
	codes := make(map[string]bool)
	for code := range snapshotItems {
		codes[code] = true
	}
	for code := range targets {
		codes[code] = true
	}
	for code := range units {
		codes[code] = true
	}
	for _, link := range pc.links[plan.AccountID] {
		linksByCode[link.PlanCode] = append(linksByCode[link.PlanCode], link)
		codes[link.PlanCode] = true
	}
	targetTotal, myTotal, externalTotal := new(big.Rat), new(big.Rat), new(big.Rat)
	type indexTotal struct {
		target           *big.Rat
		my               *big.Rat
		external         *big.Rat
		marketValueCents int64
	}
	indexTotals := make(map[string]*indexTotal)
	for code := range codes {
		target := new(big.Rat)
		name := ""
		if stored, ok := targets[code]; ok {
			target = storedUnits(stored.TargetUnits)
			name = stored.Name
		}
		if name == "" {
			if item, ok := snapshotItems[code]; ok {
				name = item.Name
			}
		}
		myUnits := new(big.Rat)
		var myUnitsText *string
		var myNote string
		var myUpdatedAt *time.Time
		if stored, ok := units[code]; ok {
			myUnits = storedUnits(stored.Units)
			value := formatUnits(myUnits)
			myUnitsText = &value
			myNote = stored.Note
			updatedAt := stored.UpdatedAt
			myUpdatedAt = &updatedAt
		}
		externalUnits := new(big.Rat)
		externals := make([]PlanExternalHolding, 0, len(linksByCode[code]))
		for _, link := range linksByCode[code] {
			holding := pc.externalHolding(link, plan.UnitCents)
			if name == "" {
				name = holding.Name
			}
			externals = append(externals, holding)
			if !holding.Missing {
				externalUnits.Add(externalUnits, storedUnits(holding.Units))
			}
		}
		if name == "" {
			name = code
		}
		sort.SliceStable(externals, func(i, j int) bool {
			if externals[i].AccountName != externals[j].AccountName {
				return externals[i].AccountName < externals[j].AccountName
			}
			if externals[i].AsOf != externals[j].AsOf {
				return externals[i].AsOf < externals[j].AsOf
			}
			return externals[i].AccountID < externals[j].AccountID
		})
		total := new(big.Rat).Add(myUnits, externalUnits)
		gap := new(big.Rat).Sub(target, total)
		var percent *float64
		if hasBaseline {
			percent = percentOf(total, target)
		}
		category := pc.categories[code]
		indexName := pc.indexes[code]
		item := PlanItemProgress{
			Code:             code,
			Name:             name,
			Category:         category,
			CategoryName:     planCategoryName(category),
			IndexName:        indexName,
			TargetUnits:      formatUnits(target),
			MyUnits:          myUnitsText,
			MyUnitsNote:      myNote,
			MyUnitsUpdatedAt: myUpdatedAt,
			ExternalUnits:    formatUnits(externalUnits),
			TotalUnits:       formatUnits(total),
			GapUnits:         formatUnits(gap),
			Percent:          percent,
			External:         externals,
		}
		if snapshotItem, ok := snapshotItems[code]; ok {
			item.InSnapshot = true
			item.Quantity = snapshotItem.Quantity
			item.MarketValueCents = snapshotItem.MarketValueCents
			item.CostCents = snapshotItem.CostCents
		}
		progress.Items = append(progress.Items, item)
		bucket := indexTotals[indexName]
		if bucket == nil {
			bucket = &indexTotal{target: new(big.Rat), my: new(big.Rat), external: new(big.Rat)}
			indexTotals[indexName] = bucket
		}
		bucket.target.Add(bucket.target, target)
		bucket.my.Add(bucket.my, myUnits)
		bucket.external.Add(bucket.external, externalUnits)
		bucket.marketValueCents += item.MarketValueCents
		targetTotal.Add(targetTotal, target)
		myTotal.Add(myTotal, myUnits)
		externalTotal.Add(externalTotal, externalUnits)
	}
	// Categories follow the owner's fixed 1→8 order with unclassified last.
	// Inside a category, larger target first, then larger total, then code.
	sort.SliceStable(progress.Items, func(i, j int) bool {
		a, b := progress.Items[i], progress.Items[j]
		if rankA, rankB := categorySortRank(a.Category), categorySortRank(b.Category); rankA != rankB {
			return rankA < rankB
		}
		targetA, targetB := storedUnits(a.TargetUnits), storedUnits(b.TargetUnits)
		if cmp := targetA.Cmp(targetB); cmp != 0 {
			return cmp > 0
		}
		totalA, totalB := storedUnits(a.TotalUnits), storedUnits(b.TotalUnits)
		if cmp := totalA.Cmp(totalB); cmp != 0 {
			return cmp > 0
		}
		return a.Code < b.Code
	})
	// Index groups roll up every fund tracking the same index. 无指数 is always
	// present and ordered last, even when empty.
	if _, ok := indexTotals[""]; !ok {
		indexTotals[""] = &indexTotal{target: new(big.Rat), my: new(big.Rat), external: new(big.Rat)}
	}
	for indexName, bucket := range indexTotals {
		total := new(big.Rat).Add(bucket.my, bucket.external)
		group := PlanIndexGroup{
			IndexName:        indexName,
			TargetUnits:      formatUnits(bucket.target),
			MyUnits:          formatUnits(bucket.my),
			ExternalUnits:    formatUnits(bucket.external),
			TotalUnits:       formatUnits(total),
			GapUnits:         formatUnits(new(big.Rat).Sub(bucket.target, total)),
			MarketValueCents: bucket.marketValueCents,
		}
		if hasBaseline {
			group.Percent = percentOf(total, bucket.target)
		}
		progress.IndexGroups = append(progress.IndexGroups, group)
	}
	sort.SliceStable(progress.IndexGroups, func(i, j int) bool {
		a, b := progress.IndexGroups[i], progress.IndexGroups[j]
		if (a.IndexName == "") != (b.IndexName == "") {
			return b.IndexName == ""
		}
		targetA, targetB := storedUnits(a.TargetUnits), storedUnits(b.TargetUnits)
		if cmp := targetA.Cmp(targetB); cmp != 0 {
			return cmp > 0
		}
		totalA, totalB := storedUnits(a.TotalUnits), storedUnits(b.TotalUnits)
		if cmp := totalA.Cmp(totalB); cmp != 0 {
			return cmp > 0
		}
		return a.IndexName < b.IndexName
	})
	total := new(big.Rat).Add(myTotal, externalTotal)
	progress.TargetUnits = formatUnits(targetTotal)
	progress.MyUnits = formatUnits(myTotal)
	progress.ExternalUnits = formatUnits(externalTotal)
	progress.TotalUnits = formatUnits(total)
	progress.GapUnits = formatUnits(new(big.Rat).Sub(targetTotal, total))
	if hasBaseline {
		progress.Percent = percentOf(total, targetTotal)
	}
	return progress
}

// Plans returns every plan account with its live progress.
func (s *Service) Plans(ctx context.Context) ([]PlanProgress, error) {
	pc, err := s.loadPlanContext(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PlanProgress, 0, len(pc.planList))
	for _, plan := range pc.planList {
		account, ok := pc.accounts[plan.AccountID]
		if !ok {
			continue
		}
		out = append(out, buildPlanProgress(plan, account, pc))
	}
	return out, nil
}

func (s *Service) PlanProgress(ctx context.Context, accountID string) (*PlanProgress, error) {
	pc, err := s.loadPlanContext(ctx)
	if err != nil {
		return nil, err
	}
	plan, ok := pc.plans[accountID]
	if !ok {
		return nil, errors.New("该账户还不是长赢计划账户")
	}
	account, ok := pc.accounts[accountID]
	if !ok {
		return nil, errors.New("账户不存在")
	}
	progress := buildPlanProgress(plan, account, pc)
	return &progress, nil
}

// PlanAccountBriefs returns per-account target and manual 份 lookups for the
// overview page.
func (s *Service) PlanAccountBriefs(ctx context.Context) (map[string]PlanAccountBrief, error) {
	plans, err := s.repo.ListPlanAccounts(ctx)
	if err != nil {
		return nil, err
	}
	targets, err := s.repo.ListPlanTargets(ctx, "")
	if err != nil {
		return nil, err
	}
	units, err := s.repo.ListPlanUnits(ctx, "")
	if err != nil {
		return nil, err
	}
	out := make(map[string]PlanAccountBrief, len(plans))
	for _, plan := range plans {
		out[plan.AccountID] = PlanAccountBrief{
			BaseUnits: plan.BaseUnits,
			UnitCents: plan.UnitCents,
			Targets:   map[string]string{},
			Units:     map[string]string{},
		}
	}
	for _, target := range targets {
		if brief, ok := out[target.AccountID]; ok {
			brief.Targets[target.Code] = target.TargetUnits
		}
	}
	for _, unit := range units {
		if brief, ok := out[unit.AccountID]; ok {
			brief.Units[unit.Code] = unit.Units
		}
	}
	return out, nil
}

// PlanHoldingCandidates lists current fund holdings in active accounts that
// are not plan accounts, so the desktop can link one to a 长赢 fund.
func (s *Service) PlanHoldingCandidates(ctx context.Context) ([]PlanHoldingCandidate, error) {
	pc, err := s.loadPlanContext(ctx)
	if err != nil {
		return nil, err
	}
	out := []PlanHoldingCandidate{}
	for _, snapshot := range pc.snapshots {
		account, ok := pc.accounts[snapshot.AccountID]
		if !ok || !usablePlanAccount(account, pc.accounts) || account.Type == AccountLiability {
			continue
		}
		if _, isPlan := pc.plans[account.ID]; isPlan {
			continue
		}
		for _, item := range snapshot.Items {
			code := strings.TrimSpace(item.Code)
			if code == "" {
				continue
			}
			candidate := PlanHoldingCandidate{
				AccountID:        account.ID,
				AccountName:      account.Name,
				Code:             code,
				Name:             item.Name,
				AsOf:             snapshot.AsOf,
				MarketValueCents: item.MarketValueCents,
				CostCents:        item.CostCents,
			}
			key := holdingKey(account.ID, code)
			if links := pc.linksByHolding[key]; len(links) > 0 {
				candidate.LinkedUnits = formatUnits(pc.linkTotals[key])
				for _, link := range links {
					summary := PlanHoldingLinkSummary{
						PlanAccountID: link.PlanAccountID,
						PlanCode:      link.PlanCode,
						Units:         formatUnits(storedUnits(link.Units)),
					}
					if planAccount, ok := pc.accounts[link.PlanAccountID]; ok {
						summary.PlanName = planAccount.Name
					}
					if target, ok := pc.targets[link.PlanAccountID][link.PlanCode]; ok {
						summary.ItemName = target.Name
					}
					candidate.Links = append(candidate.Links, summary)
				}
				sort.SliceStable(candidate.Links, func(i, j int) bool {
					if candidate.Links[i].PlanName != candidate.Links[j].PlanName {
						return candidate.Links[i].PlanName < candidate.Links[j].PlanName
					}
					return candidate.Links[i].PlanCode < candidate.Links[j].PlanCode
				})
			}
			out = append(out, candidate)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].AccountName != out[j].AccountName {
			return out[i].AccountName < out[j].AccountName
		}
		if out[i].Code != out[j].Code {
			return out[i].Code < out[j].Code
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// planRefAccount finds the account named by plan_id or an exact plan_name.
func (s *Service) planRefAccount(ctx context.Context, planID, planName string) (*Account, error) {
	if strings.TrimSpace(planID) != "" {
		account, err := s.repo.GetAccount(ctx, planID)
		if err != nil {
			return nil, errors.New("账户不存在")
		}
		return account, nil
	}
	name := strings.TrimSpace(planName)
	if name == "" {
		return nil, errors.New("请指定 plan_id 或 plan_name")
	}
	accounts, err := s.repo.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	var matches []Account
	for _, account := range accounts {
		if strings.EqualFold(strings.TrimSpace(account.Name), name) {
			matches = append(matches, account)
		}
	}
	switch len(matches) {
	case 0:
		return nil, errors.New("账户不存在")
	case 1:
		return &matches[0], nil
	default:
		return nil, errors.New("账户名不唯一，请使用 plan_id")
	}
}

// ResolvePlanAccount finds a plan account by id or name. It never marks an
// account; read-only tools must not create plans as a side effect.
func (s *Service) ResolvePlanAccount(ctx context.Context, planID, planName string) (*PlanAccount, error) {
	account, err := s.planRefAccount(ctx, planID, planName)
	if err != nil {
		return nil, err
	}
	plan, err := s.repo.GetPlanAccount(ctx, account.ID)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return nil, errors.New("该账户还不是长赢计划账户，请先在桌面端标记")
	}
	return plan, nil
}

// EnsurePlanAccount resolves a plan account by id or name, marking an
// eligible account with defaults when it is not one yet. Write tools use it so
// they stay usable without a prior desktop marking.
func (s *Service) EnsurePlanAccount(ctx context.Context, planID, planName string) (*PlanAccount, error) {
	account, err := s.planRefAccount(ctx, planID, planName)
	if err != nil {
		return nil, err
	}
	return s.ensurePlanAccount(ctx, account.ID, nil, nil)
}

// ensurePlanAccount marks an eligible account as a plan account, creating the
// defaults or updating the base unit settings when supplied.
func (s *Service) ensurePlanAccount(ctx context.Context, accountID string, baseUnits *string, unitCents *int64) (*PlanAccount, error) {
	account, err := s.writableAccount(ctx, accountID, "标记为长赢计划账户")
	if err != nil {
		return nil, err
	}
	if account.Type == AccountLiability {
		return nil, errors.New("负债账户不能作为长赢计划账户")
	}
	hasChildren, err := s.repo.HasChildren(ctx, account.ID)
	if err != nil {
		return nil, err
	}
	if hasChildren {
		return nil, errors.New("有组合的账户不能作为长赢计划账户，请选择具体组合")
	}
	plan, err := s.repo.GetPlanAccount(ctx, account.ID)
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	if plan == nil {
		// An account already linked as external 份 cannot become a plan account;
		// that would count the same holding twice.
		links, err := s.repo.ListPlanLinks(ctx, "")
		if err != nil {
			return nil, err
		}
		for _, link := range links {
			if link.ExternalAccountID == account.ID {
				return nil, errors.New("该账户已作为外部持仓关联到长赢计划，不能同时标记为计划账户")
			}
		}
		var base *string
		if baseUnits != nil {
			if base, err = normalizeBaseUnits(*baseUnits); err != nil {
				return nil, err
			}
		}
		cents := defaultUnitCents
		if unitCents != nil {
			cents = *unitCents
		}
		if cents <= 0 {
			return nil, errors.New("每份金额须大于零")
		}
		plan = &PlanAccount{AccountID: account.ID, BaseUnits: base, UnitCents: cents, CreatedAt: now, UpdatedAt: now}
		if err := s.repo.UpsertPlanAccount(ctx, plan); err != nil {
			return nil, err
		}
		return plan, nil
	}
	updated := *plan
	if baseUnits != nil {
		base, err := normalizeBaseUnits(*baseUnits)
		if err != nil {
			return nil, err
		}
		updated.BaseUnits = base
	}
	if unitCents != nil {
		if *unitCents <= 0 {
			return nil, errors.New("每份金额须大于零")
		}
		updated.UnitCents = *unitCents
	}
	if !sameOptionalString(updated.BaseUnits, plan.BaseUnits) || updated.UnitCents != plan.UnitCents {
		updated.UpdatedAt = now
		if err := s.repo.UpsertPlanAccount(ctx, &updated); err != nil {
			return nil, err
		}
	}
	return &updated, nil
}

// SetPlanAccount marks or unmarks a plan account. Unmarking removes its
// targets, manual 份 and external links through the schema cascade.
func (s *Service) SetPlanAccount(ctx context.Context, accountID string, enabled bool, baseUnits *string, unitCents *int64) (*PlanProgress, error) {
	if !enabled {
		if err := s.repo.DeletePlanAccount(ctx, accountID); err != nil {
			return nil, err
		}
		return nil, nil
	}
	if _, err := s.ensurePlanAccount(ctx, accountID, baseUnits, unitCents); err != nil {
		return nil, err
	}
	return s.PlanProgress(ctx, accountID)
}

// SetPlanTargets upserts targets by fund code inside a plan account. It never
// deletes targets that the caller omits.
func (s *Service) SetPlanTargets(ctx context.Context, in SetPlanTargetsInput) (*PlanProgress, error) {
	account, err := s.planRefAccount(ctx, in.PlanID, in.PlanName)
	if err != nil {
		return nil, err
	}
	// Validate every item before the first write so a bad entry does not leave
	// half of the submitted targets applied, or mark the account for nothing.
	type targetInput struct{ code, name, units string }
	prepared := make([]targetInput, len(in.Items))
	seen := make(map[string]bool, len(in.Items))
	for i, target := range in.Items {
		code, err := validateFundCode(target.Code)
		if err != nil {
			return nil, fmt.Errorf("items[%d]: %w", i, err)
		}
		name, err := validateOptionalName(target.Name)
		if err != nil {
			return nil, fmt.Errorf("items[%d]: %w", i, err)
		}
		units, err := validateUnits(target.TargetUnits, true)
		if err != nil {
			return nil, fmt.Errorf("items[%d]: %w", i, err)
		}
		key := strings.ToUpper(code)
		if seen[key] {
			return nil, fmt.Errorf("items[%d]: 基金代码 %s 重复", i, code)
		}
		seen[key] = true
		prepared[i] = targetInput{code: code, name: name, units: units}
	}
	plan, err := s.ensurePlanAccount(ctx, account.ID, in.BaseUnits, in.UnitCents)
	if err != nil {
		return nil, err
	}
	for _, target := range prepared {
		now := s.now().UTC()
		stored := &PlanTarget{
			AccountID: plan.AccountID, Code: target.code, Name: target.name,
			TargetUnits: target.units, CreatedAt: now, UpdatedAt: now,
		}
		if existing, err := s.repo.GetPlanTarget(ctx, plan.AccountID, target.code); err != nil {
			return nil, err
		} else if existing != nil {
			stored.CreatedAt = existing.CreatedAt
			if target.name == "" {
				stored.Name = existing.Name
			}
		}
		if err := s.repo.UpsertPlanTarget(ctx, stored); err != nil {
			return nil, err
		}
	}
	return s.PlanProgress(ctx, plan.AccountID)
}

// SetPlanUnits records the owner's manual 份 count for one fund in a plan
// account. Unlike snapshots, this row survives every new snapshot.
func (s *Service) SetPlanUnits(ctx context.Context, accountID, code, units, note string) (*PlanProgress, error) {
	plan, err := s.ensurePlanAccount(ctx, accountID, nil, nil)
	if err != nil {
		return nil, err
	}
	fundCode, err := validateFundCode(code)
	if err != nil {
		return nil, err
	}
	value, err := validateUnits(units, true)
	if err != nil {
		return nil, err
	}
	cleanNote, err := validateNote(note)
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	stored := &PlanUnit{
		AccountID: plan.AccountID, Code: fundCode, Units: value, Note: cleanNote,
		CreatedAt: now, UpdatedAt: now,
	}
	if existing, err := s.repo.GetPlanUnit(ctx, plan.AccountID, fundCode); err != nil {
		return nil, err
	} else if existing != nil {
		stored.CreatedAt = existing.CreatedAt
	}
	if err := s.repo.UpsertPlanUnit(ctx, stored); err != nil {
		return nil, err
	}
	return s.PlanProgress(ctx, plan.AccountID)
}

// planCodeKnown reports whether a plan account already knows a fund code from
// its latest snapshot, a target or a manual 份 row.
func (s *Service) planCodeKnown(ctx context.Context, planAccountID, code string) (bool, error) {
	if target, err := s.repo.GetPlanTarget(ctx, planAccountID, code); err != nil {
		return false, err
	} else if target != nil {
		return true, nil
	}
	if unit, err := s.repo.GetPlanUnit(ctx, planAccountID, code); err != nil {
		return false, err
	} else if unit != nil {
		return true, nil
	}
	snapshot, err := s.repo.LastConfirmedBefore(ctx, planAccountID, "")
	if err != nil {
		return false, err
	}
	if snapshot != nil {
		for _, item := range snapshot.Items {
			if item.Code == code {
				return true, nil
			}
		}
	}
	return false, nil
}

// SetFundCategory assigns one global category to a fund code. Category 0 clears
// the classification so the code shows as unclassified; 1..8 use the owner's
// fixed order.
func (s *Service) SetFundCategory(ctx context.Context, code string, category int) (*FundCategory, error) {
	fundCode, err := validateFundCode(code)
	if err != nil {
		return nil, err
	}
	if category < 0 || category > len(planCategoryNames) {
		return nil, fmt.Errorf("类别须为 0（未分类）或 1-%d", len(planCategoryNames))
	}
	if category == 0 {
		if _, err := s.repo.DeleteFundCategory(ctx, fundCode); err != nil {
			return nil, err
		}
		return &FundCategory{Code: fundCode, Category: 0}, nil
	}
	now := s.now().UTC()
	if err := s.repo.UpsertFundCategory(ctx, &FundCategory{
		Code: fundCode, Category: category, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return nil, err
	}
	saved, err := s.repo.GetFundCategory(ctx, fundCode)
	if err != nil {
		return nil, err
	}
	if saved == nil {
		saved = &FundCategory{Code: fundCode, Category: category, CreatedAt: now, UpdatedAt: now}
	}
	return saved, nil
}

// SetFundIndex assigns the global tracked index of one fund code. An empty name
// clears the row so the fund shows as 无指数.
func (s *Service) SetFundIndex(ctx context.Context, code, indexName string) (*FundIndex, error) {
	fundCode, err := validateFundCode(code)
	if err != nil {
		return nil, err
	}
	name, err := validateIndexName(indexName)
	if err != nil {
		return nil, err
	}
	if name == "" {
		if _, err := s.repo.DeleteFundIndex(ctx, fundCode); err != nil {
			return nil, err
		}
		return &FundIndex{Code: fundCode, IndexName: ""}, nil
	}
	now := s.now().UTC()
	if err := s.repo.UpsertFundIndex(ctx, &FundIndex{
		Code: fundCode, IndexName: name, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return nil, err
	}
	saved, err := s.repo.GetFundIndex(ctx, fundCode)
	if err != nil {
		return nil, err
	}
	if saved == nil {
		saved = &FundIndex{Code: fundCode, IndexName: name, CreatedAt: now, UpdatedAt: now}
	}
	return saved, nil
}

// LinkPlanHolding links one external account holding, matched by account and
// fund code, to a fund in a plan account. planCode defaults to the external
// code; units defaults to the owner's existing value or a cost/market-value
// suggestion on the first link.
func (s *Service) LinkPlanHolding(ctx context.Context, externalAccountID, code, planAccountID, planCode, units string) (*PlanProgress, error) {
	external, err := s.writableAccount(ctx, externalAccountID, "关联持仓")
	if err != nil {
		return nil, err
	}
	if external.Type == AccountLiability {
		return nil, errors.New("负债账户不能关联品种")
	}
	plan, err := s.ensurePlanAccount(ctx, planAccountID, nil, nil)
	if err != nil {
		return nil, err
	}
	if plan.AccountID == external.ID {
		return nil, errors.New("不能把长赢账户自己的持仓关联为外部份数")
	}
	if other, err := s.repo.GetPlanAccount(ctx, external.ID); err != nil {
		return nil, err
	} else if other != nil {
		return nil, errors.New("外部账户不能同时是长赢计划账户")
	}
	fundCode, err := validateFundCode(code)
	if err != nil {
		return nil, err
	}
	targetCode, err := resolvePlanCode(planCode, fundCode)
	if err != nil {
		return nil, err
	}
	if known, err := s.planCodeKnown(ctx, plan.AccountID, targetCode); err != nil {
		return nil, err
	} else if !known {
		return nil, fmt.Errorf("该长赢账户没有代码 %s 的品种，请先设置目标份数", targetCode)
	}
	snapshot, err := s.repo.LastConfirmedBefore(ctx, external.ID, "")
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		return nil, errors.New("该账户还没有已确认快照，无法关联持仓")
	}
	var holding *Item
	for i := range snapshot.Items {
		if snapshot.Items[i].Code == fundCode {
			holding = &snapshot.Items[i]
			break
		}
	}
	if holding == nil {
		return nil, fmt.Errorf("该账户最新快照里没有代码 %s 的持仓", fundCode)
	}
	existing, err := s.repo.GetPlanLink(ctx, external.ID, fundCode, plan.AccountID, targetCode)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, errors.New("该外部持仓已关联到这个品种，请直接修改那条关联的份数，不要重复关联")
	}
	links, err := s.repo.ListPlanLinks(ctx, "")
	if err != nil {
		return nil, err
	}
	linkedElsewhere := false
	for _, link := range links {
		if link.ExternalAccountID == external.ID && link.Code == fundCode {
			linkedElsewhere = true
			break
		}
	}
	value := strings.TrimSpace(units)
	if value == "" {
		if linkedElsewhere {
			return nil, errors.New("该外部持仓已关联其他品种，请填写本次要关联的份数")
		}
		value, _ = suggestUnits(holding.MarketValueCents, holding.CostCents, plan.UnitCents)
	}
	if value, err = validateUnits(value, true); err != nil {
		return nil, err
	}
	now := s.now().UTC()
	link := &PlanHoldingLink{
		ExternalAccountID: external.ID, Code: fundCode,
		PlanAccountID: plan.AccountID, PlanCode: targetCode,
		Units: value, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.UpsertPlanLink(ctx, link); err != nil {
		return nil, err
	}
	return s.PlanProgress(ctx, plan.AccountID)
}

func (s *Service) SetPlanHoldingUnits(ctx context.Context, externalAccountID, code, planAccountID, planCode, units string) (*PlanProgress, error) {
	fundCode, err := validateFundCode(code)
	if err != nil {
		return nil, err
	}
	targetCode, err := resolvePlanCode(planCode, fundCode)
	if err != nil {
		return nil, err
	}
	link, err := s.repo.GetPlanLink(ctx, externalAccountID, fundCode, planAccountID, targetCode)
	if err != nil {
		return nil, err
	}
	if link == nil {
		return nil, errors.New("未找到这个外部持仓关联")
	}
	value, err := validateUnits(units, true)
	if err != nil {
		return nil, err
	}
	link.Units = value
	link.UpdatedAt = s.now().UTC()
	if err := s.repo.UpsertPlanLink(ctx, link); err != nil {
		return nil, err
	}
	return s.PlanProgress(ctx, link.PlanAccountID)
}

func (s *Service) UnlinkPlanHolding(ctx context.Context, externalAccountID, code, planAccountID, planCode string) (*PlanProgress, error) {
	fundCode, err := validateFundCode(code)
	if err != nil {
		return nil, err
	}
	targetCode, err := resolvePlanCode(planCode, fundCode)
	if err != nil {
		return nil, err
	}
	link, err := s.repo.GetPlanLink(ctx, externalAccountID, fundCode, planAccountID, targetCode)
	if err != nil {
		return nil, err
	}
	if link == nil {
		return nil, errors.New("未找到这个外部持仓关联")
	}
	removed, err := s.repo.DeletePlanLink(ctx, externalAccountID, fundCode, planAccountID, targetCode)
	if err != nil {
		return nil, err
	}
	if !removed {
		return nil, errors.New("未找到这个外部持仓关联")
	}
	return s.PlanProgress(ctx, link.PlanAccountID)
}
