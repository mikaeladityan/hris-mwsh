package permohonan

// The request bodies of the own routes and the multipart reader of the create route (plan T50). The request validator
// (OpenAPI) checks a JSON body first. A multipart payload never passes through it, so the code here holds the same
// rules: no unknown field, a GUID key, and the limits of the files (BR13, AB8, skill file-upload).

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// guidPattern is the 8-4-4-4-12 form of the contract (`z.guid()`): any hexadecimal digits, no version check.
var guidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// multipartMemory is how much of a multipart body stays in memory. A larger file part spills to a temporary file that
// the handler removes. The body limit of the route caps the whole body first.
const multipartMemory = 8 << 20

// checkKey refuses a key that is not a GUID. The key is the replay key of the command (S11).
func checkKey(key string) error {
	if !guidPattern.MatchString(key) {
		return errValidation("IDEMPOTENCY_KEY", "Kunci permintaan harus berupa GUID", "idempotency_key")
	}
	return nil
}

// decodeStrict reads one JSON value and refuses an unknown field with 422 (api.md → Every body refuses an unknown
// field). A body that is not JSON is 400, as the request validator answers.
func decodeStrict(src io.Reader, dst any) error {
	dec := json.NewDecoder(src)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var syntax *json.SyntaxError
		switch {
		case errors.As(err, &syntax), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
			return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
		case strings.HasPrefix(err.Error(), "json: unknown field"):
			return errValidation("UNKNOWN_FIELD", "Isian tidak dikenal: "+strings.TrimPrefix(err.Error(), "json: unknown field "), "")
		default:
			return errValidation("BODY", "Isi permintaan tidak valid")
		}
	}
	if dec.More() {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	return nil
}

// cancelBody is the body of `POST /me/requests/{id}/cancel`: the key only (RequestPermohonanCancel).
type cancelBody struct {
	IdempotencyKey string `json:"idempotency_key"`
}

// cancellationBody is the body of `POST /me/requests/{id}/cancellations` (RequestPermohonanCancellation).
type cancellationBody struct {
	IdempotencyKey string                               `json:"idempotency_key"`
	Days           []contract.PermohonanCancellationDay `json:"days"`
	Reason         *string                              `json:"reason"`
}

// formFields are the fields that the four form bodies share (preview and create, own and on behalf). The server reads
// none of status, units, approver, or step: the struct has no such field, so DisallowUnknownFields refuses them (AB7).
type formFields struct {
	Kind           contract.PermohonanFormKind       `json:"kind"`
	LeaveTypeID    *string                           `json:"leave_type_id"`
	StartDate      *contract.PermohonanDate          `json:"start_date"`
	EndDate        *contract.PermohonanDate          `json:"end_date"`
	DayPart        *contract.PermohonanDayPart       `json:"day_part"`
	WorkDate       *contract.PermohonanDate          `json:"work_date"`
	ChangeKind     *contract.PermohonanDayChangeKind `json:"change_kind"`
	CustomStart    *string                           `json:"custom_start"`
	CustomEnd      *string                           `json:"custom_end"`
	AttendanceKind *contract.AttendanceRequestKind   `json:"attendance_kind"`
	ProposedIn     *contract.PermohonanInstant       `json:"proposed_in"`
	ProposedOut    *contract.PermohonanInstant       `json:"proposed_out"`
	Reason         *string                           `json:"reason"`
}

// previewBody is the body of `POST /me/requests/preview`: the form with no key and no files.
type previewBody struct {
	formFields
}

// createBody is the body of `POST /me/requests`, as plain JSON or as the part `payload` of the multipart form.
type createBody struct {
	formFields
	IdempotencyKey    string  `json:"idempotency_key"`
	PreviousRequestID *string `json:"previous_request_id"`
}

func (b previewBody) form(employeeID string) formInput { return b.formFields.form(employeeID) }

func (b createBody) form(employeeID string) formInput {
	f := b.formFields.form(employeeID)
	if b.PreviousRequestID != nil {
		f.PreviousRequestID = *b.PreviousRequestID
	}
	return f
}

