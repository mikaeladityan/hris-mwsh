package schedule

import (
	"errors"
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// q27-F1: only the 404 of the access rule becomes "Lokasi tidak ditemukan"; an operational error keeps its kind (S05).
func TestLocationDenied(t *testing.T) {
	var appErr *httpx.AppError
	denied := locationDenied(notFoundRoster())
	if !errors.As(denied, &appErr) || appErr.Status != http.StatusNotFound || appErr.Message != locationNotFoundMsg {
		t.Fatalf("access denial = %v, want 404 %q", denied, locationNotFoundMsg)
	}
	boom := errors.New("connection lost")
	if got := locationDenied(boom); !errors.Is(got, boom) {
		t.Fatalf("operational error = %v, want it unchanged", got)
	}
	if locationDenied(nil) != nil {
		t.Fatal("nil must stay nil")
	}
}
