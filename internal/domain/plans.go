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

// An investment plan mirrors an E-大 style 计划 such as 长赢-150份. One 份 is a
// monetary unit (unit_cents, default ¥1000); targets and holdings are counted
// in 份. Manual 份 cover the owner's 且慢 account only; linked external
// holdings are counted separately and added for the total.
type Plan struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	BaseUnits string    `json:"base_units"`
	UnitCents int64     `json:"unit_cents"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PlanItem struct {
	ID          string    `json:"id"`
	PlanID      string    `json:"plan_id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	TargetUnits string    `json:"target_units"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// PlanUnitEntry is one manual observation of 我的份数. The newest row per item
// is current; older rows keep the correction history.
type PlanUnitEntry struct {
	ID         string    `json:"id"`
	PlanItemID string    `json:"plan_item_id"`
	Units      string    `json:"units"`
	Note       string    `json:"note,omitempty"`
	RecordedAt time.Time `json:"recorded_at"`
}

// PlanHoldingLink maps one external account holding, matched by fund code, to
// a plan item. Units is the owner-declared principal 份 invested there.
type PlanHoldingLink struct {
	ID         string    `json:"id"`
	PlanItemID string    `json:"plan_item_id"`
	AccountID  string    `json:"account_id"`
	Code       string    `json:"code"`
	Units      string    `json:"units"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type PlanExternalHolding struct {
	AccountID        string `json:"account_id"`
	AccountName      string `json:"account_name"`
	AccountArchived  bool   `json:"account_archived,omitempty"`
	Code             string `json:"code"`
	AsOf             string `json:"as_of,omitempty"`
	MarketValueCents int64  `json:"market_value_cents"`
	CostCents        *int64 `json:"cost_cents,omitempty"`
	Units            string `json:"units"`
	SuggestedUnits   string `json:"suggested_units"`
	SuggestedBasis   string `json:"suggested_basis,omitempty"`
	Missing          bool   `json:"missing,omitempty"`
}

type PlanItemProgress struct {
	PlanItem
	MyUnits           *string               `json:"my_units"`
	MyUnitsNote       string                `json:"my_units_note,omitempty"`
	MyUnitsRecordedAt *time.Time            `json:"my_units_recorded_at,omitempty"`
	ExternalUnits     string                `json:"external_units"`
	TotalUnits        string                `json:"total_units"`
	GapUnits          string                `json:"gap_units"`
	Percent           *float64              `json:"percent,omitempty"`
	External          []PlanExternalHolding `json:"external,omitempty"`
}

type PlanProgress struct {
	Plan
	Items         []PlanItemProgress `json:"items"`
	TargetUnits   string             `json:"target_units"`
	MyUnits       string             `json:"my_units"`
	ExternalUnits string             `json:"external_units"`
	TotalUnits    string             `json:"total_units"`
	GapUnits      string             `json:"gap_units"`
	Percent       *float64           `json:"percent,omitempty"`
}

// PlanHoldingCandidate is an external holding the desktop can link.
type PlanHoldingCandidate struct {
	AccountID        string `json:"account_id"`
	AccountName      string `json:"account_name"`
	Code             string `json:"code"`
	Name             string `json:"name"`
	AsOf             string `json:"as_of"`
	MarketValueCents int64  `json:"market_value_cents"`
	LinkedItemID     string `json:"linked_item_id,omitempty"`
}

type PlanInput struct {
	Name      string `json:"name"`
	BaseUnits string `json:"base_units,omitempty"`
	UnitCents *int64 `json:"unit_cents,omitempty"`
}

type PlanTarget struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	TargetUnits string `json:"target_units"`
}

type SetPlanTargetsInput struct {
	PlanID    string       `json:"plan_id,omitempty"`
	PlanName  string       `json:"plan_name,omitempty"`
	BaseUnits string       `json:"base_units,omitempty"`
	UnitCents *int64       `json:"unit_cents,omitempty"`
	Items     []PlanTarget `json:"items,omitempty"`
}

const (
	defaultBaseUnits = "150"
	defaultUnitCents = int64(100000)
	maxPlanNameRunes = 60
	maxItemNameRunes = 60
	maxUnitNoteRunes = 500
)

var (
	unitPattern     = regexp.MustCompile(`^\d{1,12}(?:\.\d{1,2})?$`)
	fundCodePattern = regexp.MustCompile(`^[0-9A-Za-z._-]{1,32}$`)
)

func validatePlanName(value string) (string, error) {
	name := strings.TrimSpace(value)
	if name == "" {
		return "", errors.New("请输入计划名称")
	}
	if strings.ContainsRune(name, '\x00') || utf8.RuneCountInString(name) > maxPlanNameRunes {
		return "", fmt.Errorf("计划名称须为 1-%d 个字且不含无效字符", maxPlanNameRunes)
	}
	return name, nil
}

func validateItemName(value string) (string, error) {
	name := strings.TrimSpace(value)
	if name == "" {
		return "", errors.New("请输入品种名称")
	}
	if strings.ContainsRune(name, '\x00') || utf8.RuneCountInString(name) > maxItemNameRunes {
		return "", fmt.Errorf("品种名称须为 1-%d 个字且不含无效字符", maxItemNameRunes)
	}
	return name, nil
}

func validateFundCode(value string) (string, error) {
	code := strings.TrimSpace(value)
	if !fundCodePattern.MatchString(code) {
		return "", errors.New("基金代码须为 1-32 位字母、数字、点、下划线或连字符")
	}
	return code, nil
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
	accounts  map[string]Account
	snapshots map[string]*Snapshot
	units     map[string]PlanUnitEntry
	links     []PlanHoldingLink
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
	units, err := s.repo.LatestPlanUnits(ctx, "")
	if err != nil {
		return nil, err
	}
	links, err := s.repo.ListPlanLinks(ctx, "")
	if err != nil {
		return nil, err
	}
	pc := &planContext{
		accounts:  make(map[string]Account, len(accounts)),
		snapshots: make(map[string]*Snapshot, len(snapshots)),
		units:     units,
		links:     links,
	}
	for _, account := range accounts {
		pc.accounts[account.ID] = account
	}
	for _, snapshot := range snapshots {
		if snapshot != nil {
			pc.snapshots[snapshot.AccountID] = snapshot
		}
	}
	return pc, nil
}

func (pc *planContext) externalHolding(link PlanHoldingLink, item PlanItem, unitCents int64) PlanExternalHolding {
	holding := PlanExternalHolding{
		AccountID: link.AccountID,
		Code:      link.Code,
		Units:     formatUnits(storedUnits(link.Units)),
		Missing:   true,
	}
	account, known := pc.accounts[link.AccountID]
	if known {
		holding.AccountName = account.Name
		holding.AccountArchived = !usablePlanAccount(account, pc.accounts)
	}
	snapshot := pc.snapshots[link.AccountID]
	if !known || holding.AccountArchived || snapshot == nil {
		holding.Missing = true
		return holding
	}
	holding.AsOf = snapshot.AsOf
	for _, snapshotItem := range snapshot.Items {
		if snapshotItem.Code != item.Code {
			continue
		}
		holding.MarketValueCents = snapshotItem.MarketValueCents
		holding.CostCents = snapshotItem.CostCents
		holding.Missing = false
		holding.SuggestedUnits, holding.SuggestedBasis = suggestUnits(
			snapshotItem.MarketValueCents, snapshotItem.CostCents, unitCents)
		break
	}
	return holding
}

func buildPlanProgress(plan Plan, items []PlanItem, pc *planContext) PlanProgress {
	progress := PlanProgress{Plan: plan, Items: make([]PlanItemProgress, 0, len(items))}
	linksByItem := make(map[string][]PlanHoldingLink, len(pc.links))
	for _, link := range pc.links {
		linksByItem[link.PlanItemID] = append(linksByItem[link.PlanItemID], link)
	}
	targetTotal, myTotal, externalTotal := new(big.Rat), new(big.Rat), new(big.Rat)
	for _, item := range items {
		target := storedUnits(item.TargetUnits)
		myUnits, myNote := new(big.Rat), ""
		var myUnitsText *string
		var myRecordedAt *time.Time
		if entry, ok := pc.units[item.ID]; ok {
			myUnits = storedUnits(entry.Units)
			value := formatUnits(myUnits)
			myUnitsText = &value
			recordedAt := entry.RecordedAt
			myRecordedAt = &recordedAt
			myNote = entry.Note
		}
		externalUnits := new(big.Rat)
		externals := make([]PlanExternalHolding, 0, len(linksByItem[item.ID]))
		for _, link := range linksByItem[item.ID] {
			holding := pc.externalHolding(link, item, plan.UnitCents)
			externals = append(externals, holding)
			if !holding.Missing {
				externalUnits.Add(externalUnits, storedUnits(holding.Units))
			}
		}
		sort.SliceStable(externals, func(i, j int) bool {
			if externals[i].AccountName != externals[j].AccountName {
				return externals[i].AccountName < externals[j].AccountName
			}
			return externals[i].AsOf < externals[j].AsOf
		})
		total := new(big.Rat).Add(myUnits, externalUnits)
		gap := new(big.Rat).Sub(target, total)
		progress.Items = append(progress.Items, PlanItemProgress{
			PlanItem:          item,
			MyUnits:           myUnitsText,
			MyUnitsNote:       myNote,
			MyUnitsRecordedAt: myRecordedAt,
			ExternalUnits:     formatUnits(externalUnits),
			TotalUnits:        formatUnits(total),
			GapUnits:          formatUnits(gap),
			Percent:           percentOf(total, target),
			External:          externals,
		})
		targetTotal.Add(targetTotal, target)
		myTotal.Add(myTotal, myUnits)
		externalTotal.Add(externalTotal, externalUnits)
	}
	// Missing the most 份 comes first; ties prefer the bigger target and code.
	sort.SliceStable(progress.Items, func(i, j int) bool {
		gapI, gapJ := ratOf(progress.Items[i].GapUnits), ratOf(progress.Items[j].GapUnits)
		if cmp := gapI.Cmp(gapJ); cmp != 0 {
			return cmp > 0
		}
		targetI, targetJ := storedUnits(progress.Items[i].TargetUnits), storedUnits(progress.Items[j].TargetUnits)
		if cmp := targetI.Cmp(targetJ); cmp != 0 {
			return cmp > 0
		}
		return progress.Items[i].Code < progress.Items[j].Code
	})
	total := new(big.Rat).Add(myTotal, externalTotal)
	progress.TargetUnits = formatUnits(targetTotal)
	progress.MyUnits = formatUnits(myTotal)
	progress.ExternalUnits = formatUnits(externalTotal)
	progress.TotalUnits = formatUnits(total)
	progress.GapUnits = formatUnits(new(big.Rat).Sub(targetTotal, total))
	progress.Percent = percentOf(total, targetTotal)
	return progress
}

// Plans returns every plan with its live progress.
func (s *Service) Plans(ctx context.Context) ([]PlanProgress, error) {
	plans, err := s.repo.ListPlans(ctx)
	if err != nil {
		return nil, err
	}
	items, err := s.repo.ListPlanItems(ctx, "")
	if err != nil {
		return nil, err
	}
	pc, err := s.loadPlanContext(ctx)
	if err != nil {
		return nil, err
	}
	itemsByPlan := make(map[string][]PlanItem, len(plans))
	for _, item := range items {
		itemsByPlan[item.PlanID] = append(itemsByPlan[item.PlanID], item)
	}
	out := make([]PlanProgress, 0, len(plans))
	for _, plan := range plans {
		out = append(out, buildPlanProgress(plan, itemsByPlan[plan.ID], pc))
	}
	return out, nil
}

func (s *Service) PlanProgress(ctx context.Context, planID string) (*PlanProgress, error) {
	plan, err := s.planByID(ctx, planID)
	if err != nil {
		return nil, err
	}
	items, err := s.repo.ListPlanItems(ctx, plan.ID)
	if err != nil {
		return nil, err
	}
	pc, err := s.loadPlanContext(ctx)
	if err != nil {
		return nil, err
	}
	progress := buildPlanProgress(*plan, items, pc)
	return &progress, nil
}

// PlanHoldingCandidates lists current fund holdings in active accounts so the
// desktop can link one to a plan item.
func (s *Service) PlanHoldingCandidates(ctx context.Context) ([]PlanHoldingCandidate, error) {
	accounts, err := s.repo.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	snapshots, err := s.repo.LatestConfirmedPerAccount(ctx, "")
	if err != nil {
		return nil, err
	}
	links, err := s.repo.ListPlanLinks(ctx, "")
	if err != nil {
		return nil, err
	}
	byID := make(map[string]Account, len(accounts))
	for _, account := range accounts {
		byID[account.ID] = account
	}
	linked := make(map[string]PlanHoldingLink, len(links))
	for _, link := range links {
		linked[holdingKey(link.AccountID, link.Code)] = link
	}
	out := []PlanHoldingCandidate{}
	for _, snapshot := range snapshots {
		account, ok := byID[snapshot.AccountID]
		if !ok || !usablePlanAccount(account, byID) || account.Type == AccountLiability {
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
			}
			if link, ok := linked[holdingKey(account.ID, code)]; ok {
				candidate.LinkedItemID = link.PlanItemID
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

func (s *Service) planByID(ctx context.Context, id string) (*Plan, error) {
	if strings.TrimSpace(id) == "" {
		return nil, errors.New("请选择投资计划")
	}
	plan, err := s.repo.GetPlan(ctx, id)
	if err != nil {
		return nil, errors.New("投资计划不存在")
	}
	return plan, nil
}

func (s *Service) planItemByID(ctx context.Context, id string) (*PlanItem, error) {
	if strings.TrimSpace(id) == "" {
		return nil, errors.New("请选择品种")
	}
	item, err := s.repo.GetPlanItem(ctx, id)
	if err != nil {
		return nil, errors.New("品种不存在")
	}
	return item, nil
}

// ResolvePlan finds a plan by id or, when no id is given, by exact name.
func (s *Service) ResolvePlan(ctx context.Context, planID, planName string) (*Plan, error) {
	if strings.TrimSpace(planID) != "" {
		return s.planByID(ctx, planID)
	}
	name := strings.TrimSpace(planName)
	if name == "" {
		return nil, errors.New("请指定 plan_id 或 plan_name")
	}
	plan, err := s.repo.GetPlanByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return nil, errors.New("投资计划不存在，请先在桌面端新建计划")
	}
	return plan, nil
}

// ResolvePlanItem finds an item by id, or by plan plus fund code.
func (s *Service) ResolvePlanItem(ctx context.Context, itemID, planID, planName, code string) (*PlanItem, error) {
	if strings.TrimSpace(itemID) != "" {
		return s.planItemByID(ctx, itemID)
	}
	plan, err := s.ResolvePlan(ctx, planID, planName)
	if err != nil {
		return nil, err
	}
	fundCode, err := validateFundCode(code)
	if err != nil {
		return nil, err
	}
	item, err := s.repo.GetPlanItemByCode(ctx, plan.ID, fundCode)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, errors.New("该计划下没有这个基金代码")
	}
	return item, nil
}

func (s *Service) CreatePlan(ctx context.Context, in PlanInput) (*PlanProgress, error) {
	plan, err := s.createPlan(ctx, in)
	if err != nil {
		return nil, err
	}
	return s.PlanProgress(ctx, plan.ID)
}

func (s *Service) createPlan(ctx context.Context, in PlanInput) (*Plan, error) {
	name, err := validatePlanName(in.Name)
	if err != nil {
		return nil, err
	}
	base := defaultBaseUnits
	if strings.TrimSpace(in.BaseUnits) != "" {
		if base, err = validateUnits(in.BaseUnits, false); err != nil {
			return nil, err
		}
	}
	unitCents := defaultUnitCents
	if in.UnitCents != nil {
		unitCents = *in.UnitCents
	}
	if unitCents <= 0 {
		return nil, errors.New("每份金额须大于零")
	}
	if existing, err := s.repo.GetPlanByName(ctx, name); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, errors.New("计划名称已存在")
	}
	now := s.now().UTC()
	plan := &Plan{ID: newID("pln"), Name: name, BaseUnits: base, UnitCents: unitCents, CreatedAt: now, UpdatedAt: now}
	if err := s.repo.UpsertPlan(ctx, plan); err != nil {
		return nil, err
	}
	return plan, nil
}

func (s *Service) UpdatePlan(ctx context.Context, id string, in PlanInput) (*PlanProgress, error) {
	plan, err := s.updatePlan(ctx, id, in)
	if err != nil {
		return nil, err
	}
	return s.PlanProgress(ctx, plan.ID)
}

func (s *Service) updatePlan(ctx context.Context, id string, in PlanInput) (*Plan, error) {
	plan, err := s.planByID(ctx, id)
	if err != nil {
		return nil, err
	}
	name, err := validatePlanName(in.Name)
	if err != nil {
		return nil, err
	}
	base := plan.BaseUnits
	if strings.TrimSpace(in.BaseUnits) != "" {
		if base, err = validateUnits(in.BaseUnits, false); err != nil {
			return nil, err
		}
	}
	unitCents := plan.UnitCents
	if in.UnitCents != nil {
		unitCents = *in.UnitCents
	}
	if unitCents <= 0 {
		return nil, errors.New("每份金额须大于零")
	}
	if existing, err := s.repo.GetPlanByName(ctx, name); err != nil {
		return nil, err
	} else if existing != nil && existing.ID != plan.ID {
		return nil, errors.New("计划名称已存在")
	}
	plan.Name, plan.BaseUnits, plan.UnitCents = name, base, unitCents
	plan.UpdatedAt = s.now().UTC()
	if err := s.repo.UpsertPlan(ctx, plan); err != nil {
		return nil, err
	}
	return plan, nil
}

func (s *Service) DeletePlan(ctx context.Context, id string) error {
	if _, err := s.planByID(ctx, id); err != nil {
		return err
	}
	return s.repo.DeletePlan(ctx, id)
}

func (s *Service) SavePlanItem(ctx context.Context, planID, itemID, code, name, targetUnits string) (*PlanProgress, error) {
	item, err := s.savePlanItem(ctx, planID, itemID, code, name, targetUnits)
	if err != nil {
		return nil, err
	}
	return s.PlanProgress(ctx, item.PlanID)
}

func (s *Service) savePlanItem(ctx context.Context, planID, itemID, code, name, targetUnits string) (*PlanItem, error) {
	plan, err := s.planByID(ctx, planID)
	if err != nil {
		return nil, err
	}
	itemName, err := validateItemName(name)
	if err != nil {
		return nil, err
	}
	target, err := validateUnits(targetUnits, true)
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	if strings.TrimSpace(itemID) == "" {
		fundCode, err := validateFundCode(code)
		if err != nil {
			return nil, err
		}
		if existing, err := s.repo.GetPlanItemByCode(ctx, plan.ID, fundCode); err != nil {
			return nil, err
		} else if existing != nil {
			return nil, errors.New("该计划已有此基金代码")
		}
		item := &PlanItem{
			ID: newID("pli"), PlanID: plan.ID, Code: fundCode, Name: itemName,
			TargetUnits: target, CreatedAt: now, UpdatedAt: now,
		}
		if err := s.repo.UpsertPlanItem(ctx, item); err != nil {
			return nil, err
		}
		return item, nil
	}

	item, err := s.planItemByID(ctx, itemID)
	if err != nil {
		return nil, err
	}
	if item.PlanID != plan.ID {
		return nil, errors.New("该品种不属于这个计划")
	}
	if strings.TrimSpace(code) != "" {
		fundCode, err := validateFundCode(code)
		if err != nil {
			return nil, err
		}
		if fundCode != item.Code {
			return nil, errors.New("品种代码不能修改，请删除后重建")
		}
	}
	item.Name, item.TargetUnits, item.UpdatedAt = itemName, target, now
	if err := s.repo.UpsertPlanItem(ctx, item); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *Service) DeletePlanItem(ctx context.Context, itemID string) error {
	if _, err := s.planItemByID(ctx, itemID); err != nil {
		return err
	}
	return s.repo.DeletePlanItem(ctx, itemID)
}

func (s *Service) SetPlanUnits(ctx context.Context, itemID, units, note string) (*PlanProgress, error) {
	item, err := s.planItemByID(ctx, itemID)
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
	entry := &PlanUnitEntry{
		ID: newID("pue"), PlanItemID: item.ID, Units: value, Note: cleanNote, RecordedAt: s.now().UTC(),
	}
	if err := s.repo.InsertPlanUnitEntry(ctx, entry); err != nil {
		return nil, err
	}
	return s.PlanProgress(ctx, item.PlanID)
}

func (s *Service) LinkPlanHolding(ctx context.Context, itemID, accountID, units string) (*PlanProgress, error) {
	item, err := s.planItemByID(ctx, itemID)
	if err != nil {
		return nil, err
	}
	plan, err := s.planByID(ctx, item.PlanID)
	if err != nil {
		return nil, err
	}
	account, err := s.writableAccount(ctx, accountID, "关联持仓")
	if err != nil {
		return nil, err
	}
	if account.Type == AccountLiability {
		return nil, errors.New("负债账户不能关联品种")
	}
	snapshot, err := s.repo.LastConfirmedBefore(ctx, account.ID, "")
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		return nil, errors.New("该账户还没有已确认快照，无法关联持仓")
	}
	var holding *Item
	for i := range snapshot.Items {
		if snapshot.Items[i].Code == item.Code {
			holding = &snapshot.Items[i]
			break
		}
	}
	if holding == nil {
		return nil, fmt.Errorf("该账户最新快照里没有代码 %s 的持仓", item.Code)
	}
	existing, err := s.repo.GetPlanHoldingLink(ctx, account.ID, item.Code)
	if err != nil {
		return nil, err
	}
	if existing != nil && existing.PlanItemID != item.ID {
		return nil, errors.New("该外部持仓已关联到其他品种，请先解除原关联")
	}
	value := strings.TrimSpace(units)
	if value == "" {
		// Re-linking without units keeps the owner's confirmed amount; the
		// market-value suggestion is only for the first link.
		if existing != nil {
			value = existing.Units
		} else {
			value, _ = suggestUnits(holding.MarketValueCents, holding.CostCents, plan.UnitCents)
		}
	}
	value, err = validateUnits(value, true)
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	link := &PlanHoldingLink{
		ID: newID("phl"), PlanItemID: item.ID, AccountID: account.ID, Code: item.Code,
		Units: value, CreatedAt: now, UpdatedAt: now,
	}
	if existing != nil {
		link.ID, link.CreatedAt = existing.ID, existing.CreatedAt
	}
	if err := s.repo.UpsertPlanHoldingLink(ctx, link); err != nil {
		return nil, err
	}
	return s.PlanProgress(ctx, item.PlanID)
}

func (s *Service) SetPlanHoldingUnits(ctx context.Context, itemID, accountID, units string) (*PlanProgress, error) {
	item, err := s.planItemByID(ctx, itemID)
	if err != nil {
		return nil, err
	}
	value, err := validateUnits(units, true)
	if err != nil {
		return nil, err
	}
	link, err := s.repo.GetPlanHoldingLink(ctx, accountID, item.Code)
	if err != nil {
		return nil, err
	}
	if link == nil || link.PlanItemID != item.ID {
		return nil, errors.New("未找到这个外部持仓关联")
	}
	link.Units = value
	link.UpdatedAt = s.now().UTC()
	if err := s.repo.UpsertPlanHoldingLink(ctx, link); err != nil {
		return nil, err
	}
	return s.PlanProgress(ctx, item.PlanID)
}

func (s *Service) UnlinkPlanHolding(ctx context.Context, itemID, accountID string) error {
	item, err := s.planItemByID(ctx, itemID)
	if err != nil {
		return err
	}
	_, err = s.repo.DeletePlanHoldingLink(ctx, item.ID, accountID)
	return err
}

// SetPlanTargets upserts targets by fund code inside an existing plan. It
// never creates a plan and never deletes items that the caller omits.
func (s *Service) SetPlanTargets(ctx context.Context, in SetPlanTargetsInput) (*PlanProgress, error) {
	plan, err := s.ResolvePlan(ctx, in.PlanID, in.PlanName)
	if err != nil {
		return nil, err
	}
	// Validate every item before the first write so a bad entry does not leave
	// half of the submitted targets applied.
	items := make([]PlanTarget, len(in.Items))
	seen := make(map[string]bool, len(in.Items))
	for i, target := range in.Items {
		code, err := validateFundCode(target.Code)
		if err != nil {
			return nil, fmt.Errorf("items[%d]: %w", i, err)
		}
		name, err := validateItemName(target.Name)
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
		items[i] = PlanTarget{Code: code, Name: name, TargetUnits: units}
	}
	if strings.TrimSpace(in.BaseUnits) != "" || in.UnitCents != nil {
		if plan, err = s.updatePlan(ctx, plan.ID, PlanInput{
			Name: plan.Name, BaseUnits: in.BaseUnits, UnitCents: in.UnitCents,
		}); err != nil {
			return nil, err
		}
	}
	for i, target := range items {
		existing, err := s.repo.GetPlanItemByCode(ctx, plan.ID, target.Code)
		if err != nil {
			return nil, err
		}
		itemID := ""
		if existing != nil {
			itemID = existing.ID
		}
		if _, err := s.savePlanItem(ctx, plan.ID, itemID, target.Code, target.Name, target.TargetUnits); err != nil {
			return nil, fmt.Errorf("items[%d]: %w", i, err)
		}
	}
	return s.PlanProgress(ctx, plan.ID)
}
