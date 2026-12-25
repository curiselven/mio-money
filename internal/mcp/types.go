package mcp

import "github.com/curiselven/mio-money/internal/domain"

type EmptyInput struct{}

type SubmitSnapshotInput struct {
	AccountID  string `json:"account_id" jsonschema:"account id"`
	AsOf       string `json:"as_of" jsonschema:"date the data refers to, YYYY-MM-DD"`
	Source     string `json:"source,omitempty" jsonschema:"screenshot, mcp, statement or manual; defaults to mcp"`
	SourceNote string `json:"source_note,omitempty" jsonschema:"where the data came from"`
	Currency   string `json:"currency,omitempty" jsonschema:"snapshot currency; defaults to the account currency"`
	CashCents  *int64 `json:"cash_cents,omitempty" jsonschema:"cash balance in integer cents; negative for liabilities"`
	// TransferCents is the external net amount moved into this account since
	// the account's previous snapshot: positive means money came in, negative
	// means money went out, 0 or omitted means no transfer was recorded.
	TransferCents int64         `json:"transfer_cents,omitempty" jsonschema:"optional signed integer cents moved into the account since its previous snapshot: positive = transfer in, negative = transfer out, 0 or omitted = no transfer recorded. Set it for deposits and withdrawals so the change is reported as a transfer instead of market movement."`
	Items         []domain.Item `json:"items" jsonschema:"positions; an empty list means the position is fully closed"`
}

type SnapshotIDInput struct {
	SnapshotID string `json:"snapshot_id" jsonschema:"snapshot id"`
}

type RejectSnapshotInput struct {
	SnapshotID string `json:"snapshot_id" jsonschema:"snapshot id"`
	Reason     string `json:"reason,omitempty" jsonschema:"why the snapshot is rejected"`
}

type AccountIDInput struct {
	AccountID string `json:"account_id" jsonschema:"account id"`
}

type OptionalAccountIDInput struct {
	AccountID string `json:"account_id,omitempty" jsonschema:"optional account id; omit for all accounts"`
}

type AsOfInput struct {
	ExcludeRealEstate bool   `json:"exclude_real_estate,omitempty" jsonschema:"omit flagged real estate and mortgages; default false"`
	AsOf              string `json:"as_of,omitempty" jsonschema:"optional YYYY-MM-DD; omit for latest"`
}

type HistoryInput struct {
	ExcludeRealEstate bool   `json:"exclude_real_estate,omitempty" jsonschema:"omit flagged real estate from net worth history; default false"`
	AccountID         string `json:"account_id,omitempty" jsonschema:"optional account id; omit for net worth history"`
	From              string `json:"from,omitempty" jsonschema:"optional start date YYYY-MM-DD"`
	To                string `json:"to,omitempty" jsonschema:"optional end date YYYY-MM-DD"`
}

type ListAccountsOutput struct {
	Accounts []domain.AccountSummary `json:"accounts"`
}

type HoldingsOutput struct {
	Holdings []domain.Holdings `json:"holdings"`
}

type PurposeProgressInput struct {
	PurposeID string `json:"purpose_id,omitempty" jsonschema:"optional purpose id; omit for all, or use unclassified"`
}

type PurposeProgressOutput struct {
	Purposes []domain.PurposeProgress `json:"purposes"`
}

type PurposeChangeIDInput struct {
	ChangeID string `json:"change_id"`
}

type RejectPurposeChangeInput struct {
	ChangeID string `json:"change_id"`
	Reason   string `json:"reason,omitempty"`
}

type PendingOutput struct {
	PurposeChanges []domain.PurposeChange `json:"purpose_changes"`
	Snapshots      []*domain.Snapshot     `json:"snapshots"`
}

type SetLoanTermsInput struct {
	AccountID            string          `json:"account_id" jsonschema:"liability account id"`
	AnchorDate           string          `json:"anchor_date" jsonschema:"start date of these terms, YYYY-MM-DD"`
	AnchorPrincipalCents int64           `json:"anchor_principal_cents" jsonschema:"remaining principal at anchor_date, integer cents, positive"`
	AnnualRate           string          `json:"annual_rate" jsonschema:"annual interest rate as a decimal string, e.g. \"3.10\" for 3.10%; 0-30"`
	Method               string          `json:"method" jsonschema:"equal_installment (等额本息), equal_principal (等额本金), or interest_only (先息后本)"`
	DayCount             domain.DayCount `json:"day_count,omitempty" jsonschema:"interest_only day-count basis: act_360 (default) or act_365"`
	PaymentDay           int             `json:"payment_day" jsonschema:"monthly payment day, 1-31, clamped to month end"`
	RemainingPeriods     int             `json:"remaining_periods" jsonschema:"number of payments remaining after anchor_date"`
}

