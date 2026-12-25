package attendance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// Periodic job ids are fixed, so a restart keeps one schedule (J09).
const (
	statusRebuildJobID     = "attendance-status-rebuild"
	evidenceRetentionJobID = "attendance-evidence-retention"
	attemptsCleanupJobID   = "attendance-attempts-cleanup"
)

// ── args ─────────────────────────────────────────────────────────────────────

func activeStates() []rivertype.JobState {
	return []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning, rivertype.JobStateRetryable, rivertype.JobStateScheduled,
	}
}

// StatusRebuildArgs is the payload of the 15-minute status job. It has no field: one run at a time (J03).
type StatusRebuildArgs struct{}

// Kind is the job kind name (platform/jobs).
func (StatusRebuildArgs) Kind() string { return jobs.KindAttendanceStatusRebuild }

// InsertOpts: three attempts and one run at a time. A finished run does not block the next tick.
func (StatusRebuildArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: statusJobMaxAttempts, UniqueOpts: river.UniqueOpts{ByState: activeStates()}}
}

// EvidenceRetentionArgs is the payload of the daily retention job. RunDate makes the run unique for each day (J03).
type EvidenceRetentionArgs struct {
	RunDate string `json:"run_date"`
}

// Kind is the job kind name (platform/jobs).
func (EvidenceRetentionArgs) Kind() string { return jobs.KindAttendanceEvidenceRetention }

// InsertOpts: five attempts; after the last failure the worker notifies the holders of attendance:correct (BR25).
func (EvidenceRetentionArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: retentionJobMaxAttempts, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: activeStates()}}
}

// AttemptsCleanupArgs is the payload of the daily cleanup of refused-punch rows.
type AttemptsCleanupArgs struct {
	RunDate string `json:"run_date"`
}

// Kind is the job kind name (platform/jobs).
func (AttemptsCleanupArgs) Kind() string { return jobs.KindAttendanceAttemptsCleanup }

// InsertOpts: three attempts, one run for each day.
func (AttemptsCleanupArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: statusJobMaxAttempts, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: activeStates()}}
}

// ── status rebuild ───────────────────────────────────────────────────────────

// RebuildResult counts what one run of the status job did.
type RebuildResult struct {
	Created int // records made for a planned period with no punch
	Rebuilt int // records that the rebuild read
	Skipped int // records that another writer held (SKIP LOCKED)
	Failed  int // an employee or a record that stopped with an error; the next run tries again
}

// rebuildStatus is the job of BR19 and BR20. Step one makes a record for each planned period that began more than the grace
// ago and has none. Step two recomputes the status and the anomalies of every record of the last days. A rebuild equals the
// live write: both use the same rules (recomputeRecord, clockOutCutoff).
func (s *service) rebuildStatus(ctx context.Context) (RebuildResult, error) {
	var res RebuildResult
	now := s.now()
	today := civil(now, s.zone)
	from := today.AddDate(0, 0, -(rebuildLookbackDays - 1))

	after := ""
	for {
		ids, err := store.New(s.pool).ListActiveEmployeeIDs(ctx, store.ListActiveEmployeeIDsParams{After: after, Take: jobBatchSize})
		if err != nil {
			return res, fmt.Errorf("attendance: list the employees: %w", err)
		}
		for _, id := range ids {
			created, err := s.createDueRecords(ctx, id, from, today, now)
			res.Created += created
			if err != nil {
				res.Failed++
				s.log.WarnContext(ctx, "attendance status job: an employee failed", "employee_id", id, "error", err.Error())
			}
		}
		if len(ids) < jobBatchSize {
			break
		}
		after = ids[len(ids)-1]
	}

	records, err := store.New(s.pool).ListRecordsToRebuild(ctx, dateArg(from))
	if err != nil {
		return res, fmt.Errorf("attendance: list the records: %w", err)
	}
	// One transaction for each chunk of records: it locks the chunk, then reads the approved time off of the chunk in one batch
	// (delta-time-off.md §3, rule 1). A failed chunk counts as failed, and the next run tries it again.
	for start := 0; start < len(records); start += jobBatchSize {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		chunk := records[start:min(start+jobBatchSize, len(records))]
		ids := make([]string, len(chunk))
		for i, r := range chunk {
			ids[i] = r.ID
		}
		rebuilt, skipped, failed, err := s.rebuildChunk(ctx, ids, now)
		if err != nil {
			res.Failed += len(chunk)
			s.log.WarnContext(ctx, "attendance status job: a chunk of records failed", "records", len(chunk), "error", err.Error())
			continue
		}
		res.Rebuilt += rebuilt
		res.Skipped += skipped
		res.Failed += failed
	}
	return res, nil
}

