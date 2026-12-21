package httpx_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// ADR 0013: the end row page × take is at most 10 000.
func TestCheckListWindow(t *testing.T) {
	for _, tc := range []struct {
		name       string
		page, take int
		refused    bool
	}{
		{"first page", 1, 25, false},
		{"exactly the window", 100, 100, false},
		{"one row over", 101, 100, true},
		{"deep page", 10_001, 1, true},
		{"large take", 20, 500, false},
		{"large take over", 21, 500, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := httpx.CheckListWindow(tc.page, tc.take)
			if (err != nil) != tc.refused {
				t.Fatalf("CheckListWindow(%d, %d) = %v, refused want %v", tc.page, tc.take, err, tc.refused)
			}
		})
	}
}

// The error is the 422 of the zod issue shape, on the path ["page"] (ADR 0013 BR4).
func TestCheckListWindowAnswersWithAValidationIssueOnPage(t *testing.T) {
	err := httpx.CheckListWindow(10_001, 1)

	var appErr *httpx.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("err = %T %v, want *httpx.AppError", err, err)
	}
	if appErr.Status != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", appErr.Status)
	}
	raw, _ := json.Marshal(appErr.Details)
	const want = `[{"code":"custom","path":["page"],"message":"Halaman melebihi batas data"}]`
	if string(raw) != want {
		t.Fatalf("details = %s, want %s", raw, want)
	}
}

func TestCheckListWindowDoesNotOverflow(t *testing.T) {
	if err := httpx.CheckListWindow(1<<31-1, 1<<31-1); err == nil {
		t.Fatal("a huge page × take must be refused")
	}
}
