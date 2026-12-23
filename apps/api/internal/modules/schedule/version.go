package schedule

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

type substituteTimes struct{ start, end pgtype.Time }

func substitutePair(b body) (substituteTimes, error) {
	start, err := pgTime(b.SubstituteStart)
	if err != nil {
		return substituteTimes{}, err
	}
	end, err := pgTime(b.SubstituteEnd)
	return substituteTimes{start, end}, err
}

// patternOf reads the pattern of a version write and answers 404 outside the company access list (BR21).
func (s *Service) patternOf(ctx context.Context, q *store.Queries, patternID string, userCompanyAllowed func(string) bool) (store.GetPatternRow, error) {
	row, err := q.GetPattern(ctx, patternID)
	if isNoRows(err) || (err == nil && !userCompanyAllowed(row.CompanyID)) {
		return store.GetPatternRow{}, notFoundPattern()
	}
	if err != nil {
		return store.GetPatternRow{}, fmt.Errorf("read pattern: %w", err)
	}
	return row, nil
}

// AddVersion adds a version that starts on a date that has not begun and closes the open version at that date
// (BR2). It answers the id of the new version. A retry with the same key and body answers the same id.
func (s *Service) AddVersion(ctx context.Context, patternID string, in contract.RequestScheduleVersionCreate) (string, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return "", err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return "", err
	}
	pattern, err := s.patternOf(ctx, store.New(s.pool), patternID, scope.Allows)
	if err != nil {
		return "", err
	}
	patternType := contract.SchedulePatternType(pattern.PatternType)
	b := bodyOf(in.Days, in.Shifts, in.SubstituteStart, in.SubstituteEnd, in.CycleWeeks, in.CycleAnchor)
	if err := validateBody(patternType, b); err != nil {
		return "", err
	}
	sub, err := substitutePair(b)
	if err != nil {
		return "", err
	}
	from := dayOf(in.ValidFrom.Time)
	req, err := newRequest(user.ID, in.IdempotencyKey, "version.create:"+patternID, struct {
		From string
		Body body
	}{from.Format(time.DateOnly), b})
	if err != nil {
		return "", err
	}

	var versionID string
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if versionID, err = req.begin(ctx, q, resultTypeVersion); err != nil || versionID != "" {
			return err
		}
		if err := s.requireUnbegun(ctx, q, pattern.CompanyID, from); err != nil {
			return err
		}
		live, err := q.ListLiveVersions(ctx, patternID)
		if err != nil {
			return fmt.Errorf("list live versions: %w", err)
		}
		if n := len(live); n > 0 {
			last := live[n-1]
			if !from.After(last.ValidFrom.Time) {
				return invalid("valid_from", "Tanggal mulai harus setelah awal versi sebelumnya")
			}
			if !last.ValidTo.Valid || last.ValidTo.Time.After(from) {
				if err := q.SetVersionEnd(ctx, store.SetVersionEndParams{ID: last.ID, ValidTo: pgDate(from)}); err != nil {
					return fmt.Errorf("close previous version: %w", err)
				}
			}
		}
		versionID, err = q.InsertVersion(ctx, store.InsertVersionParams{
			PatternID: patternID, PatternType: store.SchedulePatternType(patternType), ValidFrom: pgDate(from),
			SubstituteStart: sub.start, SubstituteEnd: sub.end, CycleWeeks: int16(b.CycleWeeks), CycleAnchor: pgAnchor(b.CycleAnchor), //nolint:gosec // cycle weeks is 1 to 4 (spec and validation)
		})
		if err != nil {
			return fmt.Errorf("insert version: %w", err)
		}
		if err := writeBody(ctx, q, versionID, patternType, b); err != nil {
			return err
		}
		if err := req.finish(ctx, q, resultTypeVersion, versionID); err != nil {
			return fmt.Errorf("store request: %w", err)
		}
		return s.activity.LogTx(ctx, tx, activity.Create, `Pola kerja "`+pattern.Name+`": versi baru mulai `+from.Format(time.DateOnly))
	})
	return versionID, err
}