// createDueRecords makes the records of the periods that began more than the grace ago for one employee.
func (s *service) createDueRecords(ctx context.Context, employeeID string, from, today, now time.Time) (int, error) {
	existing, err := store.New(s.pool).ListRecordsOfDates(ctx, store.ListRecordsOfDatesParams{EmployeeID: employeeID, FromDate: dateArg(from), UntilDate: dateArg(today)})
	if err != nil {
		return 0, fmt.Errorf("attendance: read the records: %w", err)
	}
	have := map[string]bool{}
	for _, r := range existing {
		have[fmt.Sprintf("%s|%d", r.WorkDate.Time.Format(time.DateOnly), r.OccurrenceNo)] = true
	}
	cfg, err := s.loadSettings(ctx, s.pool, employeeID, today)
	if err != nil {
		return 0, err
	}
	created := 0
	for day := from; !day.After(today); day = day.AddDate(0, 0, 1) {
		answer, err := s.Planned.ResolveWork(ctx, s.pool, employeeID, day)
		if err != nil {
			return created, fmt.Errorf("attendance: planned work of %s: %w", day.Format(time.DateOnly), err)
		}
		if answer.Status != plannedwork.StatusPlanned {
			continue
		}
		occ := answer.Occurrences
		if len(occ) == 0 {
			occ = []plannedwork.Answer{answer}
		}
		for _, o := range occ {
			if have[fmt.Sprintf("%s|%d", day.Format(time.DateOnly), o.OccurrenceNo)] || !now.After(o.StartsAt.Add(cfg.NotClockedInAfter)) {
				continue
			}
			err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
				if err := plannedwork.LockEmployeeShared(ctx, tx, employeeID); err != nil { // as a Clock In does (step 1)
					return err
				}
				_, err := s.ensureRecord(ctx, tx, employeeID, day, o.OccurrenceNo)
				return err
			})
			if err != nil {
				return created, err
			}
			created++
		}
	}
	return created, nil
}

