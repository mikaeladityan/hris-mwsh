package attendance

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// correctionParams is one correction, from HR or from an approved request (BR22, BR23).
type correctionParams struct {
	recordID    string
	target      contract.AttendanceCorrectionTarget
	breakID     string
	newTime     time.Time
	reason      string
	rowVersion  int // 0 skips the check: the applier works under the lock of the approval
	key         string
	hash        []byte
	actorID     string
	source      store.AttendanceCorrectionSource
	requestID   string
	requestKind string
}

// checkReasonText applies the 10 to 1,000 characters rule to the trimmed reason (BR22).
func checkReasonText(reason string) (string, error) {
	text := strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(text); n < reasonMinLength || n > reasonMaxLength {
		return "", errValidation("reason_length", "Alasan 10 sampai 1.000 karakter", "reason")
	}
	return text, nil
}

func correctionHash(p correctionParams) []byte {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%s|%d|%s|%d", p.target, p.breakID, p.newTime.UnixMilli(), p.reason, p.rowVersion)
	return h.Sum(nil)
}

func tsPtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

// correct is the HR route (BR22): the scope check, the own-record rule, then the shared core. HR cannot correct the own
// record (AB7); another user can.
func (s *service) correct(ctx context.Context, user auth.User, recordID string, req contract.RequestAttendanceCorrection) (contract.ResponseAttendanceRecordDetail, error) {
	vis, err := s.visibilityOf(ctx, user)
	if err != nil {
		return contract.ResponseAttendanceRecordDetail{}, err
	}
	rec, err := s.recordInScope(ctx, store.New(s.pool), vis, recordID)
	if err != nil {
		return contract.ResponseAttendanceRecordDetail{}, err
	}
	if vis.self != "" && vis.self == rec.EmployeeID {
		return contract.ResponseAttendanceRecordDetail{}, httpx.Forbidden("Anda tidak dapat mengoreksi absensi sendiri", "")
	}
	reason, err := checkReasonText(req.Reason)
	if err != nil {
		return contract.ResponseAttendanceRecordDetail{}, err
	}
	breakID := ""
	if req.BreakId != nil {
		breakID = *req.BreakId
	}
	isBreak := req.Target == contract.AttendanceCorrectableTargetBREAKSTART || req.Target == contract.AttendanceCorrectableTargetBREAKEND
	switch {
	case isBreak && breakID == "":
		return contract.ResponseAttendanceRecordDetail{}, errValidation("break_required", "Koreksi istirahat memerlukan break_id", "break_id")
	case !isBreak && breakID != "":
		return contract.ResponseAttendanceRecordDetail{}, errValidation("break_not_allowed", "break_id hanya untuk koreksi istirahat", "break_id")
	}
	p := correctionParams{
		recordID: recordID, target: contract.AttendanceCorrectionTarget(req.Target), breakID: breakID, newTime: time.Time(req.NewTime), reason: reason,
		rowVersion: req.RowVersion, key: strings.ToLower(req.IdempotencyKey), actorID: user.ID, source: store.AttendanceCorrectionSourceHR,
	}
	p.hash = correctionHash(p)
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		_, _, err := s.applyCorrection(ctx, tx, p)
		return err
	})
	if err != nil {
		return contract.ResponseAttendanceRecordDetail{}, err
	}
	return s.getRecord(ctx, user, recordID)
}

