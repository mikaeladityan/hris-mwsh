package calendar

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// handler decodes the request, calls the service, and writes the envelope. The service writes the activity log
// entry of a mutation in its transaction (S02). A handler runs after authenticate, requireActive, the permission
// check, and the request validator, so its input already has the shape of the contract.
type handler struct{ svc *Service }

// decodeBody reads the JSON body. The validator already checked it, so a failure here is a 400.
func decodeBody(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	return nil
}

func (h handler) listCalendars(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	page, take := 1, defaultTake
	if n, err := strconv.Atoi(values.Get("page")); err == nil {
		page = n
	}
	if n, err := strconv.Atoi(values.Get("take")); err == nil {
		take = n
	}
	if err := httpx.CheckListWindow(page, take); err != nil {
		return err
	}
	in := ListCalendarsInput{Page: page, Take: take}
	echo := contract.QueryEcho{"page": page, "take": take}
	if values.Has("search") {
		in.Search = values.Get("search")
		echo["search"] = in.Search
	}
	if values.Has("company_id") {
		id := values.Get("company_id")
		in.CompanyID = &id
		echo["company_id"] = id
	}
	if values.Has("active") {
		active := values.Get("active") == "true"
		in.Active = &active
		echo["active"] = active
	}
	list, err := h.svc.ListCalendars(r.Context(), in)
	if err != nil {
		return err
	}
	items := make([]contract.ResponseCalendarListItem, 0, len(list.Items))
	for _, c := range list.Items {
		items = append(items, contract.ResponseCalendarListItem{
			Active: c.Active, Company: contract.CalendarNamedRef{Id: c.CompanyID, Name: c.CompanyName},
			FollowsSource: c.FollowsSource, Id: c.ID, IsDefault: c.IsDefault, LocationCount: c.LocationCount, Name: c.Name,
		})
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseCalendarList{
		Items: items, Page: list.Page, Take: list.Take, Total: list.Total, Query: echo,
	})
	return nil
}

func (h handler) createCalendar(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestCalendarCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	in := CreateCalendarInput{CompanyID: body.CompanyId, Name: body.Name}
	if body.IsDefault != nil {
		in.IsDefault = *body.IsDefault
	}
	if body.FollowsSource != nil {
		in.FollowsSource = *body.FollowsSource
	}
	created, err := h.svc.CreateCalendar(r.Context(), in)
	if err != nil {
		return err
	}
	return h.writeDetail(w, r, http.StatusCreated, created.ID)
}

func (h handler) getCalendar(w http.ResponseWriter, r *http.Request) error {
	return h.writeDetail(w, r, http.StatusOK, r.PathValue("id"))
}

func (h handler) updateCalendar(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestCalendarUpdate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	in := UpdateCalendarInput{Name: body.Name, IsDefault: body.IsDefault, FollowsSource: body.FollowsSource, Active: body.Active}
	updated, err := h.svc.UpdateCalendar(r.Context(), r.PathValue("id"), in)
	if err != nil {
		return err
	}
	return h.writeDetail(w, r, http.StatusOK, updated.ID)
}

// approvalFlowBody is the wire form of a flow. A nil flow gives empty lists and no version. The calendar detail and the
// entry import preview both use it.
func approvalFlowBody(f *ApprovalFlow) contract.CalendarApprovalFlow {
	flow := contract.CalendarApprovalFlow{Steps: []contract.CalendarApprovalStep{}, Warnings: []contract.CalendarApprovalWarning{}}
	if f == nil {
		return flow
	}
	version := f.WorkflowVersionID
	flow.WorkflowVersionId = &version
	for _, s := range f.Steps {
		step := contract.CalendarApprovalStep{ApproverPermission: s.ApproverPermission, StepOrder: s.Order}
		if s.EscalationPermission != "" {
			escalation := s.EscalationPermission
			step.EscalationPermission = &escalation
		}
		if s.TimeLimitHours > 0 {
			hours := s.TimeLimitHours
			step.TimeLimitHours = &hours
		}
		flow.Steps = append(flow.Steps, step)
	}
	for _, warn := range f.Warnings {
		flow.Warnings = append(flow.Warnings, contract.CalendarApprovalWarning{
			Code: contract.CalendarApprovalWarningCode(warn.Code), StepOrder: warn.StepOrder,
		})
	}
	return flow
}

// writeDetail reads the detail of the calendar and writes it. Create and patch answer with the full detail.
func (h handler) writeDetail(w http.ResponseWriter, r *http.Request, status int, id string) error {
	detail, err := h.svc.GetCalendar(r.Context(), id)
	if err != nil {
		return err
	}
	flow := approvalFlowBody(detail.ApprovalFlow)
	out := contract.ResponseCalendar{
		Active: detail.Active, ApprovalFlow: flow, Company: contract.CalendarNamedRef{Id: detail.CompanyID, Name: detail.CompanyName},
		FollowsSource: detail.FollowsSource, Id: detail.ID, IsDefault: detail.IsDefault, LocationCount: detail.LocationCount,
		Name: detail.Name,
	}
	if detail.LastSyncAt != nil {
		at := jsontime.Time(*detail.LastSyncAt)
		out.LastSyncAt = &at
	}
	httpx.WriteSuccess(w, status, out)
	return nil
}

func (h handler) listEntries(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	from, err := time.Parse(time.DateOnly, values.Get("from"))
	if err != nil {
		return httpx.BadRequest("from must be a date YYYY-MM-DD", "")
	}
	to, err := time.Parse(time.DateOnly, values.Get("to"))
	if err != nil {
		return httpx.BadRequest("to must be a date YYYY-MM-DD", "")
	}
	entries, err := h.svc.ListEntries(r.Context(), r.PathValue("id"), from, to, values.Get("include_cancelled") == "true")
	if err != nil {
		return err
	}
	items := make([]contract.ResponseCalendarEntry, 0, len(entries))
	for _, e := range entries {
		types := make([]contract.CalendarNamedRef, 0, len(e.EmployeeTypes))
		for _, t := range e.EmployeeTypes {
			types = append(types, contract.CalendarNamedRef{Id: t.ID, Name: t.Name})
		}
		items = append(items, contract.ResponseCalendarEntry{
			CancelledByChangeId: e.CancelledByChangeID, CreatedByChangeId: e.CreatedByChangeID,
			DayType: contract.CalendarDayTypeRef{Code: e.DayTypeCode, Id: e.DayTypeID, Name: e.DayTypeName},
			Effect:  contract.CalendarEffect(e.Effect), EmployeeTypes: types,
			EntryDate: openapi_types.Date{Time: e.EntryDate}, Id: e.ID, MovedFromEntryId: e.MovedFromEntryID,
			Name: e.Name, Origin: contract.CalendarEntryOrigin(e.Origin), ReplacesEntryId: e.ReplacesEntryID,
			Status: contract.CalendarEntryStatus(e.Status), WorkFrom: e.WorkFrom, WorkUntil: e.WorkUntil,
		})
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseCalendarEntryList{Items: items})
	return nil
}
