package calendar

import (
	"encoding/json"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

// The entry import routes (api.md endpoints 20 to 24, calendar BR40 to BR53). Each needs `calendar:manage`.

const (
	entryImportTemplateFile    = "template-hari-kalender.csv"
	entryImportTemplateVersion = 1
	// entryImportMaxBody is the largest multipart body that the route accepts: the top of the range of
	// `calendar.import.max_file_kib` (2,048 KiB) and room for the framing. The reader applies the real Settings cap (S06).
	entryImportMaxBody = (2048 << 10) + (64 << 10)
)

// entryImportNoteRows follow the header in the template. The reader skips every row that starts with `#` (BR50).
var entryImportNoteRows = [][]string{
	{"#PETUNJUK", "Baris yang diawali tanda # dilewati. Isi satu hari pada setiap baris. Tipe karyawan dipisah dengan |."},
	{"#MDL", "Kalender Kantor", "", "2027-05-14", "OFF", "HOLIDAY_COMPANY", "Hari Ulang Tahun Perusahaan", "", "", "TETAP|KONTRAK"},
}

// getEntryImportConfig answers the columns and the Settings values of BR45 at the call (endpoint 20).
func (h handler) getEntryImportConfig(w http.ResponseWriter, r *http.Request) error {
	limits, err := h.svc.EntryImportLimits(r.Context())
	if err != nil {
		return err
	}
	required := map[string]bool{}
	for _, c := range entryImportRequired {
		required[c] = true
	}
	columns := make([]contract.CalendarImportColumn, 0, len(entryImportHeaders))
	for _, name := range entryImportHeaders {
		columns = append(columns, contract.CalendarImportColumn{Name: name, Required: required[name]})
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseCalendarEntryImportConfig{
		TemplateVersion: entryImportTemplateVersion, Columns: columns, ListSeparator: entryListSeparator,
		MaxRows: limits.MaxRows, MaxItems: limits.MaxItems, MaxFileKib: limits.MaxFileKiB,
	})
	return nil
}

// getEntryImportTemplate sends the CSV template (endpoint 21). It writes no activity line.
func (h handler) getEntryImportTemplate(w http.ResponseWriter, _ *http.Request) error {
	return csvimport.ServeTemplate(w, entryImportTemplateFile, entryImportHeaders, entryImportNoteRows)
}

// previewEntryImport reads the file and the `reason` with the platform reader under the Settings caps, checks every
// row, and stores the run (endpoint 22). It makes no outbound call.
func (h handler) previewEntryImport(w http.ResponseWriter, r *http.Request) error {
	limits, err := h.svc.EntryImportLimits(r.Context())
	if err != nil {
		return err
	}
	table, fields, err := csvimport.ReadUpload(r, EntryImportSpec(),
		csvimport.Limits{MaxBytes: int64(limits.MaxFileKiB) << 10, MaxRows: limits.MaxRows},
		csvimport.UploadOptions{Fields: []string{"reason"}})
	if err != nil {
		return importUploadError(err)
	}
	preview, err := h.svc.PreviewEntryImport(r.Context(), table, fields["reason"])
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, preview)
	return nil
}

// executeEntryImport queues the job of a previewed run (endpoint 23).
func (h handler) executeEntryImport(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestCalendarImportExecute
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	enqueued, err := h.svc.ExecuteEntryImport(r.Context(), body.ImportId)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusAccepted, enqueued)
	return nil
}

// importStatusBody is `ImportRunStatus` with the result type of one import. The shared status type keeps the platform
// result, which has no module fields, so the module sets its own result type R here.
type importStatusBody[R any] struct {
	FailedCode *string                 `json:"failed_code"`
	ImportId   string                  `json:"import_id"`
	Progress   int                     `json:"progress"`
	Result     *R                      `json:"result"`
	State      contract.ImportRunState `json:"state"`
	TotalRows  int                     `json:"total_rows"`
}

// writeImportStatus answers the state, the progress, and the result of a run (endpoints 24 and 28). A previewed run
// answers 404 (importrun.ToStatus, BR47). normalize fills the empty lists of the result.
func writeImportStatus[R any](w http.ResponseWriter, run importrun.Run, normalize func(*R)) error {
	status, err := importrun.ToStatus(run)
	if err != nil {
		return importRunError(err)
	}
	body := importStatusBody[R]{
		FailedCode: status.FailedCode, ImportId: status.ImportId, Progress: status.Progress, State: status.State, TotalRows: status.TotalRows,
	}
	// An active run may hold a partial result for its retry: only a completed run shows a result.
	if run.State == importrun.StateCompleted && len(run.Result) > 0 {
		var result R
		if err := json.Unmarshal(run.Result, &result); err != nil {
			return err
		}
		normalize(&result)
		body.Result = &result
	}
	httpx.WriteSuccess(w, http.StatusOK, body)
	return nil
}

// getEntryImportStatus answers the state, the progress, and the result of a run of the actor (endpoint 24). A
// previewed run, a run of another account, module, or type, and an unknown id answer 404 (BR47).
func (h handler) getEntryImportStatus(w http.ResponseWriter, r *http.Request) error {
	run, err := h.svc.EntryImportRun(r.Context(), r.PathValue("import_id"))
	if err != nil {
		return err
	}
	return writeImportStatus(w, run, func(res *contract.EntryImportResult) {
		if res.Issues == nil {
			res.Issues = []contract.ImportRowIssue{}
		}
		if res.Requests == nil {
			res.Requests = []contract.EntryImportRequest{}
		}
	})
}
