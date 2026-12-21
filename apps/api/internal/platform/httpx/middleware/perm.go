package middleware

import (
	"net/http"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// RequirePerm answers 403 unless the user holds the key. A system account passes. Use a constant of
// package rbac for the key (S01). A missing user is 403, as in the TypeScript check.
func RequirePerm(key string) httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			user, _ := auth.UserFrom(r.Context())
			if !rbac.HasPerm(user, key) {
				return httpx.Forbidden("Permission required: "+key, "")
			}
			next.ServeHTTP(w, r)
			return nil
		})
	}
}

// RequireAnyPerm answers 403 unless the user holds at least one of the keys. A system account passes.
func RequireAnyPerm(keys ...string) httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			user, _ := auth.UserFrom(r.Context())
			if !rbac.HasAnyPerm(user, keys...) {
				return httpx.Forbidden("One permission required: "+strings.Join(keys, ", "), "")
			}
			next.ServeHTTP(w, r)
			return nil
		})
	}
}

// RequireSystem answers 403 unless the user is a system account (guard `system-only`).
func RequireSystem(next http.Handler) http.Handler {
	return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		user, _ := auth.UserFrom(r.Context())
		if !user.IsSystem {
			return httpx.Forbidden("Akses terbatas untuk Developer atau System position", "")
		}
		next.ServeHTTP(w, r)
		return nil
	})
}

// ForbidActAs answers 403 ACT_AS_BLOCKED during an act-as session (guard `forbid-act-as`). Put it
// after RequirePerm and before the request validator, so an unauthorized call still answers 403 FORBIDDEN first.
func ForbidActAs(next http.Handler) http.Handler {
	return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		if user, _ := auth.UserFrom(r.Context()); user.Act != nil {
			return httpx.Forbidden("Aksi ini tidak tersedia saat act-as", "ACT_AS_BLOCKED")
		}
		next.ServeHTTP(w, r)
		return nil
	})
}
