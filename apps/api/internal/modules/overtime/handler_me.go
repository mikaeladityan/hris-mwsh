package overtime

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// The four self-service routes under /me/orders (plan T61, N12). They carry no permission key: each handler reads the
// employee from the token and never from the request, and an order of another employee is 404 (S01, S05, AB6).

func (h handler) listOwnOrders(w http.ResponseWriter, r *http.Request) error {
	_, actor, err := h.caller(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	page, err := h.svc.ListOwnOrders(r.Context(), actor, q.Get("chip"), q.Get("cursor"), intQuery(r, "limit"))
	if err != nil {
		return err
	}
	out := contract.ResponseOvertimeMyOrderList{Items: make([]contract.OvertimeMyOrderRow, 0, len(page.Items))}
	for _, row := range page.Items {
		out.Items = append(out.Items, wireMyOrderRow(row, page.Zones))
	}
	if page.NextCursor != "" {
		out.NextCursor = &page.NextCursor
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) getOwnOrder(w http.ResponseWriter, r *http.Request) error {
	_, actor, err := h.caller(r)
	if err != nil {
		return err
	}
	view, err := h.svc.ReadOwnOrder(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, wireMyOrder(view))
	return nil
}

// acceptOwnOrder answers 200 for a new accept and for a replay of the key (S11).
func (h handler) acceptOwnOrder(w http.ResponseWriter, r *http.Request) error {
	_, actor, err := h.caller(r)
	if err != nil {
		return err
	}
	var body contract.RequestOvertimeAccept
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	order, err := h.svc.AcceptOrder(r.Context(), actor, CommandInput{
		OrderID: r.PathValue("id"), ExpectedVersion: int32(body.ExpectedVersion), Key: commandKey(body.IdempotencyKey), //nolint:gosec // the spec bounds it
	})
	if err != nil {
		return err
	}
	return h.writeOwnOrder(w, r, actor, order.ID)
}

// declineOwnOrder answers 200. The optional note is checked by the request validator (1 to 500 characters). The service
// stores it in overtime_orders.decline_note with the status (amendment A8). The decline row of overtime_commands records
// the time and the account (data.md → gap note 2).
func (h handler) declineOwnOrder(w http.ResponseWriter, r *http.Request) error {
	_, actor, err := h.caller(r)
	if err != nil {
		return err
	}
	var body contract.RequestOvertimeDecline
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	in := DeclineInput{CommandInput: CommandInput{
		OrderID: r.PathValue("id"), ExpectedVersion: int32(body.ExpectedVersion), Key: commandKey(body.IdempotencyKey), //nolint:gosec // the spec bounds it
	}}
	if body.Note != nil {
		in.Note = *body.Note
	}
	order, err := h.svc.DeclineOrder(r.Context(), actor, in)
	if err != nil {
		return err
	}
	return h.writeOwnOrder(w, r, actor, order.ID)
}

func (h handler) writeOwnOrder(w http.ResponseWriter, r *http.Request, actor Actor, id string) error {
	view, err := h.svc.ReadOwnOrder(r.Context(), actor, id)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, wireMyOrder(view))
	return nil
}
