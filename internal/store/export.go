package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
)

// ExportFormat identifies the JSON document written by the desktop export.
const ExportFormat = "mio-money-export"

// ExportFormatVersion is bumped when the document shape changes.
const ExportFormatVersion = 14

// ExportDocument is a portable snapshot of the financial data. Content,
// preferences, pending change previews, tokens and the audit log are
// deliberately absent. 长赢 plan accounts include their targets, manual 份,
// external holding links, the stored index quotes and the index display codes.
type ExportDocument struct {
	Format             string                   `json:"format"`
	FormatVersion      int                      `json:"format_version"`
	ExportedAt         string                   `json:"exported_at"`
	SchemaVersion      int                      `json:"schema_version"`
	Accounts           []domain.Account         `json:"accounts"`
	FamilyMembers      []domain.FamilyMember    `json:"family_members"`
	Purposes           []domain.Purpose         `json:"purposes"`
	Snapshots          []domain.Snapshot        `json:"snapshots"`
	Loans              []domain.LoanTerms       `json:"loans"`
	LoanHistories      []domain.LoanHistory     `json:"loan_histories"`
	PlanAccounts       []domain.PlanAccount     `json:"plan_accounts"`
	PlanTargets        []domain.PlanTarget      `json:"plan_targets"`
	PlanUnits          []domain.PlanUnit        `json:"plan_units"`
	PlanHoldingLinks   []domain.PlanHoldingLink `json:"plan_holding_links"`
	PlanFundCategories []domain.FundCategory    `json:"plan_fund_categories"`
	PlanFundIndexes    []domain.FundIndex       `json:"plan_fund_indexes"`
	IndexQuotes        []domain.IndexQuote      `json:"index_quotes"`
	IndexCodes         []domain.IndexCode       `json:"index_codes"`
	CashFlows          []domain.CashFlow        `json:"cash_flows"`
	Transfers          []domain.Transfer        `json:"transfers"`
	RecurringPlans     []domain.RecurringPlan   `json:"recurring_plans"`
	RecurringPlanRuns  []domain.RecurringRun    `json:"recurring_plan_runs"`
}

