package middleware

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// ActivityWriter writes one activity log entry for an actor who has no request user, such as the
// end of an act-as session on the expiry path. A failure must not break the request: the guard
// logs it and goes on. The writer owns the 255-character cut of the description (BR12).
type ActivityWriter interface {
	LogFor(ctx context.Context, actorEmail, activity, description string) error
}

// GuardOptions are the dependencies of a Guard.
type GuardOptions struct {
	DB     store.DBTX
	Tokens *auth.Tokens
	ActAs  *rbac.ActAsStore
	// Activity may be nil: the end of an act-as session is then not logged.
	Activity ActivityWriter
	// Now may be nil: the clock is time.Now.
	Now func() time.Time
}

// Guard holds what Authenticate, RequireActive, and RequireActAsCapability need.
type Guard struct {
	q        *store.Queries
	tokens   *auth.Tokens
	actAs    *rbac.ActAsStore
	activity ActivityWriter
	now      func() time.Time
}

// NewGuard returns a Guard.
func NewGuard(o GuardOptions) *Guard {
	g := &Guard{q: store.New(o.DB), tokens: o.Tokens, actAs: o.ActAs, activity: o.Activity, now: o.Now}
	if g.now == nil {
		g.now = time.Now
	}
	return g
}

// StepUpWindow is how long a correct password entry opens the guarded routes (SP-BR13). It is a code invariant:
// a business user must not lengthen a security control in a screen.
const StepUpWindow = 5 * time.Minute

// RequireRecentAuth is the guard `step-up` (SP-BR9, SP-BR13). It passes only when the device session of the token has a
// password entry (`auth_sessions.reauth_at`) no older than StepUpWindow, inclusive at exactly the window. Else it answers
// 403 REAUTH_REQUIRED before the handler runs, so a refused call has no side effect. The browser sends no proof: the
// API reads the session row. A token with no family, a session that ended, or a session of another account fails closed.
// Put it after Authenticate and ForbidActAs (an act-as token has no family and is refused first with ACT_AS_BLOCKED).
func (g *Guard) RequireRecentAuth(next http.Handler) http.Handler {
	return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		user, ok := auth.UserFrom(r.Context())
		if !ok {
			return httpx.Unauthorized("", "")
		}
		if user.Fid == "" {
			return reauthRequired()
		}
		at, err := g.q.ReadSessionReauth(r.Context(), store.ReadSessionReauthParams{
			FamilyID: user.Fid, AccountID: user.ID, Now: pgtype.Timestamptz{Time: g.now(), Valid: true},
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return reauthRequired()
		}
		if err != nil {
			return fmt.Errorf("step-up: read reauth time: %w", err)
		}
		if !at.Valid || g.now().After(at.Time.Add(StepUpWindow)) {
			return reauthRequired()
		}
		next.ServeHTTP(w, r)
		return nil
	})
}

func reauthRequired() *httpx.AppError {
	return httpx.Forbidden("Masukkan kata sandi Anda untuk melanjutkan", "REAUTH_REQUIRED")
}

func actAsEnded() *httpx.AppError {
	return httpx.Unauthorized("Sesi act-as telah berakhir", "ACT_AS_ENDED")
}

func invalidToken() *httpx.AppError {
	return httpx.Unauthorized("Invalid or expired access token", "")
}

