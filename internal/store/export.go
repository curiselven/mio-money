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
const ExportFormatVersion = 2

// ExportDocument is a portable snapshot of the financial data. Content,
// preferences, pending change previews, tokens and the audit log are
// deliberately absent. Investment plans include their items, manual 份 history
// and external holding links.
type ExportDocument struct {
	Format           string                   `json:"format"`
	FormatVersion    int                      `json:"format_version"`
	ExportedAt       string                   `json:"exported_at"`
	SchemaVersion    int                      `json:"schema_version"`
	Accounts         []domain.Account         `json:"accounts"`
	Purposes         []domain.Purpose         `json:"purposes"`
	Snapshots        []domain.Snapshot        `json:"snapshots"`
	Loans            []domain.LoanTerms       `json:"loans"`
	LoanHistories    []domain.LoanHistory     `json:"loan_histories"`
	Plans            []domain.Plan            `json:"plans"`
	PlanItems        []domain.PlanItem        `json:"plan_items"`
	PlanUnitEntries  []domain.PlanUnitEntry   `json:"plan_unit_entries"`
	PlanHoldingLinks []domain.PlanHoldingLink `json:"plan_holding_links"`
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
		Format:           ExportFormat,
		FormatVersion:    ExportFormatVersion,
		ExportedAt:       time.Now().UTC().Format(time.RFC3339),
		Accounts:         []domain.Account{},
		Purposes:         []domain.Purpose{},
		Snapshots:        []domain.Snapshot{},
		Loans:            []domain.LoanTerms{},
		LoanHistories:    []domain.LoanHistory{},
		Plans:            []domain.Plan{},
		PlanItems:        []domain.PlanItem{},
		PlanUnitEntries:  []domain.PlanUnitEntry{},
		PlanHoldingLinks: []domain.PlanHoldingLink{},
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

	rows, err = tx.QueryContext(ctx, `SELECT id, account_id, as_of, status, source, source_note, currency,
		cash_cents, created_at, confirmed_at FROM snapshots ORDER BY as_of, created_at, rowid`)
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

	rows, err = tx.QueryContext(ctx, selectPlan+` ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		plan, err := scanPlan(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		doc.Plans = append(doc.Plans, *plan)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = tx.QueryContext(ctx, selectPlanItem+` ORDER BY plan_id, created_at, id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		item, err := scanPlanItem(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		doc.PlanItems = append(doc.PlanItems, *item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = tx.QueryContext(ctx, selectPlanUnitEntry+` ORDER BY plan_item_id, recorded_at, id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		entry, err := scanPlanUnitEntry(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		doc.PlanUnitEntries = append(doc.PlanUnitEntries, *entry)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = tx.QueryContext(ctx, selectPlanHoldingLink+` ORDER BY plan_item_id, account_id, code`)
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

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return doc, nil
}
