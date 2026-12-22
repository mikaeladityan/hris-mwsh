package calendar

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

func (h handler) listAssignments(w http.ResponseWriter, r *http.Request) error {
	calendarID := r.PathValue("id")
	rows, err := h.svc.ListAssignments(r.Context(), calendarID)
	if err != nil {
		return err
	}
	items := make([]contract.ResponseCalendarAssignment, 0, len(rows))
	for _, a := range rows {
		items = append(items, assignmentResponse(calendarID, a))
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseCalendarAssignmentList{Items: items})
	return nil
}

func (h handler) createAssignment(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestLocationAssignmentCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	created, err := h.svc.CreateAssignment(r.Context(), AssignmentInput{
		CalendarID: body.CalendarId, LocationID: body.LocationId, StartDate: body.StartDate.Time,
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, assignmentResponse(body.CalendarId, created))
	return nil
}

func assignmentResponse(calendarID string, a Assignment) contract.ResponseCalendarAssignment {
	out := contract.ResponseCalendarAssignment{
		CalendarId: calendarID, Id: a.ID,
		Location:  contract.CalendarAssignmentLocation{Id: a.LocationID, Name: a.LocationName, TimeZone: a.TimeZone},
		StartDate: openapi_types.Date{Time: a.StartDate}, Status: contract.CalendarAssignmentStatus(a.Status),
	}
	if a.EndDate != nil {
		end := openapi_types.Date{Time: *a.EndDate}
		out.EndDate = &end
	}
	return out
}
