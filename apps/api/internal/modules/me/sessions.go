package me

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// Device session routes of the token account (docs/modules/auth/api.md, SP-BR8, SP-BR9, SP-BR13, SP-BR19, SP-BR22). Every
// query takes the token account, so the routes never read or end a row of another account (S05). The act-as token is
// refused first by ForbidActAs; the two end routes then pass through RequireRecentAuth.

const (
	// maxReauthBody is the largest body of the password entry: one password of at most 128 characters.
	maxReauthBody = 4 * 1024
	// reauthRateMax and reauthRateWindow are the limit of the password entry: 5 per 300 s per session (SP-BR19).
	reauthRateMax    = 5
	reauthRateWindow = 300 * time.Second
	// endRateMax and endRateWindow are the limit of the two end routes: 10 per 60 s per account (SP-BR19).
	endRateMax    = 10
	endRateWindow = 60 * time.Second
)

// reauthLimiter is per session: the identity is the family of the token. It is off only under Env test (L190).
func reauthLimiter(d deps.Deps) middleware.RateLimitOptions {
	return middleware.RateLimitOptions{
		Redis: d.Redis, Tokens: d.Tokens, Namespace: "auth-reauth",
		MaxRequests: reauthRateMax, Window: reauthRateWindow, BlockDuration: reauthRateWindow,
		Enabled: d.Config.Env != "test", EnableBlocking: false, EnableLogging: d.Config.IsProduction(),
		Identify: func(r *http.Request) (string, bool) {
			// The limiter runs after Authenticate. No family (a token of no session) falls back to the account bucket.
			if user, ok := platformauth.UserFrom(r.Context()); ok && user.Fid != "" {
				return "session:" + user.Fid, true
			}
			return "", false
		},
	}
}

// endLimiter is per account. It is off only under Env test (L190).
func endLimiter(d deps.Deps) middleware.RateLimitOptions {
	return middleware.RateLimitOptions{
		Redis: d.Redis, Tokens: d.Tokens, Namespace: "auth-session-end",
		MaxRequests: endRateMax, Window: endRateWindow, BlockDuration: endRateWindow,
		Enabled: d.Config.Env != "test", EnableBlocking: false, EnableLogging: d.Config.IsProduction(),
		Identify: func(r *http.Request) (string, bool) {
			if user, ok := platformauth.UserFrom(r.Context()); ok {
				return "account:" + user.ID, true
			}
			return "", false
		},
	}
}

// shortenIP hides the last blocks of an address: an IPv4 address loses its last two (`103.10.x.x`), an IPv6 address
// keeps its first two groups (`2001:db8:x:x`). Anything else answers null. The list never shows a full address
// (data.md, UU 27/2022 data minimization).
func shortenIP(ip pgtype.Text) *string {
	if !ip.Valid {
		return nil
	}
	parsed := net.ParseIP(ip.String)
	if parsed == nil {
		return nil
	}
	var out string
	if v4 := parsed.To4(); v4 != nil {
		out = strconv.Itoa(int(v4[0])) + "." + strconv.Itoa(int(v4[1])) + ".x.x"
	} else {
		groups := strings.Split(parsed.String(), ":")
		for len(groups) < 2 {
			groups = append(groups, "0")
		}
		out = groups[0] + ":" + groups[1] + ":x:x"
	}
	return &out
}

func (s *service) listSessions(ctx context.Context, accountID, currentFamily string) (contract.ResponseMeSessionList, error) {
	now := s.now()
	rows, err := s.q().ListLiveSessions(ctx, store.ListLiveSessionsParams{AccountID: accountID, Now: pgtype.Timestamptz{Time: now, Valid: true}})
	if err != nil {
		return contract.ResponseMeSessionList{}, fmt.Errorf("me: list sessions: %w", err)
	}
	out := contract.ResponseMeSessionList{Items: make([]contract.ResponseMeSession, 0, len(rows))}
	for _, row := range rows {
		current := currentFamily != "" && row.FamilyID == currentFamily
		out.Items = append(out.Items, contract.ResponseMeSession{
			Id: row.ID, DeviceLabel: row.DeviceLabel, Ip: shortenIP(row.Ip), LastIp: shortenIP(row.LastIp),
			StartedAt: jsontime.Time(row.StartedAt.Time), LastSeenAt: jsontime.Time(row.LastSeenAt.Time),
			ExpiresAt: jsontime.Time(row.AbsoluteExpiresAt.Time), Current: current,
		})
		if current && row.ReauthAt.Valid {
			if until := row.ReauthAt.Time.Add(middleware.StepUpWindow); !now.After(until) {
				v := jsontime.Time(until)
				out.StepUpValidUntil = &v
			}
		}
	}
	return out, nil
}

