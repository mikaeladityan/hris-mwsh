package organization

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// A contract type belongs to no company, so its log rows stay untagged (BR-L8 reason for none): only the
// all-companies reader sees them.

// Postgres error codes that the contract type writes map to a client error. A RESTRICT foreign key fails with
// 23001 on a delete and an update, not 23503 (L395): map both.
const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
	pgRestrictViolation   = "23001"
)

// codeContractTypeInUse is the error code of api.md → Error cases.
const codeContractTypeInUse = "CONTRACT_TYPE_IN_USE"

// ContractTypeInput is the body of a contract type create (BR16).
type ContractTypeInput struct {
	Name          string
	Category      string
	DefaultMonths *int
}

// ContractTypeUpdate is a partial update. default_months may be sent as null on purpose, so
// SetDefaultMonths says whether the request carried the field.
type ContractTypeUpdate struct {
	Name             *string
	Category         *string
	DefaultMonths    *int
	SetDefaultMonths bool
	Active           *bool
}

// CreateContractType adds a contract type (BR16). A duplicate name, in any letter case, answers 409.
func (s *Service) CreateContractType(ctx context.Context, in ContractTypeInput) (contract.ResponseContractType, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseContractType{}, err
	}
	if err := checkDefaultMonths(in.DefaultMonths); err != nil {
		return contract.ResponseContractType{}, err
	}
	var out contract.ResponseContractType
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := store.New(tx).InsertContractType(ctx, store.InsertContractTypeParams{
			Name: in.Name, Category: in.Category, DefaultMonths: int4Arg(in.DefaultMonths),
			UpdatedBy: pgtype.Text{String: actorName(user), Valid: true},
		})
		if db.ErrorCode(err) == pgUniqueViolation {
			return httpx.Conflict("Nama jenis kontrak sudah dipakai", "", nil)
		}
		if err != nil {
			return fmt.Errorf("insert contract type: %w", err)
		}
		out = toContractType(row.ID, row.Name, row.Category, row.DefaultMonths, row.Active)
		return s.activity.LogTx(ctx, tx, activity.Create, `Jenis kontrak "`+row.Name+`" dibuat`)
	})
	return out, err
}

// UpdateContractType edits a contract type. The category of a type that a contract uses cannot change: the
// composite foreign key of employee_contracts refuses it, and the service answers 409 CONTRACT_TYPE_IN_USE (AC22).
func (s *Service) UpdateContractType(ctx context.Context, id string, in ContractTypeUpdate) (contract.ResponseContractType, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseContractType{}, err
	}
	if err := checkDefaultMonths(in.DefaultMonths); err != nil {
		return contract.ResponseContractType{}, err
	}
	var out contract.ResponseContractType
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := store.New(tx).UpdateContractType(ctx, store.UpdateContractTypeParams{
			ID: id, Name: textArg(in.Name), Category: textArg(in.Category), SetDefaultMonths: in.SetDefaultMonths,
			DefaultMonths: int4Arg(in.DefaultMonths), Active: boolArg(in.Active), UpdatedBy: actorName(user),
		})
		switch code := db.ErrorCode(err); {
		case isNoRows(err):
			return httpx.NotFound("Jenis kontrak tidak ditemukan", "")
		case code == pgUniqueViolation:
			return httpx.Conflict("Nama jenis kontrak sudah dipakai", "", nil)
		case code == pgForeignKeyViolation || code == pgRestrictViolation:
			return httpx.Conflict("Jenis kontrak sedang dipakai; kategorinya tidak dapat diubah", codeContractTypeInUse, nil)
		case err != nil:
			return fmt.Errorf("update contract type: %w", err)
		}
		out = toContractType(row.ID, row.Name, row.Category, row.DefaultMonths, row.Active)
		return s.activity.LogTx(ctx, tx, activity.Update, `Jenis kontrak "`+row.Name+`" diubah`)
	})
	return out, err
}

// DeleteContractType deletes a type that no contract uses. A used type answers 409; HR deactivates it instead (AC23).
func (s *Service) DeleteContractType(ctx context.Context, id string) error {
	if _, err := requestUser(ctx); err != nil {
		return err
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		name, err := store.New(tx).DeleteContractType(ctx, id)
		switch code := db.ErrorCode(err); {
		case isNoRows(err):
			return httpx.NotFound("Jenis kontrak tidak ditemukan", "")
		case code == pgForeignKeyViolation || code == pgRestrictViolation:
			return httpx.Conflict("Jenis kontrak sedang dipakai dan tidak dapat dihapus; nonaktifkan jenis ini", codeContractTypeInUse, nil)
		case err != nil:
			return fmt.Errorf("delete contract type: %w", err)
		}
		return s.activity.LogTx(ctx, tx, activity.Delete, `Jenis kontrak "`+name+`" dihapus`)
	})
}

func toContractType(id, name, category string, months pgtype.Int4, active bool) contract.ResponseContractType {
	out := contract.ResponseContractType{Id: id, Name: name, Category: contract.ContractCategory(category), Active: active}
	if months.Valid {
		m := int(months.Int32)
		out.DefaultMonths = &m
	}
	return out
}

func textArg(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func boolArg(b *bool) pgtype.Bool {
	if b == nil {
		return pgtype.Bool{}
	}
	return pgtype.Bool{Bool: *b, Valid: true}
}

func int4Arg(n *int) pgtype.Int4 {
	if n == nil || *n < minDefaultMonths || *n > maxDefaultMonths {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*n), Valid: true}
}

// The bounds of default_months: the CHECK of contract_types and the spec hold the same two numbers (BR18).
const (
	minDefaultMonths = 1
	maxDefaultMonths = 1200
)

// checkDefaultMonths answers 422 for a value outside the bounds, so int4Arg never turns a bad value into NULL.
func checkDefaultMonths(n *int) error {
	if n != nil && (*n < minDefaultMonths || *n > maxDefaultMonths) {
		return httpx.Validation("Durasi bawaan harus antara 1 dan 1200 bulan", nil)
	}
	return nil
}
