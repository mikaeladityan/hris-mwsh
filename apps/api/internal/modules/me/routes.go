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
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/announcementread"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

type handler struct {
	svc *service
	// vapidPublicKey, reader, and zone serve GET /push/config and the register route. An empty key or a
	// nil reader means push is off.
	vapidPublicKey string
	reader         *settings.Reader
	zone           *time.Location
	// announcements serves the own announcement routes (platform/announcementread).
	announcements *announcementread.Service
	// notice answers the two privacy notice routes (platform/privacynotice).
	notice *privacynotice.Reader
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
	h := &handler{
		svc: newService(d), vapidPublicKey: d.Config.VAPIDPublicKey, zone: pushZone(d.Config.BusinessTimeZone),
		announcements: announcementread.New(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone),
	}
	if d.Pusher != nil {
		h.reader = d.Pusher.Reader
	}
	noticeSettings := h.reader
	if noticeSettings == nil {
		noticeSettings = settings.NewReader()
	}
	h.notice = privacynotice.New(noticeSettings, h.zone)

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, guards ...httpx.Middleware) {
		chain := append([]httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive}, guards...)
		chain = append(chain, d.Validate)
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}
	forbid := middleware.ForbidActAs
	capability := d.Guard.RequireActAsCapability
	photoBody := middleware.BodyLimit(maxPhotoBody, "Ukuran multipart foto melebihi batas")
	signatureBody := middleware.BodyLimit(maxSignatureBody, "Ukuran multipart tanda tangan melebihi batas")
	pushBody := middleware.BodyLimit(maxPushBody, "Ukuran body langganan notifikasi melebihi batas")
	pushRegisterLimit := middleware.RateLimit(pushRegisterLimiter(d))

	route("GET /api/app/me", h.getProfile)
	route("PATCH /api/app/me", h.updateProfile, forbid)
	route("POST /api/app/me/photo", h.uploadPhoto, forbid, photoBody)
	route("DELETE /api/app/me/photo", h.deletePhoto, forbid)
	route("PATCH /api/app/me/password", h.changePassword, forbid)
	route("PUT /api/app/me/username", h.setUsername, forbid)

	// Device sessions (docs/modules/auth/api.md): no RequirePerm (S01 exception), each route reads or ends only the rows
	// of the token account (S05). Order: ForbidActAs, the limiter, then RequireRecentAuth (SP-BR13, SP-BR19, SP-BR22).
	route("GET /api/app/me/sessions", h.listSessions, forbid)
	route("DELETE /api/app/me/sessions", h.endOtherSessions, forbid, middleware.RateLimit(endLimiter(d)), d.Guard.RequireRecentAuth)
	route("DELETE /api/app/me/sessions/{id}", h.endSession, forbid, middleware.RateLimit(endLimiter(d)), d.Guard.RequireRecentAuth)
	route("POST /api/app/me/reauth", h.reauth, forbid, middleware.RateLimit(reauthLimiter(d)),
		middleware.BodyLimit(maxReauthBody, "Ukuran body kata sandi melebihi batas"))

	route("GET /api/app/me/act-as", h.actAsStatus)
	route("GET /api/app/me/act-as/targets", h.actAsTargets, capability)
	// Starting act-as is a highly sensitive operation: it needs a password entry in the last 5 minutes (SP-BR13, Q4).
	route("POST /api/app/me/act-as/session", h.actAsStart, capability, d.Guard.RequireRecentAuth)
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

	route("GET /api/app/me/schedule", h.getSchedule)

	route("GET /api/app/me/signature", h.getSignature)
	route("POST /api/app/me/signature", h.uploadSignature, forbid, signatureBody)
	route("DELETE /api/app/me/signature", h.deleteSignature, forbid)

	// Own announcements (docs/modules/announcement/api.md #17 to #19): no RequirePerm (S01 exception); the employee is
	// the one of the token account. Only the acknowledge route changes data, so only it refuses act-as.
	route("GET /api/app/me/announcements", h.listAnnouncements)
	route("GET /api/app/me/announcements/{id}", h.getAnnouncement)
	route("POST /api/app/me/announcements/{id}/acknowledgements", h.acknowledgeAnnouncement, forbid,
		middleware.RateLimit(acknowledgeLimiter(d)), middleware.BodyLimit(maxAcknowledgeBody, "Ukuran body konfirmasi melebihi batas"))
	route("GET /api/app/me/privacy-notice", h.getPrivacyNotice)
	route("POST /api/app/me/privacy-notice/acknowledgements", h.acknowledgePrivacyNotice, forbid)

	route("GET /api/app/me/push/config", h.pushConfig)
	route("PUT /api/app/me/push/subscriptions", h.registerPush, forbid, pushRegisterLimit, pushBody)
	route("GET /api/app/me/push/subscriptions/{endpoint_hash}", h.getPushSubscription)
	route("DELETE /api/app/me/push/subscriptions/{endpoint_hash}", h.deletePushSubscription, forbid)
}