// UpdateVersion edits an unbegun version in place by a full replace (BR2, BR38, AC74). A begun version answers 422
// VERSION_BEGUN. A used shift answers 422 SHIFT_IN_USE. A new start date has not begun, lies after the start of the
// previous live version and before the start of the next one; the end of the previous version moves with it.
func (s *Service) UpdateVersion(ctx context.Context, patternID, versionID string, in contract.RequestScheduleVersionUpdate) error {
	user, err := requestUser(ctx)
	if err != nil {
		return err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return err
	}
	pattern, err := s.patternOf(ctx, store.New(s.pool), patternID, scope.Allows)
	if err != nil {
		return err
	}
	patternType := contract.SchedulePatternType(pattern.PatternType)
	b := bodyOf(in.Days, in.Shifts, in.SubstituteStart, in.SubstituteEnd, in.CycleWeeks, in.CycleAnchor)
	if err := validateBody(patternType, b); err != nil {
		return err
	}
	sub, err := substitutePair(b)
	if err != nil {
		return err
	}
	from := dayOf(in.ValidFrom.Time)

	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if touchesShift(patternType) {
			// Lock step 2 (data.md → Locks): the company lock, before the version row and the shifts are read.
			if err := q.TakeCompanyEntriesLock(ctx, pattern.CompanyID); err != nil {
				return fmt.Errorf("take company lock: %w", err)
			}
		}
		v, err := q.LockVersion(ctx, store.LockVersionParams{ID: versionID, PatternID: patternID})
		if isNoRows(err) {
			return httpx.NotFound("Versi pola tidak ditemukan", "")
		}
		if err != nil {
			return fmt.Errorf("lock version: %w", err)
		}
		today, err := s.latestToday(ctx, q, pattern.CompanyID)
		if err != nil {
			return err
		}
		if v.CancelledAt.Valid || !v.ValidFrom.Time.After(today) {
			return versionBegun()
		}
		if int(v.RowVersion) != in.RowVersion {
			return httpx.Conflict("Versi telah berubah; muat ulang halaman", codeStaleVersion, nil)
		}
		if !from.After(today) {
			return unprocessable("Tanggal mulai harus setelah hari ini", codeStartBegun, []issue{{Field: "valid_from", Message: "Tanggal mulai sudah berjalan"}})
		}
		prev, err := s.neighbour(ctx, q, patternID, v.ID, v.ValidFrom.Time, from)
		if err != nil {
			return err
		}
		before, err := q.ListShifts(ctx, v.ID)
		if err != nil {
			return fmt.Errorf("list shifts: %w", err)
		}
		if err := s.applyVersionEdit(ctx, q, v, prev, from, sub, patternType, b); err != nil {
			return err
		}
		return s.activity.LogTx(ctx, tx, activity.Update, versionEditLine(pattern.Name, v, from, b, before))
	})
}

func versionBegun() *httpx.AppError {
	return unprocessable("Versi sudah berjalan dan tidak dapat diubah atau dibatalkan", codeVersionBegun, nil)
}

// neighbour finds the previous live version of the edited one (the nearest that starts before it) and checks that the
// new start date lies after the start of the previous version and before the start of the next one (BR2).
func (s *Service) neighbour(ctx context.Context, q *store.Queries, patternID, versionID string, oldFrom, newFrom time.Time) (*store.ListLiveVersionsRow, error) {
	live, err := q.ListLiveVersions(ctx, patternID)
	if err != nil {
		return nil, fmt.Errorf("list live versions: %w", err)
	}
	var prev *store.ListLiveVersionsRow
	for i := range live {
		v := live[i]
		switch {
		case v.ID == versionID:
		case v.ValidFrom.Time.Before(oldFrom):
			prev = &live[i]
		case !newFrom.Before(v.ValidFrom.Time):
			return nil, invalid("valid_from", "Tanggal mulai harus sebelum awal versi berikutnya")
		}
	}
	if prev != nil && !newFrom.After(prev.ValidFrom.Time) {
		return nil, invalid("valid_from", "Tanggal mulai harus setelah awal versi sebelumnya")
	}
	return prev, nil
}

func (s *Service) applyVersionEdit(ctx context.Context, q *store.Queries, v store.LockVersionRow, prev *store.ListLiveVersionsRow,
	from time.Time, sub substituteTimes, patternType contract.SchedulePatternType, b body) error {
	moveEnd := func() error {
		if prev == nil {
			return nil
		}
		return q.SetVersionEnd(ctx, store.SetVersionEndParams{ID: prev.ID, ValidTo: pgDate(from)})
	}
	setStart := func() error {
		_, err := q.UpdateVersionBody(ctx, store.UpdateVersionBodyParams{
			ID: v.ID, ValidFrom: pgDate(from), SubstituteStart: sub.start, SubstituteEnd: sub.end,
			CycleWeeks: int16(b.CycleWeeks), CycleAnchor: pgAnchor(b.CycleAnchor), //nolint:gosec // cycle weeks is 1 to 4 (spec and validation)
		})
		return err
	}
	// The FK of the days is ON UPDATE RESTRICT (00024): the days go first, so a change of cycle_weeks can update the
	// version row. The caller runs in one transaction; the days are written again below.
	if patternType != contract.SchedulePatternTypeSHIFT {
		if err := q.DeleteDays(ctx, v.ID); err != nil {
			return fmt.Errorf("delete days: %w", err)
		}
	}
	// The exclusion constraint forbids an overlap at any moment: shrink the previous version before an earlier start,
	// and move the start before the previous version grows for a later start.
	steps := []func() error{moveEnd, setStart}
	if from.After(v.ValidFrom.Time) {
		steps = []func() error{setStart, moveEnd}
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return fmt.Errorf("move version dates: %w", err)
		}
	}
	if patternType == contract.SchedulePatternTypeSHIFT {
		return replaceShifts(ctx, q, v.ID, b.Shifts)
	}
	return writeBody(ctx, q, v.ID, patternType, b)
}

