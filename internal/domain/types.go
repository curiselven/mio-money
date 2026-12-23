package domain

import "time"

type AccountType string

const (
	AccountCash      AccountType = "cash"
	AccountFund      AccountType = "fund"
	AccountStock     AccountType = "stock"
	AccountMixed     AccountType = "mixed"
	AccountLiability AccountType = "liability"
	AccountOther     AccountType = "other"
)

func (t AccountType) Valid() bool {
	switch t {
	case AccountCash, AccountFund, AccountStock, AccountMixed, AccountLiability, AccountOther:
		return true
	}
	return false
}

const (
	ClassificationRealEstate = "real_estate"
	ClassificationCreditCard = "credit_card"
)

const (
	UpDownColorsRedUp   = "red_up"
	UpDownColorsGreenUp = "green_up"
)

func ValidUpDownColors(value string) bool {
	return value == UpDownColorsRedUp || value == UpDownColorsGreenUp
}

type Preferences struct {
	IncludeRealEstate   bool   `json:"include_real_estate"`
	ConfirmLargeChanges bool   `json:"confirm_large_changes"`
	UpDownColors        string `json:"up_down_colors"`
}

type Account struct {
	Classification  string      `json:"classification,omitempty"`
	InheritsPurpose bool        `json:"inherits_purpose,omitempty"`
	ID              string      `json:"id"`
	Name            string      `json:"name"`
	Platform        string      `json:"platform,omitempty"`
	Type            AccountType `json:"type"`
	Currency        string      `json:"currency"`
	Owner           string      `json:"owner,omitempty"`
	ParentID        string      `json:"parent_id,omitempty"`
	PurposeID       string      `json:"purpose_id"`
	Archived        bool        `json:"archived"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
}

type FamilyMember struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Position  int       `json:"position"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type SnapshotStatus string

const (
	StatusPending   SnapshotStatus = "pending"
	StatusConfirmed SnapshotStatus = "confirmed"
	StatusRejected  SnapshotStatus = "rejected"
	StatusUndone    SnapshotStatus = "undone"
)

// SnapshotOutcome reports whether Confirm or Reject changed the snapshot or
// found it already in the requested terminal state.
type SnapshotOutcome string

const (
	OutcomeConfirmed        SnapshotOutcome = "confirmed"
	OutcomeAlreadyConfirmed SnapshotOutcome = "already_confirmed"
	OutcomeRejected         SnapshotOutcome = "rejected"
	OutcomeAlreadyRejected  SnapshotOutcome = "already_rejected"
)

type Source string

const (
	SourceScreenshot  Source = "screenshot"
	SourceMCP         Source = "mcp"
	SourceStatement   Source = "statement"
	SourceManual      Source = "manual"
	SourceLoan        Source = "loan_schedule"
	SourceEfundImport Source = "efund_import"
)

func (s Source) Valid() bool {
	switch s {
	case SourceScreenshot, SourceMCP, SourceStatement, SourceManual, SourceLoan, SourceEfundImport:
		return true
	}
	return false
}

type Item struct {
	Name             string `json:"name"`
	Code             string `json:"code,omitempty"`
	Quantity         string `json:"quantity,omitempty"`
	MarketValueCents int64  `json:"market_value_cents"`
	CostCents        *int64 `json:"cost_cents,omitempty"`
	Note             string `json:"note,omitempty"`
}

type Snapshot struct {
	ID         string         `json:"id"`
	AccountID  string         `json:"account_id"`
	AsOf       string         `json:"as_of"`
	Status     SnapshotStatus `json:"status"`
	Source     Source         `json:"source"`
	SourceNote string         `json:"source_note,omitempty"`
	Currency   string         `json:"currency"`
	CashCents  *int64         `json:"cash_cents"`
	// TransferCents is the external net amount moved into this account since
	// its previous snapshot: positive means money came in, negative means money
	// went out, and 0 means no transfer was recorded. It is signed so the
	// history and change explanation can subtract it from the day's change.
	TransferCents int64      `json:"transfer_cents,omitempty"`
	Items         []Item     `json:"items"`
	CreatedAt     time.Time  `json:"created_at"`
	ConfirmedAt   *time.Time `json:"confirmed_at,omitempty"`
}

// SnapshotActionResult is returned by Confirm and Reject. The embedded
// Snapshot keeps every existing snapshot field at the top level of the JSON
// response, so older callers keep working.
type SnapshotActionResult struct {
	Snapshot
	Outcome SnapshotOutcome `json:"outcome"`
}

// TotalCents is cash plus the market value of every item.
func (s *Snapshot) TotalCents() int64 {
	var total int64
	if s.CashCents != nil {
		total += *s.CashCents
	}
	for _, it := range s.Items {
		total += it.MarketValueCents
	}
	return total
}

type AuditEntry struct {
	ID         int64     `json:"id"`
	Action     string    `json:"action"`
	AccountID  string    `json:"account_id"`
	SnapshotID string    `json:"snapshot_id"`
	Detail     string    `json:"detail,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}