type GetLoanInput struct {
	AccountID string `json:"account_id" jsonschema:"liability account id"`
	Schedule  bool   `json:"schedule,omitempty" jsonschema:"include every future payment"`
}

type LoanRateChangeInput struct {
	Date          string `json:"date" jsonschema:"effective date, YYYY-MM-DD; applies from the first payment after it"`
	AnnualRate    string `json:"annual_rate" jsonschema:"annual rate as a decimal string, e.g. \"3.20\"; 0-30"`
	PrincipalRule string `json:"principal_rule,omitempty" jsonschema:"equal installment principal in the transition period: new_schedule (default), fixed_payment or old_schedule"`
}

type LoanPrepaymentInput struct {
	Date        string `json:"date" jsonschema:"prepayment date, YYYY-MM-DD"`
	AmountCents int64  `json:"amount_cents" jsonschema:"principal reduction, integer cents"`
	Mode        string `json:"mode" jsonschema:"shorten_periods or reduce_payment"`
}

type SetLoanHistoryInput struct {
	AccountID              string                `json:"account_id" jsonschema:"liability account id"`
	OriginalPrincipalCents int64                 `json:"original_principal_cents" jsonschema:"original loan principal, integer cents"`
	DisbursementDate       string                `json:"disbursement_date,omitempty" jsonschema:"optional accrual start, YYYY-MM-DD; for interest_only defaults to one contractual month before first payment"`
	FirstPaymentDate       string                `json:"first_payment_date" jsonschema:"date of period 1; its day of month is the payment day"`
	TotalPeriods           int                   `json:"total_periods" jsonschema:"total contracted periods"`
	Method                 string                `json:"method" jsonschema:"equal_installment, equal_principal or interest_only"`
	DayCount               domain.DayCount       `json:"day_count,omitempty" jsonschema:"interest_only day-count basis: act_360 (default) or act_365"`
	InitialAnnualRate      string                `json:"initial_annual_rate" jsonschema:"initial annual rate as a decimal string, e.g. \"4.90\""`
	RateChanges            []LoanRateChangeInput `json:"rate_changes,omitempty" jsonschema:"rate changes, applied from the first payment strictly after each effective date"`
	Prepayments            []LoanPrepaymentInput `json:"prepayments,omitempty" jsonschema:"optional prepayments; unsupported for interest_only"`
}

type GetLoanHistoryInput struct {
	AccountID string `json:"account_id" jsonschema:"liability account id"`
	From      int    `json:"from,omitempty" jsonschema:"optional first period number (1-based)"`
	To        int    `json:"to,omitempty" jsonschema:"optional last period number (1-based)"`
	Schedule  bool   `json:"schedule,omitempty" jsonschema:"include every period; otherwise use from/to"`
}

type BankPeriodSampleInput struct {
	Date           string `json:"date" jsonschema:"bank repayment date, YYYY-MM-DD"`
	PaymentCents   int64  `json:"payment_cents" jsonschema:"amount actually deducted, integer cents"`
	PrincipalCents int64  `json:"principal_cents" jsonschema:"principal part, integer cents"`
	InterestCents  int64  `json:"interest_cents" jsonschema:"interest part, integer cents"`
	BalanceCents   *int64 `json:"balance_cents,omitempty" jsonschema:"optional remaining principal after this period, integer cents"`
}

type ReconcileLoanHistoryInput struct {
	AccountID string                  `json:"account_id" jsonschema:"liability account id"`
	Samples   []BankPeriodSampleInput `json:"samples" jsonschema:"bank statements to compare; use periods around rate changes"`
}

type PlanProgressInput struct {
	PlanID   string `json:"plan_id,omitempty" jsonschema:"optional plan account id; omit with plan_name to return every plan account"`
	PlanName string `json:"plan_name,omitempty" jsonschema:"optional exact plan account name"`
}

type PlanProgressOutput struct {
	Plans []domain.PlanProgress `json:"plans"`
}

type PlanTargetInput struct {
	Code        string `json:"code" jsonschema:"fund code; the plan item is matched by code"`
	Name        string `json:"name,omitempty" jsonschema:"fund name; may be empty to reuse the snapshot name"`
	TargetUnits string `json:"target_units" jsonschema:"E-大 target in 份, decimal string with at most two decimals"`
}