// rebuildChunk recomputes a chunk of records in one transaction. It locks the records first, then reads the approved time off
// of the locked pairs in one batch, so a concurrent job cannot write a result from time off that it read before the lock
// (D03). skipped counts the records that another writer holds or that no longer exist. Each record runs in its own savepoint:
// a record that fails is rolled back alone and counted in failed, and the other records of the chunk keep their result
// (BR19). A failure of the lock or of the batch reads rolls back the chunk.
func (s *service) rebuildChunk(ctx context.Context, ids []string, now time.Time) (rebuilt, skipped, failed int, err error) {
	if len(ids) == 0 {
		return 0, 0, 0, nil
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		rebuilt, skipped, failed = 0, 0, 0
		recs, err := store.New(tx).LockRecordsForRebuild(ctx, ids)
		if err != nil {
			return fmt.Errorf("attendance: lock the records: %w", err)
		}
		pairs := make([]timeoffports.EmployeeDate, len(recs))
		for i, r := range recs {
			pairs[i] = pairOf(r.EmployeeID, r.WorkDate.Time)
		}
		claims, err := s.timeOffFor(ctx, tx, pairs)
		if err != nil {
			return err
		}
		// Once for each employee and date, before the loop. A planned work read that fails is held by its own savepoint: the
		// records of that pair count as failed below, and the other records of the chunk are judged (tobd-r3-r3-s0-F1).
		shapes, shapeFailed, err := s.dayShapes(ctx, tx, recs, claims)
		if err != nil {
			return err
		}
		for _, rec := range recs {
			if readErr := shapeFailed[pairOf(rec.EmployeeID, rec.WorkDate.Time)]; readErr != nil {
				failed++
				s.log.WarnContext(ctx, "attendance judgment: a record failed", "record_id", rec.ID, "error", readErr.Error())
				continue
			}
			sp, err := tx.Begin(ctx) // a savepoint
			if err != nil {
				return fmt.Errorf("attendance: savepoint of record %s: %w", rec.ID, err)
			}
			if err := s.judgeRecord(ctx, sp, rec, now, claims, shapes); err != nil {
				if rbErr := sp.Rollback(ctx); rbErr != nil {
					return fmt.Errorf("attendance: roll back record %s: %w", rec.ID, rbErr)
				}
				failed++
				s.log.WarnContext(ctx, "attendance judgment: a record failed", "record_id", rec.ID, "error", err.Error())
				continue
			}
			if err := sp.Commit(ctx); err != nil {
				return fmt.Errorf("attendance: release the savepoint of record %s: %w", rec.ID, err)
			}
			rebuilt++
		}
		skipped = len(ids) - len(recs)
		return nil
	})
	if err != nil {
		return 0, 0, 0, err
	}
	return rebuilt, skipped, failed, nil
}

// rebuildRecordIn recomputes one record inside the caller's transaction. A live write (a punch or a break) calls it inside
// the punch transaction, so the status and the anomalies of the day follow the change at once (BR19, QA Q4). A failure rolls
// back the whole write. The transaction already holds the record row lock; Postgres never makes a transaction wait for or
// skip its own row lock, so the SKIP LOCKED read finds the record. The record reads its own date after the lock.
func (s *service) rebuildRecordIn(ctx context.Context, tx pgx.Tx, id string, now time.Time) (skipped bool, err error) {
	recs, err := store.New(tx).LockRecordsForRebuild(ctx, []string{id})
	if err != nil {
		return false, fmt.Errorf("attendance: lock the record: %w", err)
	}
	if len(recs) == 0 {
		return true, nil
	}
	return false, s.judgeRecord(ctx, tx, recs[0], now, nil, nil)
}

// dayShape is the planned duration of each period of one date, by occurrence number.
type dayShape map[int32]time.Duration

