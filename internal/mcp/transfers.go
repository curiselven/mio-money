package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/curiselven/mio-money/internal/domain"
)

// bindTransferReadTool is shared by the writable and migrated read-only
// servers.
func bindTransferReadTool(server *sdk.Server, svc *domain.Service) {
	sdk.AddTool(server, &sdk.Tool{
		Name:        "list_transfers",
		Description: "List recent internal transfers newest first. Each row has id, as_of, from_account_id, from_account_name, to_account_id, to_account_name, amount_cents (positive integer cents), note, status, from_snapshot_id, to_snapshot_id, created_at and undone_at when undone. status is derived from the two generated snapshots: pending (both pending), confirmed (both confirmed), undone (both undone), rejected (both rejected) or partial (the two sides differ). Optional limit defaults to 20 and is capped at 100.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in ListTransfersInput) (*sdk.CallToolResult, ListTransfersOutput, error) {
		list, err := svc.ListTransfers(ctx, in.Limit)
		if err != nil {
			return nil, ListTransfersOutput{}, err
		}
		return nil, ListTransfersOutput{Transfers: list}, nil
	})
}

func bindTransferTools(server *sdk.Server, svc *domain.Service) {
	bindTransferReadTool(server, svc)

	sdk.AddTool(server, &sdk.Tool{
		Name:        "create_transfer",
		Description: "Record one internal transfer between two different unarchived CNY accounts in a single atomic write. amount_cents is a positive integer in cents; as_of is YYYY-MM-DD and defaults to today; note is optional (at most 200 characters). Two snapshots are generated from each account's latest confirmed snapshot on or before as_of: the outgoing account balance decreases by amount_cents with transfer_cents = -amount_cents, and the incoming account balance increases by amount_cents with transfer_cents = +amount_cents, so net worth is unchanged. Outgoing deducts from cash_cents when present (fails if cash is insufficient) or proportionally from items without quantity (fails if any item carries a quantity). Incoming adds proportionally to items without quantity (tail difference balanced) or to cash_cents (fails for quantity-bearing holdings without cash). Both accounts need a confirmed snapshot on or before as_of; accounts with children or a loan plan are rejected. Both snapshots follow the confirmation switch: when confirmation is enabled they are pending and must be confirmed with confirm_snapshot (or on the desktop app if an anomaly rule is hit); otherwise they are confirmed immediately. Nothing is written when either side fails. Returns the transfer id, derived status, and both generated snapshots with transfer_cents.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in CreateTransferInput) (*sdk.CallToolResult, domain.Transfer, error) {
		transfer, err := svc.CreateTransfer(ctx, domain.CreateTransferInput{
			FromAccountID: in.FromAccountID,
			ToAccountID:   in.ToAccountID,
			AmountCents:   in.AmountCents,
			AsOf:          in.AsOf,
			Note:          in.Note,
		})
		if err != nil {
			return nil, domain.Transfer{}, err
		}
		return nil, *transfer, nil
	})

	sdk.AddTool(server, &sdk.Tool{
		Name:        "undo_transfer",
		Description: "Undo one internal transfer by transfer_id. Allowed only when both generated snapshots are confirmed and each is still the latest confirmed snapshot of its account; both snapshots become undone and undone_at is recorded, so get_history, explain_change and balances return to the pre-transfer state. Refuses when either side has a newer confirmed snapshot (for example a later same-day manual snapshot or a newer transfer from the same account), when the snapshots are pending or partial, or when the transfer is already undone.",
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in TransferIDInput) (*sdk.CallToolResult, domain.Transfer, error) {
		transfer, err := svc.UndoTransfer(ctx, in.TransferID)
		if err != nil {
			return nil, domain.Transfer{}, err
		}
		return nil, *transfer, nil
	})
}