type SetPlanTargetsInput struct {
	PlanID    string            `json:"plan_id,omitempty" jsonschema:"plan account id; marking it as a 长赢 plan account if it is not one yet"`
	PlanName  string            `json:"plan_name,omitempty" jsonschema:"exact plan account name; ignored when plan_id is given"`
	BaseUnits *string           `json:"base_units,omitempty" jsonschema:"optional new base 份 count, e.g. 150; pass an empty string to clear it and leave the plan without a total limit"`
	UnitCents *int64            `json:"unit_cents,omitempty" jsonschema:"optional new CNY value of one 份 in integer cents, default 100000"`
	Items     []PlanTargetInput `json:"items,omitempty" jsonschema:"targets to upsert by fund code; items not listed keep their current target"`
}

type SetPlanUnitsInput struct {
	PlanID   string `json:"plan_id,omitempty" jsonschema:"plan account id"`
	PlanName string `json:"plan_name,omitempty" jsonschema:"exact plan account name; ignored when plan_id is given"`
	Code     string `json:"code" jsonschema:"fund code inside the plan account"`
	Units    string `json:"units" jsonschema:"manual 份 held inside 且慢 for this fund, decimal string with at most two decimals"`
	Note     string `json:"note,omitempty" jsonschema:"optional note stored with the current count"`
}

type SetFundCategoryInput struct {
	Code     string `json:"code" jsonschema:"fund code; the category is global across every plan account and external holding with this code"`
	Category int    `json:"category" jsonschema:"1 现金, 2 A 股, 3 境内债券, 4 海外新兴市场股票, 5 海外债券, 6 海外成熟市场股票, 7 原油, 8 黄金; 0 clears the classification so the fund shows as 未分类"`
}

type SetFundIndexInput struct {
	Code      string `json:"code" jsonschema:"fund code; the tracked index is global across every plan account with this code"`
	IndexName string `json:"index_name" jsonschema:"name of the index the fund tracks, e.g. 沪深300; an empty string clears it so the fund shows as 无指数"`
}

type SetIndexCodeInput struct {
	IndexName string `json:"index_name" jsonschema:"index name, e.g. 沪深300 or 恒生科技"`
	Code      string `json:"code" jsonschema:"display code for the index, e.g. 000300 or HSTECH; an empty string clears the mapping so the index shows no code"`
}

type LinkPlanHoldingInput struct {
	PlanID    string `json:"plan_id,omitempty" jsonschema:"plan account id; marking it as a 长赢 plan account if it is not one yet"`
	PlanName  string `json:"plan_name,omitempty" jsonschema:"exact plan account name; ignored when plan_id is given"`
	PlanCode  string `json:"plan_code,omitempty" jsonschema:"fund code inside the plan account; defaults to code; with plan_id it selects the exact link to add or remove"`
	AccountID string `json:"account_id" jsonschema:"external account whose latest confirmed snapshot holds this fund code"`
	Code      string `json:"code" jsonschema:"fund code in the external account"`
	Units     string `json:"units,omitempty" jsonschema:"owner-declared 份 for this plan fund; omit on the first link to use a cost or market-value suggestion, required once the holding is linked elsewhere"`
	Unlink    bool   `json:"unlink,omitempty" jsonschema:"remove only this plan fund's link instead of adding one"`
}

type IndexQuoteInput struct {
	IndexName      string   `json:"index_name" jsonschema:"index name matching plan_fund_indexes.index_name, e.g. 沪深300"`
	AsOf           string   `json:"as_of" jsonschema:"data date, YYYY-MM-DD"`
	Close          *float64 `json:"close,omitempty" jsonschema:"latest index point; omit when unavailable"`
	ChangePct      *float64 `json:"change_pct,omitempty" jsonschema:"daily change in percent, e.g. -0.17; omit when unavailable"`
	PETTM          *float64 `json:"pe_ttm,omitempty" jsonschema:"PE(TTM); omit for indices without valuation, such as bond or commodity indices"`
	PB             *float64 `json:"pb,omitempty" jsonschema:"PB; omit when unavailable"`
	PEPercentile3Y *float64 `json:"pe_percentile_3y,omitempty" jsonschema:"3-year PE historical percentile, 0-100; omit when unavailable"`
}

type SubmitIndexQuotesInput struct {
	Source string            `json:"source" jsonschema:"data source, e.g. 妙想（东方财富）"`
	Items  []IndexQuoteInput `json:"items" jsonschema:"quotes to upsert; each (index_name, as_of) replaces the stored row"`
}

