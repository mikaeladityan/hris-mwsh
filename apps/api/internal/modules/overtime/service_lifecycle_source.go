package overtime

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
)

// InboxKind is the kind of the overtime order in the shared queue (Antrean Persetujuan).
const InboxKind = "OVERTIME_ORDER"

// InboxSource implements approvalinbox.Source for the overtime orders (plan T56, flow §7). The queue of permohonan calls
// it through the interface only. internal/app registers it (T65).
type InboxSource struct {
	svc *Service
}

var _ approvalinbox.Source = (*InboxSource)(nil)

// NewInboxSource returns the queue source of the service.
func NewInboxSource(svc *Service) *InboxSource { return &InboxSource{svc: svc} }

// Kind names the kind of item.
func (*InboxSource) Kind() string { return InboxKind }

// ListWaiting returns the first limit orders after the cursor whose current step the caller can decide. The order is the
// queue order: SubmittedAt descending, then the ID. The company access list cuts the rows.
func (i *InboxSource) ListWaiting(ctx context.Context, d approvalinbox.DBTX, caller approvalinbox.Caller, after *approvalinbox.Position, limit int) ([]approvalinbox.Item, error) {
	params := store.ListWaitingForCallerParams{
		Now: pgTime(i.svc.now()), ScopeAll: caller.AllCompanies, CompanyIds: listOrEmpty(caller.CompanyIDs),
		CallerEmployeeID: pgText(caller.EmployeeID), CallerAccountID: caller.AccountID, PermissionKeys: listOrEmpty(caller.Permissions),
		PageLimit: int32(limit), //nolint:gosec // the queue refuses a limit above 1,000
	}
	if after != nil {
		params.AfterCreatedAt, params.AfterID = pgTime(after.SubmittedAt), pgText(after.ID)
	}
	rows, err := store.New(d).ListWaitingForCaller(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("overtime: list waiting: %w", err)
	}
	items := make([]approvalinbox.Item, len(rows))
	for n, r := range rows {
		items[n] = approvalinbox.Item{
			Kind: InboxKind, ID: r.ID, Reference: r.Reference, EmployeeID: r.EmployeeID, Title: titleOf(r.Reference),
			SubmittedAt: r.CreatedAt.Time, DueAt: timePtr(r.StepDueAt),
		}
	}
	return items, nil
}

// CountWaiting counts the rows that ListWaiting lists.
func (i *InboxSource) CountWaiting(ctx context.Context, d approvalinbox.DBTX, caller approvalinbox.Caller) (int, error) {
	n, err := store.New(d).CountWaitingForCaller(ctx, store.CountWaitingForCallerParams{
		Now: pgTime(i.svc.now()), ScopeAll: caller.AllCompanies, CompanyIds: listOrEmpty(caller.CompanyIDs),
		CallerEmployeeID: pgText(caller.EmployeeID), CallerAccountID: caller.AccountID, PermissionKeys: listOrEmpty(caller.Permissions),
	})
	if err != nil {
		return 0, fmt.Errorf("overtime: count waiting: %w", err)
	}
	return int(n), nil
}

// Get returns one order with the step that decides now. An order outside the company access list, an order with no step
// of the caller, and a missing order give the same 404 (S05).
func (i *InboxSource) Get(ctx context.Context, d approvalinbox.DBTX, caller approvalinbox.Caller, id string) (approvalinbox.Detail, error) {
	order, steps, err := i.svc.readForCaller(ctx, store.New(d), caller, id)
	if err != nil {
		return approvalinbox.Detail{}, err
	}
	detail := approvalinbox.Detail{
		Item: approvalinbox.Item{
			Kind: InboxKind, ID: order.ID, Reference: order.Reference, EmployeeID: order.EmployeeID, Title: titleOf(order.Reference),
			SubmittedAt: order.CreatedAt.Time,
		},
		Reason: order.Reason,
	}
	if order.CurrentStepOrder.Valid {
		detail.StepOrder = int(order.CurrentStepOrder.Int32)
		if row, ok := stepByOrder(steps, detail.StepOrder); ok {
			detail.Item.DueAt = timePtr(row.DueAt)
		}
	}
	return detail, nil
}

// Decide records one decision in the transaction of the queue handler.
func (i *InboxSource) Decide(ctx context.Context, tx approvalinbox.DBTX, caller approvalinbox.Caller, id string, in approvalinbox.Decision) error {
	return i.svc.decide(ctx, tx, caller, id, in)
}

func titleOf(reference string) string { return "Perintah lembur " + reference }

func timePtr(v pgtype.Timestamptz) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time
	return &t
}

// listOrEmpty returns an empty slice for nil, so the SQL array is never NULL.
func listOrEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// pgNote is a step note: empty text is NULL (overtime_order_steps_note_length_check).
func pgNote(note string) pgtype.Text { return pgText(note) }
