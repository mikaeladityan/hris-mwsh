package overtime

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// BR8, AC11: HR may only lower the proposal.
func TestVerifyMinutesRule(t *testing.T) {
	if err := checkVerifiedMinutes(60, 90); err != nil {
		t.Fatalf("60 of 90: %v", err)
	}
	if err := checkVerifiedMinutes(90, 90); err != nil {
		t.Fatalf("90 of 90: %v", err)
	}
	appError(t, checkVerifiedMinutes(100, 90), http.StatusUnprocessableEntity, CodeVerifyAboveProposal)
	// tobo-r1-s35-F1: a negative value is a validation error on verified_minutes, never a pass.
	err := checkVerifiedMinutes(-1, 60)
	appError(t, err, http.StatusUnprocessableEntity, "")
	if got := validationFields(t, err); len(got) != 1 || got[0] != "verified_minutes" {
		t.Fatalf("fields = %v, want [verified_minutes]", got)
	}
}

// validationFields lists the field paths of a validation AppError (tobo-r1-s36-F4).
func validationFields(t *testing.T, err error) []string {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) {
		t.Fatalf("error = %v, want an AppError", err)
	}
	issues, ok := app.Details.([]httpx.Issue)
	if !ok {
		t.Fatalf("details = %#v, want []httpx.Issue", app.Details)
	}
	var out []string
	for _, i := range issues {
		for _, p := range i.Path {
			if s, ok := p.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

// The reason rule of the contract (RequestOvertimeVerification): required when the value differs from the proposal or
// when the row corrects an earlier revision. The first verification at the proposal stores the automatic text.
func TestVerifyReasonRule(t *testing.T) {
	long := strings.Repeat("a", 1001)
	cases := []struct {
		name                                 string
		verified, proposed, expectedRevision int32
		reason                               string
		want, wantField                      string
	}{
		{name: "first, same as proposal, no reason: automatic text", verified: 90, proposed: 90, want: autoVerifyReason},
		{name: "first, same as proposal, own reason kept", verified: 90, proposed: 90, reason: "Sesuai catatan absensi", want: "Sesuai catatan absensi"},
		{name: "first, lower, reason kept", verified: 60, proposed: 90, reason: "Istirahat tidak dihitung", want: "Istirahat tidak dihitung"},
		{name: "first, lower, no reason", verified: 60, proposed: 90, wantField: "reason"},
		{name: "first, lower, blank reason", verified: 60, proposed: 90, reason: "          ", wantField: "reason"},
		{name: "correction back to the proposal needs a reason", verified: 90, proposed: 90, expectedRevision: 1, wantField: "reason"},
		{name: "correction with reason", verified: 90, proposed: 90, expectedRevision: 1, reason: "Koreksi: absensi sudah benar", want: "Koreksi: absensi sudah benar"},
		{name: "reason under 10 characters", verified: 60, proposed: 90, reason: "pendek", wantField: "reason"},
		{name: "reason over 1000 characters", verified: 60, proposed: 90, reason: long, wantField: "reason"},
		{name: "short reason on the automatic path is still refused", verified: 90, proposed: 90, reason: "pendek", wantField: "reason"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := verifyReason(c.verified, c.proposed, c.expectedRevision, c.reason)
			if c.wantField != "" {
				appError(t, err, http.StatusUnprocessableEntity, "")
				if fields := validationFields(t, err); len(fields) != 1 || fields[0] != c.wantField {
					t.Fatalf("fields = %v, want [%s]", fields, c.wantField)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("reason = %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

// S11: the request hash binds the target and every field of the body.
func TestVerifyHashBindsTheBody(t *testing.T) {
	base := verifyHash("r1", 60, "Istirahat tidak dihitung", 0)
	if base != verifyHash("r1", 60, "Istirahat tidak dihitung", 0) {
		t.Fatal("same body gives another hash")
	}
	for name, other := range map[string]string{
		"target":   verifyHash("r2", 60, "Istirahat tidak dihitung", 0),
		"minutes":  verifyHash("r1", 61, "Istirahat tidak dihitung", 0),
		"reason":   verifyHash("r1", 60, "Alasan lain yang cukup", 0),
		"revision": verifyHash("r1", 60, "Istirahat tidak dihitung", 1),
	} {
		if other == base {
			t.Fatalf("%s does not change the hash", name)
		}
	}
	if n := len(base); n < 1 || n > 128 {
		t.Fatalf("hash length %d is outside the column check", n)
	}
}
