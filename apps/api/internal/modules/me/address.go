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

const addressNotFound = "Address not found"

func toAddress(r store.ListAddressesRow) contract.ResponseAddress {
	return contract.ResponseAddress{
		Id: r.ID, Label: r.Label, Street: r.Street, City: r.City, Province: r.Province,
		PostalCode: db.PtrFromText(r.PostalCode), IsDefault: r.IsDefault, CreatedAt: iso(r.CreatedAt), UpdatedAt: iso(r.UpdatedAt),
	}
}

func (s *service) listAddresses(ctx context.Context, userID string) ([]contract.ResponseAddress, error) {
	rows, err := s.q().ListAddresses(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("me: list addresses: %w", err)
	}
	out := make([]contract.ResponseAddress, len(rows))
	for i, r := range rows {
		out[i] = toAddress(r)
	}
	return out, nil
}

// createAddress runs in one transaction when the new address becomes the default: the old default is cleared
// under the user row lock, so two parallel calls leave one default.
func (s *service) createAddress(ctx context.Context, userID string, in contract.RequestAddress) (contract.ResponseAddress, error) {
	params := store.CreateAddressParams{
		UserID: userID, Label: in.Label, Street: in.Street, City: in.City, Province: in.Province,
		PostalCode: db.TextFromPtr(in.PostalCode), IsDefault: in.IsDefault != nil && *in.IsDefault,
	}
	if !params.IsDefault {
		row, err := s.q().CreateAddress(ctx, params)
		if err != nil {
			return contract.ResponseAddress{}, fmt.Errorf("me: create address: %w", err)
		}
		return toAddress(store.ListAddressesRow(row)), nil
	}
	var out contract.ResponseAddress
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.LockUser(ctx, userID); err != nil {
			return err
		}
		if err := q.ClearDefaultAddresses(ctx, userID); err != nil {
			return err
		}
		row, err := q.CreateAddress(ctx, params)
		out = toAddress(store.ListAddressesRow(row))
		return err
	})
	if err != nil {
		return contract.ResponseAddress{}, fmt.Errorf("me: create default address: %w", err)
	}
	return out, nil
}

func (s *service) updateAddress(ctx context.Context, userID, id string, patch fields) (contract.ResponseAddress, error) {
	var p store.UpdateAddressParams
	p.ID, p.UserID = id, userID
	p.SetLabel, p.Label = patch.str("label")
	p.SetStreet, p.Street = patch.str("street")
	p.SetCity, p.City = patch.str("city")
	p.SetProvince, p.Province = patch.str("province")
	p.SetPostalCode, p.PostalCode = patch.text("postal_code")
	p.SetIsDefault, p.IsDefault = patch.boolean("is_default")

	if !p.SetIsDefault || !p.IsDefault {
		row, err := s.q().UpdateAddress(ctx, p)
		if errors.Is(err, pgx.ErrNoRows) {
			return contract.ResponseAddress{}, notFound(addressNotFound)
		}
		if err != nil {
			return contract.ResponseAddress{}, fmt.Errorf("me: update address: %w", err)
		}
		return toAddress(store.ListAddressesRow(row)), nil
	}
	var out contract.ResponseAddress
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.LockUser(ctx, userID); err != nil {
			return err
		}
		found, err := q.AddressExists(ctx, store.AddressExistsParams{ID: id, UserID: userID})
		if err != nil {
			return err
		}
		if !found {
			return notFound(addressNotFound)
		}
		if err := q.ClearDefaultAddresses(ctx, userID); err != nil {
			return err
		}
		row, err := q.UpdateAddress(ctx, p)
		if errors.Is(err, pgx.ErrNoRows) {
			// A parallel delete removed the row after AddressExists; the tx rolls back.
			return notFound(addressNotFound)
		}
		out = toAddress(store.ListAddressesRow(row))
		return err
	})
	if err != nil {
		return contract.ResponseAddress{}, passOrWrap(err, "me: update default address")
	}
	return out, nil
}