// Authenticate reads the bearer token and puts the request user and the token account in the
// context (ADR 0010, ADR 0007). One statement asks Postgres whether the token may pass: Postgres is
// the only authority, so a Redis failure neither ends nor keeps a token. An act-as token is checked
// against the real actor, so the actor's revocation ends it too.
func (g *Guard) Authenticate(next http.Handler) http.Handler {
	return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		header := r.Header.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			return httpx.Unauthorized("Bearer token required", "")
		}
		token := strings.TrimSpace(header[len("Bearer "):])
		if token == "" {
			return httpx.Unauthorized("Empty bearer token", "")
		}

		claims, err := g.tokens.DecryptAccess(token)
		if err != nil {
			if endErr := g.endExpiredActAs(ctx, token); endErr != nil {
				return endErr
			}
			return invalidToken()
		}

		accountID := claims.Sub
		if claims.Act != nil {
			accountID = claims.Act.Sub
		}
		params := store.ReadAuthStateParams{AccountID: accountID}
		if claims.IssuedAt != nil {
			params.IssuedAt = pgtype.Timestamptz{Time: *claims.IssuedAt, Valid: true}
		}
		if claims.Fid != "" {
			params.FamilyID = pgtype.Text{String: claims.Fid, Valid: true}
		}
		state, err := g.q.ReadAuthState(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalidToken()
		}
		if err != nil {
			return fmt.Errorf("authenticate: read auth state: %w", err)
		}
		if state.Revoked || !state.FamilyLive {
			return invalidToken()
		}
		ctx = auth.WithAccount(ctx, auth.Account{ID: accountID, Status: string(state.Status), MustChangePassword: state.MustChangePassword})

		var user auth.User
		if claims.Act != nil {
			if user, err = g.resolveActAs(ctx, claims); err != nil {
				return err
			}
		} else {
			user = auth.User{ID: claims.Sub, Role: claims.Role, Perms: claims.Perms, IsSystem: claims.IsSystem, Email: claims.Email, Fid: claims.Fid}
		}
		user.IssuedAt = claims.IssuedAt
		next.ServeHTTP(w, r.WithContext(auth.WithUser(ctx, user)))
		return nil
	})
}

// resolveActAs resolves an act-as token (ADR 0007, BR6, BR10). The Redis session must exist with the
// same sid, and the grant, Division, rank, and status checks must still hold. The target's permission
// keys come from the database; the token's own perms and is_system are never used (S05).
// Every failure answers 401 ACT_AS_ENDED. A Redis failure fails closed.
func (g *Guard) resolveActAs(ctx context.Context, claims auth.AccessClaims) (auth.User, error) {
	act := claims.Act
	session, err := g.actAs.Read(ctx, act.Sub)
	if err != nil {
		slog.ErrorContext(ctx, "act-as session read failed", "error", err.Error())
		return auth.User{}, actAsEnded()
	}
	if session == nil || session.SID != act.SID || session.TargetAccountID != claims.Sub {
		return auth.User{}, actAsEnded()
	}
	// Past expires_at: refuse, but keep the key. The web app ends it and writes the end entry (BR11).
	if session.Expired(g.now()) {
		return auth.User{}, actAsEnded()
	}

	actor, err := rbac.ReadActAsActor(ctx, g.q, act.Sub)
	if err != nil {
		return auth.User{}, err
	}
	var target *rbac.ActAsTarget
	if actor != nil {
		if target, err = rbac.FindActAsTarget(ctx, g.q, *actor, claims.Sub); err != nil {
			return auth.User{}, err
		}
	}
	if target == nil {
		g.endLogged(ctx, act.Sub, act.Email, claims.Email, act.SID, "tidak berhak lagi")
		return auth.User{}, actAsEnded()
	}
	return auth.User{
		ID:    claims.Sub,
		Role:  target.RoleSlug,
		Perms: target.Perms,
		Email: target.Email,
		Act:   &auth.Actor{ID: act.Sub, Email: act.Email, SID: act.SID},
	}, nil
}

// endExpiredActAs is BR9, BR11: an act-as token past its exp still ends its own session, so the
// cleanup does not depend on the web app. Only the call whose compare-and-delete wins writes the end
// entry. A token that is not an expired act-as token returns nil and falls through to the normal 401.
func (g *Guard) endExpiredActAs(ctx context.Context, token string) error {
	claims, err := g.tokens.DecryptExpiredActAs(token)
	if err != nil {
		return nil
	}
	g.endLogged(ctx, claims.Act.Sub, claims.Act.Email, claims.Email, claims.Act.SID, "waktu habis")
	return actAsEnded()
}

