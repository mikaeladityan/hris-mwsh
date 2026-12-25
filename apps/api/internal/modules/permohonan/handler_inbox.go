package permohonan

// The handlers of the approval queue and of the decision (plan T51; api.md → GET /inbox, POST /requests/{id}/decisions).
// The two routes for an overtime order item wait for the extension of the port approvalinbox (plan report of T51): the
// port gives too few fields for the contract body, so they stay in timeOffPendingOperations.

import (
	"net/http"
	"strings"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// decisionBody is the body of `POST /requests/{id}/decisions` (RequestPermohonanDecision).
type decisionBody struct {
	IdempotencyKey string  `json:"idempotency_key"`
	Decision       string  `json:"decision"`
	StepOrder      int     `json:"step_order"`
	Note           *string `json:"note"`
}

func (h handler) inboxList(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	query := r.URL.Query()
	in := inboxInput{
		Tab: query.Get("tab"), Status: query.Get("status"), Kind: query.Get("kind"), EmployeeID: query.Get("employee_id"),
		Cursor: query.Get("cursor"),
	}
	echo := contract.QueryEcho{"tab": orDefault(in.Tab, tabWaiting)}
	for key, v := range map[string]string{"status": in.Status, "kind": in.Kind, "employee_id": in.EmployeeID, "cursor": in.Cursor} {
		if v != "" {
			echo[key] = v
		}
	}
	if in.From, err = optionalDatePtr(r, "from", echo); err != nil {
		return err
	}
	if in.To, err = optionalDatePtr(r, "to", echo); err != nil {
		return err
	}
	if page := intQuery(r, "page"); page != nil {
		in.Page = *page
	}
	if take := intQuery(r, "take"); take != nil {
		in.Take = *take
	}
	res, err := h.svc.ListInbox(r.Context(), user, in)
	if err != nil {
		return err
	}
	out := inboxResponse(res)
	echo["take"] = res.Take
	if res.Page != nil {
		echo["page"] = *res.Page
	}
	out.Query = echo
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// inboxResponse maps a page of the queue to the wire body. The page is nil for a cursor page, as the service set it.
func inboxResponse(res inboxResult) contract.ResponsePermohonanInbox {
	out := contract.ResponsePermohonanInbox{
		Tab: contract.PermohonanInboxTab(res.Tab), Take: res.Take, Page: res.Page, Total: res.Total,
		WaitingCount: res.WaitingCount, TeamCount: res.TeamCount, Partial: res.Partial, FailedSources: res.Failed,
		Items: make([]contract.PermohonanInboxItem, len(res.Rows)),
	}
	if res.NextCursor != "" {
		cursor := res.NextCursor
		out.NextCursor = &cursor
	}
	for i, row := range res.Rows {
		item := contract.PermohonanInboxItem{
			Id: row.Item.ID, Reference: row.Item.Reference, EmployeeId: row.Item.EmployeeID, EmployeeName: row.EmployeeName,
			Kind: contract.PermohonanInboxItemKind(row.Item.Kind), Source: sourceLabel(row.Source),
			SubmittedAt: jsontimeOf(row.Item.SubmittedAt), TypeName: row.TypeName,
		}
		if row.Item.DueAt != nil {
			due := jsontimeOf(*row.Item.DueAt)
			item.DueAt = &due
		}
		if row.StartDate != nil {
			d := contract.PermohonanDate{Time: *row.StartDate}
			item.StartDate = &d
		}
		if row.EndDate != nil {
			d := contract.PermohonanDate{Time: *row.EndDate}
			item.EndDate = &d
		}
		if row.Status != nil {
			st := contract.PermohonanStatus(*row.Status)
			item.Status = &st
		}
		if row.Level != nil {
			level := contract.PermohonanInboxLevel(*row.Level)
			item.Level = &level
		}
		out.Items[i] = item
	}
	return out
}

func sourceLabel(name string) string {
	if l, ok := sourceLabels[name]; ok {
		return l
	}
	return name
}

// decide decides the current step of a request. The route has the keys of both step kinds; the service checks which
// one the step needs (BR3, BR5). A replay of the key answers 200 with the stored result, like a new decision (S11).
func (h handler) decide(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	var body decisionBody
	if err := decodeStrict(r.Body, &body); err != nil {
		return err
	}
	if err := checkKey(body.IdempotencyKey); err != nil {
		return err
	}
	in := decideInput{
		User: user, RequestID: r.PathValue("id"), StepOrder: body.StepOrder, Decision: approval.Decision(body.Decision),
		IdempotencyKey: strings.ToLower(body.IdempotencyKey),
	}
	if body.Note != nil {
		if strings.TrimSpace(*body.Note) == "" {
			return errValidation("NOTE", "Catatan tidak boleh kosong", "note")
		}
		in.Note = *body.Note
	}
	done, err := h.svc.Decide(r.Context(), in)
	if err != nil {
		return err
	}
	out, err := h.svc.viewFor(r.Context(), user, done.Request)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func jsontimeOf(t time.Time) contract.PermohonanInstant { return contract.PermohonanInstant(t) }