type GetIndexQuotesInput struct {
	IndexName string `json:"index_name,omitempty" jsonschema:"optional index name; when given, returns that index's history ordered by as_of instead of the latest quote per index"`
}

type IndexQuotesOutput struct {
	Quotes []domain.IndexQuote `json:"quotes"`
}

type IndexDailyInput struct {
	IndexName string   `json:"index_name" jsonschema:"index name matching plan_fund_indexes.index_name, e.g. 沪深300"`
	TradeDate string   `json:"trade_date" jsonschema:"trade date, YYYY-MM-DD"`
	Close     *float64 `json:"close" jsonschema:"closing index point, non-negative"`
}

type SubmitIndexHistoryInput struct {
	Source string            `json:"source" jsonschema:"data source, e.g. 妙想（东方财富）"`
	Items  []IndexDailyInput `json:"items" jsonschema:"daily closes to upsert; each (index_name, trade_date) replaces the stored row"`
}

type SubmitIndexHistoryOutput struct {
	Written int `json:"written"`
}

type GetIndexHistoryInput struct {
	IndexName string `json:"index_name" jsonschema:"index name matching plan_fund_indexes.index_name, e.g. 沪深300"`
	From      string `json:"from,omitempty" jsonschema:"optional start trade date YYYY-MM-DD"`
	To        string `json:"to,omitempty" jsonschema:"optional end trade date YYYY-MM-DD"`
	Limit     int    `json:"limit,omitempty" jsonschema:"maximum rows to return, newest rows kept; default 500, max 2000"`
}

type IndexHistoryOutput struct {
	Rows []domain.IndexDaily `json:"rows"`
}

type CashFlowInput struct {
	Month       string `json:"month" jsonschema:"month this record belongs to, YYYY-MM, required"`
	OccurredOn  string `json:"occurred_on,omitempty" jsonschema:"optional actual date YYYY-MM-DD; must fall inside month"`
	Member      string `json:"member" jsonschema:"family member display name; must match a registered member"`
	Direction   string `json:"direction" jsonschema:"income, expense or transfer; transfer is an internal family transfer and never counts as income, expense or net"`
	Category    string `json:"category" jsonschema:"category free text, e.g. 工资, 生活, 教育, 内部转账; trimmed and required"`
	AmountCents int64  `json:"amount_cents" jsonschema:"amount in integer cents, positive"`
	Note        string `json:"note,omitempty" jsonschema:"optional note"`
}

type SubmitCashFlowsInput struct {
	Source string          `json:"source" jsonschema:"data source, e.g. 手动 or 银行流水"`
	Items  []CashFlowInput `json:"items" jsonschema:"records to write; the whole batch is validated before the first write, at most 500 items"`
}

type ImportCashFlowCSVInput struct {
	Path   string `json:"path" jsonschema:"absolute path of a local CSV bill file exported by WeChat Pay, Alipay or a bank"`
	Member string `json:"member" jsonschema:"family member display name; must already exist in family members"`
	Source string `json:"source,omitempty" jsonschema:"optional bill source: wechat, alipay or bank; omit to auto-detect from the header"`
	DryRun bool   `json:"dry_run,omitempty" jsonschema:"true parses and previews without writing; default false"`
}

// The filter fields are repeated instead of embedded: the MCP schema
// generator does not flatten embedded structs.
type ListCashFlowsInput struct {
	FromMonth string `json:"from_month,omitempty" jsonschema:"optional inclusive start month YYYY-MM"`
	ToMonth   string `json:"to_month,omitempty" jsonschema:"optional inclusive end month YYYY-MM"`
	Member    string `json:"member,omitempty" jsonschema:"optional family member display name"`
	Direction string `json:"direction,omitempty" jsonschema:"optional direction filter: income, expense or transfer"`
	Category  string `json:"category,omitempty" jsonschema:"optional exact category filter"`
}

type ListCashFlowsOutput struct {
	Items  []domain.CashFlow     `json:"items"`
	Totals domain.CashFlowTotals `json:"totals"`
}

type CashFlowSummaryInput struct {
	FromMonth string `json:"from_month,omitempty" jsonschema:"optional inclusive start month YYYY-MM"`
	ToMonth   string `json:"to_month,omitempty" jsonschema:"optional inclusive end month YYYY-MM"`
	Member    string `json:"member,omitempty" jsonschema:"optional family member display name"`
	Direction string `json:"direction,omitempty" jsonschema:"optional direction filter: income, expense or transfer"`
	Category  string `json:"category,omitempty" jsonschema:"optional exact category filter"`
	GroupBy   string `json:"group_by,omitempty" jsonschema:"month (default), member or category"`
}

