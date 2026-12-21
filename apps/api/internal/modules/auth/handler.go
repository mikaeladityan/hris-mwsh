package auth

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

// maxSessionBody is the largest body of refresh and logout: a refresh token is a few hundred bytes.
const maxSessionBody = 16 * 1024

// cookiePath scopes the refresh cookie to the auth routes.
const cookiePath = "/api/auth"

type handler struct {
	svc          *service
	cfg          config.Config
	cookieDomain string
}

// device reads the caller from the request. The client IP is the one that the BFF saw (middleware.ClientIP).
func device(r *http.Request) Device {
	ip := middleware.ClientIPFrom(r.Context())
	if ip == "" {
		ip = "127.0.0.1"
	}
	ua := r.Header.Get("User-Agent")
	if ua == "" {
		ua = "unknown"
	}
	if runes := []rune(ua); len(runes) > maxUserAgent {
		ua = string(runes[:maxUserAgent])
	}
	return Device{IP: ip, UserAgent: ua}
}

func decodeJSON(r *http.Request, into any) error {
	if err := json.NewDecoder(r.Body).Decode(into); err != nil {
		return httpx.BadRequest("Request body could not be read", "")
	}
	return nil
}

// refreshCookie is the refresh cookie. Outside production it is not Secure, so a local HTTP client keeps it.
func (h *handler) refreshCookie(value string, maxAgeSec int) *http.Cookie {
	c := &http.Cookie{ //nolint:gosec // Secure is on in production; a local HTTP client needs it off
		Name:     h.cfg.RefreshCookieName,
		Value:    value,
		Path:     cookiePath,
		MaxAge:   maxAgeSec,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   h.cfg.IsProduction(),
	}
	if h.cfg.IsProduction() {
		c.Domain = h.cookieDomain
	}
	if maxAgeSec == 0 {
		c.MaxAge = -1 // Max-Age=0
		c.Expires = time.Unix(0, 0)
	}
	return c
}

// refreshToken is the body token, else the cookie.
func (h *handler) refreshToken(r *http.Request, body contract.RequestRefresh) string {
	if body.RefreshToken != nil {
		return *body.RefreshToken
	}
	if c, err := r.Cookie(h.cfg.RefreshCookieName); err == nil {
		return c.Value
	}
	return ""
}

// loginBody is RequestLogin with a plain email: the request validator does not check `format: email`, so
// the handler does, and answers 422 as the zod schema did.
type loginBody struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func validEmail(s string) bool {
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Address == s
}

func (h *handler) login(w http.ResponseWriter, r *http.Request) error {
	var in loginBody
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if !validEmail(in.Email) {
		return httpx.Validation("Validasi gagal", []map[string]any{
			{"code": "invalid_format", "path": []any{"email"}, "message": "Invalid email address"},
		})
	}
	session, err := h.svc.Login(r.Context(), strings.ToLower(in.Email), in.Password, device(r))
	if err != nil {
		return err
	}
	http.SetCookie(w, h.refreshCookie(session.RefreshToken, session.RefreshTokenExpiresIn))
	httpx.WriteSuccess(w, http.StatusOK, session)
	return nil
}

// refreshAnswer is the data of a refresh: the session of the contract, and the account of the rotated token.
type refreshAnswer struct {
	contract.AuthSession
	AccountID string `json:"accountId"`
}

func (h *handler) refresh(w http.ResponseWriter, r *http.Request) error {
	var in contract.RequestRefresh
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	res, err := h.svc.Refresh(r.Context(), h.refreshToken(r, in), device(r))
	if err != nil {
		return err
	}
	http.SetCookie(w, h.refreshCookie(res.RefreshToken, res.RefreshTokenExpiresIn))
	httpx.WriteSuccess(w, http.StatusOK, refreshAnswer(res))
	return nil
}

func (h *handler) logout(w http.ResponseWriter, r *http.Request) error {
	var in contract.RequestRefresh
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	email, err := h.svc.Logout(r.Context(), h.refreshToken(r, in))
	if err != nil {
		return err
	}
	if email != "" {
		h.svc.logActivity(r.Context(), email, activity.Logout, activityLogout)
	}
	http.SetCookie(w, h.refreshCookie("", 0))
	httpx.WriteSuccess(w, http.StatusOK, contract.OkResult{Ok: true})
	return nil
}

func (h *handler) me(w http.ResponseWriter, r *http.Request) error {
	user, ok := platformauth.UserFrom(r.Context())
	if !ok {
		return httpx.Unauthorized("", "")
	}
	me, err := h.svc.Me(r.Context(), user.ID)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, me)
	return nil
}

// errReader fails every read with err.
type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

// refreshIdentity buckets the refresh limiter by the account of a live refresh token, including when its
// access token has expired. The body-before-cookie precedence matches the handler. Anything else (no token,
// a token that is revoked or unreadable) stays in the bucket of the client IP, so a bad credential cannot
// choose its own quota. The body is read once and put back for the validator.
func (h *handler) refreshIdentity(r *http.Request) (string, bool) {
	ip := middleware.ClientIPFrom(r.Context())
	if ip == "" {
		ip, _, _ = net.SplitHostPort(r.RemoteAddr)
	}
	if r.Body == nil {
		return ip, true
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		// The read error (the 413 of the body limit) comes back when the validator reads the body.
		r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(raw), errReader{err}))
		return ip, true
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	var in contract.RequestRefresh
	if json.Unmarshal(raw, &in) != nil {
		return ip, true
	}
	token := h.refreshToken(r, in)
	if token == "" {
		return ip, true
	}
	claims, err := h.svc.tokens.DecryptRefresh(token)
	if err != nil || claims.Sub == "" || claims.JTI == "" || claims.FID == "" {
		return ip, true
	}
	if account := h.svc.refreshRateLimitAccount(r.Context(), claims); account != "" {
		return "account:" + account, true
	}
	return ip, true
}
