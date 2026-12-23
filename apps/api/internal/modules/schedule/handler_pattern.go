package schedule

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// handler is the thin HTTP layer: it reads the request, calls the service, and writes the envelope (H01).
type handler struct{ svc *Service }

func decodeBody(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	return nil
}

// pageOf reads page and take. The validator checked the types and the bounds; a missing value takes the default.
func pageOf(r *http.Request, defaultTakeValue int32) (page, take int32, err error) {
	page, take = 1, defaultTakeValue
	values := r.URL.Query()
	if n, perr := strconv.ParseInt(values.Get("page"), 10, 32); perr == nil {
		page = int32(n)
	}
	if n, perr := strconv.ParseInt(values.Get("take"), 10, 32); perr == nil {
		take = int32(n)
	}
	return page, take, httpx.CheckListWindow(int(page), int(take))
}

func (h handler) listPatterns(w http.ResponseWriter, r *http.Request) error {
	page, take, err := pageOf(r, defaultTake)
	if err != nil {
		return err
	}
	values := r.URL.Query()
	q := PatternListQuery{
		Page: page, Take: take, SortBy: "name", SortOrder: "asc", Search: strings.TrimSpace(values.Get("search")),
		PatternType: values.Get("pattern_type"), CompanyID: values.Get("company_id"),
	}
	if v := values.Get("sortBy"); v != "" {
		q.SortBy = v
	}
	if v := values.Get("sortOrder"); v != "" {
		q.SortOrder = v
	}
	q.Echo = contract.QueryEcho{"page": page, "take": take, "sortBy": q.SortBy, "sortOrder": q.SortOrder}
	if v := values.Get("active"); v != "" {
		active := v == "true"
		q.Active = &active
		q.Echo["active"] = active
	}
	for key, value := range map[string]string{"search": q.Search, "pattern_type": q.PatternType, "company_id": q.CompanyID} {
		if value != "" {
			q.Echo[key] = value
		}
	}
	out, err := h.svc.ListPatterns(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) createPattern(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestSchedulePatternCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	id, err := h.svc.CreatePattern(r.Context(), body)
	if err != nil {
		return err
	}
	return h.writePattern(w, r, http.StatusCreated, id)
}

func (h handler) getPattern(w http.ResponseWriter, r *http.Request) error {
	return h.writePattern(w, r, http.StatusOK, r.PathValue("id"))
}

func (h handler) updatePattern(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestSchedulePatternUpdate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	id := r.PathValue("id")
	if err := h.svc.UpdatePattern(r.Context(), id, body); err != nil {
		return err
	}
	return h.writePattern(w, r, http.StatusOK, id)
}

func (h handler) createVersion(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleVersionCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	id := r.PathValue("id")
	if _, err := h.svc.AddVersion(r.Context(), id, body); err != nil {
		return err
	}
	return h.writePattern(w, r, http.StatusCreated, id)
}

func (h handler) updateVersion(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleVersionUpdate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	id := r.PathValue("id")
	if err := h.svc.UpdateVersion(r.Context(), id, r.PathValue("version_id"), body); err != nil {
		return err
	}
	return h.writePattern(w, r, http.StatusOK, id)
}

func (h handler) cancelVersion(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleVersionCancel
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	id := r.PathValue("id")
	if err := h.svc.CancelVersion(r.Context(), id, r.PathValue("version_id"), body.Reason); err != nil {
		return err
	}
	return h.writePattern(w, r, http.StatusOK, id)
}

func (h handler) writePattern(w http.ResponseWriter, r *http.Request, status int, id string) error {
	out, err := h.svc.GetPattern(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, status, out)
	return nil
}