// cycleText writes a cycle for the activity log: the weeks and the anchor Monday, or one week with no anchor.
func cycleText(weeks int, anchor pgtype.Date) string {
	if !anchor.Valid {
		return fmt.Sprintf("%d minggu", weeks)
	}
	return fmt.Sprintf("%d minggu dari %s", weeks, anchor.Time.Format(time.DateOnly))
}

// versionEditLine is the one activity line of an edit, with the values before and after (BR2).
func versionEditLine(name string, v store.LockVersionRow, from time.Time, b body, before []store.ListShiftsRow) string {
	oldCodes := make([]string, 0, len(before))
	for _, s := range before {
		oldCodes = append(oldCodes, s.Code)
	}
	newCodes := make([]string, 0, len(b.Shifts))
	for _, s := range b.Shifts {
		newCodes = append(newCodes, s.Code)
	}
	return fmt.Sprintf(`Pola kerja "%s": versi diubah, mulai %s -> %s; hari pengganti %s-%s -> %s-%s; shift [%s] -> [%s]; siklus %s -> %s`,
		name, v.ValidFrom.Time.Format(time.DateOnly), from.Format(time.DateOnly),
		v.SubstituteStart, v.SubstituteEnd, deref(b.SubstituteStart), deref(b.SubstituteEnd),
		strings.Join(oldCodes, ","), strings.Join(newCodes, ","),
		cycleText(int(v.CycleWeeks), v.CycleAnchor), cycleText(b.CycleWeeks, pgAnchor(b.CycleAnchor)))
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// CancelVersion cancels a version that has not begun, with a reason (BR2, AC54, AC55). The previous live version
// that ended at its start is open-ended again.
func (s *Service) CancelVersion(ctx context.Context, patternID, versionID, reason string) error {
	user, err := requestUser(ctx)
	if err != nil {
		return err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return err
	}
	pattern, err := s.patternOf(ctx, store.New(s.pool), patternID, scope.Allows)
	if err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || len(reason) > maxCancelReasonLength {
		return invalid("reason", "Alasan pembatalan harus 1 sampai 500 karakter")
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		// Lock step 2 (data.md → Locks): the company lock, before the version row is read.
		if err := q.TakeCompanyEntriesLock(ctx, pattern.CompanyID); err != nil {
			return fmt.Errorf("take company lock: %w", err)
		}
		v, err := q.LockVersion(ctx, store.LockVersionParams{ID: versionID, PatternID: patternID})
		if isNoRows(err) {
			return httpx.NotFound("Versi pola tidak ditemukan", "")
		}
		if err != nil {
			return fmt.Errorf("lock version: %w", err)
		}
		today, err := s.latestToday(ctx, q, pattern.CompanyID)
		if err != nil {
			return err
		}
		if v.CancelledAt.Valid || !v.ValidFrom.Time.After(today) {
			return versionBegun()
		}
		live, err := q.ListLiveVersions(ctx, patternID)
		if err != nil {
			return fmt.Errorf("list live versions: %w", err)
		}
		if err := q.CancelVersion(ctx, store.CancelVersionParams{ID: versionID, Reason: reason, AccountID: user.ID}); err != nil {
			return fmt.Errorf("cancel version: %w", err)
		}
		for _, p := range live {
			if p.ValidTo.Valid && p.ValidTo.Time.Equal(v.ValidFrom.Time) {
				if err := q.SetVersionEnd(ctx, store.SetVersionEndParams{ID: p.ID, ValidTo: v.ValidTo}); err != nil {
					return fmt.Errorf("reopen previous version: %w", err)
				}
			}
		}
		return s.activity.LogTx(ctx, tx, activity.Update, `Pola kerja "`+pattern.Name+`": versi mulai `+v.ValidFrom.Time.Format(time.DateOnly)+` dibatalkan`)
	})
}
