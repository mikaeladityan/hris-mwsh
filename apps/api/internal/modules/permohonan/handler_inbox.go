package permohonan

// The handlers of the approval queue and of the decision (plan T51; api.md → GET /inbox, POST /requests/{id}/decisions).
// The two routes for an overtime order item read and decide through the port approvalinbox.Source (integration task).

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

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
	var body contract.RequestPermohonanDecision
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

// inboxOvertimeGet returns one overtime order item of the queue. The overtime source applies the company access list and
// the step rules; an item that the caller may not read answers 404 (S05).
func (h handler) inboxOvertimeGet(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	detail, err := h.svc.InboxOvertimeOrder(r.Context(), user, r.PathValue("id"))
	if err != nil {
		return err
	}
	return writeInboxOvertime(w, detail)
}

// inboxOvertimeDecide decides the current step of an overtime order. The body is that of POST /requests/{id}/decisions.
// The source records the decision and its activity line in one transaction (S02, S11).
func (h handler) inboxOvertimeDecide(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	var body contract.RequestPermohonanDecision
	if err := decodeStrict(r.Body, &body); err != nil {
		return err
	}
	if err := checkKey(body.IdempotencyKey); err != nil {
		return err
	}
	decision := approval.Decision(body.Decision)
	if decision != approval.DecisionApprove && decision != approval.DecisionReject {
		return errValidation("DECISION", "Keputusan harus APPROVE atau REJECT", "decision")
	}
	if body.StepOrder < 1 {
		return errValidation("STEP_ORDER", "Urutan langkah tidak valid", "step_order")
	}
	in := approvalinbox.Decision{
		Approve: decision == approval.DecisionApprove, StepOrder: body.StepOrder, IdempotencyKey: strings.ToLower(body.IdempotencyKey),
	}
	if body.Note != nil {
		if strings.TrimSpace(*body.Note) == "" {
			return errValidation("NOTE", "Catatan tidak boleh kosong", "note")
		}
		in.Reason = *body.Note
	}
	detail, err := h.svc.DecideOvertimeOrder(r.Context(), user, r.PathValue("id"), in)
	if err != nil {
		return err
	}
	return writeInboxOvertime(w, detail)
}

func writeInboxOvertime(w http.ResponseWriter, detail approvalinbox.Detail) error {
	out, err := overtimeItemResponse(detail)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// overtimeItemResponse maps the detail of the overtime source to the wire body. A detail without the order fields means
// the source filled none: that is a wiring fault, not a client error.
func overtimeItemResponse(d approvalinbox.Detail) (contract.ResponsePermohonanInboxOvertimeOrder, error) {
	o := d.Order
	if o == nil {
		return contract.ResponsePermohonanInboxOvertimeOrder{}, errors.New("permohonan: the overtime source returned no order fields")
	}
	zone := o.TimeZone
	out := contract.ResponsePermohonanInboxOvertimeOrder{
		CanDecide: o.CanDecide, Compensation: contract.OvertimeCompensation(o.Compensation), CreatedByName: o.CreatedByName,
		CurrentStepOrder: o.CurrentStepOrder, DayType: contract.OvertimeDayType(o.DayType), EmployeeId: d.Item.EmployeeID,
		EmployeeName: o.EmployeeName, Id: d.Item.ID, Reason: d.Reason, Reference: d.Item.Reference,
		Status: contract.OvertimeOrderStatus(o.Status), Steps: make([]contract.OvertimeStep, len(o.Steps)), TimeZone: &zone,
		WindowEnd: jsontimeOf(o.WindowEnd), WindowStart: jsontimeOf(o.WindowStart),
	}
	for i, s := range o.Steps {
		step := contract.OvertimeStep{
			ApproverKind: contract.WorkflowApproverKind(s.ApproverKind), ApproverName: s.ApproverName, Note: s.Note,
			Status: contract.OvertimeStepStatus(s.Status), StepOrder: s.StepOrder,
		}
		if s.DecidedAt != nil {
			at := jsontimeOf(*s.DecidedAt)
			step.DecidedAt = &at
		}
		if s.DueAt != nil {
			at := jsontimeOf(*s.DueAt)
			step.DueAt = &at
		}
		out.Steps[i] = step
	}
	return out, nil
}
