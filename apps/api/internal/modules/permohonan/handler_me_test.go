package permohonan

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
)

const goodKey = "0f8fad5b-d9cb-469f-a165-70867728950e"

// AC29, api.md: every body refuses an unknown field with 422. The check is in the handler too, so a body that the
// request validator did not see (multipart) is held to the same rule.
func TestDecodeStrictRefusesUnknownField(t *testing.T) {
	var body contract.RequestPermohonanCancel
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"idempotency_key":"`+goodKey+`","note":"x"}`))
	wantApp(t, decodeStrict(req.Body, &body), http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	// s3-F2: a name that differs only in case is not the contract name.
	req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"IDEMPOTENCY_KEY":"`+goodKey+`"}`))
	wantApp(t, decodeStrict(req.Body, &body), http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	// s3-F1: a stray closing brace, a stray bracket, or a second value after the first value is 400.
	for _, tail := range []string{`}`, `]`, ` {}`} {
		req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"idempotency_key":"`+goodKey+`"}`+tail))
		wantApp(t, decodeStrict(req.Body, &body), http.StatusBadRequest, "")
	}

	req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"idempotency_key":"`+goodKey+`"}`))
	if err := decodeStrict(req.Body, &body); err != nil || body.IdempotencyKey != goodKey {
		t.Fatalf("decode = %v, %+v", err, body)
	}
	req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"idempotency_key":`))
	wantApp(t, decodeStrict(req.Body, &body), http.StatusBadRequest, "")
}

// AC29, tobp2-r2-r2-s1-F1: the case check goes into a nested object and an array element. The two payloads differ only
// in the case of one property inside days[0].
func TestDecodeStrictRefusesOtherCaseInNestedObject(t *testing.T) {
	const head = `{"idempotency_key":"` + goodKey + `","days":[{"work_date":"2027-02-01",`
	var ok contract.RequestPermohonanCancellation
	if err := decodeStrict(strings.NewReader(head+`"day_part":"FULL"}]}`), &ok); err != nil || len(ok.Days) != 1 {
		t.Fatalf("decode = %v, %+v", err, ok)
	}
	var bad contract.RequestPermohonanCancellation
	wantApp(t, decodeStrict(strings.NewReader(head+`"DAY_PART":"FULL"}]}`), &bad), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
}

// AC29, tobp2-r3-r3-s0-F1: a property that appears twice is checked at every occurrence. The wrong case is only in the
// first days array; the second one is clean.
func TestDecodeStrictChecksEveryOccurrenceOfARepeatedProperty(t *testing.T) {
	raw := `{"idempotency_key":"` + goodKey + `","days":[{"work_date":"2027-02-01","DAY_PART":"FULL"}],` +
		`"days":[{"work_date":"2027-02-01","day_part":"FULL"}]}`
	var body contract.RequestPermohonanCancellation
	wantApp(t, decodeStrict(strings.NewReader(raw), &body), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
}

func TestKeyMustBeGUID(t *testing.T) {
	for _, key := range []string{"", "abc", goodKey + "x", strings.Repeat("a", 65)} {
		wantApp(t, checkKey(key), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}
	if err := checkKey(strings.ToUpper(goodKey)); err != nil {
		t.Fatalf("an upper-case GUID is valid: %v", err)
	}
}

func TestFormBodyMapsFields(t *testing.T) {
	var body contract.RequestPermohonanCreate
	raw := `{"kind":"TIME_OFF","leave_type_id":"t1","start_date":"2027-02-01","end_date":"2027-02-03","day_part":"FULL",
		"reason":"keluarga","idempotency_key":"` + goodKey + `","previous_request_id":"p1"}`
	if err := decodeStrict(strings.NewReader(raw), &body); err != nil {
		t.Fatal(err)
	}
	f := createForm(body, "emp-1")
	if f.EmployeeID != "emp-1" || f.Kind != store.PermohonanKindTIMEOFF || f.LeaveTypeID != "t1" || f.Reason != "keluarga" || f.PreviousRequestID != "p1" {
		t.Fatalf("form = %+v", f)
	}
	if !f.StartDate.Equal(time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)) || !f.EndDate.Equal(time.Date(2027, 2, 3, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("dates = %v %v", f.StartDate, f.EndDate)
	}
	if f.OnBehalf || f.DayPart != store.PermohonanDayPartFULL {
		t.Fatalf("form = %+v", f)
	}

	var att contract.RequestPermohonanCreate
	raw = `{"kind":"ATTENDANCE","work_date":"2027-02-01","attendance_kind":"FORGOT_CLOCK_IN","proposed_in":"2027-02-01T01:00:00.000Z","idempotency_key":"` + goodKey + `"}`
	if err := decodeStrict(strings.NewReader(raw), &att); err != nil {
		t.Fatal(err)
	}
	g := createForm(att, "emp-1")
	if g.AttendanceKind != attendanceports.RequestForgotClockIn || g.ProposedIn == nil || g.ProposedOut != nil {
		t.Fatalf("form = %+v", g)
	}
}

func multipartRequest(t *testing.T, parts func(w *multipart.Writer)) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	parts(w)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func filePart(t *testing.T, w *multipart.Writer, name, contentType string, data []byte) {
	t.Helper()
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="files"; filename="`+name+`"`)
	h.Set("Content-Type", contentType)
	part, err := w.CreatePart(h)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(data)
}

func payloadPart(t *testing.T, w *multipart.Writer, json string) {
	t.Helper()
	if err := w.WriteField("payload", json); err != nil {
		t.Fatal(err)
	}
}

var pngBytes = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

func TestReadMultipartCreate(t *testing.T) {
	req := multipartRequest(t, func(w *multipart.Writer) {
		payloadPart(t, w, `{"kind":"TIME_OFF","idempotency_key":"`+goodKey+`"}`)
		filePart(t, w, "surat.png", "image/png", pngBytes)
	})
	payload, files, err := readCreateMultipart(req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), "TIME_OFF") || len(files) != 1 || files[0].ContentType != "image/png" || !bytes.Equal(files[0].Data, pngBytes) {
		t.Fatalf("payload = %s, files = %+v", payload, files)
	}
}

// AB8: an unknown part, a missing payload, a fourth file, and a file above 5 MiB are refused before anything is stored.
func TestReadMultipartAbuse(t *testing.T) {
	unknown := multipartRequest(t, func(w *multipart.Writer) {
		payloadPart(t, w, `{}`)
		_ = w.WriteField("employee_id", "emp-2")
	})
	_, _, err := readCreateMultipart(unknown)
	wantApp(t, err, http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	missing := multipartRequest(t, func(w *multipart.Writer) { filePart(t, w, "a.png", "image/png", pngBytes) })
	_, _, err = readCreateMultipart(missing)
	wantApp(t, err, http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	many := multipartRequest(t, func(w *multipart.Writer) {
		payloadPart(t, w, `{}`)
		for range maxAttachments + 1 {
			filePart(t, w, "a.png", "image/png", pngBytes)
		}
	})
	_, _, err = readCreateMultipart(many)
	wantApp(t, err, http.StatusUnprocessableEntity, CodeAttachmentInvalid)

	huge := multipartRequest(t, func(w *multipart.Writer) {
		payloadPart(t, w, `{}`)
		filePart(t, w, "a.png", "image/png", append(append([]byte{}, pngBytes...), make([]byte, maxAttachmentBytes)...))
	})
	_, _, err = readCreateMultipart(huge)
	wantApp(t, err, http.StatusRequestEntityTooLarge, CodeFileTooLarge)
}