// recheckCaller reads the caller session and its step-up time again under the account lock. The guard checked both before
// the lock: a password change or an end that committed while this request waited leaves a caller family that is dead.
// Without this check the request would end the replacement session (SP-BR9, SP-BR10, SP-BR13, D14).
func recheckCaller(ctx context.Context, q *store.Queries, accountID, currentFamily string, now time.Time) error {
	at, err := q.GetCallerSessionReauth(ctx, store.GetCallerSessionReauthParams{
		FamilyID: currentFamily, AccountID: accountID, Now: pgtype.Timestamptz{Time: now, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.Unauthorized("Session ended", "SESSION_ENDED")
	}
	if err != nil {
		return fmt.Errorf("me: read caller session: %w", err)
	}
	if !at.Valid || now.After(at.Time.Add(middleware.StepUpWindow)) {
		return httpx.Forbidden("Masukkan kata sandi Anda untuk melanjutkan", "REAUTH_REQUIRED")
	}
	return nil
}

// endSession ends one other live session of the account with REMOTE. It returns the device label for the log. An unknown
// id, an ended session, a session of another account, and the current session all answer the same 404.
func (s *service) endSession(ctx context.Context, accountID, currentFamily, id string) (label string, err error) {
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		// D14: every revocation of the account takes the session lock first, so it never races a refresh.
		if err := q.LockAccountSessions(ctx, accountID); err != nil {
			return err
		}
		now := s.now()
		if err := recheckCaller(ctx, q, accountID, currentFamily, now); err != nil {
			return err
		}
		found, err := q.GetOtherLiveSession(ctx, store.GetOtherLiveSessionParams{
			ID: id, AccountID: accountID, CurrentFamily: currentFamily, Now: pgtype.Timestamptz{Time: now, Valid: true},
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("Sesi tidak ditemukan", "")
		}
		if err != nil {
			return err
		}
		if err := q.RevokeFamiliesOfAccount(ctx, store.RevokeFamiliesOfAccountParams{
			RevokedAt: devicesession.UTC(now), AccountID: accountID, FamilyIds: []string{found.FamilyID},
		}); err != nil {
			return err
		}
		if _, err := q.EndSessionRow(ctx, store.EndSessionRowParams{EndedAt: pgtype.Timestamptz{Time: now, Valid: true}, ID: found.ID, AccountID: accountID}); err != nil {
			return err
		}
		label = found.DeviceLabel
		return nil
	})
	return label, err
}

// endOtherSessions ends every other live session of the account with REMOTE and returns how many ended.
func (s *service) endOtherSessions(ctx context.Context, accountID, currentFamily string) (ended int, err error) {
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockAccountSessions(ctx, accountID); err != nil {
			return err
		}
		now := s.now()
		if err := recheckCaller(ctx, q, accountID, currentFamily, now); err != nil {
			return err
		}
		families, err := q.EndOtherLiveSessions(ctx, store.EndOtherLiveSessionsParams{
			EndedAt: pgtype.Timestamptz{Time: now, Valid: true}, AccountID: accountID, CurrentFamily: currentFamily,
		})
		if err != nil {
			return err
		}
		ended = len(families)
		if ended == 0 {
			return nil
		}
		return q.RevokeFamiliesOfAccount(ctx, store.RevokeFamiliesOfAccountParams{
			RevokedAt: devicesession.UTC(now), AccountID: accountID, FamilyIds: families,
		})
	})
	return ended, err
}

