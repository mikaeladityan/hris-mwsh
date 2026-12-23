package attendance

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// breakHash is the request hash of a light punch. A break carries the key only (A12), so the hash covers the kind: the
// key of a Start Break never replays as an End Break (S11).
func breakHash(kind contract.AttendancePunchKind) []byte {
	sum := sha256.Sum256([]byte("break|" + string(kind)))
	return sum[:]
}

// allowanceOf is the break allowance of a record: the minutes of the planned work answer that the record stored, else the
// Settings fallback (BR14, AC75). The record keeps the value of the first punch, so a later roster change moves nothing.
func allowanceOf(planned pgtype.Int4, fallback int) int {
	if planned.Valid {
		return int(planned.Int32)
	}
	return fallback
}

// startBreak is the light Start Break (A12): the key and the server time only. One break is open at a time (BR14).
func (s *service) startBreak(ctx context.Context, user auth.User, key string) (contract.ResponseAttendanceBreak, bool, error) {
	return s.breakPunch(ctx, user, key, contract.AttendancePunchKindBREAKSTART)
}

// endBreak closes the open break of the employee with the server time.
func (s *service) endBreak(ctx context.Context, user auth.User, key string) (contract.ResponseAttendanceBreak, bool, error) {
	return s.breakPunch(ctx, user, key, contract.AttendancePunchKindBREAKEND)
}

func (s *service) breakPunch(ctx context.Context, user auth.User, key string, kind contract.AttendancePunchKind) (contract.ResponseAttendanceBreak, bool, error) {
	emp, err := s.employeeOf(ctx, user)
	if err != nil {
		return contract.ResponseAttendanceBreak{}, false, err
	}
	hash := breakHash(kind)
	if out, replayed, err := s.replayBreak(ctx, emp, key, hash); err != nil || replayed {
		return out, replayed, err
	}
	now := s.now()
	var out contract.ResponseAttendanceBreak
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		// Flow.md → Locks step 1: the shared employee lock comes first, as in a Clock In. Then the record and break rows.
		if err := plannedwork.LockEmployeeShared(ctx, tx, emp.id); err != nil {
			return err
		}
		cfg, err := s.loadSettings(ctx, tx, emp.id, civil(now, s.zone))
		if err != nil {
			return err
		}
		var recordID, breakID string
		if kind == contract.AttendancePunchKindBREAKSTART {
			rec, err := q.GetOpenRecordForBreak(ctx, emp.id)
			if errors.Is(err, pgx.ErrNoRows) {
				return domainError(CodeNotClockedIn, "Anda belum absen masuk")
			}
			if err != nil {
				return fmt.Errorf("attendance: lock the open record: %w", err)
			}
			recordID = rec.ID
		} else {
			var open store.GetOpenBreakForUpdateRow
			open, err = q.GetOpenBreakForUpdate(ctx, emp.id)
			recordID, breakID = open.RecordID, open.ID
			if errors.Is(err, pgx.ErrNoRows) {
				return domainError(CodeNoOpenBreak, "Tidak ada istirahat yang sedang berjalan")
			}
			if err != nil {
				return fmt.Errorf("attendance: lock the open break: %w", err)
			}
		}
		punchID, err := q.InsertPunch(ctx, store.InsertPunchParams{
			RecordID: recordID, EmployeeID: emp.id, Kind: store.AttendancePunchKind(kind), ServerAt: pgtype.Timestamptz{Time: now, Valid: true},
			ZoneResult: store.AttendanceZoneResultNOTCHECKED, Flags: []string{}, IdempotencyKey: key, RequestHash: hash,
		})
		if err != nil {
			return fmt.Errorf("attendance: insert the break punch: %w", err)
		}
		verb := "start"
		if kind == contract.AttendancePunchKindBREAKSTART {
			_, err = q.InsertBreak(ctx, store.InsertBreakParams{RecordID: recordID, StartPunchID: punchID, EffectiveStartAt: pgtype.Timestamptz{Time: now, Valid: true}})
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation && pgErr.ConstraintName == "attendance_breaks_one_open_key" {
				return domainError(CodeBreakAlreadyOpen, "Istirahat sebelumnya belum diakhiri")
			}
		} else {
			verb = "end"
			_, err = q.CloseOpenBreak(ctx, store.CloseOpenBreakParams{
				EndPunchID: pgtype.Text{String: punchID, Valid: true}, EffectiveEndAt: pgtype.Timestamptz{Time: now, Valid: true}, ID: breakID,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return domainError(CodeNoOpenBreak, "Tidak ada istirahat yang sedang berjalan")
			}
			if err == nil {
				var total int32
				if total, err = q.SumBreakMinutes(ctx, recordID); err == nil {
					err = q.SetRecordBreakMinutes(ctx, store.SetRecordBreakMinutesParams{BreakMinutes: total, ID: recordID})
				}
			}
		}
		if err != nil {
			return fmt.Errorf("attendance: write the break: %w", err)
		}
		// BR19: BREAK_OVER and BREAK_OPEN follow the break at once, not after the 15-minute job.
		if _, err := s.rebuildRecordIn(ctx, tx, recordID, now); err != nil {
			return err
		}
		desc := fmt.Sprintf("Attendance break %s: record %s, punch %s", verb, recordID, punchID)
		if err := s.activity.LogTxCompanies(ctx, tx, []string{emp.companyID}, activity.Create, desc); err != nil {
			return err
		}
		out, err = s.breakResponse(ctx, q, punchID, recordID, kind, now, cfg)
		return err
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation && pgErr.ConstraintName == "attendance_punches_employee_id_idempotency_key_key" {
			if out, replayed, rerr := s.replayBreak(ctx, emp, key, hash); rerr != nil || replayed {
				return out, replayed, rerr
			}
		}
		return contract.ResponseAttendanceBreak{}, false, err
	}
	return out, false, nil
}

