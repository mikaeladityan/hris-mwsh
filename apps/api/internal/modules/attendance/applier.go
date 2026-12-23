package attendance

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// Applier applies an approved Permohonan request inside the approval transaction (BR23, flow.md → The approval of a
// request). It implements attendanceports.AttendanceRequestApplier. The approval and the correction commit together: no
// state exists where a request is approved and the correction is missing (AC30).
type Applier struct{ s *service }

// NewApplier builds the applier with the same dependencies as the module.
func NewApplier(d deps.Deps, services Services) *Applier {
	return &Applier{s: newService(d, services)}
}

var _ attendanceports.AttendanceRequestApplier = (*Applier)(nil)

// keyOf is the idempotency key of one correction of one request: the same request and target give the same key, so a
// retry of the approval writes nothing twice.
func keyOf(requestID, target string) string {
	sum := sha256.Sum256([]byte("request|" + requestID + "|" + target))
	b := sum[:16]
	b[6] = (b[6] & 0x0f) | 0x50
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ApplyRequest checks the deadline, takes the shared employee lock, finds or makes the record, and writes the corrections
// that the kind needs with the source REQUEST. A kind that only gives a reason writes no time and closes the matching
// anomaly. It returns the id of the last correction, or "" when no time changed.
func (a *Applier) ApplyRequest(ctx context.Context, tx attendanceports.DBTX, in attendanceports.ApplyInput) (string, error) {
	s := a.s
	reason, err := checkReasonText(in.Reason)
	if err != nil {
		return "", err
	}
	day := civil(in.WorkDate, in.WorkDate.Location())
	cfg, err := s.loadSettings(ctx, tx, in.EmployeeID, day)
	if err != nil {
		return "", err
	}
	// BR23: a request is accepted until a Settings number of days after the work date.
	if s.businessToday().After(day.AddDate(0, 0, cfg.DeadlineDays)) {
		return "", domainError(CodeDeadlinePassed, "Batas waktu pengajuan koreksi sudah lewat")
	}
	if err := plannedwork.LockEmployeeShared(ctx, tx, in.EmployeeID); err != nil {
		return "", err
	}
	q := store.New(tx)
	rec, err := q.GetRecordKey(ctx, store.GetRecordKeyParams{EmployeeID: in.EmployeeID, WorkDate: dateArg(day), OccurrenceNo: int32(in.OccurrenceNo)}) //nolint:gosec // 1 to 3
	if errors.Is(err, pgx.ErrNoRows) {
		if in.Kind != attendanceports.RequestForgotClockIn && in.Kind != attendanceports.RequestDeviceOrNetworkFailure {
			return "", errRecordNotFound()
		}
		id, err := s.ensureRecord(ctx, tx, in.EmployeeID, day, in.OccurrenceNo)
		if err != nil {
			return "", err
		}
		rec.ID = id
	} else if err != nil {
		return "", fmt.Errorf("attendance: read the record: %w", err)
	}

	var last string
	apply := func(target contract.AttendanceCorrectionTarget, newTime *time.Time) error {
		if newTime == nil {
			return errValidation("time_required", "Waktu yang diajukan wajib diisi", "new_time")
		}
		p := correctionParams{
			recordID: rec.ID, target: target, newTime: *newTime, reason: reason, key: keyOf(in.RequestID, string(target)), actorID: in.ActorAccountID,
			source: store.AttendanceCorrectionSourceREQUEST, requestID: in.RequestID, requestKind: string(in.Kind),
		}
		p.hash = correctionHash(p)
		id, _, err := s.applyCorrection(ctx, tx, p)
		last = id
		return err
	}
	switch in.Kind {
	case attendanceports.RequestForgotClockIn:
		err = apply(contract.AttendanceCorrectionTargetIN, in.NewIn)
	case attendanceports.RequestForgotClockOut:
		err = apply(contract.AttendanceCorrectionTargetOUT, in.NewOut)
	case attendanceports.RequestDeviceOrNetworkFailure:
		if in.NewIn == nil && in.NewOut == nil {
			return "", errValidation("time_required", "Waktu yang diajukan wajib diisi", "new_time")
		}
		if in.NewIn != nil {
			err = apply(contract.AttendanceCorrectionTargetIN, in.NewIn)
		}
		if err == nil && in.NewOut != nil {
			err = apply(contract.AttendanceCorrectionTargetOUT, in.NewOut)
		}
	case attendanceports.RequestLateReason, attendanceports.RequestEarlyLeaveReason, attendanceports.RequestOutOfZoneReview:
		kind := map[attendanceports.RequestKind]string{
			attendanceports.RequestLateReason: "LATE", attendanceports.RequestEarlyLeaveReason: "EARLY_LEAVE", attendanceports.RequestOutOfZoneReview: "OUT_OF_ZONE",
		}[in.Kind]
		err = q.ResolveAnomalies(ctx, store.ResolveAnomaliesParams{RecordID: rec.ID, Kinds: []string{kind}})
	default:
		err = errValidation("kind", "Jenis pengajuan tidak dikenal", "kind")
	}
	if err != nil {
		return "", err
	}
	return last, nil
}
