package domain

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// TransferStatus is derived from the two snapshots a transfer generated. A
// transfer never stores its own copy, so confirm, reject and undo of either
// snapshot always show the same state.
type TransferStatus string

const (
	TransferPending   TransferStatus = "pending"
	TransferConfirmed TransferStatus = "confirmed"
	TransferUndone    TransferStatus = "undone"
	TransferRejected  TransferStatus = "rejected"
	TransferPartial   TransferStatus = "partial"
)

const (
	// MaxTransferCents caps one internal transfer at 10 billion yuan, matching
	// the cash flow limit and staying far below int64 overflow.
	MaxTransferCents = 1_000_000_000_000
	maxTransferNote  = 200
)

var (
	ErrTransferNotFound = errors.New("内部转账不存在")
	// ErrTransferConflict means the account's latest confirmed snapshot changed
	// between reading the base balance and writing the transfer.
	ErrTransferConflict = errors.New("内部转账基础快照已变化")
)

// TransferStatusFromSnapshots derives the transfer state from its two
// generated snapshots. Mixed states (one side confirmed and the other pending,
// rejected or undone) report partial so the pair is never mistaken for settled.
func TransferStatusFromSnapshots(from, to SnapshotStatus) TransferStatus {
	switch {
	case from == StatusConfirmed && to == StatusConfirmed:
		return TransferConfirmed
	case from == StatusPending && to == StatusPending:
		return TransferPending
	case from == StatusUndone && to == StatusUndone:
		return TransferUndone
	case from == StatusRejected && to == StatusRejected:
		return TransferRejected
	default:
		return TransferPartial
	}
}

