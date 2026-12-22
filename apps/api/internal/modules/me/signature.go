package me

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

// Limits of the signature upload (BR1: the limits of the TypeScript API).
const (
	maxSignatureBody  = 3 * mib
	maxSignatureImage = 2 * mib

	signatureFormatMessage = "Format tanda tangan harus PNG, JPEG, atau WebP"
	// uniqueViolation is the SQLSTATE of the partial unique index user_signatures_one_active_per_user.
	uniqueViolation = "23505"
)

var signatureRules = imageRules{
	maxBody:    maxSignatureBody,
	maxFile:    maxSignatureImage,
	missing:    "File tanda tangan wajib diisi",
	badType:    signatureFormatMessage,
	tooLarge:   "Ukuran tanda tangan maksimal 2 MB",
	dimensions: "Dimensi gambar tanda tangan terlalu besar",
	maxSide:    800,
	output:     formatWebPLossless,
}

func (s *service) toSignature(ctx context.Context, id, key string, created store.GetActiveSignatureRow) (contract.ResponseSignature, error) {
	url, err := s.signedURL(ctx, key)
	if err != nil {
		return contract.ResponseSignature{}, err
	}
	return contract.ResponseSignature{Id: id, Url: url, CreatedAt: utc(created.CreatedAt)}, nil
}

// signature returns the active signature of the user, or nil.
func (s *service) signature(ctx context.Context, userID string) (*contract.ResponseSignature, error) {
	row, err := s.q().GetActiveSignature(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("me: read signature: %w", err)
	}
	out, err := s.toSignature(ctx, row.ID, row.FileKey, row)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// uploadSignature stores the object first: a database row is a permanent reference and must never name a
// missing object. The old row ends and the new row starts in one transaction; the old object stays. When the
// transaction fails, only the new object is removed. A parallel upload loses on the partial unique index (409).
func (s *service) uploadSignature(ctx context.Context, accountID, userID string, img imageFile) (contract.ResponseSignature, error) {
	key := newKey("signatures", accountID, img.ext)
	if err := s.putObject(ctx, key, img); err != nil {
		return contract.ResponseSignature{}, err
	}
	var row store.InsertSignatureRow
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.DeactivateSignatures(ctx, userID); err != nil {
			return err
		}
		var err error
		row, err = q.InsertSignature(ctx, store.InsertSignatureParams{UserID: userID, FileKey: key})
		return err
	})
	if err != nil {
		// Cleanup is limited to a failed transaction: after commit the row references this object.
		s.deleteObject(ctx, key)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			return contract.ResponseSignature{}, httpx.Conflict("Upload tanda tangan lain sedang diproses, coba lagi", "SIGNATURE_UPLOAD_CONFLICT", nil)
		}
		return contract.ResponseSignature{}, fmt.Errorf("me: save signature: %w", err)
	}
	// Built outside the transaction: a presign failure after commit never deletes the committed object.
	return s.toSignature(ctx, row.ID, row.FileKey, store.GetActiveSignatureRow(row))
}

func (s *service) deleteSignature(ctx context.Context, userID string) error {
	n, err := s.q().DeactivateSignatures(ctx, userID)
	if err != nil {
		return fmt.Errorf("me: deactivate signature: %w", err)
	}
	if n == 0 {
		return notFound("Tanda tangan tidak ditemukan")
	}
	return nil
}

func (h *handler) getSignature(w http.ResponseWriter, r *http.Request) error {
	userID, err := h.accountUserID(r)
	if err != nil {
		return err
	}
	out, err := h.svc.signature(r.Context(), userID)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h *handler) uploadSignature(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	img, err := readImage(r, signatureRules)
	if err != nil {
		return err
	}
	userID, err := h.svc.userID(r.Context(), user.ID)
	if err != nil {
		return err
	}
	out, err := h.svc.uploadSignature(r.Context(), user.ID, userID, img)
	if err != nil {
		return err
	}
	h.svc.logActivity(r.Context(), activity.Update, "Uploaded signature")
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

func (h *handler) deleteSignature(w http.ResponseWriter, r *http.Request) error {
	userID, err := h.accountUserID(r)
	if err != nil {
		return err
	}
	if err := h.svc.deleteSignature(r.Context(), userID); err != nil {
		return err
	}
	h.svc.logActivity(r.Context(), activity.Delete, "Deleted signature")
	httpx.WriteSuccess(w, http.StatusOK, contract.OkResult{Ok: true})
	return nil
}
