package middleware

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// UserFromRequest returns the account that Authenticate put in the request context.
// In an act-as session it is the target account. It returns a 401 when Authenticate did not run (S01).
func UserFromRequest(r *http.Request) (auth.User, error) {
	user, ok := auth.UserFrom(r.Context())
	if !ok {
		return auth.User{}, httpx.Unauthorized("", "")
	}
	return user, nil
}