// dayShapes builds the shape of each date whose claims cut a half. A period that has a record uses the stored window, which is
// the snapshot of the first punch: a later roster change must not move the half (BR5, data.md). A period with no record yet
// takes its length from the planned work, read once for each employee and date. The records of the date are read in one
// statement for the whole batch. A date with no half cut is not in the map.
//
// Each planned work read runs in its own savepoint (tobd-r3-r3-s0-F1). A pair whose read fails is rolled back alone and
// returned in failed with its error, and it is not in the shapes. The caller counts only the records of that pair as failed;
// the other pairs of the chunk keep their result (BR19). Only a failure of the batch read or of a savepoint call is an error.
func (s *service) dayShapes(ctx context.Context, tx pgx.Tx, recs []store.LockRecordsForRebuildRow, claims map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim) (shapes map[timeoffports.EmployeeDate]dayShape, failed map[timeoffports.EmployeeDate]error, err error) {
	out := map[timeoffports.EmployeeDate]dayShape{}
	failed = map[timeoffports.EmployeeDate]error{}
	var ids []string
	var dates []pgtype.Date
	var cutPairs []timeoffports.EmployeeDate
	for _, r := range recs {
		pair := pairOf(r.EmployeeID, r.WorkDate.Time)
		if _, done := out[pair]; done || !combineClaims(claims[pair]).cuts() {
			continue
		}
		out[pair] = dayShape{}
		cutPairs = append(cutPairs, pair)
		ids = append(ids, pair.EmployeeID)
		dates = append(dates, pgtype.Date{Time: pair.Date, Valid: true})
	}
	if len(cutPairs) == 0 {
		return out, failed, nil
	}
	for _, pair := range cutPairs { // the reader fills the periods that have no record yet
		answer, readErr, err := s.resolveInSavepoint(ctx, tx, pair)
		if err != nil {
			return nil, nil, err
		}
		if readErr != nil {
			failed[pair] = readErr
			delete(out, pair)
			continue
		}
		if answer.Status != plannedwork.StatusPlanned {
			continue
		}
		occ := answer.Occurrences
		if len(occ) == 0 {
			occ = []plannedwork.Answer{answer}
		}
		for _, o := range occ {
			if d := o.EndsAt.Sub(o.StartsAt); d > 0 {
				out[pair][int32(o.OccurrenceNo)] = d //nolint:gosec // 1 to 3 (BR62)
			}
		}
	}
	periods, err := store.New(tx).ListPeriodsOfPairs(ctx, store.ListPeriodsOfPairsParams{EmployeeIds: ids, WorkDates: dates})
	if err != nil {
		return nil, nil, fmt.Errorf("attendance: list the periods of the dates: %w", err)
	}
	for _, p := range periods { // the snapshot wins over the reader
		shape, ok := out[pairOf(p.EmployeeID, p.WorkDate.Time)]
		if !ok { // the pair failed its planned work read
			continue
		}
		if d := p.PlannedEndAt.Time.Sub(p.PlannedStartAt.Time); d > 0 {
			shape[p.OccurrenceNo] = d
		}
	}
	return out, failed, nil
}

// resolveInSavepoint reads the planned work of one pair inside a savepoint. readErr is the failure of the reader: the savepoint
// is rolled back and the transaction stays usable. err is a failure of the savepoint itself, which ends the chunk.
func (s *service) resolveInSavepoint(ctx context.Context, tx pgx.Tx, pair timeoffports.EmployeeDate) (answer plannedwork.Answer, readErr, err error) {
	sp, err := tx.Begin(ctx) // a savepoint
	if err != nil {
		return answer, nil, fmt.Errorf("attendance: savepoint of the planned work of %s: %w", pair.Date.Format(time.DateOnly), err)
	}
	answer, readErr = s.Planned.ResolveWork(ctx, sp, pair.EmployeeID, pair.Date)
	if readErr != nil {
		if rbErr := sp.Rollback(ctx); rbErr != nil {
			return answer, nil, fmt.Errorf("attendance: roll back the planned work read of %s: %w", pair.Date.Format(time.DateOnly), rbErr)
		}
		return answer, fmt.Errorf("attendance: planned work of %s: %w", pair.Date.Format(time.DateOnly), readErr), nil
	}
	if err := sp.Commit(ctx); err != nil {
		return answer, nil, fmt.Errorf("attendance: release the savepoint of the planned work of %s: %w", pair.Date.Format(time.DateOnly), err)
	}
	return answer, nil, nil
}

// shares gives the planned duration of the periods before the occurrence, and of all periods of the date. A half day is half of
// that total, so a split shift is cut across its periods (delta-time-off.md §3). A shape without the occurrence gives the own
// window of the record.
func (d dayShape) shares(occurrence int32, own time.Duration) (before, total time.Duration) {
	if _, ok := d[occurrence]; !ok {
		return 0, own
	}
	for no, length := range d {
		total += length
		if no < occurrence {
			before += length
		}
	}
	return before, total
}