type UpdateCashFlowInput struct {
	ID string `json:"id" jsonschema:"record id to update"`
	CashFlowInput
}

type DeleteCashFlowInput struct {
	ID string `json:"id" jsonschema:"record id to delete"`
}

type DeleteCashFlowOutput struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
}

type SubmitCashFlowsOutput struct {
	Created []domain.CashFlow `json:"created"`
	Count   int               `json:"count"`
}

type CreateTransferInput struct {
	FromAccountID string `json:"from_account_id" jsonschema:"outgoing account id"`
	ToAccountID   string `json:"to_account_id" jsonschema:"incoming account id; must differ from from_account_id"`
	AmountCents   int64  `json:"amount_cents" jsonschema:"transfer amount in positive integer cents"`
	AsOf          string `json:"as_of,omitempty" jsonschema:"date YYYY-MM-DD; defaults to today"`
	Note          string `json:"note,omitempty" jsonschema:"optional note, at most 200 characters"`
}

type ListTransfersInput struct {
	Limit int `json:"limit,omitempty" jsonschema:"maximum rows, newest first; default 20, capped at 100"`
}

type ListTransfersOutput struct {
	Transfers []domain.Transfer `json:"transfers"`
}

type TransferIDInput struct {
	TransferID string `json:"transfer_id" jsonschema:"transfer id to undo"`
}

type CreateRecurringPlanInput struct {
	Name          string `json:"name" jsonschema:"plan name, required"`
	Kind          string `json:"kind" jsonschema:"transfer (internal transfer from from_account_id to to_account_id) or deposit (single-account deposit into to_account_id)"`
	FromAccountID string `json:"from_account_id,omitempty" jsonschema:"outgoing account id; required for transfer, omit for deposit"`
	ToAccountID   string `json:"to_account_id" jsonschema:"incoming account id for transfer, or the credited account for deposit"`
	AmountCents   int64  `json:"amount_cents" jsonschema:"amount moved each month in positive integer cents"`
	DayOfMonth    int    `json:"day_of_month" jsonschema:"day of each month, 1-28"`
	StartMonth    string `json:"start_month,omitempty" jsonschema:"first month YYYY-MM; defaults to next month when omitted"`
	Note          string `json:"note,omitempty" jsonschema:"optional note, at most 200 characters"`
}

type UpdateRecurringPlanInput struct {
	PlanID      string  `json:"plan_id" jsonschema:"recurring plan id"`
	Name        *string `json:"name,omitempty" jsonschema:"new name; omit to keep the current one"`
	AmountCents *int64  `json:"amount_cents,omitempty" jsonschema:"new monthly amount in positive integer cents; omit to keep the current one"`
	DayOfMonth  *int    `json:"day_of_month,omitempty" jsonschema:"new day of month 1-28; omit to keep the current one"`
	StartMonth  *string `json:"start_month,omitempty" jsonschema:"new first month YYYY-MM; omit to keep the current one"`
	Note        *string `json:"note,omitempty" jsonschema:"new note, at most 200 characters; pass an empty string to clear it"`
	Active      *bool   `json:"active,omitempty" jsonschema:"true to enable future months, false to pause; omit to keep the current state"`
}

type PlanIDInput struct {
	PlanID string `json:"plan_id" jsonschema:"recurring plan id"`
}

type DeleteRecurringPlanOutput struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
}

type ListRecurringPlansOutput struct {
	Plans []domain.RecurringPlan `json:"plans"`
}

type ListRecurringRunsInput struct {
	PlanID string `json:"plan_id,omitempty" jsonschema:"optional recurring plan id; omit for every plan"`
	Limit  int    `json:"limit,omitempty" jsonschema:"maximum rows, newest month first; default 20, capped at 100"`
}

type ListRecurringRunsOutput struct {
	Runs []domain.RecurringRun `json:"runs"`
}

type RunIDInput struct {
	RunID string `json:"run_id" jsonschema:"recurring run id to undo"`
}

type SkipRecurringMonthInput struct {
	PlanID string `json:"plan_id" jsonschema:"recurring plan id"`
	Month  string `json:"month,omitempty" jsonschema:"month YYYY-MM to skip; defaults to the current month"`
}
