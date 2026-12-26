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
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// The flags of BR40 in the order of the spec enum. The order fixes which flag a REFUSE names first.
var flagOrder = []string{"OUT_OF_ZONE", "STALE_LOCATION", "IMPLAUSIBLE_TRAVEL", "DUPLICATE_PHOTO", "NEW_DEVICE", "SHARED_DEVICE", "NON_MOBILE_AGENT"}

// punchInput is a Clock In or a Clock Out after the handler read the form. It holds no time, no zone result, no employee
// id, and no flag: the server derives them (BR2, BR5, BR35, BR46).
type punchInput struct {
	kind       contract.AttendancePunchKind
	user       auth.User
	challenge  string
	lat, lng   float64
	accuracy   float64
	positionAt time.Time
	deviceID   string
	key        string
	note       string
	userAgent  string
	ip         string
	photo      selfie
}

// requestHash covers every field of the request except the key (S11): the same key with the same hash is a replay, with
// another hash it is a conflict.
func (in punchInput) requestHash() []byte {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%s|%.6f|%.6f|%.2f|%d|%s|%s|", in.kind, in.challenge, in.lat, in.lng, in.accuracy, in.positionAt.UnixMilli(), in.deviceID, in.note)
	h.Write(in.photo.sum[:])
	return h.Sum(nil)
}

// refusal is a refused punch that BR41 records as an attempt. The transaction rolls back and the service writes the
// attempt row in its own short transaction. The punch, the selfie, and the challenge are untouched.
type refusal struct {
	reason string // the enum attendance_attempt_reason
	flag   string
	err    *httpx.AppError
	// workDate is the work date of the occurrence that the punch targeted. The attempt row keeps it (QA Q3).
	workDate time.Time
}

func (r *refusal) Error() string { return r.err.Error() }
func (r *refusal) Unwrap() error { return r.err }

func (s *service) punch(ctx context.Context, in punchInput) (contract.ResponseAttendancePunch, bool, error) {
	emp, err := s.employeeOf(ctx, in.user)
	if err != nil {
		return contract.ResponseAttendancePunch{}, false, err
	}
	hash := in.requestHash()
	if view, replayed, err := s.replay(ctx, emp, in.key, hash); err != nil || replayed {
		return view, replayed, err
	}
	now := s.now()

	var putKey string
	var view contract.ResponseAttendancePunch
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		v, err := s.punchTx(ctx, tx, emp, in, hash, now, &putKey)
		view = v
		return err
	})
	if err != nil {
		// The selfie object goes to storage before the commit. A failed transaction deletes it (D03, file-upload).
		s.deleteSelfie(ctx, putKey)
		var ref *refusal
		if errors.As(err, &ref) {
			s.recordAttempt(ctx, emp, in, ref)
			return contract.ResponseAttendancePunch{}, false, ref.err
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
			// Two requests with one key, or two Clock In requests for one period, met on a unique index.
			if view, replayed, rerr := s.replay(ctx, emp, in.key, hash); rerr != nil || replayed {
				return view, replayed, rerr
			}
			return contract.ResponseAttendancePunch{}, false, domainError(CodeAlreadyClockedIn, "Anda sudah absen untuk periode ini")
		}
		return contract.ResponseAttendancePunch{}, false, err
	}
	return view, false, nil
}

func (s *service) deleteSelfie(ctx context.Context, key string) {
	if key == "" {
		return
	}
	if err := s.storage.Delete(context.WithoutCancel(ctx), key); err != nil {
		s.log.ErrorContext(ctx, "attendance: could not delete the selfie of a failed punch", "key", key, "error", err.Error())
	}
}