// judgeRecord is the judgment of one record that the transaction has locked. claims is the time off that the caller read after
// the lock. A nil map means that the record reads its own date inside the transaction (a live write).
//
// Time off (delta-time-off.md §3): an excused day gets EXCUSED and raises only PUNCH_ON_EXCUSED_DAY for a punch. An excused
// half cuts the planned window, so the due times, the late minutes, and the early-leave minutes follow the other half.
func (s *service) judgeRecord(ctx context.Context, tx pgx.Tx, rec store.LockRecordsForRebuildRow, now time.Time, claims map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim, shapes map[timeoffports.EmployeeDate]dayShape) error {
	q := store.New(tx)
	id := rec.ID
	cfg, err := s.loadSettings(ctx, tx, rec.EmployeeID, rec.WorkDate.Time)
	if err != nil {
		return err
	}
	window := plannedWindow{Start: rec.PlannedStartAt.Time, End: rec.PlannedEndAt.Time, LatestStart: tsPtr(rec.LatestStartAt)}
	if rec.RequiredMinutes.Valid {
		n := int(rec.RequiredMinutes.Int32)
		window.RequiredMinutes = &n
	}
	pair := pairOf(rec.EmployeeID, rec.WorkDate.Time)
	if claims == nil {
		if claims, err = s.timeOffFor(ctx, tx, []timeoffports.EmployeeDate{pair}); err != nil {
			return err
		}
	}
	effect := combineClaims(claims[pair])
	if effect.cuts() {
		if shapes == nil { // a live write: the one record builds its own shape
			var shapeFailed map[timeoffports.EmployeeDate]error
			if shapes, shapeFailed, err = s.dayShapes(ctx, tx, []store.LockRecordsForRebuildRow{rec}, claims); err != nil {
				return err
			}
			if readErr := shapeFailed[pair]; readErr != nil {
				return readErr
			}
		}
		before, total := shapes[pair].shares(rec.OccurrenceNo, window.End.Sub(window.Start))
		window = window.cutShare(effect, before, total)
		if !window.Start.Before(window.End) { // the excused half covers the whole period of this record
			effect = dayEffect{Excused: true}
		}
	}

	// The minutes always count from the window that holds now, so a leave that is cancelled gives the full window back.
	in, out := tsPtr(rec.EffectiveInAt), tsPtr(rec.EffectiveOutAt)
	closed := rec.CloseReason.Valid
	late, early := 0, 0
	if in != nil && !effect.Excused {
		late = lateMinutes(window.referenceStart(), *in, cfg.LateTolerance)
	}
	if in != nil && out != nil && !effect.Excused {
		early = earlyLeaveMinutes(*out, window.referenceEnd(*in), cfg.EarlyTolerance)
	}

	status := "PLANNED"
	wanted := map[string]time.Time{}
	switch {
	case effect.Excused:
		status = string(store.AttendanceDailyStatusEXCUSED)
		if in != nil {
			wanted["PUNCH_ON_EXCUSED_DAY"] = *in
		}
	case in == nil:
		if due := window.Start.Add(cfg.NotClockedInAfter); now.After(due) {
			status, wanted["NOT_CLOCKED_IN"] = "NOT_CLOCKED_IN", due
		}
	case out != nil:
		status = "COMPLETE"
	default:
		status = "IN_PROGRESS"
		cutoff, err := clockOutCutoffFor(ctx, s.Planned, tx, rec.EmployeeID, window, cfg.cutoff())
		if err != nil {
			return err
		}
		if closed || !clockOutOpen(now, cutoff) {
			status = "MISSING_CLOCK_OUT"
			if !closed {
				wanted["MISSING_CLOCK_OUT"] = cutoff
			} else {
				wanted["MISSING_CLOCK_OUT"] = now
			}
		}
		if due := window.End.Add(openPastEndAfter); now.After(due) {
			wanted["OPEN_PAST_END"] = due
		}
	}
	if in != nil && late > 0 && !effect.Excused {
		wanted["LATE"] = *in
	}
	if out != nil && early > 0 && !effect.Excused {
		wanted["EARLY_LEAVE"] = *out
	}
	if !effect.Excused { // an excused day raises no break anomaly (delta-time-off.md §3)
		if int(rec.BreakMinutes) > allowanceOf(rec.PlannedBreakMinutes, cfg.BreakFallback) {
			wanted["BREAK_OVER"] = now
		}
		if rec.HasOpenBreak && (out != nil || closed || status == "MISSING_CLOCK_OUT") {
			wanted["BREAK_OPEN"] = now
		}
	}
	if rec.OutOfZone && in != nil {
		wanted["OUT_OF_ZONE"] = *in
	}

	if err := q.SetRecordStatus(ctx, store.SetRecordStatusParams{Status: store.AttendanceDailyStatus(status), ID: id}); err != nil {
		return fmt.Errorf("attendance: set the status: %w", err)
	}
	if err := q.SetRecordLateEarly(ctx, store.SetRecordLateEarlyParams{LateMinutes: int32(late), EarlyLeaveMinutes: int32(early), ID: id}); err != nil { //nolint:gosec // minutes of a day
		return fmt.Errorf("attendance: set the late and early-leave minutes: %w", err)
	}
	var unwanted []string
	for _, kind := range []string{"NOT_CLOCKED_IN", "MISSING_CLOCK_OUT", "OPEN_PAST_END", "LATE", "EARLY_LEAVE", "BREAK_OVER", "BREAK_OPEN", "PUNCH_ON_EXCUSED_DAY"} {
		if since, ok := wanted[kind]; ok {
			if err := q.InsertAnomalyIfAbsent(ctx, store.InsertAnomalyIfAbsentParams{RecordID: id, Kind: store.AttendanceAnomalyKind(kind), Since: pgtype.Timestamptz{Time: since, Valid: true}}); err != nil {
				return fmt.Errorf("attendance: set the anomaly: %w", err)
			}
		} else {
			unwanted = append(unwanted, kind)
		}
	}
	if since, ok := wanted["OUT_OF_ZONE"]; ok { // closed only by a request, so it is never resolved here
		if err := q.InsertAnomalyIfAbsent(ctx, store.InsertAnomalyIfAbsentParams{RecordID: id, Kind: store.AttendanceAnomalyKindOUTOFZONE, Since: pgtype.Timestamptz{Time: since, Valid: true}}); err != nil {
			return fmt.Errorf("attendance: set the anomaly: %w", err)
		}
	}
	if err := q.ResolveAnomalies(ctx, store.ResolveAnomaliesParams{RecordID: id, Kinds: unwanted}); err != nil {
		return fmt.Errorf("attendance: resolve the anomalies: %w", err)
	}
	return nil
}

