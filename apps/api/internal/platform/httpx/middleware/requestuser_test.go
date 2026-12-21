package middleware_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

func TestUserFromRequestReturnsTheContextUser(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(auth.WithUser(req.Context(), auth.User{ID: "acc-1"}))

	user, err := middleware.UserFromRequest(req)
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if user.ID != "acc-1" {
		t.Errorf("user.ID = %q, want acc-1", user.ID)
	}
}

// S01: a request that authenticate did not mark has no user. The answer is the 401 of the module copies.
func TestUserFromRequestWithoutUserIs401(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	user, err := middleware.UserFromRequest(req)
	var appErr *httpx.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("err = %v, want *httpx.AppError", err)
	}
	if appErr.Status != http.StatusUnauthorized || appErr.Message != "Unauthorized" || appErr.Code != "UNAUTHORIZED" {
		t.Errorf("error = %+v, want 401 UNAUTHORIZED \"Unauthorized\"", appErr)
	}
	if user.ID != "" {
		t.Errorf("user.ID = %q, want empty", user.ID)
	}
}
