package organization

import (
	"net/http"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

func (h handler) listAssignments(w http.ResponseWriter, r *http.Request) error {
	var asOf *time.Time
	if raw := r.URL.Query().Get("as_of"); raw != "" {
		day, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			return httpx.BadRequest("as_of must be a date YYYY-MM-DD", "")
		}
		asOf = &day
	}
	items, err := h.svc.ListAssignments(r.Context(), r.PathValue("id"), asOf)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseAssignmentList{Items: items})
	return nil
}

func (h handler) createAssignment(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestAssignmentCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	in := AssignmentInput{
		IdempotencyKey: body.IdempotencyKey, AssignmentTypeID: body.AssignmentTypeId, DivisionID: body.DivisionId,
		PositionID: body.PositionId, LocationID: body.LocationId, EmployeeTypeID: body.EmployeeTypeId,
		WorkArrangementID: body.WorkArrangementId, ManagerID: body.ManagerId, StartDate: body.StartDate.Time,
	}
	if body.EndDate != nil {
		in.EndDate = &body.EndDate.Time
	}
	out, err := h.svc.AddAssignment(r.Context(), r.PathValue("id"), in)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

func (h handler) cancelAssignment(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestAssignmentCancel
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.CancelAssignment(r.Context(), r.PathValue("id"), body.Reason)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
