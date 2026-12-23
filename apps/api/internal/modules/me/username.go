package me

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// usernameInterval reads the Settings parameter of the self-change interval in days (0 turns the limit off).
func (s *service) usernameInterval(ctx context.Context) (int, error) {
	return s.policy.UsernameSelfChangeIntervalDays(ctx, s.pool, businessDay(s.now(), s.zone))
}

// usernameNextChange is the time from which the account may change its username again, or nil when it may change
// now. The field is for display: a failed Settings read leaves it nil and never fails the profile.
func (s *service) usernameNextChange(ctx context.Context, row store.GetProfileRow) *jsontime.Time {
	if !row.UsernameChangedAt.Valid {
		return nil
	}
	days, err := s.usernameInterval(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "could not read the username change interval", "error", err.Error())
		return nil
	}
	if days <= 0 {
		return nil
	}
	next := accountadmin.NextUsernameChange(row.UsernameChangedAt.Time, days)
	if !next.After(s.now()) {
		return nil
	}
	out := jsontime.Time(next.UTC())
	return &out
}

// setUsername changes the username of the token account (BR59). One transaction: SetUsername and the activity line.
// The session of the caller stays; every other session of the account ends.
func (s *service) setUsername(ctx context.Context, accountID, familyID, username string) (contract.ResponseMeProfile, error) {
	days, err := s.usernameInterval(ctx)
	if err != nil {
		return contract.ResponseMeProfile{}, err
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		res, err := accountadmin.SetUsername(ctx, tx, accountadmin.SetUsernameInput{
			AccountID: accountID, Username: username, Self: true, IntervalDays: days, KeepFamilyID: familyID, Now: s.now(),
		})
		if err != nil {
			return err
		}
		if !res.Changed {
			return nil
		}
		// BR59 item 6: one line, the way (self) and no name.
		return s.activity.LogTx(ctx, tx, activity.Update, "Changed own username (self)")
	})
	if errors.Is(err, accountadmin.ErrNotFound) {
		return contract.ResponseMeProfile{}, accountNotFound()
	}
	if errors.Is(err, accountadmin.ErrSelfChangeNeedsSession) {
		// A token with no session family (an old token): the caller signs in again. Nothing was changed.
		return contract.ResponseMeProfile{}, httpx.Unauthorized("Sesi tidak dikenali, silakan masuk ulang", "")
	}
	if err != nil {
		return contract.ResponseMeProfile{}, err
	}
	return s.profile(ctx, accountID)
}

func (h *handler) setUsername(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	var in contract.RequestMeUsername
	if err := decodeBody(r, &in); err != nil {
		return err
	}
	out, err := h.svc.setUsername(r.Context(), user.ID, user.Fid, in.Username)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
