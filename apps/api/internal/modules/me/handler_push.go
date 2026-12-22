package me

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

const (
	// maxPushBody bounds the register body: an endpoint of at most 2 KiB and two short keys (S06).
	maxPushBody = 8 << 10
	// pushRegisterRateMax and pushRegisterRateWindow limit the register route per account (S15).
	// One browser registers once per session, so 30 a minute leaves a wide margin.
	pushRegisterRateMax    = 30
	pushRegisterRateWindow = time.Minute
)

// pushRegisterLimiter returns the limiter of the register route: per account, off only under Env test (L190).
func pushRegisterLimiter(d deps.Deps) middleware.RateLimitOptions {
	return middleware.RateLimitOptions{
		Redis: d.Redis, Tokens: d.Tokens, Namespace: "me-push-register",
		MaxRequests: pushRegisterRateMax, Window: pushRegisterRateWindow, BlockDuration: pushRegisterRateWindow,
		Enabled: d.Config.Env != "test", EnableBlocking: false, EnableLogging: d.Config.IsProduction(),
	}
}

// pushConfig answers the Web Push configuration. Push is on only when the VAPID key is set (BR42) and the
// Settings list of types that push is not empty (BR35). An unreadable or missing value means off: this
// read never fails the screen.
func (h *handler) pushConfig(w http.ResponseWriter, r *http.Request) error {
	out := contract.ResponsePushConfig{}
	if h.vapidPublicKey != "" && h.pushTypesNotEmpty(r) {
		key := h.vapidPublicKey
		out = contract.ResponsePushConfig{Enabled: true, PublicKey: &key}
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// pushTypesNotEmpty reads the Settings list of types at the business date. A missing version, a value of
// another shape, and an empty list are all false. Only a database failure is logged.
func (h *handler) pushTypesNotEmpty(r *http.Request) bool {
	if h.reader == nil {
		return false
	}
	resolved, err := h.reader.Resolve(r.Context(), h.svc.pool, notify.KeyPushTypes, settings.Subject{}, h.businessDate())
	if err != nil {
		if !errors.Is(err, settings.ErrNoValue) {
			h.svc.log.WarnContext(r.Context(), "push config: read the types", "error", err)
		}
		return false
	}
	var value struct {
		Types []string `json:"types"`
	}
	if err := json.Unmarshal(resolved.Value, &value); err != nil {
		return false
	}
	return len(value.Types) > 0
}

// businessDate is today in the business time zone.
func (h *handler) businessDate() time.Time {
	now := h.svc.now().In(h.zone)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

// registerPush stores the subscription of the token account. The service writes the activity row.
func (h *handler) registerPush(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	var in contract.RequestPushSubscription
	if err := decodeBody(r, &in); err != nil {
		return err
	}
	out, err := h.svc.registerPush(r.Context(), user.ID, in, h.vapidPublicKey)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// getPushSubscription answers whether this browser is registered for the token account.
func (h *handler) getPushSubscription(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	out, err := h.svc.pushStatus(r.Context(), user.ID, r.PathValue("endpoint_hash"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// deletePushSubscription removes the own subscription of this browser. The service writes the activity row.
func (h *handler) deletePushSubscription(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	out, err := h.svc.deletePush(r.Context(), user.ID, r.PathValue("endpoint_hash"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// pushZone loads the business time zone. An empty or unknown name gives UTC.
func pushZone(name string) *time.Location {
	if name == "" {
		name = "Asia/Jakarta"
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return zone
}