// ExportData reads every exported table in one read transaction so the document
// is internally consistent. Archived accounts and snapshots of every status are
// included with their items.
func (s *Store) ExportData(ctx context.Context) (*ExportDocument, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	doc := &ExportDocument{
		Format:             ExportFormat,
		FormatVersion:      ExportFormatVersion,
		ExportedAt:         time.Now().UTC().Format(time.RFC3339),
		Accounts:           []domain.Account{},
		FamilyMembers:      []domain.FamilyMember{},
		Purposes:           []domain.Purpose{},
		Snapshots:          []domain.Snapshot{},
		Loans:              []domain.LoanTerms{},
		LoanHistories:      []domain.LoanHistory{},
		PlanAccounts:       []domain.PlanAccount{},
		PlanTargets:        []domain.PlanTarget{},
		PlanUnits:          []domain.PlanUnit{},
		PlanHoldingLinks:   []domain.PlanHoldingLink{},
		PlanFundCategories: []domain.FundCategory{},
		PlanFundIndexes:    []domain.FundIndex{},
		IndexQuotes:        []domain.IndexQuote{},
		IndexCodes:         []domain.IndexCode{},
		CashFlows:          []domain.CashFlow{},
		Transfers:          []domain.Transfer{},
		RecurringPlans:     []domain.RecurringPlan{},
		RecurringPlanRuns:  []domain.RecurringRun{},
	}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_version`).
		Scan(&doc.SchemaVersion); err != nil {
		return nil, err
	}

	rows, err := tx.QueryContext(ctx, selectAccount+` ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		account, err := scanAccount(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		doc.Accounts = append(doc.Accounts, *account)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = tx.QueryContext(ctx, selectFamilyMember+` ORDER BY position, created_at, id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		member, err := scanFamilyMember(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		doc.FamilyMembers = append(doc.FamilyMembers, *member)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = tx.QueryContext(ctx, `SELECT id, name, target_cents FROM purposes ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var purpose domain.Purpose
		if err := rows.Scan(&purpose.ID, &purpose.Name, &purpose.TargetCents); err != nil {
			rows.Close()
			return nil, err
		}
		doc.Purposes = append(doc.Purposes, purpose)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = tx.QueryContext(ctx, `SELECT `+snapshotColumnsFor(doc.SchemaVersion, "")+
		` FROM snapshots ORDER BY as_of, created_at, rowid`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		snapshot, err := scanSnapshot(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		doc.Snapshots = append(doc.Snapshots, *snapshot)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	items := map[string][]domain.Item{}
	rows, err = tx.QueryContext(ctx, `SELECT snapshot_id, name, code, quantity, market_value_cents, cost_cents, note
		FROM snapshot_items ORDER BY snapshot_id, position`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var snapshotID string
		var item domain.Item
		var cost sql.NullInt64
		if err := rows.Scan(&snapshotID, &item.Name, &item.Code, &item.Quantity,
			&item.MarketValueCents, &cost, &item.Note); err != nil {
			rows.Close()
			return nil, err
		}
		item.CostCents = centsOf(cost)
		items[snapshotID] = append(items[snapshotID], item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range doc.Snapshots {
		if snapshotItems := items[doc.Snapshots[i].ID]; snapshotItems != nil {
			doc.Snapshots[i].Items = snapshotItems
		}
	}

	rows, err = tx.QueryContext(ctx, `SELECT `+loanColumns+` FROM loans ORDER BY account_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		loan, err := scanLoan(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		doc.Loans = append(doc.Loans, *loan)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = tx.QueryContext(ctx, `SELECT `+loanHistoryColumns+` FROM loan_histories ORDER BY account_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		history, err := scanLoanHistory(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		doc.LoanHistories = append(doc.LoanHistories, *history)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = tx.QueryContext(ctx, selectPlanAccount+` ORDER BY created_at, account_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		plan, err := scanPlanAccount(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		doc.PlanAccounts = append(doc.PlanAccounts, *plan)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = tx.QueryContext(ctx, selectPlanTarget+` ORDER BY account_id, code`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		target, err := scanPlanTarget(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		doc.PlanTargets = append(doc.PlanTargets, *target)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = tx.QueryContext(ctx, selectPlanUnit+` ORDER BY account_id, code`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		unit, err := scanPlanUnit(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		doc.PlanUnits = append(doc.PlanUnits, *unit)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = tx.QueryContext(ctx, selectPlanHoldingLink+` ORDER BY plan_account_id, external_account_id, code, plan_code`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		link, err := scanPlanHoldingLink(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		doc.PlanHoldingLinks = append(doc.PlanHoldingLinks, *link)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = tx.QueryContext(ctx, selectFundCategory+` ORDER BY category, code`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		category, err := scanFundCategory(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		doc.PlanFundCategories = append(doc.PlanFundCategories, *category)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = tx.QueryContext(ctx, selectFundIndex+` ORDER BY index_name, code`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		index, err := scanFundIndex(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		doc.PlanFundIndexes = append(doc.PlanFundIndexes, *index)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = tx.QueryContext(ctx, selectIndexQuote+` ORDER BY index_name, as_of`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		quote, err := scanIndexQuote(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		doc.IndexQuotes = append(doc.IndexQuotes, *quote)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = tx.QueryContext(ctx, selectIndexCode+` ORDER BY index_name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var code domain.IndexCode
		if err := rows.Scan(&code.IndexName, &code.Code); err != nil {
			rows.Close()
			return nil, err
		}
		doc.IndexCodes = append(doc.IndexCodes, code)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = tx.QueryContext(ctx, selectCashFlow+` ORDER BY month, created_at, id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		flow, err := scanCashFlow(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		doc.CashFlows = append(doc.CashFlows, *flow)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	if doc.SchemaVersion >= TransfersSchemaVersion {
		rows, err = tx.QueryContext(ctx, `SELECT `+transferColumns+transferFrom+` ORDER BY t.created_at, t.id`)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			transfer, err := scanTransfer(rows)
			if err != nil {
				rows.Close()
				return nil, err
			}
			doc.Transfers = append(doc.Transfers, *transfer)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}

	if doc.SchemaVersion >= RecurringPlansSchemaVersion {
		rows, err = tx.QueryContext(ctx, `SELECT `+recurringPlanColumns+recurringPlanFrom+` ORDER BY p.created_at, p.id`)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			plan, err := scanRecurringPlan(rows)
			if err != nil {
				rows.Close()
				return nil, err
			}
			doc.RecurringPlans = append(doc.RecurringPlans, *plan)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()

		rows, err = tx.QueryContext(ctx, `SELECT `+recurringRunColumns+recurringRunFrom+` ORDER BY r.month, r.created_at, r.id`)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			run, err := scanRecurringRun(rows)
			if err != nil {
				rows.Close()
				return nil, err
			}
			doc.RecurringPlanRuns = append(doc.RecurringPlanRuns, *run)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return doc, nil
}