// recordAttempt writes the attempt row of a refusal in its own transaction (BR41). A failure is logged: the refusal
// answer stays the same.
func (s *service) recordAttempt(ctx context.Context, emp employeeRow, in punchInput, ref *refusal) {
	err := store.New(s.pool).InsertAttempt(context.WithoutCancel(ctx), store.InsertAttemptParams{
		EmployeeID: emp.id, Reason: store.AttendanceAttemptReason(ref.reason), Flag: pgtype.Text{String: ref.flag, Valid: ref.flag != ""},
		Ip: pgtype.Text{String: in.ip, Valid: in.ip != ""}, DeviceHash: deviceHash(in.deviceID),
		WorkDate: pgtype.Date{Time: ref.workDate, Valid: !ref.workDate.IsZero()},
	})
	if err != nil {
		s.log.ErrorContext(ctx, "attendance: could not write an attempt row", "reason", ref.reason, "error", err.Error())
	}
}

// replay answers a key that was used before: the first result for the same hash, 409 for another hash (S11).
func (s *service) replay(ctx context.Context, emp employeeRow, key string, hash []byte) (contract.ResponseAttendancePunch, bool, error) {
	q := store.New(s.pool)
	row, err := q.GetPunchByKey(ctx, store.GetPunchByKeyParams{EmployeeID: emp.id, IdempotencyKey: key})
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ResponseAttendancePunch{}, false, nil
	}
	if err != nil {
		return contract.ResponseAttendancePunch{}, false, fmt.Errorf("attendance: read the key: %w", err)
	}
	if !bytes.Equal(row.RequestHash, hash) {
		return contract.ResponseAttendancePunch{}, false, domainError(CodeIdempotencyConflict, "Kunci permintaan sudah dipakai untuk permintaan lain")
	}
	view, err := s.punchView(ctx, q, row.ID, true)
	return view, true, err
}

func (s *service) punchView(ctx context.Context, q *store.Queries, punchID string, replayed bool) (contract.ResponseAttendancePunch, error) {
	row, err := q.GetPunchView(ctx, punchID)
	if err != nil {
		return contract.ResponseAttendancePunch{}, fmt.Errorf("attendance: read the punch: %w", err)
	}
	local := row.ServerAt.Time.In(zoneLoc(row.TimeZone)).Format("15:04")
	mode := contract.ScheduleWorkMode(row.WorkMode)
	return contract.ResponseAttendancePunch{
		PunchId: row.PunchID, RecordId: row.RecordID, Kind: contract.AttendancePunchKind(row.Kind), OccurrenceNo: int(row.OccurrenceNo),
		ServerAt: contract.AttendanceInstant(row.ServerAt.Time), LocalTime: &local, WorkMode: &mode,
		ZoneResult: contract.AttendanceZoneResult(row.ZoneResult), DailyStatus: contract.AttendanceDailyStatus(row.DailyStatus),
		LateMinutes: int(row.LateMinutes), EarlyLeaveMinutes: int(row.EarlyLeaveMinutes), Replayed: replayed,
	}, nil
}

// judgement is what the checks of a punch found.
type judgement struct {
	zoneResult string
	distance   *int32
	versionID  string
	flags      []string
	deviceRow  string
}

