package calendar

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

func (h handler) listChanges(w http.ResponseWriter, r *http.Request) error {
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
	in := ChangeListInput{Scope: values.Get("scope"), Page: page, Take: take}
	echo := contract.QueryEcho{"page": page, "take": take}
	if in.Scope != "" {
		echo["scope"] = in.Scope
	}
	list, err := h.svc.ListChanges(r.Context(), in)
	if err != nil {
		return err
	}
	items := make([]contract.ResponseCalendarChangeListItem, 0, len(list.Items))
	for _, c := range list.Items {
		items = append(items, contract.ResponseCalendarChangeListItem{
			Calendar: namedRef(c.Calendar), CurrentStep: c.CurrentStep, Id: c.ID, ItemCount: c.ItemCount, Maker: namedRefPtr(c.Maker),
			Origin: contract.CalendarChangeOrigin(c.Origin), Status: contract.CalendarChangeStatus(c.Status), SubmittedAt: jsontime.Time(c.SubmittedAt),
		})
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseCalendarChangeList{
		Counts: contract.CalendarChangeCounts{Decided: list.Counts.Decided, Mine: list.Counts.Mine, WaitingMe: list.Counts.WaitingMe},
		Items:  items, Page: list.Page, Take: list.Take, Total: list.Total, Query: echo,
	})
	return nil
}

func (h handler) getChange(w http.ResponseWriter, r *http.Request) error {
	return h.writeChange(w, r, http.StatusOK, r.PathValue("id"))
}

func (h handler) createChange(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestCalendarChangeCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	in := SubmitChangeInput{CalendarID: body.CalendarId, Reason: body.Reason, IdempotencyKey: body.IdempotencyKey, Items: make([]ChangeItemInput, 0, len(body.Items))}
	for _, it := range body.Items {
		item := ChangeItemInput{
			Action: string(it.Action), EntryID: it.EntryId, DayTypeID: it.DayTypeId, Name: it.Name, WorkFrom: it.WorkFrom, WorkUntil: it.WorkUntil,
		}
		if it.EntryDate != nil {
			date := it.EntryDate.Time
			item.EntryDate = &date
		}
		if it.Effect != nil {
			effect := string(*it.Effect)
			item.Effect = &effect
		}
		if it.EmployeeTypeIds != nil {
			item.EmployeeTypeIDs = *it.EmployeeTypeIds
		}
		in.Items = append(in.Items, item)
	}
	created, err := h.svc.SubmitChange(r.Context(), in)
	if err != nil {
		return err
	}
	return h.writeChange(w, r, http.StatusCreated, created.ID)
}

func (h handler) approveChange(w http.ResponseWriter, r *http.Request) error {
	changed, err := h.svc.ApproveChange(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	return h.writeChange(w, r, http.StatusOK, changed.ID)
}

func (h handler) rejectChange(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestCalendarChangeReject
	// The reason may be empty, so the body may be absent.
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	reason := ""
	if body.Reason != nil {
		reason = *body.Reason
	}
	changed, err := h.svc.RejectChange(r.Context(), r.PathValue("id"), reason)
	if err != nil {
		return err
	}
	return h.writeChange(w, r, http.StatusOK, changed.ID)
}

func (h handler) cancelChange(w http.ResponseWriter, r *http.Request) error {
	changed, err := h.svc.CancelChange(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	return h.writeChange(w, r, http.StatusOK, changed.ID)
}

// writeChange reads the detail of the request and writes it. Every change endpoint answers with the full detail.
func (h handler) writeChange(w http.ResponseWriter, r *http.Request, status int, id string) error {
	detail, err := h.svc.GetChange(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, status, changeResponse(detail))
	return nil
}

func namedRef(n NamedRef) contract.CalendarNamedRef {
	return contract.CalendarNamedRef{Id: n.ID, Name: n.Name}
}

func namedRefPtr(n *NamedRef) *contract.CalendarNamedRef {
	if n == nil {
		return nil
	}
	ref := namedRef(*n)
	return &ref
}

func jsonTimePtr(t *time.Time) *jsontime.Time {
	if t == nil {
		return nil
	}
	v := jsontime.Time(*t)
	return &v
}

func changeResponse(d ChangeDetail) contract.ResponseCalendarChange {
	out := contract.ResponseCalendarChange{
		Calendar: namedRef(d.Calendar), CanDecide: d.CanDecide, CurrentStep: d.CurrentStep, DecidedAt: jsonTimePtr(d.DecidedAt),
		Decider: namedRefPtr(d.Decider), Id: d.ID, ItemCount: d.ItemCount, Maker: namedRefPtr(d.Maker), Proposer: namedRefPtr(d.Maker),
		Origin: contract.CalendarChangeOrigin(d.Origin), Reason: d.Reason, Status: contract.CalendarChangeStatus(d.Status),
		SubmittedAt: jsontime.Time(d.SubmittedAt), Items: make([]contract.ResponseCalendarChangeItem, 0, len(d.Items)),
		Steps: make([]contract.ResponseCalendarChangeStep, 0, len(d.Steps)),
	}
	if d.SourceRun != nil {
		out.SourceRun = &contract.CalendarChangeSourceRun{Id: d.SourceRun.ID, FinishedAt: jsonTimePtr(d.SourceRun.FinishedAt)}
	}
	for _, it := range d.Items {
		item := contract.ResponseCalendarChangeItem{
			Action: contract.CalendarChangeAction(it.Action), EmployeeTypeIds: it.EmployeeTypeIDs, EntryId: it.EntryID, Name: it.Name,
			Result: it.Result, Seq: it.Seq, WorkFrom: it.WorkFrom, WorkUntil: it.WorkUntil,
		}
		if it.EntryDate != nil {
			item.EntryDate = &openapi_types.Date{Time: *it.EntryDate}
		}
		if it.Effect != nil {
			effect := contract.CalendarEffect(*it.Effect)
			item.Effect = &effect
		}
		if it.DayType != nil {
			item.DayType = &contract.CalendarDayTypeRef{Code: it.DayType.Code, Id: it.DayType.ID, Name: it.DayType.Name}
		}
		if e := it.Entry; e != nil {
			entry := &contract.CalendarChangeItemEntry{
				DayType: contract.CalendarDayTypeRef{Code: e.DayType.Code, Id: e.DayType.ID, Name: e.DayType.Name},
				Effect:  contract.CalendarEffect(e.Effect), EntryDate: openapi_types.Date{Time: e.Date}, Id: e.ID, Name: e.Name,
				Origin: contract.CalendarEntryOrigin(e.Origin), Status: contract.CalendarEntryStatus(e.Status), WorkFrom: e.WorkFrom, WorkUntil: e.WorkUntil,
			}
			if e.Source != nil {
				entry.Source = &contract.CalendarSourceValue{
					Date: openapi_types.Date{Time: e.Source.Date}, DayKind: contract.CalendarSourceDayKind(e.Source.DayKind), Name: e.Source.Name,
				}
			}
			item.Entry = entry
		}
		out.Items = append(out.Items, item)
	}
	for _, st := range d.Steps {
		out.Steps = append(out.Steps, contract.ResponseCalendarChangeStep{
			ApproverPermission: st.ApproverPermission, DecidedAt: jsonTimePtr(st.DecidedAt), DecidedBy: namedRefPtr(st.DecidedBy),
			DueAt: jsonTimePtr(st.DueAt), Reason: st.Reason, Status: contract.CalendarStepStatus(st.Status), StepOrder: st.Order,
		})
	}
	return out
}
