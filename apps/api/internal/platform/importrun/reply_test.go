package importrun_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

// Settings BR59: the one mapping of the execute reply, shared by every module.
func TestEnqueueErrorMapsTheExecuteReply(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{importrun.ErrNotFound, http.StatusNotFound, ""},
		{importrun.ErrNotPreviewed, http.StatusConflict, ""},
		{importrun.ErrExpired, http.StatusBadRequest, importrun.CodePreviewExpired},
		{importrun.ErrNoValidRows, http.StatusBadRequest, importrun.CodeNoValidRows},
	} {
		var ae *httpx.AppError
		if !errors.As(importrun.EnqueueError(fmt.Errorf("wrapped: %w", c.err)), &ae) || ae.Status != c.status || (c.code != "" && ae.Code != c.code) {
			t.Errorf("%v: got %+v, want %d %q", c.err, ae, c.status, c.code)
		}
	}
	other := importrun.EnqueueError(errors.New("db down"))
	var ae *httpx.AppError
	if errors.As(other, &ae) {
		t.Fatalf("an unknown error must stay a plain error (500), got %+v", ae)
	}
}

func TestIssuesOfKeepsColumnAndParamsAndNeverReturnsNil(t *testing.T) {
	is := csvimport.NewIssues(0)
	if got := importrun.IssuesOf(is); got == nil || len(got) != 0 {
		t.Fatalf("no issues = %#v, want an empty slice", got)
	}
	is.Add(csvimport.Issue{Row: 3, Column: "code", Code: "X", Severity: csvimport.SeverityWarning, Params: map[string]string{"max": "9"}})
	is.Add(csvimport.Issue{Row: 4, Code: "Y"})

	got := importrun.IssuesOf(is)

	if len(got) != 2 || got[0].Column == nil || *got[0].Column != "code" || (*got[0].Params)["max"] != "9" || got[0].Severity != "WARNING" {
		t.Fatalf("first issue = %+v", got[0])
	}
	if got[1].Column != nil || got[1].Params != nil || got[1].Severity != "ERROR" {
		t.Fatalf("second issue = %+v", got[1])
	}
}