// punchTx is one punch inside its transaction. Lock order (flow.md → Locks): the shared employee lock, the record row, the
// other open records in a fixed order, the punch rows, and the Redis delete last, just before the commit.
func (s *service) punchTx(ctx context.Context, tx pgx.Tx, emp employeeRow, in punchInput, hash []byte, now time.Time, putKey *string) (contract.ResponseAttendancePunch, error) {
	q := store.New(tx)
	clockIn := in.kind == contract.AttendancePunchKindCLOCKIN
	if clockIn {
		if err := plannedwork.LockEmployeeShared(ctx, tx, emp.id); err != nil { // step 1
			return contract.ResponseAttendancePunch{}, err
		}
	}
	// BR26, D8: the real reader of the privacy notice decides. Compliant includes the grace period.
	notice, err := s.Privacy.Status(ctx, tx, emp.id, civil(now, s.zone))
	if err != nil {
		return contract.ResponseAttendancePunch{}, fmt.Errorf("attendance: privacy status: %w", err)
	}
	if !notice.Compliant {
		return contract.ResponseAttendancePunch{}, domainError(CodePrivacyNotAcknowledged, "Baca dan akui pemberitahuan privasi sebelum absen")
	}
	cfg, err := s.loadSettings(ctx, tx, emp.id, civil(now, s.zone))
	if err != nil {
		return contract.ResponseAttendancePunch{}, err
	}
	var tgt target
	if clockIn {
		tgt, err = s.pickClockInTarget(ctx, tx, emp, now, cfg)
	} else {
		tgt, err = s.pickClockOutTarget(ctx, tx, emp, now, cfg)
	}
	if err != nil {
		return contract.ResponseAttendancePunch{}, err
	}

	// The order of api.md: accuracy, then the challenge, then the flags.
	if in.accuracy > cfg.MaxAccuracy {
		return contract.ResponseAttendancePunch{}, &refusal{workDate: tgt.workDate, reason: "LOW_ACCURACY", err: domainError(CodeLowAccuracy, "Akurasi lokasi kurang baik. Coba lagi di tempat terbuka")}
	}
	issued, found, err := s.challengeIssuedAt(ctx, in.user.ID, in.challenge, now)
	if err != nil {
		return contract.ResponseAttendancePunch{}, err
	}
	if !found {
		return contract.ResponseAttendancePunch{}, &refusal{workDate: tgt.workDate, reason: "CHALLENGE_INVALID", err: domainError(CodeChallengeInvalid, "Tantangan tidak berlaku. Ulangi absen")}
	}

	if tgt.locationID == "" {
		place, ok, err := s.Placement.EffectivePlacement(ctx, tx, emp.id, tgt.workDate)
		if err != nil {
			return contract.ResponseAttendancePunch{}, err
		}
		if !ok {
			return contract.ResponseAttendancePunch{}, domainError(CodeOutsideEmployment, "Penempatan kerja tidak ditemukan untuk tanggal ini")
		}
		tgt.locationID = place.LocationID
	}
	j, err := s.judge(ctx, tx, emp, in, tgt, now, issued)
	if err != nil {
		return contract.ResponseAttendancePunch{}, err
	}
	for _, f := range flagOrder {
		if slicesContains(j.flags, f) && cfg.FlagAction[f] == actionRefuse {
			return contract.ResponseAttendancePunch{}, &refusal{workDate: tgt.workDate, reason: "SUSPICIOUS_PUNCH", flag: f,
				err: domainError(CodeSuspiciousPunch, "Absen ditolak: "+f, map[string]string{"flag": f})}
		}
	}
	note := strings.TrimSpace(in.note)
	if n := utf8.RuneCountInString(note); len(j.flags) > 0 && (n < noteMinLength || n > noteMaxLength) {
		// The answer names no flag (BR48, AC70). It holds the zone result for OUT_OF_ZONE only, so the note step can say
		// that the point is outside the punch area. Every other case holds no details.
		var details []any
		if j.zoneResult == string(contract.AttendanceZoneResultOUTOFZONE) {
			details = []any{map[string]string{"zone_result": j.zoneResult}}
		}
		return contract.ResponseAttendancePunch{}, domainError(CodeNoteRequired, "Tambahkan catatan 10 sampai 500 karakter untuk melanjutkan absen", details...)
	} else if note != "" && (n < noteMinLength || n > noteMaxLength) {
		return contract.ResponseAttendancePunch{}, errValidation("note_length", "Catatan 10 sampai 500 karakter", "note")
	}

	var recordID string
	if clockIn {
		recordID, err = s.writeClockIn(ctx, q, emp, tgt, cfg, now)
	} else {
		recordID = tgt.recordID
		err = s.writeClockOut(ctx, q, tgt, cfg, now)
	}
	if err != nil {
		return contract.ResponseAttendancePunch{}, err
	}

	key, err := newSelfieKey(in.photo.ext)
	if err != nil {
		return contract.ResponseAttendancePunch{}, err
	}
	punchID, err := q.InsertPunch(ctx, store.InsertPunchParams{
		RecordID: recordID, EmployeeID: emp.id, Kind: store.AttendancePunchKind(in.kind), ServerAt: pgtype.Timestamptz{Time: now, Valid: true},
		AccuracyM: pgtype.Float8{Float64: in.accuracy, Valid: true}, ZoneResult: store.AttendanceZoneResult(j.zoneResult),
		DistanceM: pgtype.Int4{Int32: derefInt32(j.distance), Valid: j.distance != nil}, GeofenceVersionID: textOf(j.versionID),
		AssignmentID: textOf(tgt.assignmentID), PatternVersionID: textOf(tgt.patternVersionID), RosterEntryID: textOf(tgt.rosterEntryID),
		Flags: nonNil(j.flags), Note: textOf(note), PhotoSha256: in.photo.sum[:], Ip: textOf(in.ip), UserAgent: textOf(in.userAgent),
		DeviceID: textOf(j.deviceRow), IdempotencyKey: in.key, RequestHash: hash,
	})
	if err != nil {
		return contract.ResponseAttendancePunch{}, fmt.Errorf("attendance: insert the punch: %w", err)
	}
	if err := q.InsertPunchEvidence(ctx, store.InsertPunchEvidenceParams{
		PunchID: punchID, SelfieKey: key, Latitude: in.lat, Longitude: in.lng, PositionAt: pgtype.Timestamptz{Time: in.positionAt, Valid: true},
	}); err != nil {
		return contract.ResponseAttendancePunch{}, fmt.Errorf("attendance: insert the evidence: %w", err)
	}
	if err := s.storage.Put(ctx, key, in.photo.data, in.photo.contentType); err != nil {
		return contract.ResponseAttendancePunch{}, fmt.Errorf("attendance: store the selfie: %w", err)
	}
	*putKey = key

	// The challenge is deleted in the transaction, just before the commit. A delete that removes nothing rolls back (AC47).
	won, err := s.consumeChallenge(ctx, in.user.ID, in.challenge)
	if err != nil {
		return contract.ResponseAttendancePunch{}, err
	}
	if !won {
		return contract.ResponseAttendancePunch{}, &refusal{workDate: tgt.workDate, reason: "CHALLENGE_INVALID", err: domainError(CodeChallengeInvalid, "Tantangan tidak berlaku. Ulangi absen")}
	}

	if slicesContains(j.flags, "OUT_OF_ZONE") {
		if _, err := s.Ports.Opener.OpenRequest(ctx, tx, attendanceports.OpenRequestInput{EmployeeID: emp.id, PunchID: punchID, Kind: attendanceports.RequestOutOfZoneReview}); err != nil {
			return contract.ResponseAttendancePunch{}, fmt.Errorf("attendance: open the zone review: %w", err)
		}
	}
	// BR19: the status and the anomalies of the day follow this write at once, not after the 15-minute job.
	if _, err := s.rebuildRecordIn(ctx, tx, recordID, now); err != nil {
		return contract.ResponseAttendancePunch{}, err
	}
	verb := "clock in"
	if !clockIn {
		verb = "clock out"
	}
	desc := fmt.Sprintf("Attendance %s: record %s, punch %s, occurrence %d, zone %s", verb, recordID, punchID, tgt.occurrenceNo, j.zoneResult)
	if err := s.activity.LogTxCompanies(ctx, tx, []string{emp.companyID}, activity.Create, desc); err != nil {
		return contract.ResponseAttendancePunch{}, err
	}
	return s.punchView(ctx, q, punchID, false)
}

