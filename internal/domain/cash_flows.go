package domain

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// ErrCashFlowNotFound reports a missing record on update or delete.
var ErrCashFlowNotFound = errors.New("收支记录不存在")

// CashFlowDirection is the economic meaning of one cash flow record.
// transfer is an internal family transfer (for example money sent to a child's
// account): it is stored and listed, but never counted as income, expense or
// net in any summary.
type CashFlowDirection string

const (
	CashFlowIncome   CashFlowDirection = "income"
	CashFlowExpense  CashFlowDirection = "expense"
	CashFlowTransfer CashFlowDirection = "transfer"
)

func (d CashFlowDirection) Valid() bool {
	switch d {
	case CashFlowIncome, CashFlowExpense, CashFlowTransfer:
		return true
	}
	return false
}

const (
	// MaxCashFlowBatch bounds one submit_cash_flows call. The whole batch is
	// validated before the first write.
	MaxCashFlowBatch = 500
	// MaxCashFlowCents caps one record at 10 billion yuan, far below int64
	// overflow even for a full batch.
	MaxCashFlowCents           = 1_000_000_000_000
	maxCashFlowCategoryRunes   = 40
	maxCashFlowNoteRunes       = 200
	maxCashFlowMemberRunes     = 30
	maxCashFlowExternalIDRunes = 160
)

