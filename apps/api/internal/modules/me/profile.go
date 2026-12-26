package me

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/authsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
)

// roleNameSeparator joins the Division and the Position into the display name of a Role (a Role has no stored name).
const roleNameSeparator = " · "

// Limits of the photo upload (BR1: the limits of the TypeScript API).
const (
	maxPhotoBody  = 6 * mib
	maxPhotoImage = 5 * mib
)

var photoRules = imageRules{
	maxBody:    maxPhotoBody,
	maxFile:    maxPhotoImage,
	missing:    "File required",
	badType:    "Unsupported image type",
	tooLarge:   "Image too large",
	dimensions: "Image dimensions too large",
	maxSide:    512,
	output:     formatWebPLossy,
}

func (s *service) profile(ctx context.Context, accountID string) (contract.ResponseMeProfile, error) {
	row, err := s.q().GetProfile(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ResponseMeProfile{}, accountNotFound()
	}
	if err != nil {
		return contract.ResponseMeProfile{}, fmt.Errorf("me: read profile: %w", err)
	}
	return s.toProfile(ctx, row)
}

func (s *service) toProfile(ctx context.Context, row store.GetProfileRow) (contract.ResponseMeProfile, error) {
	var out contract.ResponseMeProfile
	out.Account.Id = row.AccountID
	out.Account.Email = &row.Email
	out.Account.Status = contract.Status(row.Status)
	out.Account.CreatedAt = iso(row.CreatedAt)
	out.Account.MustChangePassword = &row.MustChangePassword
	if row.Username != "" {
		out.Account.Username = &row.Username
	}
	out.Account.UsernameNextChangeAt = s.usernameNextChange(ctx, row)
	out.Account.Role.Slug = row.RoleSlug
	out.Account.Role.Name = row.DivisionName + roleNameSeparator + row.PositionName
	out.Account.Role.Division = contract.MasterRef{Name: row.DivisionName, Slug: row.DivisionSlug}
	out.Account.Role.Position = contract.MasterRef{Name: row.PositionName, Slug: row.PositionSlug}
	out.Profile.FirstName = row.FirstName
	out.Profile.LastName = db.PtrFromText(row.LastName)
	out.Profile.Phone = db.PtrFromText(row.Phone)
	out.Profile.Whatsapp = db.PtrFromText(row.Whatsapp)
	if row.Photo.Valid {
		url, err := s.signedURL(ctx, row.Photo.String)
		if err != nil {
			return contract.ResponseMeProfile{}, err
		}
		out.Profile.Photo = &url
	}
	return out, nil
}

func (s *service) updateProfile(ctx context.Context, accountID string, patch fields) (contract.ResponseMeProfile, error) {
	var p store.UpdateProfileParams
	p.AccountID = accountID
	p.SetFirstName, p.FirstName = patch.str("first_name")
	p.SetLastName, p.LastName = patch.text("last_name")
	// Tidy each sent name by itself (BR76). A request with no name field reads no rules (BR75, AC178). The read
	// is outside any write and a missing value answers 500 (BR79, AC168).
	if p.SetFirstName || p.SetLastName {
		rules, err := s.policy.NameTidyRules(ctx, s.pool, businessDay(s.now(), s.zone))
		if err != nil {
			return contract.ResponseMeProfile{}, fmt.Errorf("me: read name tidy rules: %w", err)
		}
		if p.SetFirstName {
			p.FirstName = nametidy.Tidy(p.FirstName, rules)
			if p.FirstName == "" {
				return contract.ResponseMeProfile{}, httpx.Validation("Validasi gagal", []httpx.Issue{
					{Code: "invalid_value", Path: []any{"first_name"}, Message: "Nama depan wajib diisi"}})
			}
		}
		if p.SetLastName && p.LastName.Valid {
			// A last name that tidies to nothing is cleared, as the empty text of an optional field.
			last := nametidy.Tidy(p.LastName.String, rules)
			p.LastName = pgtype.Text{}
			if last != "" {
				p.LastName = textOf(last)
			}
		}
	}
	p.SetPhone, p.Phone = patch.text("phone")
	p.SetWhatsapp, p.Whatsapp = patch.text("whatsapp")
	n, err := s.q().UpdateProfile(ctx, p)
	if err != nil {
		return contract.ResponseMeProfile{}, fmt.Errorf("me: update profile: %w", err)
	}
	if n == 0 {
		return contract.ResponseMeProfile{}, accountNotFound()
	}
	return s.profile(ctx, accountID)
}

