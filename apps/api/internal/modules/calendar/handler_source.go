package calendar

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// failureMessages are the texts of the last failure on the status screen. The run row keeps the short code only.
var failureMessages = map[string]string{
	RunCodeFetchFailed:      "Sumber hari libur tidak dapat dibaca.",
	RunCodeParseFailed:      "Isi file sumber tidak sesuai bentuk yang diharapkan.",
	SyncCodeInvalidSnapshot: "Data dari sumber tidak valid.",
	SyncCodeDayTypeMissing:  "Tipe hari libur belum tersedia di daftar referensi.",
	SyncCodeNoApprovalFlow:  "Satu perusahaan belum memiliki alur persetujuan.",
	SyncCodeTooManyItems:    "Satu kalender memiliki lebih dari 100 perubahan.",
	SyncCodeRunNotActive:    "Sinkronisasi berhenti sebelum selesai.",
	SyncCodeInternal:        "Sinkronisasi gagal karena kesalahan sistem.",
}

func failureMessage(code string) string {
	if m, ok := failureMessages[code]; ok {
		return m
	}
	return failureMessages[SyncCodeInternal]
}

func sourceRunBody(r SourceRun) contract.ResponseCalendarSourceRun {
	return contract.ResponseCalendarSourceRun{
		Id: r.ID, Trigger: contract.CalendarSourceTrigger(r.Trigger), Kind: contract.CalendarSourceKind(r.Kind),
		Status: contract.CalendarRunStatus(r.Status), StartedAt: jsontime.Time(r.StartedAt), FinishedAt: jsonTimePtr(r.FinishedAt),
		ErrorCode: r.ErrorCode, RowsFetched: r.RowsFetched, RequestsCreated: r.RequestsCreated,
		SkippedOverrides: r.SkippedOverrides, SkippedPast: r.SkippedPast,
	}
}

// getSourceStatus answers from the database and the Settings. It makes no outbound call (BR24).
func (h handler) getSourceStatus(w http.ResponseWriter, r *http.Request) error {
	st, err := h.svc.SourceStatus(r.Context())
	if err != nil {
		return err
	}
	body := contract.ResponseCalendarSourceStatus{
		Enabled: st.Enabled, Configured: st.Configured, LastSuccessAt: jsonTimePtr(st.LastSuccessAt), NextRunAt: jsonTimePtr(st.NextRunAt),
	}
	if st.Host != "" {
		host := st.Host
		body.SourceHost = &host
	}
	if f := st.LastFailure; f != nil {
		body.LastFailure = &contract.CalendarSourceFailure{At: jsontime.Time(f.At), ErrorCode: f.ErrorCode, Message: failureMessage(f.ErrorCode)}
	}
	httpx.WriteSuccess(w, http.StatusOK, body)
	return nil
}

func (h handler) listSourceRuns(w http.ResponseWriter, r *http.Request) error {
	runs, err := h.svc.ListSourceRuns(r.Context())
	if err != nil {
		return err
	}
	items := make([]contract.ResponseCalendarSourceRun, 0, len(runs))
	for _, run := range runs {
		items = append(items, sourceRunBody(run))
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseCalendarSourceRunList{Items: items})
	return nil
}

// startSourceRun queues a run and its job and answers 202 at once. It makes no outbound call (BR24, C-AC36).
func (h handler) startSourceRun(w http.ResponseWriter, r *http.Request) error {
	run, err := h.svc.StartSourceRun(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusAccepted, sourceRunBody(run))
	return nil
}

// requireCSV answers 415 for a body that is not text/csv, before the validator reads it (the spec has no other body).
func requireCSV(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "text/csv" {
			httpx.WriteError(w, r, &httpx.AppError{Status: http.StatusUnsupportedMediaType, Class: "AppError", Code: "UNSUPPORTED_MEDIA_TYPE", Message: "Gunakan Content-Type text/csv"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// uploadSourceCSV reads the body (the body limit caps it at 64 KiB) and runs the upload. It makes no outbound call.
func (h handler) uploadSourceCSV(w http.ResponseWriter, r *http.Request) error {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var appErr *httpx.AppError
		if errors.As(err, &appErr) {
			return appErr // 413 from the body limit
		}
		return httpx.BadRequest("Request body could not be read", "")
	}
	res, err := h.svc.UploadSourceCSV(r.Context(), string(raw))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, contract.ResponseCalendarSourceCsv{
		RunId: res.RunID, Status: contract.ResponseCalendarSourceCsvStatusSUCCEEDED, RowsFetched: res.DaysRead,
		RequestsCreated: res.RequestsCreated, SkippedOverrides: res.SkippedOverrides, SkippedPast: res.SkippedPast,
	})
	return nil
}

func (h handler) listSourceDays(w http.ResponseWriter, r *http.Request) error {
	year, err := strconv.Atoi(r.URL.Query().Get("year"))
	if err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Query year is not a number")
	}
	days, err := h.svc.ListSourceDays(r.Context(), year)
	if err != nil {
		return err
	}
	items := make([]contract.ResponseCalendarSourceDay, 0, len(days))
	for _, d := range days {
		items = append(items, contract.ResponseCalendarSourceDay{
			SourceDate: openapi_types.Date{Time: d.Date}, DayKind: contract.CalendarSourceDayKind(d.Kind), Name: d.Name,
			RunFinishedAt: jsontime.Time(d.RunFinishedAt),
		})
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseCalendarSourceDayList{Items: items})
	return nil
}
