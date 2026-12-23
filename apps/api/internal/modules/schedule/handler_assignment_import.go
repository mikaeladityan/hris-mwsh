package schedule

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

// The assignment import routes (api.md → CSV import of assignments, BR40 to BR45). Each needs `schedule:manage`.

const (
	assignmentImportTemplateVersion = 1
	// assignmentImportMaxBody is the largest multipart body that the preview route accepts: the ceiling of the platform
	// (csvimport.CeilingBytes) and room for the framing. The reader applies the real Settings cap (S06, S19).
	assignmentImportMaxBody = csvimport.CeilingBytes + (64 << 10)
	// assignmentImportPreviewPath is the path of the preview route under the module base.
	assignmentImportPreviewPath = "/assignments/import/preview"
)

// UploadPaths lists the routes that take a multipart body above the default body limit (app.go, S06, S19).
func UploadPaths() []string { return []string{basePath + assignmentImportPreviewPath} }

// requireMultipart answers 415 for a body that is not multipart, before the validator reads it.
func requireMultipart(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "multipart/form-data" {
			httpx.WriteError(w, r, &httpx.AppError{Status: http.StatusUnsupportedMediaType, Class: "AppError", Code: "UNSUPPORTED_MEDIA_TYPE", Message: "Gunakan Content-Type multipart/form-data"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// importUploadError maps a platform file error to its 400 or 413 body. Any other error passes on.
func importUploadError(err error) error {
	var fe *csvimport.FileError
	if errors.As(err, &fe) {
		return fe.AppError()
	}
	return err
}

// getAssignmentImportConfig answers the columns, the levels, and the Settings limits at the call (BR41, BR45).
func (h handler) getAssignmentImportConfig(w http.ResponseWriter, r *http.Request) error {
	lim, err := h.svc.AssignmentImportLimits(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseScheduleAssignmentImportConfig{
		TemplateVersion: assignmentImportTemplateVersion, Columns: AssignmentImportColumns(), TargetLevels: AssignmentImportLevels(),
		MaxRows: lim.MaxRows, MaxFileBytes: int(lim.MaxBytes),
	})
	return nil
}

// getAssignmentImportTemplate sends the CSV template. It writes no activity line.
func (h handler) getAssignmentImportTemplate(w http.ResponseWriter, _ *http.Request) error {
	return WriteAssignmentImportTemplate(w)
}

// previewAssignmentImport reads the file with the platform reader under the Settings caps, checks every row, and
// stores the run. It writes no assignment and makes no outbound call.
func (h handler) previewAssignmentImport(w http.ResponseWriter, r *http.Request) error {
	lim, err := h.svc.AssignmentImportLimits(r.Context())
	if err != nil {
		return err
	}
	table, _, err := csvimport.ReadUpload(r, AssignmentImportSpec(), lim, csvimport.UploadOptions{})
	if err != nil {
		return importUploadError(err)
	}
	preview, err := h.svc.PreviewAssignmentImport(r.Context(), table)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, preview)
	return nil
}

// executeAssignmentImport queues the job of a previewed run.
func (h handler) executeAssignmentImport(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleAssignmentImportExecute
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	enqueued, err := h.svc.ExecuteAssignmentImport(r.Context(), body.ImportId)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusAccepted, enqueued)
	return nil
}

// assignmentImportStatusBody is `ImportRunStatus` with the result type of this import. The shared status type keeps the
// platform result, which has no `closed`, so the module sets its own result type here.
type assignmentImportStatusBody struct {
	FailedCode *string                                  `json:"failed_code"`
	ImportId   string                                   `json:"import_id"`
	Progress   int                                      `json:"progress"`
	Result     *contract.ScheduleAssignmentImportResult `json:"result"`
	State      contract.ImportRunState                  `json:"state"`
	TotalRows  int                                      `json:"total_rows"`
}

// getAssignmentImportStatus answers the state, the progress, and the result of a run of the actor. A previewed run, a
// run of another account, module, or type, and an unknown id answer 404 (S05, AB15).
func (h handler) getAssignmentImportStatus(w http.ResponseWriter, r *http.Request) error {
	run, err := h.svc.AssignmentImportRun(r.Context(), r.PathValue("import_id"))
	if err != nil {
		return err
	}
	status, err := importrun.ToStatus(run)
	if err != nil {
		return importRunError(err)
	}
	body := assignmentImportStatusBody{
		FailedCode: status.FailedCode, ImportId: status.ImportId, Progress: status.Progress, State: status.State, TotalRows: status.TotalRows,
	}
	// An active run may hold a partial result for its retry: only a completed run shows a result.
	if run.State == importrun.StateCompleted && len(run.Result) > 0 {
		var result contract.ScheduleAssignmentImportResult
		if err := json.Unmarshal(run.Result, &result); err != nil {
			return err
		}
		if result.Issues == nil {
			result.Issues = []contract.ImportRowIssue{}
		}
		body.Result = &result
	}
	httpx.WriteSuccess(w, http.StatusOK, body)
	return nil
}