// uploadPhoto stores the image first and points the profile at it second: a profile never names a missing
// object. When the profile write fails, the new object is removed. The old object goes last, best effort.
func (s *service) uploadPhoto(ctx context.Context, accountID string, img imageFile) (contract.ResponsePhoto, error) {
	current, err := s.q().GetUserPhoto(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ResponsePhoto{}, accountNotFound()
	}
	if err != nil {
		return contract.ResponsePhoto{}, fmt.Errorf("me: read photo: %w", err)
	}
	key := newKey("accounts", accountID, img.ext)
	if err := s.putObject(ctx, key, img); err != nil {
		return contract.ResponsePhoto{}, err
	}
	n, err := s.q().SetUserPhoto(ctx, store.SetUserPhotoParams{ID: current.ID, Photo: textOf(key)})
	if err != nil || n == 0 {
		s.deleteObject(ctx, key)
		if err != nil {
			return contract.ResponsePhoto{}, fmt.Errorf("me: set photo: %w", err)
		}
		return contract.ResponsePhoto{}, accountNotFound()
	}
	if current.Photo.Valid {
		s.deleteObject(ctx, current.Photo.String)
	}
	url, err := s.signedURL(ctx, key)
	if err != nil {
		return contract.ResponsePhoto{}, err
	}
	return contract.ResponsePhoto{Photo: url}, nil
}

func (s *service) deletePhoto(ctx context.Context, accountID string) error {
	current, err := s.q().GetUserPhoto(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return accountNotFound()
	}
	if err != nil {
		return fmt.Errorf("me: read photo: %w", err)
	}
	n, err := s.q().SetUserPhoto(ctx, store.SetUserPhotoParams{ID: current.ID})
	if err != nil {
		return fmt.Errorf("me: clear photo: %w", err)
	}
	if n == 0 {
		return accountNotFound()
	}
	if current.Photo.Valid {
		s.deleteObject(ctx, current.Photo.String)
	}
	return nil
}