// applyCorrection writes one correction inside the caller's transaction (flow.md → Locks step 5): the record row, the row
// version, the new state, the append-only correction row, the record update, the anomalies, the activity line, and the
// count of BR44. A replay of the key with the same hash writes nothing and returns the first correction.
func (s *service) applyCorrection(ctx context.Context, tx dbstore.DBTX, p correctionParams) (id string, replayed bool, err error) {
	q := store.New(tx)
	rec, err := q.LockRecordForCorrection(ctx, p.recordID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, errRecordNotFound()
	}
	if err != nil {
		return "", false, fmt.Errorf("attendance: lock the record: %w", err)
	}
	if prior, err := q.GetCorrectionByKey(ctx, store.GetCorrectionByKeyParams{RecordID: p.recordID, IdempotencyKey: p.key}); err == nil {
		if !bytes.Equal(prior.RequestHash, p.hash) {
			return "", false, domainError(CodeIdempotencyConflict, "Kunci permintaan sudah dipakai untuk permintaan lain")
		}
		return prior.ID, true, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, fmt.Errorf("attendance: read the key: %w", err)
	}
	if p.rowVersion != 0 && int(rec.RowVersion) != p.rowVersion {
		return "", false, domainError(CodeStaleVersion, "Data absensi sudah berubah. Muat ulang lalu coba lagi")
	}
	now := s.now()
	if p.newTime.After(now) {
		return "", false, errValidation("time_future", "Waktu koreksi tidak boleh di masa depan", "new_time")
	}
	cfg, err := s.loadSettings(ctx, tx, rec.EmployeeID, rec.WorkDate.Time)
	if err != nil {
		return "", false, err
	}

	effIn, effOut := tsPtr(rec.EffectiveInAt), tsPtr(rec.EffectiveOutAt)
	var before *time.Time
	breakMinutes := int(rec.BreakMinutes)
	switch p.target {
	case contract.AttendanceCorrectionTargetIN:
		if effOut != nil && !p.newTime.Before(*effOut) {
			return "", false, errValidation("in_after_out", "Jam masuk harus sebelum jam pulang", "new_time")
		}
		before, effIn = effIn, &p.newTime
	case contract.AttendanceCorrectionTargetOUT:
		if effIn == nil {
			return "", false, errValidation("out_without_in", "Koreksi jam masuk dulu sebelum jam pulang", "new_time")
		}
		if !p.newTime.After(*effIn) {
			return "", false, errValidation("out_before_in", "Jam pulang harus setelah jam masuk", "new_time")
		}
		before, effOut = effOut, &p.newTime
	case contract.AttendanceCorrectionTargetBREAKSTART, contract.AttendanceCorrectionTargetBREAKEND:
		b, err := q.GetBreakOfRecordForUpdate(ctx, store.GetBreakOfRecordForUpdateParams{ID: p.breakID, RecordID: p.recordID})
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false, domainError(CodeNotFound, "Istirahat tidak ditemukan")
		}
		if err != nil {
			return "", false, fmt.Errorf("attendance: lock the break: %w", err)
		}
		start, end := b.EffectiveStartAt.Time, tsPtr(b.EffectiveEndAt)
		if p.target == contract.AttendanceCorrectionTargetBREAKSTART {
			before, start = &start, p.newTime
		} else {
			before, end = end, &p.newTime
		}
		if err := checkBreakWindow(start, end, effIn, effOut); err != nil {
			return "", false, err
		}
		if err := q.UpdateBreakTimes(ctx, store.UpdateBreakTimesParams{ID: b.ID, EffectiveStartAt: pgtype.Timestamptz{Time: start, Valid: true}, EffectiveEndAt: tsOf(end)}); err != nil {
			return "", false, fmt.Errorf("attendance: update the break: %w", err)
		}
		total, err := q.SumBreakMinutes(ctx, p.recordID)
		if err != nil {
			return "", false, fmt.Errorf("attendance: sum the breaks: %w", err)
		}
		breakMinutes = int(total)
	}

	window := plannedWindow{Start: rec.PlannedStartAt.Time, End: rec.PlannedEndAt.Time, LatestStart: tsPtr(rec.LatestStartAt)}
	if rec.RequiredMinutes.Valid {
		n := int(rec.RequiredMinutes.Int32)
		window.RequiredMinutes = &n
	}
	state := recomputeRecord(rec.CloseReason.Valid, rec.DailyStatus, effIn, effOut, window, breakMinutes, cfg)

	correctionID, err := q.InsertCorrection(ctx, store.InsertCorrectionParams{
		RecordID: p.recordID, Target: store.AttendanceCorrectionTarget(p.target), BreakID: textOf(p.breakID), ValueBefore: tsOf(before),
		ValueAfter: pgtype.Timestamptz{Time: p.newTime, Valid: true}, Reason: p.reason, ActorAccountID: p.actorID, Source: p.source,
		RequestID: textOf(p.requestID), RequestKind: nullRequestKind(p.requestKind), IdempotencyKey: p.key, RequestHash: p.hash, RowVersionBefore: rec.RowVersion,
		CreatedAt: pgtype.Timestamptz{Time: now, Valid: true}, // the service clock, so the count of the day and the report follow it
	})
	if err != nil {
		return "", false, fmt.Errorf("attendance: insert the correction: %w", err)
	}
	if err := q.UpdateRecordAfterCorrection(ctx, store.UpdateRecordAfterCorrectionParams{
		ID: p.recordID, EffectiveInAt: tsOf(effIn), EffectiveOutAt: tsOf(effOut), CloseReason: textOf(state.closeReason),
		DailyStatus: store.AttendanceDailyStatus(state.status), LateMinutes: int32(state.late), EarlyLeaveMinutes: int32(state.early), //nolint:gosec // minutes of a day
		WorkedMinutes: int32(state.worked), BreakMinutes: int32(breakMinutes), //nolint:gosec // minutes of a day
	}); err != nil {
		return "", false, fmt.Errorf("attendance: update the record: %w", err)
	}
	if err := q.ResolveAnomalies(ctx, store.ResolveAnomaliesParams{
		RecordID: p.recordID, CorrectionID: pgtype.Text{String: correctionID, Valid: true},
		Kinds: anomaliesResolvedBy(p.target, state, breakMinutes, allowanceOf(rec.PlannedBreakMinutes, cfg.BreakFallback)),
	}); err != nil {
		return "", false, fmt.Errorf("attendance: resolve the anomalies: %w", err)
	}

	company, err := q.GetEmployeeCompanyID(ctx, rec.EmployeeID)
	if err != nil {
		return "", false, fmt.Errorf("attendance: read the company: %w", err)
	}
	desc := fmt.Sprintf("Attendance correction: record %s, %s, before %s, after %s, reason: %s", p.recordID, p.target, formatTime(before, rec.TimeZone),
		formatTime(&p.newTime, rec.TimeZone), p.reason)
	if err := s.activity.LogTxCompanies(ctx, tx, []string{company}, activity.Update, desc); err != nil {
		return "", false, err
	}
	if err := s.alertOnManyCorrections(ctx, tx, q, p.actorID); err != nil {
		return "", false, err
	}
	return correctionID, false, nil
}