// judge runs the zone check and raises the flags of BR32 to BR39. It records the device of the account. Nothing here refuses:
// the caller applies the Settings actions.
func (s *service) judge(ctx context.Context, tx pgx.Tx, emp employeeRow, in punchInput, tgt target, now, challengeIssued time.Time) (judgement, error) {
	q := store.New(tx)
	j := judgement{zoneResult: string(contract.AttendanceZoneResultNOTCHECKED)}
	raised := map[string]bool{}

	if tgt.workMode == string(plannedwork.WorkModeWFO) {
		rule, err := ResolveZoneRule(ctx, tx, tgt.locationID, emp.id, tgt.workDate)
		if err != nil {
			return j, err
		}
		switch rule.Kind {
		case ZoneRuleNoGeofence:
			return j, domainError(CodeNoGeofence, "Titik Absen lokasi kerja belum diatur. Hubungi HR")
		case ZoneRuleCheck:
			res := judgeZones(rule.Zones, in.lat, in.lng)
			j.zoneResult, j.versionID = string(res.Result), rule.VersionID
			d := int32(res.DistanceM) //nolint:gosec // a distance on Earth fits an int32
			j.distance = &d
			raised["OUT_OF_ZONE"] = res.Result == contract.AttendanceZoneResultOUTOFZONE
		}
	}
	raised["STALE_LOCATION"] = staleLocation(challengeIssued, in.positionAt, now)

	last, err := q.LastPunchPoint(ctx, emp.id)
	if err == nil {
		raised["IMPLAUSIBLE_TRAVEL"] = implausibleTravel(travelPoint{Lat: last.Latitude, Lng: last.Longitude, At: last.ServerAt.Time}, travelPoint{Lat: in.lat, Lng: in.lng, At: now})
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return j, fmt.Errorf("attendance: read the last punch: %w", err)
	}
	same, err := q.FindPhotoChecksumOwners(ctx, in.photo.sum[:])
	if err != nil {
		return j, fmt.Errorf("attendance: read the photo checksum: %w", err)
	}
	raised["DUPLICATE_PHOTO"] = same > 0

	hash := deviceHash(in.deviceID)
	ua := pgtype.Text{String: in.userAgent, Valid: in.userAgent != ""}
	id, err := q.InsertDeviceIfNew(ctx, store.InsertDeviceIfNewParams{AccountID: in.user.ID, DeviceHash: hash, UserAgent: ua})
	switch {
	case err == nil:
		raised["NEW_DEVICE"], j.deviceRow = true, id
	case errors.Is(err, pgx.ErrNoRows):
		if j.deviceRow, err = q.TouchDevice(ctx, store.TouchDeviceParams{UserAgent: ua, AccountID: in.user.ID, DeviceHash: hash}); err != nil {
			return j, fmt.Errorf("attendance: touch the device: %w", err)
		}
	default:
		return j, fmt.Errorf("attendance: record the device: %w", err)
	}
	accounts, err := q.CountAccountsOfDevice(ctx, hash)
	if err != nil {
		return j, fmt.Errorf("attendance: count the accounts of the device: %w", err)
	}
	raised["SHARED_DEVICE"] = accounts > 1
	raised["NON_MOBILE_AGENT"] = !isMobileAgent(in.userAgent)

	for _, f := range flagOrder {
		if raised[f] {
			j.flags = append(j.flags, f)
		}
	}
	return j, nil
}

