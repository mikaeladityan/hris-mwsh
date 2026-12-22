package me

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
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
	firstLogin, err := h.svc.changePassword(r.Context(), user.ID, in.CurrentPassword, in.NewPassword)
	if err != nil {
		return err
	}
	// BR23: the first-login change writes one line of its own; no other line for the same call.
	if firstLogin {
		h.svc.logActivity(r.Context(), activity.Update, "password changed at first login")
	} else {
		h.svc.logActivity(r.Context(), activity.Update, "Changed account password")
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.OkResult{Ok: true})
	return nil
}