func formatTime(t *time.Time, zone string) string {
	if t == nil {
		return "empty"
	}
	return t.In(zoneLoc(zone)).Format("2006-01-02 15:04:05")
}

func nullRequestKind(kind string) store.NullAttendanceRequestKind {
	if kind == "" {
		return store.NullAttendanceRequestKind{}
	}
	return store.NullAttendanceRequestKind{AttendanceRequestKind: store.AttendanceRequestKind(kind), Valid: true}
}

// checkBreakWindow keeps a break between the in time and the out time, with the end after the start (AC27, BR22).
func checkBreakWindow(start time.Time, end, effIn, effOut *time.Time) error {
	switch {
	case effIn == nil:
		return errValidation("break_without_in", "Istirahat memerlukan jam masuk", "new_time")
	case start.Before(*effIn):
		return errValidation("break_before_in", "Istirahat harus di antara jam masuk dan jam pulang", "new_time")
	case effOut != nil && start.After(*effOut):
		return errValidation("break_after_out", "Istirahat harus di antara jam masuk dan jam pulang", "new_time")
	case end != nil && !end.After(start):
		return errValidation("break_order", "Akhir istirahat harus setelah awalnya", "new_time")
	case end != nil && effOut != nil && end.After(*effOut):
		return errValidation("break_after_out", "Istirahat harus di antara jam masuk dan jam pulang", "new_time")
	}
	return nil
}