var cashFlowMonthPattern = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// CashFlow is one income, expense or internal transfer record. month is the
// month it belongs to in the monthly summary; occurred_on is optional and is
// reserved for future single-transaction entry and CSV import. member holds the
// family member display name, matching accounts.owner and family_members.name.
type CashFlow struct {
	ID          string            `json:"id"`
	Month       string            `json:"month"`
	OccurredOn  string            `json:"occurred_on,omitempty"`
	Member      string            `json:"member"`
	Direction   CashFlowDirection `json:"direction"`
	Category    string            `json:"category"`
	AmountCents int64             `json:"amount_cents"`
	Note        string            `json:"note,omitempty"`
	Source      string            `json:"source"`
	ExternalID  string            `json:"external_id,omitempty"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

// CashFlowInput is one submitted record. Source and timestamps are set by the
// service. ExternalID is set by CSV bill import so a repeated import skips the
// same order; manual submissions leave it empty.
type CashFlowInput struct {
	Month       string `json:"month"`
	OccurredOn  string `json:"occurred_on,omitempty"`
	Member      string `json:"member"`
	Direction   string `json:"direction"`
	Category    string `json:"category"`
	AmountCents int64  `json:"amount_cents"`
	Note        string `json:"note,omitempty"`
	ExternalID  string `json:"external_id,omitempty"`
}

// CashFlowImportResult is the outcome of one import batch. Imported holds the
// rows actually written; Duplicates counts rows skipped because they matched an
// existing record or an earlier row in the same batch.
type CashFlowImportResult struct {
	Imported   []CashFlow `json:"imported"`
	Duplicates int        `json:"duplicates"`
}

// SubmitCashFlowsInput writes a batch of records from one source.
type SubmitCashFlowsInput struct {
	Source string          `json:"source"`
	Items  []CashFlowInput `json:"items"`
}

// CashFlowQuery filters the detail list and the summary. FromMonth and ToMonth
// are inclusive YYYY-MM bounds; an empty bound is open-ended. Member and
// Category are optional exact filters, Direction an optional enum filter.
type CashFlowQuery struct {
	FromMonth string
	ToMonth   string
	Member    string
	Direction string
	Category  string
}

// CashFlowTotals aggregates a set of records. TransferCents is the sum of
// internal transfers and is deliberately excluded from NetCents, which is
// income - expense.
type CashFlowTotals struct {
	IncomeCents   int64 `json:"income_cents"`
	ExpenseCents  int64 `json:"expense_cents"`
	NetCents      int64 `json:"net_cents"`
	TransferCents int64 `json:"transfer_cents"`
	Entries       int   `json:"entries"`
}

func (t *CashFlowTotals) add(row CashFlow) {
	switch row.Direction {
	case CashFlowIncome:
		t.IncomeCents += row.AmountCents
	case CashFlowExpense:
		t.ExpenseCents += row.AmountCents
	case CashFlowTransfer:
		t.TransferCents += row.AmountCents
	}
	t.Entries++
}

func (t CashFlowTotals) finish() CashFlowTotals {
	t.NetCents = t.IncomeCents - t.ExpenseCents
	return t
}

// CashFlowList is the detail list plus its totals.
type CashFlowList struct {
	Items  []CashFlow     `json:"items"`
	Totals CashFlowTotals `json:"totals"`
}

// CashFlowSummaryRow is one month, member or category inside a summary.
type CashFlowSummaryRow struct {
	Key string `json:"key"`
	CashFlowTotals
}

// CashFlowSummary answers 收入多少、支出多少、结余多少、钱花在哪 for a range.
type CashFlowSummary struct {
	GroupBy   string               `json:"group_by"`
	FromMonth string               `json:"from_month,omitempty"`
	ToMonth   string               `json:"to_month,omitempty"`
	Groups    []CashFlowSummaryRow `json:"groups"`
	Grand     CashFlowTotals       `json:"grand"`
}

const (
	CashFlowGroupMonth    = "month"
	CashFlowGroupMember   = "member"
	CashFlowGroupCategory = "category"
)

func validCashFlowMonth(value string) bool {
	return cashFlowMonthPattern.MatchString(value)
}

func validateCashFlowMonth(value string) (string, error) {
	month := strings.TrimSpace(value)
	if month == "" {
		return "", errors.New("month 不能为空，格式为 YYYY-MM")
	}
	if !validCashFlowMonth(month) {
		return "", fmt.Errorf("month %q 不是合法月份，格式为 YYYY-MM", month)
	}
	return month, nil
}

// validateCashFlowOccurredOn keeps a record's date inside its summary month so
// the monthly totals never disagree with the dated rows.
func validateCashFlowOccurredOn(value, month string) (string, error) {
	date := strings.TrimSpace(value)
	if date == "" {
		return "", nil
	}
	if err := validDate(date); err != nil {
		return "", err
	}
	if date[:7] != month {
		return "", fmt.Errorf("occurred_on %s 不在 %s 内", date, month)
	}
	return date, nil
}

func validateCashFlowText(field, value string, maxRunes int, required bool) (string, error) {
	text := strings.TrimSpace(value)
	if text == "" {
		if required {
			return "", fmt.Errorf("%s 不能为空", field)
		}
		return "", nil
	}
	if strings.ContainsRune(text, '\x00') || utf8.RuneCountInString(text) > maxRunes {
		return "", fmt.Errorf("%s 最多 %d 个字且不含无效字符", field, maxRunes)
	}
	return text, nil
}

// cashFlowMemberResolver accepts only a registered family member and returns
// the registry's canonical name, so a case-only difference never splits a
// member's records in two. One resolver serves a whole batch, so a 500-item
// submit reads the registry once.
func (s *Service) cashFlowMemberResolver(ctx context.Context) (func(string) (string, error), error) {
	members, err := s.repo.ListFamilyMembers(ctx)
	if err != nil {
		return nil, err
	}
	return func(value string) (string, error) {
		name, err := validateCashFlowText("member", value, maxCashFlowMemberRunes, true)
		if err != nil {
			return "", err
		}
		for _, member := range members {
			if strings.EqualFold(member.Name, name) {
				return member.Name, nil
			}
		}
		return "", fmt.Errorf("成员 %q 不存在，请先在账户管理里添加成员", name)
	}, nil
}

// ResolveCashFlowMember returns the registered family member name matching
// value, so callers can validate a member before an import preview with no
// rows to validate.
func (s *Service) ResolveCashFlowMember(ctx context.Context, value string) (string, error) {
	resolveMember, err := s.cashFlowMemberResolver(ctx)
	if err != nil {
		return "", err
	}
	return resolveMember(value)
}

// validateCashFlowInput turns one submitted record into a stored record.
// Timestamps and source are filled by the caller.
func validateCashFlowInput(in CashFlowInput, resolveMember func(string) (string, error)) (CashFlow, error) {
	month, err := validateCashFlowMonth(in.Month)
	if err != nil {
		return CashFlow{}, err
	}
	occurredOn, err := validateCashFlowOccurredOn(in.OccurredOn, month)
	if err != nil {
		return CashFlow{}, err
	}
	direction := CashFlowDirection(strings.TrimSpace(in.Direction))
	if !direction.Valid() {
		return CashFlow{}, fmt.Errorf("direction 须为 income、expense 或 transfer")
	}
	category, err := validateCashFlowText("category", in.Category, maxCashFlowCategoryRunes, true)
	if err != nil {
		return CashFlow{}, err
	}
	note, err := validateCashFlowText("note", in.Note, maxCashFlowNoteRunes, false)
	if err != nil {
		return CashFlow{}, err
	}
	if in.AmountCents <= 0 {
		return CashFlow{}, errors.New("amount_cents 须为正整数（分）")
	}
	if in.AmountCents > MaxCashFlowCents {
		return CashFlow{}, fmt.Errorf("amount_cents 不能超过 %d（分）", int64(MaxCashFlowCents))
	}
	member, err := resolveMember(in.Member)
	if err != nil {
		return CashFlow{}, err
	}
	externalID, err := validateCashFlowText("external_id", in.ExternalID, maxCashFlowExternalIDRunes, false)
	if err != nil {
		return CashFlow{}, err
	}
	return CashFlow{
		Month: month, OccurredOn: occurredOn, Member: member, Direction: direction,
		Category: category, AmountCents: in.AmountCents, Note: note, ExternalID: externalID,
	}, nil
}

// cashFlowExternalKey identifies an imported order. It combines the order id
// with direction and amount because a refund can share the original order
// number; a repeated import of the same file produces the same keys.
func cashFlowExternalKey(row CashFlow) string {
	return "id\x00" + row.ExternalID + "\x00" + string(row.Direction) + "\x00" + fmt.Sprint(row.AmountCents)
}

// cashFlowCompositeKey identifies a bank row without an order number by the
// exact fields the import would write.
func cashFlowCompositeKey(row CashFlow) string {
	return "row\x00" + row.OccurredOn + "\x00" + fmt.Sprint(row.AmountCents) + "\x00" +
		string(row.Direction) + "\x00" + strings.ToLower(row.Member) + "\x00" +
		row.Category + "\x00" + row.Note
}

func validateCashFlowSource(value string) (string, error) {
	return validateIndexSource(value)
}

// prepareCashFlowRows validates every item of a batch and fills the service
// owned fields. Both SubmitCashFlows and ImportCashFlows use it so a rejected
// item never leaves a partial batch.
func (s *Service) prepareCashFlowRows(ctx context.Context, in SubmitCashFlowsInput) ([]CashFlow, error) {
	source, err := validateCashFlowSource(in.Source)
	if err != nil {
		return nil, err
	}
	if len(in.Items) == 0 {
		return nil, errors.New("items 不能为空")
	}
	if len(in.Items) > MaxCashFlowBatch {
		return nil, fmt.Errorf("单批最多 %d 条记录", MaxCashFlowBatch)
	}
	return s.validateCashFlowRows(ctx, source, in.Items)
}

// validateCashFlowRows validates and fills rows without imposing the per-batch
// limit, so a whole bill file can be previewed at once.
func (s *Service) validateCashFlowRows(ctx context.Context, source string, items []CashFlowInput) ([]CashFlow, error) {
	resolveMember, err := s.cashFlowMemberResolver(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	rows := make([]CashFlow, len(items))
	for i, item := range items {
		row, err := validateCashFlowInput(item, resolveMember)
		if err != nil {
			return nil, fmt.Errorf("items[%d]: %w", i, err)
		}
		row.ID = newID("cf")
		row.Source = source
		row.CreatedAt = now
		row.UpdatedAt = now
		rows[i] = row
	}
	return rows, nil
}

// SubmitCashFlows validates the whole batch, then writes it in one
// transaction. A rejected item leaves nothing written.
func (s *Service) SubmitCashFlows(ctx context.Context, in SubmitCashFlowsInput) ([]CashFlow, error) {
	rows, err := s.prepareCashFlowRows(ctx, in)
	if err != nil {
		return nil, err
	}
	if err := s.repo.InsertCashFlows(ctx, rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// filterDuplicateCashFlows keeps the first occurrence of each row not already
// stored, using the same external order key and composite tuple as the desktop
// preview.
func (s *Service) filterDuplicateCashFlows(ctx context.Context, rows []CashFlow) ([]CashFlow, int, error) {
	existing, err := s.repo.ListCashFlows(ctx, CashFlowQuery{})
	if err != nil {
		return nil, 0, err
	}
	seenExternal := map[string]bool{}
	seenComposite := map[string]bool{}
	for _, row := range existing {
		if row.ExternalID != "" {
			seenExternal[cashFlowExternalKey(row)] = true
		}
		seenComposite[cashFlowCompositeKey(row)] = true
	}
	kept := make([]CashFlow, 0, len(rows))
	duplicates := 0
	for _, row := range rows {
		if row.ExternalID != "" {
			key := cashFlowExternalKey(row)
			if seenExternal[key] {
				duplicates++
				continue
			}
			seenExternal[key] = true
		} else {
			key := cashFlowCompositeKey(row)
			if seenComposite[key] {
				duplicates++
				continue
			}
			seenComposite[key] = true
		}
		kept = append(kept, row)
	}
	return kept, duplicates, nil
}

// ImportCashFlows validates a bill batch like SubmitCashFlows, then skips rows
// that already exist. Rows with an order id match on (external_id, direction,
// amount_cents); rows without one match on the full imported tuple. Skipped
// rows are counted, not written, so importing the same file twice writes
// nothing the second time.
func (s *Service) ImportCashFlows(ctx context.Context, in SubmitCashFlowsInput) (*CashFlowImportResult, error) {
	rows, err := s.prepareCashFlowRows(ctx, in)
	if err != nil {
		return nil, err
	}
	kept, duplicates, err := s.filterDuplicateCashFlows(ctx, rows)
	if err != nil {
		return nil, err
	}
	if len(kept) > 0 {
		if err := s.repo.InsertCashFlows(ctx, kept); err != nil {
			return nil, err
		}
	}
	return &CashFlowImportResult{Imported: kept, Duplicates: duplicates}, nil
}

// PreviewCashFlowImport validates and deduplicates a bill batch exactly like
// ImportCashFlows without writing anything. It accepts any number of items so
// a whole file can be previewed in one call.
func (s *Service) PreviewCashFlowImport(ctx context.Context, in SubmitCashFlowsInput) (*CashFlowImportResult, error) {
	source, err := validateCashFlowSource(in.Source)
	if err != nil {
		return nil, err
	}
	rows, err := s.validateCashFlowRows(ctx, source, in.Items)
	if err != nil {
		return nil, err
	}
	kept, duplicates, err := s.filterDuplicateCashFlows(ctx, rows)
	if err != nil {
		return nil, err
	}
	return &CashFlowImportResult{Imported: kept, Duplicates: duplicates}, nil
}

func validateCashFlowQuery(q CashFlowQuery) (CashFlowQuery, error) {
	if q.FromMonth != "" {
		month, err := validateCashFlowMonth(q.FromMonth)
		if err != nil {
			return q, fmt.Errorf("from_month: %w", err)
		}
		q.FromMonth = month
	}
	if q.ToMonth != "" {
		month, err := validateCashFlowMonth(q.ToMonth)
		if err != nil {
			return q, fmt.Errorf("to_month: %w", err)
		}
		q.ToMonth = month
	}
	if q.FromMonth != "" && q.ToMonth != "" && q.FromMonth > q.ToMonth {
		return q, errors.New("from_month 不能晚于 to_month")
	}
	q.Member = strings.TrimSpace(q.Member)
	q.Category = strings.TrimSpace(q.Category)
	q.Direction = strings.TrimSpace(q.Direction)
	if q.Direction != "" && !CashFlowDirection(q.Direction).Valid() {
		return q, errors.New("direction 须为 income、expense 或 transfer")
	}
	return q, nil
}

// ListCashFlows returns the filtered records newest month first, with totals
// that keep transfers separate from income and expense.
func (s *Service) ListCashFlows(ctx context.Context, q CashFlowQuery) (*CashFlowList, error) {
	query, err := validateCashFlowQuery(q)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.ListCashFlows(ctx, query)
	if err != nil {
		return nil, err
	}
	list := &CashFlowList{Items: rows}
	for _, row := range rows {
		list.Totals.add(row)
	}
	list.Totals = list.Totals.finish()
	return list, nil
}

// CashFlowSummary aggregates the filtered records by month (default), member or
// category. Months sort ascending for a readable trend; member and category
// groups sort by total income plus expense descending, so the biggest first.
func (s *Service) CashFlowSummary(ctx context.Context, q CashFlowQuery, groupBy string) (*CashFlowSummary, error) {
	query, err := validateCashFlowQuery(q)
	if err != nil {
		return nil, err
	}
	groupBy = strings.TrimSpace(groupBy)
	if groupBy == "" {
		groupBy = CashFlowGroupMonth
	}
	switch groupBy {
	case CashFlowGroupMonth, CashFlowGroupMember, CashFlowGroupCategory:
	default:
		return nil, errors.New("group_by 须为 month、member 或 category")
	}
	rows, err := s.repo.ListCashFlows(ctx, query)
	if err != nil {
		return nil, err
	}
	summary := &CashFlowSummary{GroupBy: groupBy, FromMonth: query.FromMonth, ToMonth: query.ToMonth, Groups: []CashFlowSummaryRow{}}
	totals := map[string]*CashFlowTotals{}
	order := []string{}
	for _, row := range rows {
		summary.Grand.add(row)
		key := row.Month
		switch groupBy {
		case CashFlowGroupMember:
			key = row.Member
		case CashFlowGroupCategory:
			key = row.Category
		}
		bucket, ok := totals[key]
		if !ok {
			bucket = &CashFlowTotals{}
			totals[key] = bucket
			order = append(order, key)
		}
		bucket.add(row)
	}
	summary.Grand = summary.Grand.finish()
	for _, key := range order {
		summary.Groups = append(summary.Groups, CashFlowSummaryRow{Key: key, CashFlowTotals: totals[key].finish()})
	}
	sort.SliceStable(summary.Groups, func(i, j int) bool {
		a, b := summary.Groups[i], summary.Groups[j]
		if groupBy == CashFlowGroupMonth {
			return a.Key < b.Key
		}
		weightA := a.IncomeCents + a.ExpenseCents
		weightB := b.IncomeCents + b.ExpenseCents
		if weightA != weightB {
			return weightA > weightB
		}
		return a.Key < b.Key
	})
	return summary, nil
}

// UpdateCashFlow applies the provided fields to an existing record and
// validates the merged result exactly like a new record.
func (s *Service) UpdateCashFlow(ctx context.Context, id string, in CashFlowInput) (*CashFlow, error) {
	current, err := s.repo.GetCashFlow(ctx, id)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, fmt.Errorf("收支记录 %q 不存在", id)
	}
	resolveMember, err := s.cashFlowMemberResolver(ctx)
	if err != nil {
		return nil, err
	}
	merged, err := validateCashFlowInput(in, resolveMember)
	if err != nil {
		return nil, err
	}
	merged.ID = current.ID
	merged.Source = current.Source
	merged.ExternalID = current.ExternalID
	merged.CreatedAt = current.CreatedAt
	merged.UpdatedAt = s.now().UTC()
	if err := s.repo.UpdateCashFlow(ctx, &merged); err != nil {
		return nil, err
	}
	return &merged, nil
}

// DeleteCashFlow removes one record and reports a missing id explicitly.
func (s *Service) DeleteCashFlow(ctx context.Context, id string) error {
	removed, err := s.repo.DeleteCashFlow(ctx, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	if !removed {
		return fmt.Errorf("收支记录 %q 不存在", id)
	}
	return nil
}
