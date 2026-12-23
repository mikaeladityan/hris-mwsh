package attendance

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// handler decodes the request, calls the service, and writes the envelope. The service writes the activity line of a
// mutation in its transaction (S02). A handler runs after authenticate, requireActive, the permission check, the body
// limit, and the request validator, so its input already has the shape of the contract (BR46: an unknown field is a 422
// there).
type handler struct{ svc *service }

func malformedBody() error {
	return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
}

func decodeBody(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return malformedBody()
	}
	return nil
}

// intQuery reads an integer query value that the validator already checked. A missing value is 0 (the default).
func intQuery(r *http.Request, key string) int {
	n, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil {
		return 0
	}
	return n
}

// echoQuery is the validated query that a list returns, so the web restores the filter state.
func echoQuery(r *http.Request, page, take int, keys ...string) contract.QueryEcho {
	out := contract.QueryEcho{"page": pageNumber(page)}
	if take < 1 {
		take = defaultPageSize
	}
	out["take"] = take
	for _, key := range keys {
		if v := r.URL.Query().Get(key); v != "" {
			out[key] = v
		}
	}
	return out
}

// ── geofences ────────────────────────────────────────────────────────────────

func (h handler) listGeofences(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	page, take := intQuery(r, "page"), intQuery(r, "take")
	out, err := h.svc.listLocations(r.Context(), user, r.URL.Query().Get("company_id"), page, take)
	if err != nil {
		return err
	}
	out.Query = echoQuery(r, page, take, "company_id")
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) getGeofence(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	out, err := h.svc.getLocation(r.Context(), user, r.PathValue("locationId"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) createGeofenceVersion(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	var body contract.RequestAttendanceGeofenceVersionCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	zones := make([]zoneInput, len(body.Zones))
	for i, z := range body.Zones {
		// The coordinates are float64 in the contract, so a point keeps the six decimals that the column stores.
		zones[i] = zoneInput{Name: z.Name, Latitude: z.Latitude, Longitude: z.Longitude, RadiusM: z.RadiusM}
	}
	out, err := h.svc.createVersion(r.Context(), user, r.PathValue("locationId"), versionInput{ValidFrom: body.ValidFrom.Time, Zones: zones})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

func (h handler) cancelGeofenceVersion(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	var body contract.RequestAttendanceGeofenceVersionCancel
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.cancelVersion(r.Context(), user, r.PathValue("locationId"), r.PathValue("versionId"), body.RowVersion)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// ── exceptions ───────────────────────────────────────────────────────────────

func (h handler) listGeofenceExceptions(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	page, take := intQuery(r, "page"), intQuery(r, "take")
	q := r.URL.Query()
	out, err := h.svc.listExceptions(r.Context(), user, q.Get("employee_id"), q.Get("status"), page, take)
	if err != nil {
		return err
	}
	out.Query = echoQuery(r, page, take, "employee_id", "status")
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) createGeofenceException(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	var body contract.RequestAttendanceGeofenceExceptionCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.createException(r.Context(), user, exceptionInput{
		EmployeeID: body.EmployeeId, ValidFrom: body.ValidFrom.Time, ValidUntil: body.ValidUntil.Time, Reason: body.Reason,
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

func (h handler) cancelGeofenceException(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	var body contract.RequestAttendanceGeofenceExceptionCancel
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.cancelException(r.Context(), user, r.PathValue("id"), body.Reason)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
