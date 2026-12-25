package overtime

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
)

// The notice of a new order (BR17, flow §2). The next approver after a decision gets the same notice from openNextStep, in
// service_lifecycle_decide.go. Both use the same recipients and the same text, so one rule picks the approver.

// queueLink is the page of the approval queue (Antrean Persetujuan) that lists the order for its approver.
const queueLink = "/permohonan/persetujuan"

type orderNotifier struct{}

// NewOrderNotifier returns the production OrderNotifier. It writes one notice for the approvers of the first step, in the
// transaction of the create (J02). The creator never receives it (S14). internal/app binds it.
func NewOrderNotifier() OrderNotifier { return orderNotifier{} }

// OrderSubmitted tells the approvers of the first step that the order waits. The text is a code default: BR16 asks for a
// Settings template, and no template renderer exists in platform/ yet (see the notice constants of the decision file).
func (orderNotifier) OrderSubmitted(ctx context.Context, tx pgx.Tx, event OrderSubmittedEvent) error {
	recipients, err := stepApprovers(ctx, tx, store.New(tx), event.Order, event.FirstStep)
	if err != nil {
		return err
	}
	return notify.Insert(ctx, tx, recipients, titleApprovalWaiting, fmt.Sprintf(messageApprovalWaiting, event.Order.Reference), queueLink)
}