// changePassword is the revocation site of the password. In one transaction under the account session lock (D14) it
// writes the new hash, ends every session of the account (the caller's too, reason PASSWORD_CHANGED) and revokes every
// refresh row, stamps the account revocation time (BR3, ADR 0010), and then opens one new session for the caller's
// device (SP-BR10). The new session has a new family and counts as a reauthentication: its absolute end starts now.
// So the account has exactly one live session when the call returns, and no session of another device survives.
// The slow hash runs before the lock.
//
// The new password passes the policy first (checkNewPassword, 422). The result says whether this change cleared
// the flag "must change password" (the first-login change, BR23); the handler logs a different line for it.
func (s *service) changePassword(ctx context.Context, accountID, current, next string, dev devicesession.Device) (firstLogin bool, session contract.AuthSession, err error) {
	if err := checkNewPassword(next, s.defaultPassword); err != nil {
		return false, contract.AuthSession{}, err
	}
	newHash, err := platformauth.HashPassword(next)
	if err != nil {
		return false, contract.AuthSession{}, err
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockAccountSessions(ctx, accountID); err != nil {
			return err
		}
		stored, err := q.GetAccountPassword(ctx, accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			return accountNotFound()
		}
		if err != nil {
			return err
		}
		valid, verifyErr := platformauth.VerifyPassword(stored.Password, current)
		if verifyErr != nil {
			// A stored hash that cannot be parsed is a server fault, never a wrong password.
			return fmt.Errorf("me: verify password: %w", verifyErr)
		}
		if !valid {
			return httpx.Unauthorized("Current password is incorrect", httpx.CodePasswordIncorrect)
		}
		firstLogin = stored.MustChangePassword
		// The change ends the password period (BR37) before it clears the flag: the period has one writer,
		// accountadmin (plan N5), and the CHECK of the table needs the flag while a period runs.
		if err := accountadmin.ClearPeriod(ctx, tx, accountID); err != nil {
			return err
		}
		if err := q.SetAccountPassword(ctx, store.SetAccountPasswordParams{ID: accountID, Password: newHash}); err != nil {
			return err
		}
		// The first password of the owner voids a live ACTIVATE link in the same transaction (AA-BR7, AA-AC29): a later
		// redeem of that link gets the uniform 404. A RESET link stays. The account lock is held, so the void and a redeem
		// of the same link never run together.
		if firstLogin {
			if _, err := accountlink.New().VoidLive(ctx, tx, accountID, accountlink.VoidPasswordSet, accountlink.PurposeActivate); err != nil {
				return err
			}
		}
		now := s.now()
		if err := devicesession.EndAll(ctx, tx, accountID, devicesession.ReasonPasswordChanged, now); err != nil {
			return err
		}
		if err := devicesession.Stamp(ctx, tx, accountID); err != nil {
			if errors.Is(err, devicesession.ErrNotFound) {
				return accountNotFound()
			}
			return err
		}
		// The new session is read and issued after the stamp: its `iat` is after the revocation time (L168).
		row, err := devicesession.Account(ctx, tx, accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			return accountNotFound()
		}
		if err != nil {
			return err
		}
		limits, err := authsettings.ReadLimits(ctx, s.reader, tx, now)
		if err != nil {
			return err
		}
		session, err = s.issuer.Open(ctx, tx, row, devicesession.OpenInput{Now: now, Limits: limits, Device: dev})
		return err
	})
	if err != nil {
		return false, contract.AuthSession{}, err
	}
	return firstLogin, session, nil
}

func (h *handler) getProfile(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	out, err := h.svc.profile(r.Context(), user.ID)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h *handler) updateProfile(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	var patch fields
	if err := decodeBody(r, &patch); err != nil {
		return err
	}
	out, err := h.svc.updateProfile(r.Context(), user.ID, patch)
	if err != nil {
		return err
	}
	h.svc.logActivity(r.Context(), activity.Update, "Updated profile")
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h *handler) uploadPhoto(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	img, err := readImage(r, photoRules)
	if err != nil {
		return err
	}
	out, err := h.svc.uploadPhoto(r.Context(), user.ID, img)
	if err != nil {
		return err
	}
	h.svc.logActivity(r.Context(), activity.Update, "Updated profile photo")
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h *handler) deletePhoto(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	if err := h.svc.deletePhoto(r.Context(), user.ID); err != nil {
		return err
	}
	h.svc.logActivity(r.Context(), activity.Delete, "Deleted profile photo")
	httpx.WriteSuccess(w, http.StatusOK, contract.OkResult{Ok: true})
	return nil
}

func (h *handler) changePassword(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	var in contract.RequestMePassword
	if err := decodeBody(r, &in); err != nil {
		return err
	}
	firstLogin, session, err := h.svc.changePassword(r.Context(), user.ID, in.CurrentPassword, in.NewPassword, devicesession.DeviceFrom(r))
	if err != nil {
		return err
	}
	// BR23: the first-login change writes one line of its own; no other line for the same call.
	if firstLogin {
		h.svc.logActivity(r.Context(), activity.Update, "password changed at first login")
	} else {
		h.svc.logActivity(r.Context(), activity.Update, "Changed account password")
	}
	// SP-BR10: the answer is the new session of this device. The BFF stores it and rotates its cookie.
	httpx.WriteSuccess(w, http.StatusOK, session)
	return nil
}
