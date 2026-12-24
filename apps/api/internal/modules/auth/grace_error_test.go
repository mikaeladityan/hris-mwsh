package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth/store"
)

// Retro s5-F4: a read error of T2 is no proof of reuse. graceApplies returns the error, and the caller rolls back, so
// a transient database failure never revokes a live session. A missing T2 row is "no grace".

// failingDB answers every QueryRow with the same error. It needs no database.
type failingDB struct{ err error }

type errRow struct{ err error }

func (r errRow) Scan(...any) error { return r.err }

func (f failingDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, f.err
}
func (f failingDB) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, f.err }
func (f failingDB) QueryRow(context.Context, string, ...any) pgx.Row        { return errRow{f.err} }

func rotatedT1(now time.Time) store.GetRefreshTokenByJTIRow {
	return store.GetRefreshTokenByJTIRow{
		FamilyID:     "fam",
		RevokedAt:    pgtype.Timestamp{Time: now.Add(-time.Second), Valid: true},
		ReplacedByID: pgtype.Text{String: "t2", Valid: true},
	}
}

func TestGraceAppliesReturnsAReadError(t *testing.T) {
	now := time.Now().UTC()
	boom := errors.New("connection reset")

	ok, err := (&service{}).graceApplies(t.Context(), store.New(failingDB{boom}), rotatedT1(now), attemptHashSample, now)

	if !errors.Is(err, boom) || ok {
		t.Fatalf("graceApplies = %v, %v; want false and the read error", ok, err)
	}
}

func TestGraceAppliesTreatsAMissingReplacementAsNoGrace(t *testing.T) {
	now := time.Now().UTC()

	ok, err := (&service{}).graceApplies(t.Context(), store.New(failingDB{pgx.ErrNoRows}), rotatedT1(now), attemptHashSample, now)

	if err != nil || ok {
		t.Fatalf("graceApplies = %v, %v; want false and no error", ok, err)
	}
}

const attemptHashSample = "00112233445566778899aabbccddeeff"
