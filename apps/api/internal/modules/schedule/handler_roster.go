package schedule

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// dateQuery reads an optional date query parameter. The validator checked the format; an empty value is absent.
func dateQuery(r *http.Request, name string) (*pgtype.Date, string, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return nil, "", nil
	}
	day, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return nil, "", httpx.HTTPException(http.StatusBadRequest, "Invalid "+name)
	}
	value := pgDate(day)
	return &value, raw, nil
}

func (h handler) listRosters(w http.ResponseWriter, r *http.Request) error {
	page, take, err := pageOf(r, defaultTake)
	if err != nil {
		return err
	}
	values := r.URL.Query()
	q := RosterListQuery{
		Page: page, Take: take, LocationID: values.Get("location_id"), CompanyID: values.Get("company_id"), Status: values.Get("status"),
	}
	q.Echo = contract.QueryEcho{"page": page, "take": take}
	for key, value := range map[string]string{"location_id": q.LocationID, "company_id": q.CompanyID, "status": q.Status} {
		if value != "" {
			q.Echo[key] = value
		}
	}
	for name, target := range map[string]**pgtype.Date{"period_from": &q.PeriodFrom, "period_to": &q.PeriodTo} {
		value, raw, err := dateQuery(r, name)
		if err != nil {
			return err
		}
		if value != nil {
			*target = value
			q.Echo[name] = raw
		}
	}
	out, err := h.svc.ListRosters(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) createRoster(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleRosterCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	id, report, err := h.svc.CreateRosterReport(r.Context(), body)
	if err != nil {
		return err
	}
	out, err := h.svc.GetRoster(r.Context(), id)
	if err != nil {
		return err
	}
	if body.CopyPrevious != nil && *body.CopyPrevious {
		out.Skipped = skippedOf(report)
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

func skippedOf(report CopyReport) *[]contract.ScheduleSkippedEntry {
	skipped := report.Skipped
	if skipped == nil {
		skipped = []contract.ScheduleSkippedEntry{}
	}
	return &skipped
}

func (h handler) getRoster(w http.ResponseWriter, r *http.Request) error {
	var revision *int
	if raw := r.URL.Query().Get("revision"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return httpx.HTTPException(http.StatusBadRequest, "Invalid revision")
		}
		revision = &n
	}
	out, err := h.svc.GetRosterRevision(r.Context(), r.PathValue("id"), revision)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) getBoard(w http.ResponseWriter, r *http.Request) error {
	start, _, err := dateQuery(r, "period_start")
	if err != nil {
		return err
	}
	if start == nil {
		return httpx.HTTPException(http.StatusBadRequest, "period_start is required")
	}
	out, err := h.svc.GetBoard(r.Context(), r.URL.Query().Get("location_id"), start.Time)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) saveEntries(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleEntriesSave
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.SaveEntries(r.Context(), r.PathValue("id"), body)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) copyPrevious(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleRosterCopyPrevious
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, _, err := h.svc.CopyPrevious(r.Context(), r.PathValue("id"), body)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) listCandidates(w http.ResponseWriter, r *http.Request) error {
	page, take, err := pageOf(r, defaultTake)
	if err != nil {
		return err
	}
	q := LookupQuery{Page: page, Take: min(take, maxLookup), Search: strings.TrimSpace(r.URL.Query().Get("search"))}
	q.Echo = contract.QueryEcho{"page": q.Page, "take": q.Take}
	if q.Search != "" {
		q.Echo["search"] = q.Search
	}
	out, err := h.svc.RosterCandidates(r.Context(), r.PathValue("id"), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) bulkFill(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleBulkFill
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.BulkFill(r.Context(), body)
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if body.DryRun {
		status = http.StatusOK
	}
	httpx.WriteSuccess(w, status, out)
	return nil
}