// endLogged ends the session and writes its end entry. A failure is logged and never breaks the request.
func (g *Guard) endLogged(ctx context.Context, actorID, actorEmail, targetEmail, sid, reason string) {
	ended, err := g.actAs.End(ctx, actorID, sid)
	if err != nil {
		slog.ErrorContext(ctx, "act-as end did not complete", "error", err.Error())
		return
	}
	if !ended || g.activity == nil {
		return
	}
	suffix := ""
	if reason != "" {
		suffix = " (" + reason + ")"
	}
	if err := g.activity.LogFor(ctx, actorEmail, "LOGOUT", "Selesai act-as sebagai "+targetEmail+suffix); err != nil {
		slog.ErrorContext(ctx, "act-as end entry was not written", "error", err.Error())
	}
}

// CodePasswordChangeRequired is the error code of a route that a flagged account may not call (employee BR23).
const CodePasswordChangeRequired = "PASSWORD_CHANGE_REQUIRED"

// MustChangeAllowlist is the one list of the routes that an account with the flag "must change password" may
// call (employee/api.md → Allowlist, BR23). Each entry is the mux pattern of the route. RequireActive answers
// 403 PASSWORD_CHANGE_REQUIRED for every other route. The other routes of the document list (GET /api/auth/me,
// POST /api/auth/refresh, POST /api/auth/logout) are outside /api/app and never run RequireActive. A route joins
// this list only with a change to the table in api.md; the archtest mustchange_test.go keeps both in step.
var MustChangeAllowlist = []string{
	"PATCH /api/app/me/password",
	"GET /api/app/me",
}

// RequireActive answers 403 for any account status but ACTIVE. The status of the token account
// comes from Authenticate; this middleware reads it again only when the user is not that account
// (act-as: the target).
func (g *Guard) RequireActive(next http.Handler) http.Handler {
	return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		user, ok := auth.UserFrom(ctx)
		if !ok {
			return httpx.Unauthorized("", "")
		}
		status := ""
		mustChange := false
		if checked, found := auth.AccountFrom(ctx); found && checked.ID == user.ID {
			status, mustChange = checked.Status, checked.MustChangePassword
		} else {
			row, err := g.q.GetAccountStatus(ctx, user.ID)
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.Unauthorized("Account not found", "")
			}
			if err != nil {
				return fmt.Errorf("require active: %w", err)
			}
			status, mustChange = string(row.Status), row.MustChangePassword
		}
		if status != string(store.STATUSACTIVE) {
			return httpx.Forbidden("Account is not active", "")
		}
		// BR23: deny by default. Only the routes of MustChangeAllowlist pass while the flag is true. A route
		// with no matched pattern (r.Pattern empty) is not on the list either.
		if mustChange && !slices.Contains(MustChangeAllowlist, r.Pattern) {
			return httpx.Forbidden("Anda harus mengganti password sebelum melanjutkan", CodePasswordChangeRequired)
		}
		next.ServeHTTP(w, r)
		return nil
	})
}

// RequireActAsCapability is S01 for `me/act-as`: the caller holds a grant with a Division, or a
// system Position. It reads the database, never the token. An act-as token never starts or lists
// act-as: no nesting (ADR 0007, ASSUMPTION A1).
func (g *Guard) RequireActAsCapability(next http.Handler) http.Handler {
	return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		user, ok := auth.UserFrom(r.Context())
		if !ok {
			return httpx.Unauthorized("", "")
		}
		if user.Act != nil {
			return httpx.Forbidden("Act-as tidak dapat dimulai dari sesi act-as", "ACT_AS_BLOCKED")
		}
		actor, err := rbac.ReadActAsActor(r.Context(), g.q, user.ID)
		if err != nil {
			return err
		}
		if actor == nil || !actor.CanStart() {
			return httpx.Forbidden("Akun Anda tidak memiliki izin act-as", "ACT_AS_NOT_ELIGIBLE")
		}
		next.ServeHTTP(w, r)
		return nil
	})
}