// ── evidence retention ───────────────────────────────────────────────────────

// RetentionResult counts what one run of the retention job did.
type RetentionResult struct {
	Punches int // punches whose selfie object and GPS were deleted
	Kept    int // punches kept because an open request names them
	Failed  int // an object that could not be deleted; the row stays and the next run tries again
}

// retainEvidence deletes the selfie object and the GPS row of the punches whose work date is more than the retention
// months ago (BR25, BR47), unless an open request names the punch (BR42). The times, the flags, and the corrections stay.
// The object goes first: when its delete fails the row stays, so the next run finds it again.
func (s *service) retainEvidence(ctx context.Context) (RetentionResult, error) {
	var res RetentionResult
	now := s.now()
	today := civil(now, s.zone)
	cfg, err := s.loadSettings(ctx, s.pool, "", today)
	if err != nil {
		return res, err
	}
	before := today.AddDate(0, -cfg.RetentionMonths, 0)

	after := ""
	for {
		var batch int
		err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
			q := store.New(tx)
			rows, err := q.ListEvidenceDue(ctx, store.ListEvidenceDueParams{Before: dateArg(before), After: after, Take: jobBatchSize})
			if err != nil {
				return fmt.Errorf("attendance: list the evidence due: %w", err)
			}
			batch = len(rows)
			if batch == 0 {
				return nil
			}
			ids := make([]string, batch)
			for i, r := range rows {
				ids[i] = r.PunchID
			}
			after = ids[batch-1]
			openRequests, err := s.Ports.OpenRequests.OpenRequestPunchIDs(ctx, tx, ids)
			if err != nil {
				return fmt.Errorf("attendance: read the open requests: %w", err)
			}
			for _, r := range rows {
				if openRequests[r.PunchID] {
					res.Kept++
					continue
				}
				if err := s.storage.Delete(ctx, r.SelfieKey); err != nil {
					res.Failed++
					s.log.WarnContext(ctx, "attendance retention: an object was not deleted", "punch_id", r.PunchID, "error", err.Error())
					continue
				}
				if err := q.DeleteEvidenceRow(ctx, r.PunchID); err != nil {
					return fmt.Errorf("attendance: delete the evidence row: %w", err)
				}
				if err := q.MarkEvidenceRemoved(ctx, store.MarkEvidenceRemovedParams{RemovedAt: pgtype.Timestamptz{Time: now, Valid: true}, ID: r.PunchID}); err != nil {
					return fmt.Errorf("attendance: mark the evidence removed: %w", err)
				}
				res.Punches++
			}
			return nil
		})
		if err != nil {
			return res, err
		}
		if batch < jobBatchSize {
			break
		}
	}
	if res.Punches > 0 {
		desc := fmt.Sprintf("Attendance evidence retention: %d punches (work date before %s), %d kept for an open request", res.Punches, before.Format(time.DateOnly), res.Kept)
		if err := s.activity.LogAsTx(ctx, s.pool, jobActorEmail, "", activity.Delete, desc); err != nil {
			return res, err
		}
	}
	if res.Failed > 0 {
		return res, fmt.Errorf("attendance: %d selfie objects were not deleted", res.Failed)
	}
	return res, nil
}