// recordState is the projection that a correction recomputes (BR19, BR21).
type recordState struct {
	status      contract.AttendanceDailyStatus
	closeReason string
	late        int
	early       int
	worked      int
}

// recomputeRecord derives the status and the minutes from the effective times. An out time ends the closed state: a record
// has an out time or a close reason, never both (AC83).
func recomputeRecord(closed bool, status string, in, out *time.Time, w plannedWindow, breakMinutes int, cfg attendanceSettings) recordState {
	s := recordState{status: contract.AttendanceDailyStatus(status)}
	if in != nil {
		s.late = lateMinutes(w.referenceStart(), *in, cfg.LateTolerance)
	}
	switch {
	case in != nil && out != nil:
		s.status = contract.AttendanceDailyStatusCOMPLETE
		s.early = earlyLeaveMinutes(*out, w.referenceEnd(*in), cfg.EarlyTolerance)
		s.worked = max(0, int(out.Sub(*in)/time.Minute)-breakMinutes)
	case in != nil && closed:
		s.status, s.closeReason = contract.AttendanceDailyStatusMISSINGCLOCKOUT, "MISSING_CLOCK_OUT"
	case in != nil:
		s.status = contract.AttendanceDailyStatusINPROGRESS
	}
	return s
}

// anomaliesResolvedBy lists the anomaly kinds that a correction closes. LATE and EARLY_LEAVE close only when the new
// minutes are zero; the other kinds follow the target.
func anomaliesResolvedBy(target contract.AttendanceCorrectionTarget, s recordState, breakMinutes, allowance int) []string {
	kinds := []string{}
	switch target {
	case contract.AttendanceCorrectionTargetIN:
		kinds = append(kinds, "NOT_CLOCKED_IN", "ABSENT")
		if s.late == 0 {
			kinds = append(kinds, "LATE")
		}
	case contract.AttendanceCorrectionTargetOUT:
		kinds = append(kinds, "MISSING_CLOCK_OUT", "OPEN_PAST_END")
		if s.early == 0 {
			kinds = append(kinds, "EARLY_LEAVE")
		}
	case contract.AttendanceCorrectionTargetBREAKSTART, contract.AttendanceCorrectionTargetBREAKEND:
		if target == contract.AttendanceCorrectionTargetBREAKEND {
			kinds = append(kinds, "BREAK_OPEN")
		}
		if breakMinutes <= allowance {
			kinds = append(kinds, "BREAK_OVER")
		}
	}
	return kinds
}

// alertOnManyCorrections is BR44: the correction that passes the daily count of one actor notifies the holders of
// attendance:audit:read once. The correction still saves. Later ones send nothing.
func (s *service) alertOnManyCorrections(ctx context.Context, tx dbstore.DBTX, q *store.Queries, actorID string) error {
	count, err := q.CountCorrectionsByActorAndDay(ctx, store.CountCorrectionsByActorAndDayParams{
		ActorAccountID: actorID, TimeZone: s.zone.String(), OnDate: dateArg(s.businessToday()),
	})
	if err != nil {
		return fmt.Errorf("attendance: count the corrections of the day: %w", err)
	}
	if int(count) != correctionAlertPerActorPerDay+1 {
		return nil
	}
	holders, err := q.ListAccountsWithPermission(ctx, rbac.AttendanceAuditRead)
	if err != nil {
		return fmt.Errorf("attendance: read the audit holders: %w", err)
	}
	if len(holders) == 0 {
		return nil
	}
	if err := notify.Insert(ctx, tx, holders, "Koreksi absensi melebihi batas harian",
		fmt.Sprintf("Satu pengguna sudah menyimpan lebih dari %d koreksi absensi hari ini. Periksa Laporan Koreksi.", correctionAlertPerActorPerDay),
		"/attendance/reports/corrections"); err != nil {
		return fmt.Errorf("attendance: notify the audit holders: %w", err)
	}
	return nil
}
