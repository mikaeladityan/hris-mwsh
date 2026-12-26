package permohonan

// Pure tests of the create service helpers (plan T84): the request body decoder (AB7), the request hash (S11), and the
// storage key extension (S19). The submit transaction has its own DB tests in service_create_db_test.go.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// D03 (tobp2-r3-r3-s1-F1): the objects go only when the transaction surely rolled back. A COMMIT whose answer was lost
// (a broken connection) is unknown, and the objects stay.
func TestTransactionSurelyRolledBack(t *testing.T) {
	commitErr := func(err error) error { return fmt.Errorf("db: commit: %w", err) }
	cases := []struct {
		name     string
		err      error
		bodyDone bool
		want     bool
	}{
		{"the body failed", errors.New("body"), false, true},
		{"commit refused by PostgreSQL", commitErr(&pgconn.PgError{Code: "P0001"}), true, true},
		{"commit answered ROLLBACK", commitErr(pgx.ErrTxCommitRollback), true, true},
		{"08007 transaction resolution unknown", commitErr(&pgconn.PgError{Code: "08007"}), true, false},
		{"40003 statement completion unknown", commitErr(&pgconn.PgError{Code: "40003"}), true, false},
		{"serialization failure 40001 proves a rollback", commitErr(&pgconn.PgError{Code: "40001"}), true, true},
		{"connection failure class 08", commitErr(&pgconn.PgError{Code: "08006"}), true, false},
		{"admin shutdown 57P01", commitErr(&pgconn.PgError{Code: "57P01"}), true, false},
		{"commit answer lost", commitErr(io.ErrUnexpectedEOF), true, false},
		{"commit cancelled", commitErr(context.Canceled), true, false},
	}
	for _, c := range cases {
		if got := transactionSurelyRolledBack(c.err, c.bodyDone); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// TestCreateTamperedBody_AB7 (L-AB1): a body that carries a field of authority gives 422 and the decoder returns no
// form. The submit never sees such a body, so it writes no row.
func TestCreateTamperedBody_AB7(t *testing.T) {
	valid := `{"idempotency_key":"7b1c2d3e-0000-4000-8000-000000000001","kind":"TIME_OFF","leave_type_id":"7b1c2d3e-0000-4000-8000-000000000002","start_date":"2027-01-18"}`
	if _, err := decodeCreateBody([]byte(valid)); err != nil {
		t.Fatalf("a valid body: %v", err)
	}
	for _, field := range []string{`"status":"APPROVED"`, `"units":99`, `"bucket":"ANNUAL"`, `"approver":"emp1"`, `"steps":[{"step_order":1}]`, `"employee_id":"emp2"`} {
		raw := valid[:len(valid)-1] + "," + field + "}"
		_, err := decodeCreateBody([]byte(raw))
		var app *httpx.AppError
		if !errors.As(err, &app) || app.Status != 422 {
			t.Errorf("body with %s: error %v, want a 422", field, err)
		}
	}
	for name, raw := range map[string]string{
		"two values": valid + valid,
		"not json":   `nope`,
		"empty":      ``,
	} {
		_, err := decodeCreateBody([]byte(raw))
		var app *httpx.AppError
		if !errors.As(err, &app) || app.Status != 422 {
			t.Errorf("%s: error %v, want a 422", name, err)
		}
	}
}

func baseForm() formInput {
	return formInput{
		EmployeeID: "emp1", Kind: store.PermohonanKindTIMEOFF, LeaveTypeID: "type-annual",
		StartDate: time.Date(2027, 1, 18, 0, 0, 0, 0, time.UTC), EndDate: time.Date(2027, 1, 20, 0, 0, 0, 0, time.UTC),
		DayPart: store.PermohonanDayPartFULL, Reason: "Acara keluarga",
	}
}

func TestCreateRequestHashIsStable(t *testing.T) {
	a, b := baseForm(), baseForm()
	if requestHash(a) != requestHash(b) {
		t.Fatal("the same form gave two hashes")
	}
	// An omitted day part and FULL are the same request.
	b.DayPart = ""
	if requestHash(a) != requestHash(b) {
		t.Fatal("an empty day part and FULL gave two hashes")
	}
}

func TestCreateRequestHashChangesWithEveryField(t *testing.T) {
	base := requestHash(baseForm())
	changes := map[string]func(*formInput){
		"employee":  func(f *formInput) { f.EmployeeID = "emp2" },
		"type":      func(f *formInput) { f.LeaveTypeID = "type-sick" },
		"start":     func(f *formInput) { f.StartDate = f.StartDate.AddDate(0, 0, 1) },
		"end":       func(f *formInput) { f.EndDate = f.EndDate.AddDate(0, 0, 1) },
		"part":      func(f *formInput) { f.DayPart = store.PermohonanDayPartMORNING },
		"reason":    func(f *formInput) { f.Reason = "Lain" },
		"on behalf": func(f *formInput) { f.OnBehalf, f.OnBehalfReason = true, "Karyawan sedang sakit" },
		"attachment": func(f *formInput) {
			f.Attachments = []attachmentInput{{Name: "a.pdf", ContentType: "application/pdf", Data: []byte("x")}}
		},
		"proposed in": func(f *formInput) { at := time.Date(2027, 1, 18, 8, 0, 0, 0, time.UTC); f.ProposedIn = &at },
	}
	for name, change := range changes {
		f := baseForm()
		change(&f)
		if requestHash(f) == base {
			t.Errorf("a change of %s kept the hash", name)
		}
	}
	// The reason of an on-behalf request counts alone: the same flag with another reason is another request
	// (tobp2-r1-r1-s29-F2).
	behalfA, behalfB := baseForm(), baseForm()
	behalfA.OnBehalf, behalfA.OnBehalfReason = true, "Karyawan sedang sakit"
	behalfB.OnBehalf, behalfB.OnBehalfReason = true, "Karyawan sedang cuti melahirkan"
	if requestHash(behalfA) == requestHash(behalfB) {
		t.Error("two on-behalf reasons gave one hash")
	}
	// The content of a file counts, not only its name.
	one, two := baseForm(), baseForm()
	one.Attachments = []attachmentInput{{Name: "a.pdf", ContentType: "application/pdf", Data: []byte("x")}}
	two.Attachments = []attachmentInput{{Name: "a.pdf", ContentType: "application/pdf", Data: []byte("y")}}
	if requestHash(one) == requestHash(two) {
		t.Error("two different files gave one hash")
	}
}

func TestCreateAttachmentExtension(t *testing.T) {
	for mime, want := range map[string]string{"image/jpeg": "jpg", "image/png": "png", "application/pdf": "pdf"} {
		if got := attachmentExt(mime); got != want {
			t.Errorf("%s: %q, want %q", mime, got, want)
		}
	}
	if got := attachmentExt("text/html"); got != "bin" {
		t.Errorf("an unknown type gave %q, want bin", got)
	}
}

func TestCreateProcessKeyPerKind(t *testing.T) {
	for kind, want := range map[store.PermohonanKind]string{
		store.PermohonanKindTIMEOFF:    "permohonan.time_off",
		store.PermohonanKindDAYCHANGE:  "permohonan.day_change",
		store.PermohonanKindATTENDANCE: "permohonan.attendance",
	} {
		if got, ok := processKey(kind); !ok || got != want {
			t.Errorf("%s: %q %v, want %q", kind, got, ok, want)
		}
	}
	if _, ok := processKey(store.PermohonanKindCANCELLATION); ok {
		t.Error("a CANCELLATION has no create process: it follows the process of its target (T47)")
	}
}