// notifyRetentionFailure tells the holders of attendance:correct that the retention job failed on its last attempt (BR25).
func (s *service) notifyRetentionFailure(ctx context.Context) error {
	holders, err := store.New(s.pool).ListAccountsWithPermission(ctx, rbac.AttendanceCorrect)
	if err != nil {
		return fmt.Errorf("attendance: read the holders: %w", err)
	}
	if len(holders) == 0 {
		return nil
	}
	return notify.Insert(ctx, s.pool, holders, "Penghapusan bukti absen gagal",
		"Pekerjaan harian penghapusan foto dan lokasi absen gagal setelah beberapa percobaan. Bukti lama masih tersimpan. Hubungi administrator.", "/attendance/records")
}

// ── attempts cleanup ─────────────────────────────────────────────────────────

// cleanupAttempts deletes the refused-punch rows older than attemptRetention (BR41).
func (s *service) cleanupAttempts(ctx context.Context) (int, error) {
	n, err := store.New(s.pool).DeleteAttemptsOlderThan(ctx, pgtype.Timestamptz{Time: s.now().Add(-attemptRetention), Valid: true})
	if err != nil {
		return 0, fmt.Errorf("attendance: delete the old attempts: %w", err)
	}
	return int(n), nil
}

// ── workers ──────────────────────────────────────────────────────────────────

// StatusRebuildWorker runs the periodic status job.
type StatusRebuildWorker struct {
	river.WorkerDefaults[StatusRebuildArgs]
	svc *service
}

// Work rebuilds the status. A failed record is counted and tried again by the next run.
func (w *StatusRebuildWorker) Work(ctx context.Context, _ *river.Job[StatusRebuildArgs]) error {
	res, err := w.svc.rebuildStatus(ctx)
	if err != nil {
		return err
	}
	if recErr := river.RecordOutput(ctx, res); recErr != nil {
		w.svc.log.WarnContext(ctx, "attendance status job: record output", "error", recErr.Error())
	}
	return nil
}

