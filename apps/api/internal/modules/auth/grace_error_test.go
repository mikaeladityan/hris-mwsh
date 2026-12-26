package auth

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth/store"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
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
func (f failingDB) QueryRow(context.Context, string, ...any) pgx.Row        { return errRow(f) }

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

// Retro sp-r1-r1-s0-F3, T2: the refresh decision itself must return the T2 read error, so the transaction rolls back and
// the API answers 500. A decideRefresh that treated the failed read as "no grace" would end the family with REUSE: it
// would run an UPDATE. The fake transaction scripts the rows of T1 and the session, fails the read of T2, and counts every write.

type scriptedRow struct{ vals []any }

func (r scriptedRow) Scan(dest ...any) error {
	for i, d := range dest {
		reflect.ValueOf(d).Elem().Set(reflect.ValueOf(r.vals[i]))
	}
	return nil
}

type refreshTx struct {
	pgx.Tx
	t1, session []any
	readT2Err   error
	writes      []string
}

func (f *refreshTx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "WHERE jti = $1"):
		return scriptedRow{f.t1}
	case strings.Contains(sql, "FROM auth_sessions") && strings.Contains(sql, "family_id = $1"):
		return scriptedRow{f.session}
	case strings.Contains(sql, "FROM refresh_tokens") && strings.Contains(sql, "WHERE id = $1"):
		return errRow{f.readT2Err}
	}
	return errRow{errors.New("unexpected query: " + sql)}
}

func (f *refreshTx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	f.writes = append(f.writes, sql)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func TestDecideRefreshReturnsTheT2ReadErrorWithoutEndingTheSession(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	ts := func(at time.Time) pgtype.Timestamp { return pgtype.Timestamp{Time: at, Valid: true} }
	tstz := func(at time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: at, Valid: true} }
	boom := errors.New("connection reset")
	tx := &refreshTx{
		// id, jti, account_id, family_id, expires_at, revoked_at, replaced_by_id, rotation_attempt_hash, created_at
		t1: []any{"t1", "jti1", "acc", "fam", ts(now.Add(time.Hour)), ts(now.Add(-time.Second)), pgtype.Text{String: "t2", Valid: true}, pgtype.Text{}, ts(now.Add(-time.Hour))},
		// id, account_id, started_at, last_seen_at, absolute_expires_at, ended_at, end_reason, device_label
		session:   []any{"s1", "acc", tstz(now.Add(-time.Hour)), tstz(now.Add(-time.Minute)), tstz(now.Add(24 * time.Hour)), pgtype.Timestamptz{}, pgtype.Text{}, "Perangkat uji"},
		readT2Err: boom,
	}
	// The fake transaction has no clock: the decision time is a fixed read (SR-BR2).
	svc := &service{now: func() time.Time { return now }, decide: func(context.Context, devicesession.DBTX) (time.Time, error) { return now, nil }}

	_, err := svc.decideRefresh(t.Context(), tx, platformauth.RefreshClaims{Sub: "acc", JTI: "jti1", FID: "fam"}, attemptHashSample, Device{})

	if !errors.Is(err, boom) {
		t.Fatalf("decideRefresh error = %v, want the T2 read error", err)
	}
	if len(tx.writes) != 0 {
		t.Fatalf("decideRefresh wrote %d statements after a read failure, want none: %v", len(tx.writes), tx.writes)
	}
}