// reauth checks the password of the token account and opens the step-up window of its session (SP-BR13). The slow
// hash check runs outside any transaction. A wrong password answers 401 and keeps the session; the entry is logged
// either way (SP-BR20), never with the password.
func (s *service) reauth(ctx context.Context, accountID, family, password string) (contract.ResponseMeReauth, error) {
	if family == "" {
		return contract.ResponseMeReauth{}, httpx.Forbidden("Masukkan kata sandi Anda untuk melanjutkan", "REAUTH_REQUIRED")
	}
	stored, err := s.q().GetAccountPassword(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ResponseMeReauth{}, accountNotFound()
	}
	if err != nil {
		return contract.ResponseMeReauth{}, fmt.Errorf("me: read password: %w", err)
	}
	valid, verifyErr := platformauth.VerifyPassword(stored.Password, password)
	if verifyErr != nil {
		// A stored hash that cannot be parsed is a server fault, never a wrong password.
		return contract.ResponseMeReauth{}, fmt.Errorf("me: verify password: %w", verifyErr)
	}
	now := s.now()
	if !valid {
		// SR-BR5: a session that ended during the reauth keeps SESSION_ENDED, with a wrong password too.
		_, err := s.q().GetCallerSessionReauth(ctx, store.GetCallerSessionReauthParams{
			FamilyID: family, AccountID: accountID, Now: pgtype.Timestamptz{Time: now, Valid: true},
		})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			s.logActivity(ctx, activity.Update, "Step-up password check refused: session ended")
			return contract.ResponseMeReauth{}, httpx.Unauthorized("Session ended", "SESSION_ENDED")
		case err != nil:
			return contract.ResponseMeReauth{}, fmt.Errorf("me: read session: %w", err)
		}
		s.logActivity(ctx, activity.Update, "Step-up password check failed")
		return contract.ResponseMeReauth{}, httpx.Unauthorized("Kata sandi salah", httpx.CodePasswordIncorrect)
	}
	n, err := s.q().SetSessionReauth(ctx, store.SetSessionReauthParams{
		ReauthAt: pgtype.Timestamptz{Time: now, Valid: true}, FamilyID: family, AccountID: accountID,
	})
	if err != nil {
		return contract.ResponseMeReauth{}, fmt.Errorf("me: set reauth time: %w", err)
	}
	if n == 0 {
		// The session ended while the password was checked. The entry is logged without the password (SP-BR20).
		s.logActivity(ctx, activity.Update, "Step-up password check refused: session ended")
		return contract.ResponseMeReauth{}, httpx.Unauthorized("Session ended", "SESSION_ENDED")
	}
	s.logActivity(ctx, activity.Update, "Step-up password check passed")
	return contract.ResponseMeReauth{ValidUntil: jsontime.Time(now.Add(middleware.StepUpWindow))}, nil
}

func (h *handler) listSessions(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	out, err := h.svc.listSessions(r.Context(), user.ID, user.Fid)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h *handler) endSession(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	label, err := h.svc.endSession(r.Context(), user.ID, user.Fid, r.PathValue("id"))
	if err != nil {
		return err
	}
	h.svc.logActivity(r.Context(), activity.Logout, "Session ended from another device: "+label)
	httpx.WriteSuccess(w, http.StatusOK, contract.OkResult{Ok: true})
	return nil
}

func (h *handler) endOtherSessions(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	ended, err := h.svc.endOtherSessions(r.Context(), user.ID, user.Fid)
	if err != nil {
		return err
	}
	if ended > 0 {
		h.svc.logActivity(r.Context(), activity.Logout, "Ended all other sessions: "+strconv.Itoa(ended))
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseMeSessionsEnded{Ended: ended})
	return nil
}

func (h *handler) reauth(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	var in contract.RequestMeReauth
	if err := decodeBody(r, &in); err != nil {
		return err
	}
	out, err := h.svc.reauth(r.Context(), user.ID, user.Fid, in.Password)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