// replayBreak answers a key that was used before: the first result for the same hash, 409 for another one (S11).
func (s *service) replayBreak(ctx context.Context, emp employeeRow, key string, hash []byte) (contract.ResponseAttendanceBreak, bool, error) {
	q := store.New(s.pool)
	row, err := q.GetPunchByKey(ctx, store.GetPunchByKeyParams{EmployeeID: emp.id, IdempotencyKey: key})
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ResponseAttendanceBreak{}, false, nil
	}
	if err != nil {
		return contract.ResponseAttendanceBreak{}, false, fmt.Errorf("attendance: read the key: %w", err)
	}
	if string(row.RequestHash) != string(hash) {
		return contract.ResponseAttendanceBreak{}, false, domainError(CodeIdempotencyConflict, "Kunci permintaan sudah dipakai untuk permintaan lain")
	}
	view, err := q.GetPunchView(ctx, row.ID)
	if err != nil {
		return contract.ResponseAttendanceBreak{}, false, fmt.Errorf("attendance: read the break punch: %w", err)
	}
	cfg, err := s.loadSettings(ctx, s.pool, emp.id, civil(view.ServerAt.Time, s.zone))
	if err != nil {
		return contract.ResponseAttendanceBreak{}, false, err
	}
	out, err := s.breakResponse(ctx, q, row.ID, row.RecordID, contract.AttendancePunchKind(view.Kind), view.ServerAt.Time, cfg)
	return out, true, err
}

func (s *service) breakResponse(ctx context.Context, q *store.Queries, punchID, recordID string, kind contract.AttendancePunchKind, at time.Time, cfg attendanceSettings) (contract.ResponseAttendanceBreak, error) {
	rec, err := q.GetRecordBreakAllowance(ctx, recordID)
	if err != nil {
		return contract.ResponseAttendanceBreak{}, fmt.Errorf("attendance: read the allowance: %w", err)
	}
	total, err := q.SumBreakMinutes(ctx, recordID)
	if err != nil {
		return contract.ResponseAttendanceBreak{}, fmt.Errorf("attendance: sum the breaks: %w", err)
	}
	breakID, err := q.GetBreakIDOfPunch(ctx, punchID)
	if err != nil {
		return contract.ResponseAttendanceBreak{}, fmt.Errorf("attendance: read the break: %w", err)
	}
	over := max(0, int(total)-allowanceOf(rec.PlannedBreakMinutes, cfg.BreakFallback))
	return contract.ResponseAttendanceBreak{
		RecordId: recordID, BreakId: &breakID, Kind: kind, ServerAt: contract.AttendanceInstant(at), BreakMinutes: int(total), OverMinutes: over,
	}, nil
}
