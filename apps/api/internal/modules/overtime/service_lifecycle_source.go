package overtime

import (
	"context"
	"encoding/json"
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
	q := store.New(d)
	order, steps, err := i.svc.readForCaller(ctx, q, caller, id)
	if err != nil {
		return approvalinbox.Detail{}, err
	}
	view, err := q.GetOrderView(ctx, id)
	if err != nil {
		return approvalinbox.Detail{}, fmt.Errorf("overtime: read order view: %w", err)
	}
	stepViews, err := q.ListStepViews(ctx, []string{id})
	if err != nil {
		return approvalinbox.Detail{}, fmt.Errorf("overtime: read step views: %w", err)
	}
	zones, err := zonesWith(ctx, q, []zonePair{{view.EmployeeID, view.WorkDate.Time}})
	if err != nil {
		return approvalinbox.Detail{}, err
	}
	detail := approvalinbox.Detail{
		Item: approvalinbox.Item{
			Kind: InboxKind, ID: order.ID, Reference: order.Reference, EmployeeID: order.EmployeeID, Title: titleOf(order.Reference),
			SubmittedAt: order.CreatedAt.Time,
		},
		Reason: order.Reason,
		Order: &approvalinbox.OrderFields{
			EmployeeName: view.EmployeeName, CreatedByName: view.CreatedByName, Status: view.Status, DayType: view.DayType,
			Compensation: view.Compensation, TimeZone: zones.of(view.EmployeeID, view.WorkDate.Time),
			WindowStart: view.WindowStart.Time, WindowEnd: view.WindowEnd.Time, Steps: orderSteps(stepViews),
			CanDecide: i.svc.callerCanDecide(order, steps, caller),
		},
	}
	if order.CurrentStepOrder.Valid {
		detail.StepOrder = int(order.CurrentStepOrder.Int32)
		current := detail.StepOrder
		detail.Order.CurrentStepOrder = &current
		if row, ok := stepByOrder(steps, detail.StepOrder); ok {
			detail.Item.DueAt = timePtr(row.DueAt)
		}
	}
	return detail, nil
}

// callerCanDecide is true when the caller may decide the current step now: the order waits, its window has not started,
// the caller is not the creator, and the caller owns the step (S10, S14). Decide applies the same rules.
func (s *Service) callerCanDecide(order store.OvertimeOrder, steps []store.OvertimeOrderStep, caller approvalinbox.Caller) bool {
	if order.Status != statusPending || !order.CurrentStepOrder.Valid || !order.WindowStart.Time.After(s.now()) || isCreator(order, caller) {
		return false
	}
	step, ok := stepByOrder(steps, int(order.CurrentStepOrder.Int32))
	return ok && mayDecideStep(step, caller.EmployeeID, caller.Permissions)
}

// orderSteps maps the step views to the port type. The due time is set only for the step that waits.
func orderSteps(rows []store.ListStepViewsRow) []approvalinbox.OrderStep {
	out := make([]approvalinbox.OrderStep, 0, len(rows))
	for _, r := range rows {
		step := approvalinbox.OrderStep{
			StepOrder: int(r.StepOrder), ApproverKind: r.ApproverKind, ApproverName: firstName(r.StoredApproverName, r.DeciderName),
			Status: r.Status, DecidedAt: timePtr(r.DecidedAt), Note: textPtr(r.Note),
		}
		if r.Status == "PENDING" {
			step.DueAt = timePtr(r.DueAt)
		}
		out = append(out, step)
	}
	return out
}

// Decide records one decision in the transaction of the queue handler and returns the order as the caller read it right
// after the decision. The first call stores that answer with its command. A replay of the same key and body returns the
// stored answer, also after the order moved on, for example to ACTIVE when the employee accepted (S11, towire-r1-s10-F2).
func (i *InboxSource) Decide(ctx context.Context, tx approvalinbox.DBTX, caller approvalinbox.Caller, id string, in approvalinbox.Decision) (approvalinbox.Detail, error) {
	var (
		replayed bool
		stored   string
	)
	if err := i.svc.decide(ctx, tx, caller, id, in, &replayed, &stored); err != nil {
		return approvalinbox.Detail{}, err
	}
	if stored != "" {
		var detail approvalinbox.Detail
		if err := json.Unmarshal([]byte(stored), &detail); err != nil {
			return approvalinbox.Detail{}, fmt.Errorf("overtime: read the stored decision result: %w", err)
		}
		return detail, nil
	}
	detail, err := i.Get(ctx, tx, caller, id)
	if err != nil {
		return approvalinbox.Detail{}, err
	}
	if replayed {
		// A command from before the answer was stored: answer the current state and store nothing. A later state must
		// never become the first answer of the key (towire-r2-s2-F2, S11).
		return detail, nil
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		return approvalinbox.Detail{}, fmt.Errorf("overtime: encode the decision result: %w", err)
	}
	err = store.New(tx).SetCommandResult(ctx, store.SetCommandResultParams{
		ActorAccountID: caller.AccountID, Operation: OperationDecision, IdempotencyKey: in.IdempotencyKey, ResultRef: string(raw),
	})
	if err != nil {
		return approvalinbox.Detail{}, fmt.Errorf("overtime: store the decision result: %w", err)
	}
	return detail, nil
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
