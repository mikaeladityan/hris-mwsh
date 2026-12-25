package settings

import (
	"context"
	"errors"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/referencelist"
)

// managedByModuleCode is the stable machine code of the 409 that a generic write route answers for a managed kind.
const managedByModuleCode = "MANAGED_BY_MODULE"

// managedKindError is the 409 for a write on a list kind that a module owns (`managed_by_module`). Only the
// owner module writes such a kind, through platform/referencelist (settings delta-time-off §3).
func managedKindError(kind string) *httpx.AppError {
	return httpx.Conflict("Daftar referensi "+kind+" dikelola oleh modul lain dan tidak dapat diubah di sini", managedByModuleCode, nil)
}

// requireWritableKind answers 404 for a kind that no module registered and 409 for a managed kind.
func requireWritableKind(ctx context.Context, q *store.Queries, kind string) error {
	managed, err := q.GetReferenceKindManaged(ctx, kind)
	if isNoRows(err) {
		return notFound("Daftar referensi tidak ditemukan")
	}
	if err != nil {
		return fmt.Errorf("check reference kind: %w", err)
	}
	if managed {
		return managedKindError(kind)
	}
	return nil
}

// referenceListError maps an error of the shared writer to the client error of this module. An error that the
// service already checked (the kind) or that has no client meaning passes through as an internal error.
func referenceListError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, referencelist.ErrDuplicateCode):
		return conflict("Kode sudah digunakan di daftar ini")
	case errors.Is(err, referencelist.ErrNotFound):
		return notFound("Item daftar referensi tidak ditemukan")
	case errors.Is(err, referencelist.ErrUnknownKind):
		return notFound("Daftar referensi tidak ditemukan")
	case errors.Is(err, referencelist.ErrInvalidCode):
		return invalid("invalid_value", "Kode harus 1 sampai 20 karakter: huruf besar, angka, garis bawah, atau strip", "code")
	case errors.Is(err, referencelist.ErrInvalidName):
		return invalid("invalid_value", "Nama harus 1 sampai 200 karakter", "name")
	case errors.Is(err, referencelist.ErrInvalidSortOrder):
		return invalid("too_big", "Urutan harus antara 0 dan 9999", "sort_order")
	}
	return err
}
