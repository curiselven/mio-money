package mcp

import (
	"context"
	"errors"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

// GrantClientRecorder attaches MCP clientInfo to the grant that authenticated
// the request. A read-only server passes its grant store; stdio passes nil.
type GrantClientRecorder interface {
	RecordGrantClient(ctx context.Context, grantID, name, version string) error
}

func NewServer(svc *domain.Service, st *store.Store) *sdk.Server {
	server := queryServer(svc, st)
	bindContentTools(server, st, true)
	bindPlanTools(server, svc)
	bindCashFlowTools(server, svc)
	bindTransferTools(server, svc)
	bindRecurringTools(server, svc)

	sdk.AddTool(server, &sdk.Tool{
		Name:        "submit_purpose_change",
		Description: "Submit a purpose creation, update, deletion or account assignment. By default it takes effect immediately (confirmed). When confirmation is enabled, show the pending preview to the user before confirming. Update replaces both name and target (omit target_cents to clear). Delete moves assigned accounts to unclassified.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in domain.PurposeChangeInput) (*sdk.CallToolResult, *domain.PurposeChange, error) {
		change, err := svc.SubmitPurposeChange(ctx, in)
		return nil, change, err
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "confirm_purpose_change",
		Description: "Apply a pending purpose change after the user confirms the preview. A stale preview must be discarded and resubmitted.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in PurposeChangeIDInput) (*sdk.CallToolResult, *domain.PurposeChange, error) {
		change, err := svc.ConfirmPurposeChange(ctx, in.ChangeID)
		return nil, change, err
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "reject_purpose_change",
		Description: "Discard a pending purpose change with an optional reason.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in RejectPurposeChangeInput) (*sdk.CallToolResult, *domain.PurposeChange, error) {
		change, err := svc.RejectPurposeChange(ctx, in.ChangeID, in.Reason)
		return nil, change, err
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "submit_snapshot",
		Description: "Submit a snapshot and return its status and diff. By default it is confirmed immediately. When confirmation is enabled it is pending: show the preview and confirm after user approval; anomalies require desktop review. Amounts are integer cents. quantity is a decimal string. Empty items means the position is fully closed. transfer_cents is optional and signed: positive means money was moved into this account since its previous snapshot, negative means money left it, 0 or omitted means no transfer was recorded. Record deposits and withdrawals there so get_history and explain_change report them as 转入/转出 instead of market movement.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in SubmitSnapshotInput) (*sdk.CallToolResult, domain.SubmitResult, error) {
		if in.Source == string(domain.SourceEfundImport) || in.Source == string(domain.SourceLoan) {
			return nil, domain.SubmitResult{}, errors.New("该来源不能通过 MCP submit_snapshot 写入")
		}
		cash := in.CashCents
		res, err := svc.Submit(ctx, domain.SubmitInput{
			AccountID:     in.AccountID,
			AsOf:          in.AsOf,
			Source:        domain.Source(in.Source),
			SourceNote:    in.SourceNote,
			Currency:      in.Currency,
			CashCents:     cash,
			TransferCents: in.TransferCents,
			Items:         in.Items,
		})
		if err != nil {
			return nil, domain.SubmitResult{}, err
		}
		return nil, *res, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "confirm_snapshot",
		Description: "Make a pending snapshot live. Repeating the call on an already confirmed snapshot succeeds with outcome already_confirmed. Refuses when an anomaly rule is hit (large total change, disappearing position, negative quantity/value, currency mismatch); the user must confirm on the desktop app.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in SnapshotIDInput) (*sdk.CallToolResult, domain.SnapshotActionResult, error) {
		snapshot, err := svc.Confirm(ctx, in.SnapshotID)
		if err != nil {
			return nil, domain.SnapshotActionResult{}, err
		}
		return nil, *snapshot, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "reject_snapshot",
		Description: "Discard a pending snapshot. Repeating the call on an already rejected snapshot succeeds with outcome already_rejected. The reason is stored in the audit log.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in RejectSnapshotInput) (*sdk.CallToolResult, domain.SnapshotActionResult, error) {
		snapshot, err := svc.Reject(ctx, in.SnapshotID, in.Reason)
		if err != nil {
			return nil, domain.SnapshotActionResult{}, err
		}
		return nil, *snapshot, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "undo_snapshot",
		Description: "Undo the most recently confirmed snapshot of an account. The snapshot becomes undone and the previous confirmed snapshot becomes current again.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in AccountIDInput) (*sdk.CallToolResult, domain.Snapshot, error) {
		snapshot, err := svc.Undo(ctx, in.AccountID)
		if err != nil {
			return nil, domain.Snapshot{}, err
		}
		return nil, *snapshot, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "upsert_account",
		Description: "Create an account (omit id) or update one by id. type is cash, fund, stock, mixed, liability or other. currency defaults to CNY. Liability balances are recorded as negative cash_cents in snapshots.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in domain.UpsertAccountInput) (*sdk.CallToolResult, domain.Account, error) {
		account, err := svc.UpsertAccount(ctx, in)
		if err != nil {
			return nil, domain.Account{}, err
		}
		return nil, *account, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "set_loan_terms",
		Description: "Set or reset the repayment terms of a liability account. For interest_only, interest accrues over actual calendar days using day_count and principal is due at maturity. Use the current remaining principal to model a rate change or prepayment. If anchor_date has no snapshot yet, a confirmed snapshot with cash_cents = -anchor_principal_cents (source loan_schedule) is written. Amounts are integer cents; annual_rate is a decimal string like \"3.10\".",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in SetLoanTermsInput) (*sdk.CallToolResult, domain.LoanTerms, error) {
		terms, err := svc.SetLoanTerms(ctx, domain.SetLoanTermsInput{
			AccountID:            in.AccountID,
			AnchorDate:           in.AnchorDate,
			AnchorPrincipalCents: in.AnchorPrincipalCents,
			AnnualRate:           in.AnnualRate,
			Method:               domain.LoanMethod(in.Method),
			DayCount:             in.DayCount,
			PaymentDay:           in.PaymentDay,
			RemainingPeriods:     in.RemainingPeriods,
		})
		if err != nil {
			return nil, domain.LoanTerms{}, err
		}
		return nil, *terms, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "set_loan_history",
		Description: "Replace the account's plan with a full-history plan replayed from period 1 like a bank: initial principal, optional disbursement date, first payment date, total periods, method, initial annual rate, rate changes and optional prepayments. For interest_only, day_count applies to every actual-day segment, principal is due at maturity and prepayments are unsupported. A rate change applies from the first payment strictly after its effective date. This removes any anchor-mode terms for the account; existing snapshots are kept.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in SetLoanHistoryInput) (*sdk.CallToolResult, domain.LoanHistory, error) {
		changes := make([]domain.LoanRateChange, len(in.RateChanges))
		for i, c := range in.RateChanges {
			changes[i] = domain.LoanRateChange{
				Date:          c.Date,
				AnnualRate:    c.AnnualRate,
				PrincipalRule: domain.PrincipalRule(c.PrincipalRule),
			}
		}
		prepayments := make([]domain.LoanPrepayment, len(in.Prepayments))
		for i, p := range in.Prepayments {
			prepayments[i] = domain.LoanPrepayment{Date: p.Date, AmountCents: p.AmountCents, Mode: domain.PrepaymentMode(p.Mode)}
		}
		history, err := svc.SetLoanHistory(ctx, domain.SetLoanHistoryInput{
			AccountID:              in.AccountID,
			OriginalPrincipalCents: in.OriginalPrincipalCents,
			DisbursementDate:       in.DisbursementDate,
			FirstPaymentDate:       in.FirstPaymentDate,
			TotalPeriods:           in.TotalPeriods,
			Method:                 domain.LoanMethod(in.Method),
			DayCount:               in.DayCount,
			InitialAnnualRate:      in.InitialAnnualRate,
			RateChanges:            changes,
			Prepayments:            prepayments,
		})
		if err != nil {
			return nil, domain.LoanHistory{}, err
		}
		return nil, *history, nil
	})

	return server
}

// NewReadOnlyServer exposes read tools over a read-only connection. plans is
// false for databases older than the investment-plan migration, where the
// plan tables do not exist yet; quotes is false before index_quotes exists;
// history is false before index_daily exists; cashFlows is false before
// cash_flows exists; transfers is false before the transfers table exists;
// recurring is false before recurring_plans exists.
func NewReadOnlyServer(svc *domain.Service, st *store.Store, recorder GrantClientRecorder, plans, quotes, history, cashFlows, transfers, recurring bool) *sdk.Server {
	server := queryServer(svc, recorder)
	bindContentTools(server, st, false)
	if plans {
		bindPlanReadTool(server, svc)
	}
	if quotes {
		bindIndexQuoteReadTool(server, svc)
	}
	if history {
		bindIndexHistoryReadTool(server, svc)
	}
	if cashFlows {
		bindCashFlowReadTools(server, svc)
	}
	if transfers {
		bindTransferReadTool(server, svc)
	}
	if recurring {
		bindRecurringReadTools(server, svc)
	}
	return server
}

func queryServer(svc *domain.Service, recorder GrantClientRecorder) *sdk.Server {
	server := sdk.NewServer(&sdk.Implementation{
		Name:    "mio-money",
		Version: "0.1.0",
	}, &sdk.ServerOptions{
		InitializedHandler: func(ctx context.Context, req *sdk.InitializedRequest) {
			grantID := GrantID(ctx)
			if recorder == nil || grantID == "" {
				return
			}
			var name, version string
			if info := req.ClientInfo(); info != nil {
				name, version = info.Name, info.Version
			}
			_ = recorder.RecordGrantClient(ctx, grantID, name, version)
		},
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "get_purpose_progress",
		Description: "Totals from the latest confirmed snapshot of each active non-liability account, grouped by purpose. total_cents and target_cents are CNY. Other currencies have separate totals. Percent is present only for configured targets.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in PurposeProgressInput) (*sdk.CallToolResult, PurposeProgressOutput, error) {
		rows, err := svc.PurposeProgress(ctx, in.PurposeID)
		return nil, PurposeProgressOutput{Purposes: rows}, err
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "list_accounts",
		Description: "List all accounts with the date of each account's latest confirmed snapshot.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, _ EmptyInput) (*sdk.CallToolResult, ListAccountsOutput, error) {
		accounts, err := svc.ListAccounts(ctx)
		if err != nil {
			return nil, ListAccountsOutput{}, err
		}
		return nil, ListAccountsOutput{Accounts: accounts}, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "get_data_health",
		Description: "Active accounts with their latest confirmed snapshot date, days since, and fresh/stale/missing status, plus pending snapshot and purpose-change counts. The default threshold is 14 days. Use it to decide what to collect next.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in DataHealthInput) (*sdk.CallToolResult, domain.DataHealth, error) {
		health, err := svc.DataHealth(ctx, in.StaleAfterDays, "")
		if err != nil {
			return nil, domain.DataHealth{}, err
		}
		return nil, *health, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "get_holdings",
		Description: "Current holdings from confirmed observations and scheduled loan balances, for one account or all accounts when account_id is omitted.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in OptionalAccountIDInput) (*sdk.CallToolResult, HoldingsOutput, error) {
		holdings, err := svc.Holdings(ctx, in.AccountID)
		if err != nil {
			return nil, HoldingsOutput{}, err
		}
		return nil, HoldingsOutput{Holdings: holdings}, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "get_net_worth",
		Description: "Net worth = assets - liabilities, grouped by account type and account. Includes real estate by default; set exclude_real_estate to omit marked accounts. Uses confirmed observations and scheduled loan balances at as_of (default current). Liability values are reported as positive liabilities_cents.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in AsOfInput) (*sdk.CallToolResult, domain.NetWorth, error) {
		nw, err := svc.NetWorthIncludingRealEstate(ctx, in.AsOf, !in.ExcludeRealEstate)
		if err != nil {
			return nil, domain.NetWorth{}, err
		}
		return nil, *nw, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "get_history",
		Description: "Time series of effective account values including scheduled loan balances. With account_id: that account's total per date. Without: net worth per date. from/to are optional YYYY-MM-DD bounds. Each point also reports onboarding_cents (value brought by accounts first observed on that date, excluding scheduled loan balances) and comparable_change_cents (value_cents minus the previous dated point minus onboarding_cents); comparable_change_cents is omitted on the first dated point.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in HistoryInput) (*sdk.CallToolResult, domain.History, error) {
		history, err := svc.HistoryIncludingRealEstate(ctx, in.AccountID, in.From, in.To, !in.ExcludeRealEstate)
		if err != nil {
			return nil, domain.History{}, err
		}
		return nil, *history, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "explain_change",
		Description: "Explain why net worth changed between two dates per account and holding. from is required (YYYY-MM-DD); to defaults to today and must not be earlier than from. Uses confirmed snapshots and scheduled loan balances. Accounts without a balance on from that first appear on to are flagged onboarded; their value is reported separately as onboarding_cents, and comparable_change_cents excludes it. For a holding with usable positive quantities in both snapshots, the quantity change is valued at the end price as estimated flow and the rest of the value change is the estimated price effect; otherwise estimates are omitted and the line is unpriced. Holdings only in the end snapshot are new; holdings only in the start snapshot are cleared.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in ExplainChangeInput) (*sdk.CallToolResult, domain.ChangeExplanation, error) {
		explanation, err := svc.ExplainChange(ctx, in.From, in.To, in.ExcludeRealEstate)
		if err != nil {
			return nil, domain.ChangeExplanation{}, err
		}
		return nil, *explanation, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "list_pending",
		Description: "List snapshots and purpose changes waiting for confirmation.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, _ EmptyInput) (*sdk.CallToolResult, PendingOutput, error) {
		pending, err := svc.Pending(ctx)
		if err != nil {
			return nil, PendingOutput{}, err
		}
		changes, err := svc.PendingPurposeChanges(ctx)
		return nil, PendingOutput{Snapshots: pending, PurposeChanges: changes}, err
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "get_loan",
		Description: "Repayment terms including day_count plus the computed state as of today: remaining balance, remaining periods, next payment (date, payment, principal, interest) and remaining total interest. Pass schedule:true for every future period.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in GetLoanInput) (*sdk.CallToolResult, domain.LoanView, error) {
		view, err := svc.Loan(ctx, in.AccountID, in.Schedule)
		if err != nil {
			return nil, domain.LoanView{}, err
		}
		return nil, *view, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "get_loan_history",
		Description: "Full-history plan including day_count and loan state as of today: paid periods, balance, next payment and remaining interest, plus the period detail. Pass from/to (1-based) for a slice or schedule:true for all periods.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in GetLoanHistoryInput) (*sdk.CallToolResult, domain.LoanHistoryView, error) {
		view, err := svc.LoanHistory(ctx, in.AccountID)
		if err != nil {
			return nil, domain.LoanHistoryView{}, err
		}
		if in.From > 0 || in.To > 0 {
			from := in.From
			if from < 1 {
				from = 1
			}
			to := in.To
			if to <= 0 || to > len(view.Periods) {
				to = len(view.Periods)
			}
			if from <= to {
				view.Periods = view.Periods[from-1 : to]
			} else {
				view.Periods = nil
			}
		} else if !in.Schedule {
			view.Periods = nil
		}
		return nil, *view, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "reconcile_loan_history",
		Description: "Read-only reconciliation: compare a full-history plan with bank samples (payment, principal, interest, optional balance) around rate changes, and suggest corrected rate-change dates and principal rules. Returns the suggested plan as applied_history; save it with set_loan_history after the user agrees. Samples can be read by an Agent from bank app screenshots.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in ReconcileLoanHistoryInput) (*sdk.CallToolResult, domain.ReconcileResult, error) {
		samples := make([]domain.BankPeriodSample, len(in.Samples))
		for i, sample := range in.Samples {
			samples[i] = domain.BankPeriodSample{
				Date:           sample.Date,
				PaymentCents:   sample.PaymentCents,
				PrincipalCents: sample.PrincipalCents,
				InterestCents:  sample.InterestCents,
				BalanceCents:   sample.BalanceCents,
			}
		}
		result, err := svc.ReconcileLoanHistory(ctx, in.AccountID, samples)
		if err != nil {
			return nil, domain.ReconcileResult{}, err
		}
		return nil, *result, nil
	})

	return server
}

// bindPlanReadTool is shared by the writable and migrated read-only servers.
func bindPlanReadTool(server *sdk.Server, svc *domain.Service) {
	sdk.AddTool(server, &sdk.Tool{
		Name:        "get_plan_progress",
		Description: "长赢 plan progress per plan account (an existing 且慢 holding account marked as a plan). Each fund reports its current snapshot quantity and market value, its category (category and category_name), its tracked index (index_name, empty means 无指数), the E-大 target 份, the owner's manually counted 且慢 份, externally linked 份 broken down by account, total and gap (target - total); funds are ordered by category 1→8 with 未分类 last, then by target 份 largest first, then total 份 largest first, then fund code. Each plan also carries index_groups, rolling all funds tracking the same index into one row with target, manually counted, external, total, gap, market value and completion; groups are ordered by target 份 largest first, then total 份 largest first, then index name, with 无指数 last. Categories and tracked indexes are global by fund code and can be changed with set_fund_category and set_fund_index. completion is omitted when the plan account has no base 份 limit. Manual 份 and links are stored outside snapshots; each link is keyed by external account + fund code + plan fund, so new snapshots never erase them. External 份 are read from each linked account's latest confirmed snapshot by fund code; a holding that disappeared is flagged and excluded.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in PlanProgressInput) (*sdk.CallToolResult, PlanProgressOutput, error) {
		if in.PlanID != "" || in.PlanName != "" {
			plan, err := svc.ResolvePlanAccount(ctx, in.PlanID, in.PlanName)
			if err != nil {
				return nil, PlanProgressOutput{}, err
			}
			progress, err := svc.PlanProgress(ctx, plan.AccountID)
			if err != nil {
				return nil, PlanProgressOutput{}, err
			}
			return nil, PlanProgressOutput{Plans: []domain.PlanProgress{*progress}}, nil
		}
		plans, err := svc.Plans(ctx)
		if err != nil {
			return nil, PlanProgressOutput{}, err
		}
		return nil, PlanProgressOutput{Plans: plans}, nil
	})
}

// bindIndexQuoteReadTool is shared by the writable and migrated read-only
// servers.
func bindIndexQuoteReadTool(server *sdk.Server, svc *domain.Service) {
	sdk.AddTool(server, &sdk.Tool{
		Name:        "get_index_quotes",
		Description: "Read stored index market data. Without index_name it returns the latest quote per index (point, daily change, PE(TTM), PB, 3-year PE percentile, source, as_of, fetched_at), metrics omitted when the index has none. With index_name it returns that index's rows ordered by as_of, so an Agent can see the accumulated history before writing today's quote.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in GetIndexQuotesInput) (*sdk.CallToolResult, IndexQuotesOutput, error) {
		quotes, err := svc.IndexQuotes(ctx, in.IndexName)
		if err != nil {
			return nil, IndexQuotesOutput{}, err
		}
		return nil, IndexQuotesOutput{Quotes: quotes}, nil
	})
}

// bindIndexHistoryReadTool is shared by the writable and migrated read-only
// servers.
func bindIndexHistoryReadTool(server *sdk.Server, svc *domain.Service) {
	sdk.AddTool(server, &sdk.Tool{
		Name:        "get_index_history",
		Description: "Read stored index daily closing points for one index, ordered by trade_date ascending. Optional from/to filter by trade date (YYYY-MM-DD). When more rows match than limit, the newest rows are kept; limit defaults to 500 and is capped at 2000. Use this to inspect the accumulated daily history before backfilling more days.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in GetIndexHistoryInput) (*sdk.CallToolResult, IndexHistoryOutput, error) {
		rows, err := svc.IndexHistory(ctx, domain.IndexHistoryQuery{
			IndexName: in.IndexName, From: in.From, To: in.To, Limit: in.Limit,
		})
		if err != nil {
			return nil, IndexHistoryOutput{}, err
		}
		return nil, IndexHistoryOutput{Rows: rows}, nil
	})
}

func bindPlanTools(server *sdk.Server, svc *domain.Service) {
	bindPlanReadTool(server, svc)
	bindIndexQuoteReadTool(server, svc)
	bindIndexHistoryReadTool(server, svc)

	sdk.AddTool(server, &sdk.Tool{
		Name:        "submit_index_history",
		Description: "Store historical daily closing points collected by an Agent for one or more indices, e.g. the last five years of 沪深300 closes used to compute drawdown, five-year range position and the low-point zone. items carry {index_name, trade_date, close}; close is required and non-negative, trade_date is YYYY-MM-DD. Each (index_name, trade_date) replaces the stored row, so re-running a backfill is idempotent. The whole batch is validated before the first write; duplicate pairs in one batch are rejected. Index names must match plan_fund_indexes.index_name. Returns the number of rows written.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in SubmitIndexHistoryInput) (*sdk.CallToolResult, SubmitIndexHistoryOutput, error) {
		items := make([]domain.IndexDailyInput, len(in.Items))
		for i, item := range in.Items {
			items[i] = domain.IndexDailyInput{
				IndexName: item.IndexName, TradeDate: item.TradeDate, Close: item.Close,
			}
		}
		written, err := svc.SubmitIndexHistory(ctx, domain.SubmitIndexHistoryInput{Source: in.Source, Items: items})
		if err != nil {
			return nil, SubmitIndexHistoryOutput{}, err
		}
		return nil, SubmitIndexHistoryOutput{Written: written}, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "submit_index_quotes",
		Description: "Store index market data collected by an Agent, e.g. 最新点位, 日涨跌, PE(TTM), PB and the 3-year PE historical percentile for 沪深300, 恒生科技 or 纳斯达克100. Each (index_name, as_of) replaces the stored row, so re-running the daily collector is idempotent. Metrics are optional: a bond, 原油 or 黄金 index may carry only close and change_pct, or nothing. pe_percentile_3y must be 0-100. Index names must match the strings in plan_fund_indexes; get_plan_progress reports them as index_name and index_groups. Returns the latest quote per index after the write.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in SubmitIndexQuotesInput) (*sdk.CallToolResult, IndexQuotesOutput, error) {
		items := make([]domain.IndexQuoteInput, len(in.Items))
		for i, item := range in.Items {
			items[i] = domain.IndexQuoteInput{
				IndexName: item.IndexName, AsOf: item.AsOf, Close: item.Close,
				ChangePct: item.ChangePct, PETTM: item.PETTM, PB: item.PB,
				PEPercentile3Y: item.PEPercentile3Y,
			}
		}
		quotes, err := svc.SubmitIndexQuotes(ctx, domain.SubmitIndexQuotesInput{Source: in.Source, Items: items})
		if err != nil {
			return nil, IndexQuotesOutput{}, err
		}
		return nil, IndexQuotesOutput{Quotes: quotes}, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "set_plan_targets",
		Description: "Upsert E-大 target 份 for an existing account marked as a 长赢 plan, matching funds by code. If the account is not marked yet, this call marks it. It never deletes funds: unlisted codes keep their current target. base_units is optional; pass an empty string to clear the account's total 份 limit. amounts use integer cents; 份 are decimal strings with at most two decimals. Link external holdings in the desktop app or with link_plan_holding.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in SetPlanTargetsInput) (*sdk.CallToolResult, domain.PlanProgress, error) {
		targets := make([]domain.PlanTarget, len(in.Items))
		for i, target := range in.Items {
			targets[i] = domain.PlanTarget{Code: target.Code, Name: target.Name, TargetUnits: target.TargetUnits}
		}
		progress, err := svc.SetPlanTargets(ctx, domain.SetPlanTargetsInput{
			PlanID: in.PlanID, PlanName: in.PlanName, BaseUnits: in.BaseUnits,
			UnitCents: in.UnitCents, Items: targets,
		})
		if err != nil {
			return nil, domain.PlanProgress{}, err
		}
		return nil, *progress, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "set_plan_units",
		Description: "Record the owner's manually counted 份 held inside 且慢 for one fund in a 长赢 plan account. The row is keyed by account + fund code and is separate from snapshots, so the nightly snapshot does not overwrite it. Linked external holdings are added on top for the total.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in SetPlanUnitsInput) (*sdk.CallToolResult, domain.PlanProgress, error) {
		plan, err := svc.EnsurePlanAccount(ctx, in.PlanID, in.PlanName)
		if err != nil {
			return nil, domain.PlanProgress{}, err
		}
		progress, err := svc.SetPlanUnits(ctx, plan.AccountID, in.Code, in.Units, in.Note)
		if err != nil {
			return nil, domain.PlanProgress{}, err
		}
		return nil, *progress, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "link_plan_holding",
		Description: "Link or unlink part of one external account holding, matched by account + fund code, to a fund in a 长赢 plan account. A holding can be split across several plan funds, each with its own units; call again with another plan to add a row, but repeating the exact same plan fund is rejected. units is the owner-declared 份 for that plan fund; it is required when the holding is already linked elsewhere, and omitted on the first link to use a cost or market-value suggestion. Every external entry in the returned plan carries linked_total_units, the sum across all of that holding's links. A link whose holding disappeared from the latest confirmed snapshot is flagged and excluded from totals.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in LinkPlanHoldingInput) (*sdk.CallToolResult, domain.PlanProgress, error) {
		plan, err := svc.EnsurePlanAccount(ctx, in.PlanID, in.PlanName)
		if err != nil {
			return nil, domain.PlanProgress{}, err
		}
		if in.Unlink {
			progress, err := svc.UnlinkPlanHolding(ctx, in.AccountID, in.Code, plan.AccountID, in.PlanCode)
			if err != nil {
				return nil, domain.PlanProgress{}, err
			}
			return nil, *progress, nil
		}
		progress, err := svc.LinkPlanHolding(ctx, in.AccountID, in.Code, plan.AccountID, in.PlanCode, in.Units)
		if err != nil {
			return nil, domain.PlanProgress{}, err
		}
		return nil, *progress, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "set_fund_category",
		Description: "Assign a global category to a fund code. Categories are 1 现金, 2 A 股, 3 境内债券, 4 海外新兴市场股票, 5 海外债券, 6 海外成熟市场股票, 7 原油, 8 黄金; 0 clears the classification so the fund shows as 未分类. The category is shared by every plan account and external holding with that code, and get_plan_progress orders funds by category then target 份 descending.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in SetFundCategoryInput) (*sdk.CallToolResult, domain.FundCategory, error) {
		saved, err := svc.SetFundCategory(ctx, in.Code, in.Category)
		if err != nil {
			return nil, domain.FundCategory{}, err
		}
		return nil, *saved, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "set_fund_index",
		Description: "Assign the global index a fund code tracks, e.g. 沪深300 or 中证500. An empty index_name clears it so the fund shows as 无指数 (active funds, money market, active bonds). The index is shared by every plan account with that code and get_plan_progress rolls funds tracking the same index into index_groups.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in SetFundIndexInput) (*sdk.CallToolResult, domain.FundIndex, error) {
		saved, err := svc.SetFundIndex(ctx, in.Code, in.IndexName)
		if err != nil {
			return nil, domain.FundIndex{}, err
		}
		return nil, *saved, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "set_index_code",
		Description: "Set or clear the display code of an index shown beside its name on the desktop 指数 page, e.g. 沪深300 → 000300 or 恒生科技 → HSTECH. The mapping is global by index name and has no foreign key to quotes or daily history. An empty code deletes the mapping so the index shows no code (bonds, 原油 and 黄金 are left blank until registered). Returns the saved index_name and code, or an empty code after clearing.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in SetIndexCodeInput) (*sdk.CallToolResult, domain.IndexCode, error) {
		saved, err := svc.SetIndexCode(ctx, in.IndexName, in.Code)
		if err != nil {
			return nil, domain.IndexCode{}, err
		}
		return nil, *saved, nil
	})
}
