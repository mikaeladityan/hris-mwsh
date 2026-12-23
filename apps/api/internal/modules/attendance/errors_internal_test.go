package attendance

import (
	"errors"
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// api.md → Error cases: each code has the documented status. A client keys on the code, so a drift is a contract break.
func TestDomainErrorsHaveTheDocumentedStatus(t *testing.T) {
	cases := map[string]int{
		CodeAlreadyClockedIn:       http.StatusConflict,
		CodeBreakAlreadyOpen:       http.StatusConflict,
		CodeStaleVersion:           http.StatusConflict,
		CodeVersionInUse:           http.StatusConflict,
		CodeIdempotencyConflict:    http.StatusConflict,
		CodePayloadTooLarge:        http.StatusRequestEntityTooLarge,
		CodeNoPlannedWork:          http.StatusUnprocessableEntity,
		CodeDayOff:                 http.StatusUnprocessableEntity,
		CodeOutsideEmployment:      http.StatusUnprocessableEntity,
		CodeNoGeofence:             http.StatusUnprocessableEntity,
		CodeOutsideWindow:          http.StatusUnprocessableEntity,
		CodeLowAccuracy:            http.StatusUnprocessableEntity,
		CodeChallengeInvalid:       http.StatusUnprocessableEntity,
		CodeNoteRequired:           http.StatusUnprocessableEntity,
		CodeSuspiciousPunch:        http.StatusUnprocessableEntity,
		CodePrivacyNotAcknowledged: http.StatusUnprocessableEntity,
		CodeNotClockedIn:           http.StatusUnprocessableEntity,
		CodeNoOpenBreak:            http.StatusUnprocessableEntity,
		CodeRecordClosed:           http.StatusUnprocessableEntity,
		CodeFilterTooBroad:         http.StatusUnprocessableEntity,
		CodeRangeTooLong:           http.StatusUnprocessableEntity,
		CodeDeadlinePassed:         http.StatusUnprocessableEntity,
		CodeRateLimited:            http.StatusTooManyRequests,
		CodeNotFound:               http.StatusNotFound,
	}
	for code, status := range cases {
		err := domainError(code, "pesan")
		var app *httpx.AppError
		if !errors.As(err, &app) {
			t.Fatalf("%s: %T is not an AppError", code, err)
		}
		if app.Status != status || app.Code != code {
			t.Errorf("%s: status %d code %q, want status %d", code, app.Status, app.Code, status)
		}
	}
}

// An unknown code is a programming error: it must not turn into a silent 500-less answer.
func TestDomainErrorOfAnUnknownCodePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("an unknown code must panic")
		}
	}()
	_ = domainError("NOT_A_CODE", "x")
}

// AC62: a missing id and an out-of-scope id give one body, so a caller cannot tell them apart.
func TestNotFoundBodyIsOneBody(t *testing.T) {
	a, b := errRecordNotFound(), errRecordNotFound()
	if *a != *b {
		t.Fatalf("bodies differ: %+v %+v", a, b)
	}
	if a.Status != http.StatusNotFound || a.Code != CodeNotFound {
		t.Fatalf("not found = %+v", a)
	}
}
