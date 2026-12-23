package announcement

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// versionNumber reads the {number} path value. The validator checked the type and the minimum.
func versionNumber(r *http.Request) int {
	n, _ := strconv.Atoi(r.PathValue("number"))
	return n
}

// create is POST /announcements (#2). The answer is the full detail.
func (h handler) create(w http.ResponseWriter, r *http.Request) error {
	var in contract.RequestAnnouncementCreate
	if err := decodeBody(r, &in); err != nil {
		return err
	}
	ref, err := h.svc.Create(r.Context(), CreateInput{
		Audience: audienceIn(in),
		DraftText: DraftText{
			Title: in.Title, Body: in.Body, AckRequired: in.AckRequired,
			DueDate: dateIn(in.DueDate), DisplayEndsAt: timeIn(in.DisplayEndsAt),
		},
	})
	if err != nil {
		return err
	}
	out, err := h.svc.Get(r.Context(), ref.AnnouncementID)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, detailOut(out))
	return nil
}

// createCorrection is POST /announcements/{id}/versions (#7).
func (h handler) createCorrection(w http.ResponseWriter, r *http.Request) error {
	ref, err := h.svc.CreateCorrection(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	out, err := h.svc.GetVersion(r.Context(), ref.AnnouncementID, ref.Number)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, versionOut(out))
	return nil
}

// update is PATCH /announcements/{id}/versions/{number} (#5). The body is read twice: into the contract type for the
// values, and into a key map to tell a missing key (keep) from a null one (clear) for `due_date` and `display_ends_at`.
func (h handler) update(w http.ResponseWriter, r *http.Request) error {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return malformedBody()
	}
	var in contract.RequestAnnouncementUpdate
	var keys map[string]json.RawMessage
	if json.Unmarshal(raw, &in) != nil || json.Unmarshal(raw, &keys) != nil {
		return malformedBody()
	}
	_, dueSent := keys["due_date"]
	_, endSent := keys["display_ends_at"]

	patch := AudiencePatch{
		AllCompanies: in.AllCompanies, CompanyIDs: in.CompanyIds, EmployeeTypeIDs: in.EmployeeTypeIds,
		DivisionIDs: in.DivisionIds, PositionIDs: in.PositionIds, LocationIDs: in.LocationIds, EmployeeIDs: in.EmployeeIds,
	}
	if in.AudienceMode != nil {
		mode := store.AnnouncementAudienceMode(*in.AudienceMode)
		patch.Mode = &mode
	}
	number := versionNumber(r)
	ref, err := h.svc.Update(r.Context(), r.PathValue("id"), number, UpdateInput{
		Title: in.Title, Body: in.Body, AckRequired: in.AckRequired,
		DueDate:       NullableTime{Set: dueSent, Value: dateIn(in.DueDate)},
		DisplayEndsAt: NullableTime{Set: endSent, Value: timeIn(in.DisplayEndsAt)},
		Audience:      patch,
	})
	if err != nil {
		return err
	}
	out, err := h.svc.GetVersion(r.Context(), ref.AnnouncementID, ref.Number)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, versionOut(out))
	return nil
}

// deleteVersion is DELETE /announcements/{id}/versions/{number} (#6).
func (h handler) deleteVersion(w http.ResponseWriter, r *http.Request) error {
	if err := h.svc.Delete(r.Context(), r.PathValue("id"), versionNumber(r)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