// EvidenceRetentionWorker runs the daily retention job.
type EvidenceRetentionWorker struct {
	river.WorkerDefaults[EvidenceRetentionArgs]
	svc *service
}

// Work deletes the due evidence. After the last failed attempt it notifies the holders of attendance:correct (BR25).
func (w *EvidenceRetentionWorker) Work(ctx context.Context, job *river.Job[EvidenceRetentionArgs]) error {
	res, err := w.svc.retainEvidence(ctx)
	if err != nil {
		if job.Attempt >= job.MaxAttempts {
			if nerr := w.svc.notifyRetentionFailure(ctx); nerr != nil {
				w.svc.log.ErrorContext(ctx, "attendance retention: the failure notice failed", "error", nerr.Error())
			}
		}
		return err
	}
	if recErr := river.RecordOutput(ctx, res); recErr != nil {
		w.svc.log.WarnContext(ctx, "attendance retention: record output", "error", recErr.Error())
	}
	return nil
}

// AttemptsCleanupWorker runs the daily cleanup of attempts.
type AttemptsCleanupWorker struct {
	river.WorkerDefaults[AttemptsCleanupArgs]
	svc *service
}

// Work deletes the old attempts.
func (w *AttemptsCleanupWorker) Work(ctx context.Context, _ *river.Job[AttemptsCleanupArgs]) error {
	n, err := w.svc.cleanupAttempts(ctx)
	if err != nil {
		return err
	}
	if recErr := river.RecordOutput(ctx, map[string]int{"deleted": n}); recErr != nil {
		w.svc.log.WarnContext(ctx, "attendance attempts cleanup: record output", "error", recErr.Error())
	}
	return nil
}

// RegisterJobs adds the four workers of this module to workers and returns its periodic jobs (J01 to J03, J09). cmd/worker
// passes the result to jobs.NewWorkerClient. The retention job needs the object storage in d.
func RegisterJobs(workers *river.Workers, d deps.Deps, services Services) ([]*river.PeriodicJob, error) {
	if err := services.validate(); err != nil {
		return nil, err
	}
	if d.Storage == nil {
		return nil, errors.New("attendance: the object storage is missing for the retention job")
	}
	svc := newService(d, services)
	for _, w := range []struct {
		name   string
		worker func() error
	}{
		{"status rebuild", func() error { return river.AddWorkerSafely(workers, &StatusRebuildWorker{svc: svc}) }},
		{"evidence retention", func() error { return river.AddWorkerSafely(workers, &EvidenceRetentionWorker{svc: svc}) }},
		{"attempts cleanup", func() error { return river.AddWorkerSafely(workers, &AttemptsCleanupWorker{svc: svc}) }},
		{"rejudge", func() error { return river.AddWorkerSafely(workers, &RejudgeWorker{svc: svc}) }},
	} {
		if err := w.worker(); err != nil {
			return nil, fmt.Errorf("attendance: register the %s worker: %w", w.name, err)
		}
	}
	runDate := func() string { return d.Now().In(svc.zone).Format(time.DateOnly) }
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(statusJobEvery),
			func() (river.JobArgs, *river.InsertOpts) { return StatusRebuildArgs{}, nil }, &river.PeriodicJobOpts{ID: statusRebuildJobID}),
		river.NewPeriodicJob(river.PeriodicInterval(dailyJobEvery),
			func() (river.JobArgs, *river.InsertOpts) { return EvidenceRetentionArgs{RunDate: runDate()}, nil }, &river.PeriodicJobOpts{ID: evidenceRetentionJobID}),
		river.NewPeriodicJob(river.PeriodicInterval(dailyJobEvery),
			func() (river.JobArgs, *river.InsertOpts) { return AttemptsCleanupArgs{RunDate: runDate()}, nil }, &river.PeriodicJobOpts{ID: attemptsCleanupJobID}),
	}, nil
}
