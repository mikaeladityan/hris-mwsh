package permohonan

// The pieces of the submit that need no database (plan T84): the strict body decoder (AB7), the request hash that
// the replay compares (S11), the storage key extension (S19), and the workflow process of each kind (BR2).

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
)

// decodeCreateBody reads the JSON of a create request (the plain body, or the part "payload" of the multipart form).
// An unknown field gives 422: a body that carries "status", "units", "bucket", "approver", or a step never reaches the
// service, so the server computes every authority field itself (AB7, S10). The body holds one JSON value.
func decodeCreateBody(raw []byte) (contract.RequestPermohonanCreate, error) {
	var body contract.RequestPermohonanCreate
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		return contract.RequestPermohonanCreate{}, errValidation("BODY", "Isi permintaan tidak valid atau memuat isian yang tidak dikenal")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return contract.RequestPermohonanCreate{}, errValidation("BODY", "Isi permintaan harus satu objek JSON")
	}
	return body, nil
}

// hashedForm is the canonical form of a request. The key of the request is not in it, so the same key on another form
// is a reuse. A file counts by its digest, so the same key with another file is a reuse too.
type hashedForm struct {
	EmployeeID     string       `json:"employee_id"`
	Kind           string       `json:"kind"`
	LeaveTypeID    string       `json:"leave_type_id"`
	StartDate      string       `json:"start_date"`
	EndDate        string       `json:"end_date"`
	DayPart        string       `json:"day_part"`
	WorkDate       string       `json:"work_date"`
	ChangeKind     string       `json:"change_kind"`
	CustomStart    string       `json:"custom_start"`
	CustomEnd      string       `json:"custom_end"`
	AttendanceKind string       `json:"attendance_kind"`
	ProposedIn     string       `json:"proposed_in"`
	ProposedOut    string       `json:"proposed_out"`
	Reason         string       `json:"reason"`
	PreviousID     string       `json:"previous_request_id"`
	OnBehalf       bool         `json:"on_behalf"`
	OnBehalfReason string       `json:"on_behalf_reason"`
	Files          []hashedFile `json:"files"`
}

type hashedFile struct {
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	SHA256      string `json:"sha256"`
}

func dateText(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return dateOnly(t).Format(time.DateOnly)
}

func instantText(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// requestHash is the SHA-256 (hex) of the canonical form. An omitted day part is FULL, and an omitted end date is the
// start date, so two spellings of one request have one hash.
func requestHash(f formInput) string {
	part := string(f.DayPart)
	if part == "" {
		part = string(store.PermohonanDayPartFULL)
	}
	end := f.EndDate
	if end.IsZero() {
		end = f.StartDate
	}
	files := make([]hashedFile, 0, len(f.Attachments))
	for _, a := range f.Attachments {
		sum := sha256.Sum256(a.Data)
		files = append(files, hashedFile{Name: cleanAttachmentName(a.Name), ContentType: a.ContentType, SHA256: hex.EncodeToString(sum[:])})
	}
	raw, err := json.Marshal(hashedForm{
		EmployeeID: f.EmployeeID, Kind: string(f.Kind), LeaveTypeID: f.LeaveTypeID,
		StartDate: dateText(f.StartDate), EndDate: dateText(end), DayPart: part, WorkDate: dateText(f.WorkDate),
		ChangeKind: f.ChangeKind, CustomStart: f.CustomStart, CustomEnd: f.CustomEnd,
		AttendanceKind: string(f.AttendanceKind), ProposedIn: instantText(f.ProposedIn), ProposedOut: instantText(f.ProposedOut),
		Reason: f.Reason, PreviousID: f.PreviousRequestID, OnBehalf: f.OnBehalf, OnBehalfReason: f.OnBehalfReason, Files: files,
	})
	if err != nil {
		// A struct of strings, a bool, and a slice always marshals.
		panic("permohonan: request hash: " + err.Error())
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// attachmentExt is the extension of the storage key. The type is one that checkAttachments let pass.
func attachmentExt(mime string) string {
	switch mime {
	case "image/jpeg":
		return "jpg"
	case "image/png":
		return "png"
	case "application/pdf":
		return "pdf"
	default:
		return "bin"
	}
}

// The workflow processes of the three form kinds (BR2). A key is an identifier in the Settings catalog, not a business
// value: the steps and the limits stay in Settings (BR23). A CANCELLATION follows the process of its target (T47).
const (
	processTimeOff    = "permohonan.time_off"
	processDayChange  = "permohonan.day_change"
	processAttendance = "permohonan.attendance"
)

func processKey(kind store.PermohonanKind) (string, bool) {
	switch kind {
	case store.PermohonanKindTIMEOFF:
		return processTimeOff, true
	case store.PermohonanKindDAYCHANGE:
		return processDayChange, true
	case store.PermohonanKindATTENDANCE:
		return processAttendance, true
	default:
		return "", false
	}
}
