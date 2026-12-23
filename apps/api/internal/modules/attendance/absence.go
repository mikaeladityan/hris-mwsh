package attendance

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// ensureRecord returns the id of the record of an occurrence and makes it from the planned work when it is absent (BR5). A
// date with no such planned period gives 422: HR cannot mark absence on a day with no work (BR20).
func (s *service) ensureRecord(ctx context.Context, tx dbstore.DBTX, employeeID string, day time.Time, occurrence int) (string, error) {
	q := store.New(tx)
	answer, err := s.Planned.ResolveWork(ctx, tx, employeeID, day)
	if err != nil {
		return "", fmt.Errorf("attendance: planned work of %s: %w", day.Format(time.DateOnly), err)
	}
	if answer.Status != plannedwork.StatusPlanned {
		return "", noWorkError(answer)
	}
	occ := answer.Occurrences
	if len(occ) == 0 {
		occ = []plannedwork.Answer{answer}
	}
	for _, o := range occ {
		if o.OccurrenceNo != occurrence {
			continue
		}
		tgt, err := occurrenceOf(o, day)
		if err != nil {
			return "", err
		}
		place, ok, err := s.Placement.EffectivePlacement(ctx, tx, employeeID, day)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", domainError(CodeOutsideEmployment, "Penempatan kerja tidak ditemukan untuk tanggal ini")
		}
		tgt.locationID = place.LocationID
		if err := insertRecord(ctx, q, employeeID, tgt); err != nil {
			return "", err
		}
		key, err := q.GetRecordKey(ctx, store.GetRecordKeyParams{EmployeeID: employeeID, WorkDate: dateArg(day), OccurrenceNo: int32(occurrence)}) //nolint:gosec // 1 to 3
		if err != nil {
			return "", fmt.Errorf("attendance: read the record: %w", err)
		}
		return key.ID, nil
	}
	return "", domainError(CodeNoPlannedWork, "Periode kerja ini tidak ada pada tanggal tersebut")
}

// setAbsence marks an occurrence ABSENT (BR20, BR22). It makes the record when none exists, refuses a day with a Clock In,
// and refuses the own absence of HR. The row is a correction of the target ABSENCE.
func (s *service) setAbsence(ctx context.Context, user auth.User, req contract.RequestAttendanceAbsence) (contract.ResponseAttendanceRecordDetail, error) {
	vis, err := s.visibilityOf(ctx, user)
	if err != nil {
		return contract.ResponseAttendanceRecordDetail{}, err
	}
	emp, err := store.New(s.pool).GetEmployeeInScope(ctx, store.GetEmployeeInScopeParams{ID: req.EmployeeId, HasAllCompanies: vis.all, CompanyIds: vis.companies})
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ResponseAttendanceRecordDetail{}, domainError(CodeNotFound, msgEmployeeNotFound)
	}
	if err != nil {
		return contract.ResponseAttendanceRecordDetail{}, fmt.Errorf("attendance: read the employee: %w", err)
	}
	if vis.self != "" && vis.self == emp.ID {
		return contract.ResponseAttendanceRecordDetail{}, httpx.Forbidden("Anda tidak dapat menetapkan ketidakhadiran sendiri", "")
	}
	reason, err := checkReasonText(req.Reason)
	if err != nil {
		return contract.ResponseAttendanceRecordDetail{}, err
	}
	day := req.WorkDate.Time
	if day.After(s.businessToday()) {
		return contract.ResponseAttendanceRecordDetail{}, errValidation("date_future", "Tanggal kerja tidak boleh di masa depan", "work_date")
	}
	key := strings.ToLower(req.IdempotencyKey)
	hashSum := sha256.Sum256([]byte(fmt.Sprintf("absence|%s|%d|%s|%s", day.Format(time.DateOnly), req.OccurrenceNo, reason, emp.ID)))
	hash := hashSum[:]

	var recordID string
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		// The first write of a record takes the shared employee lock, as a Clock In does (flow.md → Locks step 1).
		if err := plannedwork.LockEmployeeShared(ctx, tx, emp.ID); err != nil {
			return err
		}
		var err error
		recordID, err = s.ensureRecord(ctx, tx, emp.ID, day, req.OccurrenceNo)
		if err != nil {
			return err
		}
		q := store.New(tx)
		rec, err := q.LockRecordForCorrection(ctx, recordID)
		if err != nil {
			return fmt.Errorf("attendance: lock the record: %w", err)
		}
		if prior, err := q.GetCorrectionByKey(ctx, store.GetCorrectionByKeyParams{RecordID: recordID, IdempotencyKey: key}); err == nil {
			if !bytes.Equal(prior.RequestHash, hash) {
				return domainError(CodeIdempotencyConflict, "Kunci permintaan sudah dipakai untuk permintaan lain")
			}
			return nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("attendance: read the key: %w", err)
		}
		if rec.EffectiveInAt.Valid {
			return httpx.Conflict("Karyawan sudah absen masuk pada periode ini", "", nil)
		}
		if rec.DailyStatus == string(contract.AttendanceDailyStatusABSENT) {
			return httpx.Conflict("Periode ini sudah ditetapkan tidak hadir", "", nil)
		}
		id, err := q.InsertCorrection(ctx, store.InsertCorrectionParams{
			RecordID: recordID, Target: store.AttendanceCorrectionTargetABSENCE, Reason: reason, ActorAccountID: user.ID,
			Source: store.AttendanceCorrectionSourceHR, IdempotencyKey: key, RequestHash: hash, RowVersionBefore: rec.RowVersion,
			CreatedAt: pgtype.Timestamptz{Time: s.now(), Valid: true},
		})
		if err != nil {
			return fmt.Errorf("attendance: insert the absence: %w", err)
		}
		if err := q.UpdateRecordAfterCorrection(ctx, store.UpdateRecordAfterCorrectionParams{
			ID: recordID, DailyStatus: store.AttendanceDailyStatusABSENT,
		}); err != nil {
			return fmt.Errorf("attendance: update the record: %w", err)
		}
		if err := q.ResolveAnomalies(ctx, store.ResolveAnomaliesParams{RecordID: recordID, CorrectionID: pgtype.Text{String: id, Valid: true}, Kinds: []string{"NOT_CLOCKED_IN"}}); err != nil {
			return fmt.Errorf("attendance: resolve the anomalies: %w", err)
		}
		if err := q.UpsertAnomaly(ctx, store.UpsertAnomalyParams{RecordID: recordID, Kind: store.AttendanceAnomalyKindABSENT, Since: pgtype.Timestamptz{Time: s.now(), Valid: true}}); err != nil {
			return fmt.Errorf("attendance: set the anomaly: %w", err)
		}
		desc := fmt.Sprintf("Attendance absence: record %s (employee %s, %s period %d), reason: %s", recordID, emp.ID, day.Format(time.DateOnly), req.OccurrenceNo, reason)
		if err := s.activity.LogTxCompanies(ctx, tx, []string{emp.CompanyID}, activity.Update, desc); err != nil {
			return err
		}
		return s.alertOnManyCorrections(ctx, tx, q, user.ID)
	})
	if err != nil {
		return contract.ResponseAttendanceRecordDetail{}, err
	}
	return s.getRecord(ctx, user, recordID)
}