// Transfer records one internal transfer and the two snapshots it generated.
// FromSnapshot and ToSnapshot are populated on create and undo; list returns
// the ids and account names only.
type Transfer struct {
	ID              string         `json:"id"`
	AsOf            string         `json:"as_of"`
	FromAccountID   string         `json:"from_account_id"`
	FromAccountName string         `json:"from_account_name,omitempty"`
	ToAccountID     string         `json:"to_account_id"`
	ToAccountName   string         `json:"to_account_name,omitempty"`
	AmountCents     int64          `json:"amount_cents"`
	Note            string         `json:"note,omitempty"`
	Status          TransferStatus `json:"status"`
	FromSnapshotID  string         `json:"from_snapshot_id"`
	ToSnapshotID    string         `json:"to_snapshot_id"`
	FromSnapshot    *Snapshot      `json:"from_snapshot,omitempty"`
	ToSnapshot      *Snapshot      `json:"to_snapshot,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
	UndoneAt        *time.Time     `json:"undone_at,omitempty"`
}

// CreateTransferInput is one internal transfer request. AsOf defaults to today
// and Note is optional.
type CreateTransferInput struct {
	FromAccountID string
	ToAccountID   string
	AmountCents   int64
	AsOf          string
	Note          string
}

// CreateTransfer writes both sides of one internal transfer in a single
// transaction. The outgoing snapshot lowers the balance and records
// -AmountCents; the incoming snapshot raises it and records +AmountCents, so
// net worth is unchanged. Both snapshots follow the database confirmation
// switch: confirmed immediately by default, pending when confirmation is on.
func (s *Service) CreateTransfer(ctx context.Context, in CreateTransferInput) (*Transfer, error) {
	return s.createTransfer(ctx, in, nil)
}

// createTransfer is shared by the MCP/desktop path and recurring plans. When
// run is non-nil the run row is written in the same transaction as the transfer
// and its two snapshots, so a crash cannot leave a transfer without its run.
func (s *Service) createTransfer(ctx context.Context, in CreateTransferInput, run *RecurringRun) (*Transfer, error) {
	if strings.TrimSpace(in.FromAccountID) == "" {
		return nil, errors.New("from_account_id is required")
	}
	if strings.TrimSpace(in.ToAccountID) == "" {
		return nil, errors.New("to_account_id is required")
	}
	if in.FromAccountID == in.ToAccountID {
		return nil, errors.New("转出账户和转入账户不能相同")
	}
	if in.AmountCents <= 0 {
		return nil, errors.New("转账金额必须为正数（整数分）")
	}
	if in.AmountCents > MaxTransferCents {
		return nil, fmt.Errorf("转账金额不能超过 %d（分）", int64(MaxTransferCents))
	}
	asOf := in.AsOf
	if asOf == "" {
		asOf = s.today()
	}
	if err := validDate(asOf); err != nil {
		return nil, fmt.Errorf("as_of: %w", err)
	}
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > maxTransferNote {
		return nil, fmt.Errorf("备注最多 %d 字", maxTransferNote)
	}
	from, err := s.transferAccount(ctx, in.FromAccountID, "转出", "记录内部转账")
	if err != nil {
		return nil, err
	}
	to, err := s.transferAccount(ctx, in.ToAccountID, "转入", "记录内部转账")
	if err != nil {
		return nil, err
	}
	fromBase, err := s.transferBase(ctx, from, asOf, "转出")
	if err != nil {
		return nil, err
	}
	toBase, err := s.transferBase(ctx, to, asOf, "转入")
	if err != nil {
		return nil, err
	}

	now := s.now().UTC()
	prefs, err := s.repo.Preferences(ctx)
	if err != nil {
		return nil, err
	}
	status, action := StatusPending, "submit"
	var confirmedAt *time.Time
	if !prefs.ConfirmLargeChanges {
		status, action = StatusConfirmed, "confirm_direct"
		confirmedAt = &now
	}
	transferID := newID("trf")
	fromNote := transferSourceNote("转出至", to.Name, note)
	toNote := transferSourceNote("来自", from.Name, note)
	fromSnap, err := outgoingTransferSnapshot(fromBase, from, asOf, in.AmountCents, fromNote, transferID, now, status, confirmedAt)
	if err != nil {
		return nil, err
	}
	toSnap, err := incomingTransferSnapshot(toBase, to, asOf, in.AmountCents, toNote, transferID, now, status, confirmedAt)
	if err != nil {
		return nil, err
	}
	if _, err := validateSnapshotItems(fromSnap.Items); err != nil {
		return nil, err
	}
	if _, err := validateSnapshotItems(toSnap.Items); err != nil {
		return nil, err
	}
	transfer := &Transfer{
		ID:              transferID,
		AsOf:            asOf,
		FromAccountID:   from.ID,
		FromAccountName: from.Name,
		ToAccountID:     to.ID,
		ToAccountName:   to.Name,
		AmountCents:     in.AmountCents,
		Note:            note,
		Status:          TransferStatusFromSnapshots(fromSnap.Status, toSnap.Status),
		FromSnapshotID:  fromSnap.ID,
		ToSnapshotID:    toSnap.ID,
		FromSnapshot:    fromSnap,
		ToSnapshot:      toSnap,
		CreatedAt:       now,
	}
	entries := []AuditEntry{
		{Action: action, AccountID: from.ID, SnapshotID: fromSnap.ID, Detail: "内部转账 " + transferID, CreatedAt: now},
		{Action: action, AccountID: to.ID, SnapshotID: toSnap.ID, Detail: "内部转账 " + transferID, CreatedAt: now},
	}
	if run != nil {
		run.TransferID = transfer.ID
		run.Status = RecurringRunStatus(transfer.Status)
		err = s.repo.InsertTransferWithRun(ctx, transfer, fromSnap, toSnap, fromBase.ID, toBase.ID, entries, run)
	} else {
		err = s.repo.InsertTransfer(ctx, transfer, fromSnap, toSnap, fromBase.ID, toBase.ID, entries)
	}
	if err != nil {
		if errors.Is(err, ErrTransferConflict) {
			return nil, fmt.Errorf("账户「%s」或「%s」的最新已确认快照在记录过程中发生变化，请重试: %w", from.Name, to.Name, err)
		}
		return nil, err
	}
	return transfer, nil
}

// transferAccount checks that an account can take a transfer snapshot: it must
// exist, be unarchived, have no child portfolios, be CNY and have no loan plan.
func (s *Service) transferAccount(ctx context.Context, id, direction, action string) (*Account, error) {
	account, err := s.writableAccount(ctx, id, action)
	if err != nil {
		return nil, err
	}
	children, err := s.repo.HasChildren(ctx, account.ID)
	if err != nil {
		return nil, err
	}
	if children {
		return nil, fmt.Errorf("账户「%s」下有组合，%s必须记在具体组合上", account.Name, direction)
	}
	currency := strings.ToUpper(strings.TrimSpace(account.Currency))
	if currency == "" {
		currency = "CNY"
	}
	if currency != "CNY" {
		return nil, fmt.Errorf("内部转账目前只支持 CNY 账户；%s账户「%s」的币种是 %s", direction, account.Name, account.Currency)
	}
	loan, err := s.repo.GetLoan(ctx, account.ID)
	if err != nil {
		return nil, err
	}
	history, err := s.repo.GetLoanHistory(ctx, account.ID)
	if err != nil {
		return nil, err
	}
	if loan != nil || history != nil {
		return nil, fmt.Errorf("账户「%s」有贷款计划，不支持内部转账；请用贷款页更新", account.Name)
	}
	return account, nil
}

// transferBase returns the latest confirmed snapshot on or before asOf and
// rejects dates earlier than the account's latest confirmed snapshot, where a
// backdated transfer could never become the current balance.
func (s *Service) transferBase(ctx context.Context, account *Account, asOf, direction string) (*Snapshot, error) {
	latest, err := s.repo.LastConfirmedBefore(ctx, account.ID, "")
	if err != nil {
		return nil, err
	}
	if latest != nil && asOf < latest.AsOf {
		return nil, fmt.Errorf("转账日期 %s 不能早于%s账户「%s」最近的已确认快照 %s", asOf, direction, account.Name, latest.AsOf)
	}
	base, err := s.repo.LastConfirmedBefore(ctx, account.ID, asOf)
	if err != nil {
		return nil, err
	}
	if base == nil {
		return nil, fmt.Errorf("%s账户「%s」在 %s 及之前没有已确认快照，无法记录内部转账；请先记录该账户余额", direction, account.Name, asOf)
	}
	return base, nil
}

func transferSourceNote(direction, counterpart, note string) string {
	text := "内部转账：" + direction + "「" + counterpart + "」"
	if note != "" {
		text += " · 备注：" + note
	}
	return text
}

func newTransferSnapshot(base *Snapshot, account *Account, asOf, sourceNote string, now time.Time, status SnapshotStatus, confirmedAt *time.Time) *Snapshot {
	return &Snapshot{
		ID:            newID("snp"),
		AccountID:     base.AccountID,
		AsOf:          asOf,
		Status:        status,
		Source:        SourceManual,
		SourceNote:    sourceNote,
		Currency:      "CNY",
		TransferCents: 0,
		CreatedAt:     now,
		ConfirmedAt:   confirmedAt,
	}
}

// outgoingTransferSnapshot lowers the base balance by amount. Cash is used when
// the base snapshot has a cash balance; otherwise quantity-less items are
// reduced in proportion to their market value. Holdings with quantities are
// refused because an internal transfer cannot know how many shares to sell.
func outgoingTransferSnapshot(base *Snapshot, account *Account, asOf string, amount int64, sourceNote, transferID string, now time.Time, status SnapshotStatus, confirmedAt *time.Time) (*Snapshot, error) {
	sn := newTransferSnapshot(base, account, asOf, sourceNote, now, status, confirmedAt)
	sn.TransferCents = -amount
	if base.CashCents != nil {
		if *base.CashCents < amount {
			return nil, fmt.Errorf("账户「%s」现金余额 %s 不足，无法转出 %s", account.Name, formatCents(*base.CashCents), formatCents(amount))
		}
		cash := *base.CashCents - amount
		sn.CashCents = &cash
		sn.Items = cloneItems(base.Items)
		return sn, nil
	}
	if len(base.Items) == 0 {
		return nil, fmt.Errorf("账户「%s」在 %s 及之前的已确认快照没有现金余额或持仓，无法转出", account.Name, base.AsOf)
	}
	for _, it := range base.Items {
		if strings.TrimSpace(it.Quantity) != "" {
			return nil, fmt.Errorf("账户「%s」持仓带份额，内部转账前需要先手动更新余额", account.Name)
		}
	}
	weights := make([]int64, len(base.Items))
	var total int64
	for i, it := range base.Items {
		if it.MarketValueCents < 0 {
			return nil, fmt.Errorf("账户「%s」的持仓「%s」市值为负数，无法按比例转出", account.Name, it.Name)
		}
		weights[i] = it.MarketValueCents
		total += it.MarketValueCents
	}
	if total < amount {
		return nil, fmt.Errorf("账户「%s」持仓市值 %s 不足，无法转出 %s", account.Name, formatCents(total), formatCents(amount))
	}
	parts := splitByWeight(amount, weights)
	items := cloneItems(base.Items)
	for i := range items {
		items[i].MarketValueCents -= parts[i]
	}
	sn.Items = items
	return sn, nil
}

// incomingTransferSnapshot raises the base balance by amount. Quantity-less
// items are increased proportionally, keeping their mix; otherwise cash is used
// (including zero). Quantity-bearing holdings without cash are refused because
// there is no share price to buy at.
func incomingTransferSnapshot(base *Snapshot, account *Account, asOf string, amount int64, sourceNote, transferID string, now time.Time, status SnapshotStatus, confirmedAt *time.Time) (*Snapshot, error) {
	sn := newTransferSnapshot(base, account, asOf, sourceNote, now, status, confirmedAt)
	sn.TransferCents = amount
	if len(base.Items) > 0 && itemsWithoutQuantity(base.Items) {
		weights := make([]int64, len(base.Items))
		var total int64
		for i, it := range base.Items {
			if it.MarketValueCents < 0 {
				return nil, fmt.Errorf("账户「%s」的持仓「%s」市值为负数，无法按比例转入", account.Name, it.Name)
			}
			weights[i] = it.MarketValueCents
			total += it.MarketValueCents
		}
		if total <= 0 {
			return nil, fmt.Errorf("账户「%s」持仓市值合计为 %s，无法按比例分配转入金额", account.Name, formatCents(total))
		}
		parts := splitByWeight(amount, weights)
		items := cloneItems(base.Items)
		for i := range items {
			items[i].MarketValueCents += parts[i]
		}
		sn.Items = items
		if base.CashCents != nil {
			cash := *base.CashCents
			sn.CashCents = &cash
		}
		return sn, nil
	}
	if base.CashCents != nil {
		cash := *base.CashCents + amount
		sn.CashCents = &cash
		sn.Items = cloneItems(base.Items)
		return sn, nil
	}
	if len(base.Items) == 0 {
		return nil, fmt.Errorf("账户「%s」在 %s 及之前的已确认快照没有现金余额或持仓，无法转入", account.Name, base.AsOf)
	}
	return nil, fmt.Errorf("账户「%s」持有带份额的基金/股票，转入需先手动更新余额快照", account.Name)
}

func itemsWithoutQuantity(items []Item) bool {
	for _, it := range items {
		if strings.TrimSpace(it.Quantity) != "" {
			return false
		}
	}
	return true
}

func cloneItems(items []Item) []Item {
	out := make([]Item, len(items))
	for i, it := range items {
		out[i] = it
		if it.CostCents != nil {
			value := *it.CostCents
			out[i].CostCents = &value
		}
	}
	return out
}

// splitByWeight divides amount across weights in proportion to each weight,
// using whole cents. Each part is floor or ceil of the exact share, and the
// leftover cents go to the largest fractional remainders (ties keep the
// earlier item), so parts always sum to amount and stay within [0, weight] when
// 0 <= amount <= sum(weights).
func splitByWeight(amount int64, weights []int64) []int64 {
	parts := make([]int64, len(weights))
	var total int64
	for _, w := range weights {
		total += w
	}
	if total <= 0 || amount <= 0 {
		return parts
	}
	rems := make([]*big.Rat, len(weights))
	var allocated int64
	for i, w := range weights {
		exact := new(big.Rat).SetFrac(new(big.Int).Mul(big.NewInt(amount), big.NewInt(w)), big.NewInt(total))
		floor := new(big.Int).Quo(exact.Num(), exact.Denom())
		parts[i] = floor.Int64()
		allocated += parts[i]
		rems[i] = new(big.Rat).Sub(exact, new(big.Rat).SetInt(floor))
	}
	order := make([]int, len(weights))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		return rems[order[a]].Cmp(rems[order[b]]) > 0
	})
	leftover := amount - allocated
	for _, i := range order {
		if leftover == 0 {
			break
		}
		if rems[i].Sign() > 0 {
			parts[i]++
			leftover--
		}
	}
	return parts
}

func formatCents(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s¥%d.%02d", sign, cents/100, cents%100)
}

// ListTransfers returns the most recent internal transfers newest first. limit
// defaults to 20 and is capped at 100.
func (s *Service) ListTransfers(ctx context.Context, limit int) ([]Transfer, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return s.repo.ListTransfers(ctx, limit)
}

// UndoTransfer undoes one internal transfer only when both generated snapshots
// are still confirmed and each is its account's latest confirmed snapshot. Both
// snapshots become undone and undone_at is recorded in one transaction.
func (s *Service) UndoTransfer(ctx context.Context, transferID string) (*Transfer, error) {
	return s.undoTransfer(ctx, transferID, "")
}

// undoTransfer is shared by undo_transfer and undo_recurring_run. When runID is
// non-empty the run row is marked undone in the same transaction.
func (s *Service) undoTransfer(ctx context.Context, transferID, runID string) (*Transfer, error) {
	transferID = strings.TrimSpace(transferID)
	if transferID == "" {
		return nil, errors.New("transfer_id is required")
	}
	transfer, err := s.repo.GetTransfer(ctx, transferID)
	if err != nil {
		return nil, err
	}
	fromSnap, err := s.repo.GetSnapshot(ctx, transfer.FromSnapshotID)
	if err != nil {
		return nil, err
	}
	toSnap, err := s.repo.GetSnapshot(ctx, transfer.ToSnapshotID)
	if err != nil {
		return nil, err
	}
	transfer.FromSnapshot = fromSnap
	transfer.ToSnapshot = toSnap
	if transfer.Status == TransferUndone {
		return nil, errors.New("该内部转账已撤销，不能重复撤销")
	}
	if fromSnap.Status != StatusConfirmed || toSnap.Status != StatusConfirmed {
		return nil, fmt.Errorf("该内部转账的两份快照必须都是已确认状态才能撤销（当前转出侧 %s，转入侧 %s）", fromSnap.Status, toSnap.Status)
	}
	fromLatest, err := s.repo.LastConfirmed(ctx, transfer.FromAccountID)
	if err != nil {
		return nil, err
	}
	if fromLatest == nil || fromLatest.ID != fromSnap.ID {
		return nil, newerSnapshotError("转出", transfer.FromAccountName, fromLatest)
	}
	toLatest, err := s.repo.LastConfirmed(ctx, transfer.ToAccountID)
	if err != nil {
		return nil, err
	}
	if toLatest == nil || toLatest.ID != toSnap.ID {
		return nil, newerSnapshotError("转入", transfer.ToAccountName, toLatest)
	}
	now := s.now().UTC()
	entries := []AuditEntry{
		{Action: "undo", AccountID: transfer.FromAccountID, SnapshotID: fromSnap.ID, Detail: "撤销内部转账 " + transfer.ID, CreatedAt: now},
		{Action: "undo", AccountID: transfer.ToAccountID, SnapshotID: toSnap.ID, Detail: "撤销内部转账 " + transfer.ID, CreatedAt: now},
	}
	ok, err := s.repo.UndoTransferWithRun(ctx, transfer.ID, transfer.FromAccountID, fromSnap.ID, transfer.ToAccountID, toSnap.ID, now, entries, runID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("这笔内部转账的状态刚刚发生变化，不能撤销；请刷新后重试")
	}
	transfer.Status = TransferUndone
	transfer.UndoneAt = &now
	fromSnap.Status = StatusUndone
	toSnap.Status = StatusUndone
	return transfer, nil
}

func newerSnapshotError(direction, accountName string, latest *Snapshot) error {
	detail := ""
	if latest != nil {
		detail = fmt.Sprintf("（最新为 %s）", latest.AsOf)
	}
	return fmt.Errorf("%s账户「%s」在这笔内部转账之后还有更新的已确认快照%s，不能撤销；请先撤销更新的快照", direction, accountName, detail)
}