// writeClockIn makes the record of the period if it is absent, locks it, closes the other open records, and sets the Clock In
// projection (flow.md → Locks steps 2 and 3).
// insertRecord makes the record of an occurrence with the snapshot of the planned work (BR5), unless it exists. No error
// means that the record exists after the call.
func insertRecord(ctx context.Context, q *store.Queries, employeeID string, tgt target) error {
	_, err := q.InsertRecordIfAbsent(ctx, store.InsertRecordIfAbsentParams{
		EmployeeID: employeeID, WorkDate: dateArg(tgt.workDate), OccurrenceNo: int32(tgt.occurrenceNo), //nolint:gosec // 1 to 3
		LocationID: tgt.locationID, WorkMode: store.AttendanceWorkMode(tgt.workMode), WfaAreaID: textOf(tgt.areaID), TimeZone: tgt.timeZone,
		PlannedStartAt: pgtype.Timestamptz{Time: tgt.window.Start, Valid: true}, PlannedEndAt: pgtype.Timestamptz{Time: tgt.window.End, Valid: true},
		LatestStartAt: tsOf(tgt.window.LatestStart), RequiredMinutes: int4Of(tgt.window.RequiredMinutes), PlannedBreakMinutes: int4Of(tgt.breakMinutes),
		AssignmentID: textOf(tgt.assignmentID), PatternVersionID: textOf(tgt.patternVersionID), RosterEntryID: textOf(tgt.rosterEntryID),
		OvertimeOrderID: textOf(tgt.orderID),
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("attendance: insert the record: %w", err)
	}
	return nil
}

func (s *service) writeClockIn(ctx context.Context, q *store.Queries, emp employeeRow, tgt target, cfg attendanceSettings, now time.Time) (string, error) {
	if err := insertRecord(ctx, q, emp.id, tgt); err != nil {
		return "", err
	}
	rec, err := q.GetRecordForUpdate(ctx, store.GetRecordForUpdateParams{EmployeeID: emp.id, WorkDate: dateArg(tgt.workDate), OccurrenceNo: int32(tgt.occurrenceNo)}) //nolint:gosec // 1 to 3
	if err != nil {
		return "", fmt.Errorf("attendance: lock the record: %w", err)
	}
	if rec.HasClockIn {
		records, err := q.ListRecordsOfDates(ctx, store.ListRecordsOfDatesParams{EmployeeID: emp.id, FromDate: dateArg(tgt.workDate), UntilDate: dateArg(tgt.workDate)})
		if err != nil {
			return "", fmt.Errorf("attendance: read the first Clock In: %w", err)
		}
		for _, r := range records {
			if r.ID == rec.ID && r.ClockInAt.Valid {
				return "", alreadyClockedIn(r.ClockInAt.Time, tgt.timeZone)
			}
		}
		return "", domainError(CodeAlreadyClockedIn, "Anda sudah absen masuk untuk periode ini")
	}
	if _, err := q.LockOpenRecords(ctx, emp.id); err != nil { // step 3
		return "", fmt.Errorf("attendance: lock the open records: %w", err)
	}
	if _, err := q.CloseOpenRecords(ctx, store.CloseOpenRecordsParams{EmployeeID: emp.id, KeepID: rec.ID}); err != nil {
		return "", fmt.Errorf("attendance: close the open records: %w", err)
	}
	window := plannedWindow{Start: rec.PlannedStartAt.Time, End: rec.PlannedEndAt.Time}
	if rec.LatestStartAt.Valid {
		t := rec.LatestStartAt.Time
		window.LatestStart = &t
	}
	late := int32(lateMinutes(window.referenceStart(), now, cfg.LateTolerance)) //nolint:gosec // minutes of a day
	if err := q.SetClockIn(ctx, store.SetClockInParams{EffectiveInAt: pgtype.Timestamptz{Time: now, Valid: true}, LateMinutes: late, ID: rec.ID}); err != nil {
		return "", fmt.Errorf("attendance: set the Clock In: %w", err)
	}
	return rec.ID, nil
}

// writeClockOut is the atomic update of flow.md → Locks step 4. Zero rows mean that the record closed meanwhile.
func (s *service) writeClockOut(ctx context.Context, q *store.Queries, tgt target, cfg attendanceSettings, now time.Time) error {
	early := int32(earlyLeaveMinutes(now, tgt.window.referenceEnd(tgt.effectiveIn), cfg.EarlyTolerance)) //nolint:gosec // minutes of a day
	n, err := q.SetClockOut(ctx, store.SetClockOutParams{EffectiveOutAt: pgtype.Timestamptz{Time: now, Valid: true}, EarlyLeaveMinutes: early, ID: tgt.recordID})
	if err != nil {
		return fmt.Errorf("attendance: set the Clock Out: %w", err)
	}
	if n == 0 {
		return domainError(CodeRecordClosed, "Absen masuk periode ini sudah ditutup. Ajukan koreksi")
	}
	return nil
}

func slicesContains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func textOf(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func derefInt32(p *int32) int32 {
	if p == nil {
		return 0
	}
	return *p
}

func tsOf(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func int4Of(n *int) pgtype.Int4 {
	if n == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*n), Valid: true} //nolint:gosec // minutes of a day
}
