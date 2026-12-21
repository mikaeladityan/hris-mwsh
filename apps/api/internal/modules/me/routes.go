// Package me holds the self-service routes of the token account under /api/app/me: the profile and
// photo, the password, the addresses, the signature, the notifications, and act-as.
//
// These routes have no requirePerm (S01 exception): each one reads or writes only the rows of the token
// account (S05), and act-as checks its own capability. The routes that change the account refuse an
// act-as token (guard forbid-act-as).
package me

import (
	"encoding/json"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

type handler struct{ svc *service }

// requestUser is the account that authenticate put in the context. In an act-as session it is the target.
func requestUser(r *http.Request) (auth.User, error) {
	user, ok := auth.UserFrom(r.Context())
	if !ok {
		return auth.User{}, httpx.Unauthorized("", "")
	}
	return user, nil
}

// decodeBody reads a JSON body that the request validator accepted already.
func decodeBody(r *http.Request, into any) error {
	if err := json.NewDecoder(r.Body).Decode(into); err != nil {
		return httpx.BadRequest("Request body could not be read", "")
	}
	return nil
}

// Register mounts the me routes on mux.
//
// Chain per route: authenticate, requireActive, the guards of the operation (forbid-act-as,
// act-as-capability, the body limit), the request validator, the handler. The validator never runs before
// the 401 of authenticate or the 403 of a guard.
func Register(mux *http.ServeMux, d deps.Deps) {
	h := &handler{svc: newService(d)}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, guards ...httpx.Middleware) {
		chain := append([]httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive}, guards...)
		chain = append(chain, d.Validate)
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}
	forbid := middleware.ForbidActAs
	capability := d.Guard.RequireActAsCapability
	photoBody := middleware.BodyLimit(maxPhotoBody, "Ukuran multipart foto melebihi batas")
	signatureBody := middleware.BodyLimit(maxSignatureBody, "Ukuran multipart tanda tangan melebihi batas")

	route("GET /api/app/me", h.getProfile)
	route("PATCH /api/app/me", h.updateProfile, forbid)
	route("POST /api/app/me/photo", h.uploadPhoto, forbid, photoBody)
	route("DELETE /api/app/me/photo", h.deletePhoto, forbid)
	route("PATCH /api/app/me/password", h.changePassword, forbid)

	route("GET /api/app/me/act-as", h.actAsStatus)
	route("GET /api/app/me/act-as/targets", h.actAsTargets, capability)
	route("POST /api/app/me/act-as/session", h.actAsStart, capability)
	route("POST /api/app/me/act-as/session/resume", h.actAsResume, forbid)
	route("DELETE /api/app/me/act-as/session", h.actAsEnd)

	route("GET /api/app/me/addresses", h.listAddresses)
	route("POST /api/app/me/addresses", h.createAddress, forbid)
	route("PATCH /api/app/me/addresses/{id}", h.updateAddress, forbid)
	route("DELETE /api/app/me/addresses/{id}", h.deleteAddress, forbid)
	route("PATCH /api/app/me/addresses/{id}/default", h.setDefaultAddress, forbid)

	route("GET /api/app/me/notifications", h.listNotifications)
	route("GET /api/app/me/notifications/unread-count", h.countUnreadNotifications)
	route("POST /api/app/me/notifications/{slug}/read", h.markNotificationRead, forbid)

	route("GET /api/app/me/signature", h.getSignature)
	route("POST /api/app/me/signature", h.uploadSignature, forbid, signatureBody)
	route("DELETE /api/app/me/signature", h.deleteSignature, forbid)
}