// form copies the fields into the input of the service. A missing key stays the zero value, which the service reads as
// "not sent". The employee comes from the token, never from the body (S05).
func (b formFields) form(employeeID string) formInput {
	f := formInput{EmployeeID: employeeID, Kind: store.PermohonanKind(b.Kind)}
	if b.LeaveTypeID != nil {
		f.LeaveTypeID = *b.LeaveTypeID
	}
	f.StartDate, f.EndDate, f.WorkDate = dateValue(b.StartDate), dateValue(b.EndDate), dateValue(b.WorkDate)
	if b.DayPart != nil {
		f.DayPart = store.PermohonanDayPart(*b.DayPart)
	}
	if b.ChangeKind != nil {
		f.ChangeKind = string(*b.ChangeKind)
	}
	if b.CustomStart != nil {
		f.CustomStart = *b.CustomStart
	}
	if b.CustomEnd != nil {
		f.CustomEnd = *b.CustomEnd
	}
	if b.AttendanceKind != nil {
		f.AttendanceKind = attendanceports.RequestKind(*b.AttendanceKind)
	}
	f.ProposedIn, f.ProposedOut = instantValueOf(b.ProposedIn), instantValueOf(b.ProposedOut)
	if b.Reason != nil {
		f.Reason = *b.Reason
	}
	return f
}

func dateValue(d *contract.PermohonanDate) time.Time {
	if d == nil {
		return time.Time{}
	}
	return d.Time
}

func instantValueOf(t *contract.PermohonanInstant) *time.Time {
	if t == nil {
		return nil
	}
	v := time.Time(*t)
	return &v
}

// readCreateMultipart reads the parts of the create form: one `payload` (JSON) and up to 3 `files`. Another part name,
// a missing payload, a fourth file, and a file above 5 MiB are refused before any byte reaches storage. The handler
// reads at most one file of 5 MiB at a time into memory (AB8).
func readCreateMultipart(r *http.Request) ([]byte, []attachmentInput, error) {
	if err := r.ParseMultipartForm(multipartMemory); err != nil { //nolint:gosec // the BodyLimit middleware of the route caps the body first
		var app *httpx.AppError
		if errors.As(err, &app) {
			return nil, nil, app
		}
		return nil, nil, errValidation("FORM", "Form pengajuan tidak dapat dibaca")
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()

	form := r.MultipartForm
	for name := range form.Value {
		if name != "payload" {
			return nil, nil, errValidation("UNKNOWN_FIELD", "Bagian form tidak dikenal: "+name, name)
		}
	}
	for name := range form.File {
		if name != "files" {
			return nil, nil, errValidation("UNKNOWN_FIELD", "Bagian form tidak dikenal: "+name, name)
		}
	}
	payload := form.Value["payload"]
	if len(payload) != 1 || strings.TrimSpace(payload[0]) == "" {
		return nil, nil, errValidation("PAYLOAD", "Bagian payload wajib ada satu kali", "payload")
	}
	headers := form.File["files"]
	if len(headers) > maxAttachments {
		return nil, nil, domainError(CodeAttachmentInvalid, "Maksimal 3 lampiran per pengajuan")
	}
	files := make([]attachmentInput, 0, len(headers))
	for _, h := range headers {
		if h.Size > maxAttachmentBytes {
			return nil, nil, domainError(CodeFileTooLarge, "Ukuran lampiran maksimal 5 MB")
		}
		data, err := readPart(h)
		if err != nil {
			return nil, nil, err
		}
		files = append(files, attachmentInput{Name: h.Filename, ContentType: h.Header.Get("Content-Type"), Data: data})
	}
	return []byte(payload[0]), files, nil
}

// readPart reads one file part. It stops one byte after the limit, so a header that lies about the size cannot fill the
// memory.
func readPart(h *multipart.FileHeader) ([]byte, error) {
	f, err := h.Open()
	if err != nil {
		return nil, fmt.Errorf("permohonan: open upload: %w", err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxAttachmentBytes+1))
	if err != nil {
		return nil, fmt.Errorf("permohonan: read upload: %w", err)
	}
	if len(data) > maxAttachmentBytes {
		return nil, domainError(CodeFileTooLarge, "Ukuran lampiran maksimal 5 MB")
	}
	return data, nil
}

// readCreateRequest reads the body of a create route into dst, as plain JSON or as a multipart form, and returns the
// files of the form. Both create routes (own and on behalf) use it.
func readCreateRequest(r *http.Request, dst any) ([]attachmentInput, error) {
	if !isMultipart(r) {
		return nil, decodeStrict(r.Body, dst)
	}
	payload, files, err := readCreateMultipart(r)
	if err != nil {
		return nil, err
	}
	if err := decodeStrict(strings.NewReader(string(payload)), dst); err != nil {
		return nil, err
	}
	return files, nil
}

// isMultipart reports whether the request is a multipart form. The create route also takes plain JSON.
func isMultipart(r *http.Request) bool {
	return strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data")
}
