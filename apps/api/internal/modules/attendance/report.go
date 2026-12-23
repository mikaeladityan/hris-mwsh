package attendance

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// correctionReport is the report of BR44 (A14): the corrections for each actor and month with the count of each target,
// for the records in the scope of the reader. The month is the local month of the business zone.
func (s *service) correctionReport(ctx context.Context, user auth.User, month string, page, take int) (contract.ResponseAttendanceCorrectionReport, error) {
	vis, err := s.visibilityOf(ctx, user)
	if err != nil {
		return contract.ResponseAttendanceCorrectionReport{}, err
	}
	if month != "" {
		if _, err := time.Parse("2006-01", month); err != nil {
			return contract.ResponseAttendanceCorrectionReport{}, errValidation("month_format", "Bulan harus berformat YYYY-MM", "month")
		}
	}
	q := store.New(s.pool)
	zone := s.zone.String()
	total, err := q.CountCorrectionReport(ctx, store.CountCorrectionReportParams{
		TimeZone: zone, HasAllCompanies: vis.all, CompanyIds: vis.companies, TeamIds: vis.team, Month: textOf(month),
	})
	if err != nil {
		return contract.ResponseAttendanceCorrectionReport{}, fmt.Errorf("attendance: count the report: %w", err)
	}
	skip, limit := pageOf(page, take)
	rows, err := q.ListCorrectionReport(ctx, store.ListCorrectionReportParams{
		TimeZone: zone, HasAllCompanies: vis.all, CompanyIds: vis.companies, TeamIds: vis.team, Month: textOf(month), Skip: skip, Take: limit,
	})
	if err != nil {
		return contract.ResponseAttendanceCorrectionReport{}, fmt.Errorf("attendance: list the report: %w", err)
	}
	actors := make([]string, 0, len(rows))
	for _, r := range rows {
		actors = append(actors, r.ActorAccountID)
	}
	kinds, err := q.ListCorrectionKinds(ctx, store.ListCorrectionKindsParams{
		TimeZone: zone, Actors: actors, HasAllCompanies: vis.all, CompanyIds: vis.companies, TeamIds: vis.team,
	})
	if err != nil {
		return contract.ResponseAttendanceCorrectionReport{}, fmt.Errorf("attendance: list the kinds: %w", err)
	}
	byKey := map[string][]contract.AttendanceCorrectionReportKind{}
	for _, k := range kinds {
		key := k.ActorAccountID + "|" + k.Month
		byKey[key] = append(byKey[key], contract.AttendanceCorrectionReportKind{Target: contract.AttendanceCorrectionTarget(k.Target), Count: int(k.Count)})
	}
	items := make([]contract.AttendanceCorrectionReportRow, len(rows))
	for i, r := range rows {
		kindList := byKey[r.ActorAccountID+"|"+r.Month]
		if kindList == nil {
			kindList = []contract.AttendanceCorrectionReportKind{}
		}
		items[i] = contract.AttendanceCorrectionReportRow{
			ActorAccountId: r.ActorAccountID, ActorName: textPtrOut(r.ActorName), Month: r.Month, Count: int(r.Count), Kinds: kindList,
		}
	}
	return contract.ResponseAttendanceCorrectionReport{Items: items, Total: int(total), Page: pageNumber(page), Take: int(limit)}, nil
}

// The write routes of HR: the permission check and the validator ran; ForbidActAs ran before them.

func (h handler) correctRecord(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	var body contract.RequestAttendanceCorrection
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.correct(r.Context(), user, r.PathValue("id"), body)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

func (h handler) setAbsence(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	var body contract.RequestAttendanceAbsence
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.setAbsence(r.Context(), user, body)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

func (h handler) correctionReport(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	page, take := intQuery(r, "page"), intQuery(r, "take")
	out, err := h.svc.correctionReport(r.Context(), user, r.URL.Query().Get("month"), page, take)
	if err != nil {
		return err
	}
	out.Query = echoQuery(r, page, take, "month")
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
