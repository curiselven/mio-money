package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/curiselven/mio-money/internal/billimport"
	"github.com/curiselven/mio-money/internal/domain"
)

func cashFlowQuery(in ListCashFlowsInput) domain.CashFlowQuery {
	return domain.CashFlowQuery{
		FromMonth: in.FromMonth, ToMonth: in.ToMonth, Member: in.Member,
		Direction: in.Direction, Category: in.Category,
	}
}

func cashFlowInputs(items []CashFlowInput) []domain.CashFlowInput {
	out := make([]domain.CashFlowInput, len(items))
	for i, item := range items {
		out[i] = domain.CashFlowInput{
			Month: item.Month, OccurredOn: item.OccurredOn, Member: item.Member,
			Direction: item.Direction, Category: item.Category,
			AmountCents: item.AmountCents, Note: item.Note,
		}
	}
	return out
}

// bindCashFlowReadTools is shared by the writable and migrated read-only
// servers. Every description states that internal transfers never count as
// income or expense, because an Agent reading only the tool list would
// otherwise fold them in.
func bindCashFlowReadTools(server *sdk.Server, svc *domain.Service) {
	sdk.AddTool(server, &sdk.Tool{
		Name:        "list_cash_flows",
		Description: "List family income, expense and internal transfer records, newest month first. Optional from_month/to_month (inclusive YYYY-MM), member, direction and category filters. Returns items plus totals: income_cents, expense_cents, net_cents (income - expense) and transfer_cents. Internal transfers are listed and totalled separately and never counted as income or expense.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in ListCashFlowsInput) (*sdk.CallToolResult, ListCashFlowsOutput, error) {
		list, err := svc.ListCashFlows(ctx, cashFlowQuery(in))
		if err != nil {
			return nil, ListCashFlowsOutput{}, err
		}
		return nil, ListCashFlowsOutput{Items: list.Items, Totals: list.Totals}, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "get_cash_flow_summary",
		Description: "Monthly cash flow summary for a range. group_by is month (default), member or category. Each group reports income_cents, expense_cents, net_cents (income - expense), transfer_cents, entries and the group key, plus grand totals for the whole range. Internal transfers are never counted as income, expense or net; they are reported in transfer_cents so money moved to a child's account is not mistaken for spending. Month groups sort ascending; member and category groups sort by income plus expense descending, so an Agent can answer 某月收入多少、支出多少、结余多少、钱花在哪 in one call.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in CashFlowSummaryInput) (*sdk.CallToolResult, domain.CashFlowSummary, error) {
		summary, err := svc.CashFlowSummary(ctx, domain.CashFlowQuery{
			FromMonth: in.FromMonth, ToMonth: in.ToMonth, Member: in.Member,
			Direction: in.Direction, Category: in.Category,
		}, in.GroupBy)
		if err != nil {
			return nil, domain.CashFlowSummary{}, err
		}
		return nil, *summary, nil
	})
}

func bindCashFlowTools(server *sdk.Server, svc *domain.Service) {
	bindCashFlowReadTools(server, svc)

	sdk.AddTool(server, &sdk.Tool{
		Name:        "submit_cash_flows",
		Description: "Write family income, expense and internal transfer records. Each item carries {month, occurred_on?, member, direction, category, amount_cents, note?}. month is YYYY-MM and required; occurred_on is optional and must fall inside month; member must match a registered family member; direction is income, expense or transfer; category is trimmed free text; amount_cents is a positive integer. The whole batch (at most 500 items) is validated before the first write, and a rejected item leaves nothing written. Use direction transfer for money moved between family members (for example to a child's account): summaries never count it as income or expense. Returns the created records with their ids.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in SubmitCashFlowsInput) (*sdk.CallToolResult, SubmitCashFlowsOutput, error) {
		created, err := svc.SubmitCashFlows(ctx, domain.SubmitCashFlowsInput{
			Source: in.Source, Items: cashFlowInputs(in.Items),
		})
		if err != nil {
			return nil, SubmitCashFlowsOutput{}, err
		}
		return nil, SubmitCashFlowsOutput{Created: created, Count: len(created)}, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "update_cash_flow",
		Description: "Replace the editable fields of one cash flow record. Validation matches submit_cash_flows. A missing id returns an explicit error.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in UpdateCashFlowInput) (*sdk.CallToolResult, domain.CashFlow, error) {
		updated, err := svc.UpdateCashFlow(ctx, in.ID, domain.CashFlowInput{
			Month: in.Month, OccurredOn: in.OccurredOn, Member: in.Member,
			Direction: in.Direction, Category: in.Category,
			AmountCents: in.AmountCents, Note: in.Note,
		})
		if err != nil {
			return nil, domain.CashFlow{}, err
		}
		return nil, *updated, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "delete_cash_flow",
		Description: "Delete one cash flow record by id. A missing id returns an explicit error.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in DeleteCashFlowInput) (*sdk.CallToolResult, DeleteCashFlowOutput, error) {
		if err := svc.DeleteCashFlow(ctx, in.ID); err != nil {
			return nil, DeleteCashFlowOutput{}, err
		}
		return nil, DeleteCashFlowOutput{ID: in.ID, Deleted: true}, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "import_cash_flow_csv",
		Description: "Import a local CSV bill exported by WeChat Pay, Alipay or a bank into family income/expense records (收支), using the same parsing and deduplication rules as the desktop 导入账单 dialog. path is an absolute local file path; member must already exist in family members (add members in the desktop 账户管理). source is optional (wechat, alipay or bank); omit it to auto-detect from the header. The server detects UTF-8 or falls back to GBK, normalizes dates to YYYY-MM-DD, maps 收/支 or 借贷标志 to income/expense, converts yuan amounts to integer cents, skips 不计收支/中性交易 rows plus Alipay 支出/收入 rows whose 交易状态 is 交易关闭 or 已关闭, and reports unparseable rows with reasons. dry_run=true parses and previews without writing; imported is then 0 and would_import is the number of rows that would be written. Repeated calls on the same file never duplicate rows: rows with an external order id dedupe on (external_id, direction, amount_cents), and rows without one dedupe on (occurred_on, amount_cents, direction, member, category, note). Only cash_flows is written. Returns source, source_label, path, member, dry_run, header_line, rows_total, imported, would_import (dry run only), skipped_duplicate, skipped_excluded, skipped_invalid, up to 5 invalid_examples {line, reason}, months (sorted YYYY-MM covered by parseable rows) and up to 5 sample rows.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in ImportCashFlowCSVInput) (*sdk.CallToolResult, billimport.ImportSummary, error) {
		summary, err := billimport.ImportFile(ctx, svc, billimport.ImportOptions{
			Path: in.Path, Member: in.Member, Source: in.Source, DryRun: in.DryRun,
		})
		if err != nil {
			return nil, billimport.ImportSummary{}, err
		}
		return nil, *summary, nil
	})
}