func (s *service) deleteAddress(ctx context.Context, userID, id string) error {
	n, err := s.q().DeleteAddress(ctx, store.DeleteAddressParams{ID: id, UserID: userID})
	if err != nil {
		return fmt.Errorf("me: delete address: %w", err)
	}
	if n == 0 {
		return notFound(addressNotFound)
	}
	return nil
}

func (s *service) setDefaultAddress(ctx context.Context, userID, id string) (contract.ResponseAddress, error) {
	var out contract.ResponseAddress
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.LockUser(ctx, userID); err != nil {
			return err
		}
		found, err := q.AddressExists(ctx, store.AddressExistsParams{ID: id, UserID: userID})
		if err != nil {
			return err
		}
		if !found {
			return notFound(addressNotFound)
		}
		if err := q.ClearDefaultAddresses(ctx, userID); err != nil {
			return err
		}
		row, err := q.SetAddressDefault(ctx, store.SetAddressDefaultParams{ID: id, UserID: userID})
		if errors.Is(err, pgx.ErrNoRows) {
			// A parallel delete removed the row after AddressExists; the tx rolls back.
			return notFound(addressNotFound)
		}
		out = toAddress(store.ListAddressesRow(row))
		return err
	})
	if err != nil {
		return contract.ResponseAddress{}, passOrWrap(err, "me: set default address")
	}
	return out, nil
}

// passOrWrap keeps an error the client may see and wraps any other.
func passOrWrap(err error, context string) error {
	var appErr *httpx.AppError
	if errors.As(err, &appErr) {
		return err
	}
	return fmt.Errorf("%s: %w", context, err)
}

func (h *handler) accountUserID(r *http.Request) (string, error) {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return "", err
	}
	return h.svc.userID(r.Context(), user.ID)
}

func (h *handler) listAddresses(w http.ResponseWriter, r *http.Request) error {
	userID, err := h.accountUserID(r)
	if err != nil {
		return err
	}
	out, err := h.svc.listAddresses(r.Context(), userID)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h *handler) createAddress(w http.ResponseWriter, r *http.Request) error {
	userID, err := h.accountUserID(r)
	if err != nil {
		return err
	}
	var in contract.RequestAddress
	if err := decodeBody(r, &in); err != nil {
		return err
	}
	out, err := h.svc.createAddress(r.Context(), userID, in)
	if err != nil {
		return err
	}
	h.svc.logActivity(r.Context(), activity.Create, "Added new address")
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

func (h *handler) updateAddress(w http.ResponseWriter, r *http.Request) error {
	userID, err := h.accountUserID(r)
	if err != nil {
		return err
	}
	var patch fields
	if err := decodeBody(r, &patch); err != nil {
		return err
	}
	out, err := h.svc.updateAddress(r.Context(), userID, r.PathValue("id"), patch)
	if err != nil {
		return err
	}
	h.svc.logActivity(r.Context(), activity.Update, "Updated address")
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h *handler) deleteAddress(w http.ResponseWriter, r *http.Request) error {
	userID, err := h.accountUserID(r)
	if err != nil {
		return err
	}
	if err := h.svc.deleteAddress(r.Context(), userID, r.PathValue("id")); err != nil {
		return err
	}
	h.svc.logActivity(r.Context(), activity.Delete, "Deleted address")
	httpx.WriteSuccess(w, http.StatusOK, contract.OkResult{Ok: true})
	return nil
}

func (h *handler) setDefaultAddress(w http.ResponseWriter, r *http.Request) error {
	userID, err := h.accountUserID(r)
	if err != nil {
		return err
	}
	out, err := h.svc.setDefaultAddress(r.Context(), userID, r.PathValue("id"))
	if err != nil {
		return err
	}
	h.svc.logActivity(r.Context(), activity.Update, "Set default address")
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
