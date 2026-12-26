package permohonan

// The request bodies of the own routes and the multipart reader of the create route (plan T50). The request validator
// (OpenAPI) checks a JSON body first. A multipart payload never passes through it, so the code here holds the same
// rules: no unknown field, a GUID key, and the limits of the files (BR13, AB8, skill file-upload).

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"reflect"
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
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return malformedOr(err)
	}
	// A second value, or a stray `}` or `]` after the first one, is not one JSON value: only io.EOF is accepted.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	inner := json.NewDecoder(bytes.NewReader(raw))
	inner.DisallowUnknownFields()
	if err := inner.Decode(dst); err != nil {
		return malformedOr(err)
	}
	return refuseOtherCaseNames(raw, dst)
}

// malformedOr maps a decode error: broken JSON is 400, an unknown field is 422, a wrong type is 422.
func malformedOr(err error) error {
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

// refuseOtherCaseNames refuses a property name that matches a field only after case folding. encoding/json matches
// names without case, so `KIND` would pass DisallowUnknownFields. The contract names are exact (api.md → Every body
// refuses an unknown field). The allowed names come from the json tags of the generated request type.
func refuseOtherCaseNames(raw []byte, dst any) error {
	t := reflect.TypeOf(dst)
	if t == nil || t.Kind() != reflect.Pointer {
		return nil
	}
	return refuseOtherCaseIn(raw, t.Elem())
}

// refuseOtherCaseIn checks one JSON value against a type, and goes down into every nested object and every array
// element (tobp2-r2-r2-s1-F1). A value that is not an object or an array for the type is left to encoding/json.
func refuseOtherCaseIn(raw []byte, t reflect.Type) error {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil
		}
		for _, item := range items {
			if err := refuseOtherCaseIn(item, t.Elem()); err != nil {
				return err
			}
		}
	case reflect.Struct:
		fields := map[string]reflect.Type{}
		for f := range t.Fields() {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name != "" && name != "-" {
				fields[name] = f.Type
			}
		}
		props, ok := objectMembers(raw)
		if !ok {
			return nil
		}
		for _, p := range props {
			ft, known := fields[p.name]
			if !known {
				return errValidation("UNKNOWN_FIELD", "Isian tidak dikenal: "+p.name, p.name)
			}
			if err := refuseOtherCaseIn(p.value, ft); err != nil {
				return err
			}
		}
	}
	return nil
}

type objectMember struct {
	name  string
	value json.RawMessage
}

// objectMembers lists the members of a JSON object in source order and keeps a repeated name at each occurrence. A map
// would keep only the last one (tobp2-r3-r3-s0-F1). It reports false when the value is not an object.
func objectMembers(raw []byte) ([]objectMember, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, false
	}
	var members []objectMember
	for dec.More() {
		key, err := dec.Token()
		name, isString := key.(string)
		if err != nil || !isString {
			return nil, false
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, false
		}
		members = append(members, objectMember{name: name, value: value})
	}
	return members, true
}

// formFields are the fields that the form bodies share (preview and create, own and on behalf). It is the generated
// preview body of the contract. The server reads none of status, units, approver, or step: the type has no such field,
// so decodeStrict refuses them (AB7).
type formFields = contract.RequestPermohonanPreview

// previewForm maps the own preview body. The employee comes from the token (S05).
func previewForm(b contract.RequestPermohonanPreview, employeeID string) formInput {
	return formOf(b, employeeID)
}

// createForm maps the own create body.
func createForm(b contract.RequestPermohonanCreate, employeeID string) formInput {
	f := formOf(formFields{
		Kind: b.Kind, LeaveTypeId: b.LeaveTypeId, StartDate: b.StartDate, EndDate: b.EndDate, DayPart: b.DayPart, WorkDate: b.WorkDate,
		ChangeKind: b.ChangeKind, CustomStart: b.CustomStart, CustomEnd: b.CustomEnd, AttendanceKind: b.AttendanceKind,
		ProposedIn: b.ProposedIn, ProposedOut: b.ProposedOut, Reason: b.Reason,
	}, employeeID)
	if b.PreviousRequestId != nil {
		f.PreviousRequestID = *b.PreviousRequestId
	}
	return f
}

// onBehalfPreviewForm maps the HR preview body. The employee comes from the body: the service checks it against the
// company access list (S05).
func onBehalfPreviewForm(b contract.RequestPermohonanPreviewOnBehalf) formInput {
	return formOf(formFields{
		Kind: b.Kind, LeaveTypeId: b.LeaveTypeId, StartDate: b.StartDate, EndDate: b.EndDate, DayPart: b.DayPart, WorkDate: b.WorkDate,
		ChangeKind: b.ChangeKind, CustomStart: b.CustomStart, CustomEnd: b.CustomEnd, AttendanceKind: b.AttendanceKind,
		ProposedIn: b.ProposedIn, ProposedOut: b.ProposedOut, Reason: b.Reason,
	}, b.EmployeeId)
}

// onBehalfCreateForm maps the HR create body.
func onBehalfCreateForm(b contract.RequestPermohonanCreateOnBehalf) formInput {
	f := formOf(formFields{
		Kind: b.Kind, LeaveTypeId: b.LeaveTypeId, StartDate: b.StartDate, EndDate: b.EndDate, DayPart: b.DayPart, WorkDate: b.WorkDate,
		ChangeKind: b.ChangeKind, CustomStart: b.CustomStart, CustomEnd: b.CustomEnd, AttendanceKind: b.AttendanceKind,
		ProposedIn: b.ProposedIn, ProposedOut: b.ProposedOut, Reason: b.Reason,
	}, b.EmployeeId)
	f.OnBehalfReason = b.OnBehalfReason
	if b.PreviousRequestId != nil {
		f.PreviousRequestID = *b.PreviousRequestId
	}
	return f
}

// formOf copies the fields into the input of the service. A missing key stays the zero value, which the service reads as
// "not sent". The employee comes from the token, never from the body (S05).
func formOf(b formFields, employeeID string) formInput {
	f := formInput{EmployeeID: employeeID, Kind: store.PermohonanKind(b.Kind)}
	if b.LeaveTypeId != nil {
		f.LeaveTypeID = *b.LeaveTypeId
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
// a missing payload, a fourth file, and a file above 5 MiB are refused before any byte reaches storage. The service
// needs every file of the request together (it checks them all before the first write). The memory is bounded: 3 files
// of 5 MiB, inside the body limit of the route (AB8).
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
		files = append(files, attachmentInput{Name: rawFilename(h), ContentType: h.Header.Get("Content-Type"), Data: data})
	}
	return []byte(payload[0]), files, nil
}

// rawFilename is the filename parameter of the Content-Disposition header as the client sent it. FileHeader.Filename
// already went through filepath.Base, which hides a path in the name; checkAttachments needs the raw value (AB8).
func rawFilename(h *multipart.FileHeader) string {
	if _, params, err := mime.ParseMediaType(h.Header.Get("Content-Disposition")); err == nil {
		if name, ok := params["filename"]; ok {
			return name
		}
	}
	return h.Filename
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
