package schedule

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
)

// body is the days or the shifts of a version, with its substitute hours (BR1, BR9).
type body struct {
	Days            []contract.ScheduleDay
	Shifts          []contract.ScheduleShiftInput
	SubstituteStart *string
	SubstituteEnd   *string
}

func bodyOf(days *[]contract.ScheduleDay, shifts *[]contract.ScheduleShiftInput, subStart, subEnd *string) body {
	b := body{SubstituteStart: subStart, SubstituteEnd: subEnd}
	if days != nil {
		b.Days = *days
	}
	if shifts != nil {
		b.Shifts = *shifts
	}
	return b
}

// validateBody checks the rules of BR1 and BR9 for the pattern type and answers 422 with the first problem.
func validateBody(patternType contract.SchedulePatternType, b body) error {
	if err := validateSubstitute(patternType, b); err != nil {
		return err
	}
	if patternType == contract.SchedulePatternTypeSHIFT {
		if len(b.Days) > 0 {
			return invalid("days", "Pola shift tidak memiliki jam per hari")
		}
		return validateShifts(b.Shifts)
	}
	if len(b.Shifts) > 0 {
		return invalid("shifts", "Hanya pola shift yang memiliki daftar shift")
	}
	if len(b.Days) != weekdaysInPattern {
		return invalid("days", "Pola harus memuat tujuh hari")
	}
	seen := map[int]bool{}
	for i, d := range b.Days {
		field := "days[" + strconv.Itoa(i) + "]"
		if d.Weekday < 1 || d.Weekday > weekdaysInPattern || seen[d.Weekday] {
			return invalid(field+".weekday", "Hari harus 1 sampai 7 dan tidak boleh ganda")
		}
		seen[d.Weekday] = true
		if err := validateDay(patternType, field, d); err != nil {
			return err
		}
	}
	return nil
}

func validateSubstitute(patternType contract.SchedulePatternType, b body) error {
	hasStart, hasEnd := b.SubstituteStart != nil, b.SubstituteEnd != nil
	if hasStart != hasEnd {
		return invalid("substitute_start", "Jam awal dan jam akhir hari pengganti harus diisi bersama")
	}
	if !hasStart {
		return nil
	}
	if patternType == contract.SchedulePatternTypeSHIFT {
		return invalid("substitute_start", "Pola shift tidak memiliki jam hari pengganti")
	}
	start, okStart := clockMinutes(*b.SubstituteStart)
	end, okEnd := clockMinutes(*b.SubstituteEnd)
	if !okStart || !okEnd || end <= start {
		return invalid("substitute_end", "Jam akhir hari pengganti harus setelah jam awal")
	}
	return nil
}

func validateDay(patternType contract.SchedulePatternType, field string, d contract.ScheduleDay) error {
	if d.BreakMinutes < 0 || d.BreakMinutes > minutesPerDay {
		return invalid(field+".break_minutes", "Istirahat harus 0 sampai 1440 menit")
	}
	times := []*string{d.StartTime, d.EndTime, d.EarliestStart, d.LatestStart, d.CoreStart, d.CoreEnd}
	if d.IsDayOff {
		for _, t := range times {
			if t != nil {
				return invalid(field, "Hari libur tidak memiliki jam")
			}
		}
		if d.MinWorkMinutes != nil || d.BreakMinutes != 0 || d.BreakPaid {
			return invalid(field, "Hari libur tidak memiliki istirahat atau durasi minimum")
		}
		return nil
	}
	if patternType == contract.SchedulePatternTypeFIXED {
		start, end, ok := twoTimes(d.StartTime, d.EndTime)
		if !ok || d.EarliestStart != nil || d.LatestStart != nil || d.CoreStart != nil || d.CoreEnd != nil || d.MinWorkMinutes != nil {
			return invalid(field, "Hari kerja tetap memuat jam mulai dan jam selesai saja")
		}
		if end <= start {
			return invalid(field+".end_time", "Jam selesai harus setelah jam mulai")
		}
		return nil
	}
	earliest, latest, ok := twoTimes(d.EarliestStart, d.LatestStart)
	coreStart, coreEnd, okCore := twoTimes(d.CoreStart, d.CoreEnd)
	if !ok || !okCore || d.MinWorkMinutes == nil || d.StartTime != nil || d.EndTime != nil {
		return invalid(field, "Hari kerja fleksibel memuat rentang mulai, jam inti, dan durasi minimum")
	}
	if latest < earliest {
		return invalid(field+".latest_start", "Mulai paling akhir tidak boleh sebelum mulai paling awal")
	}
	if coreEnd <= coreStart {
		return invalid(field+".core_end", "Jam inti selesai harus setelah jam inti mulai")
	}
	if *d.MinWorkMinutes < 1 || *d.MinWorkMinutes > minutesPerDay {
		return invalid(field+".min_work_minutes", "Durasi minimum harus 1 sampai 1440 menit")
	}
	return nil
}

// twoTimes parses two local times that must both be set and valid.
func twoTimes(a, b *string) (int, int, bool) {
	if a == nil || b == nil {
		return 0, 0, false
	}
	first, okA := clockMinutes(*a)
	second, okB := clockMinutes(*b)
	return first, second, okA && okB
}

func validateShifts(shifts []contract.ScheduleShiftInput) error {
	if len(shifts) == 0 {
		return invalid("shifts", "Pola shift memuat paling sedikit satu shift")
	}
	seen := map[string]bool{}
	for i, s := range shifts {
		field := "shifts[" + strconv.Itoa(i) + "]"
		code := strings.TrimSpace(s.Code)
		switch {
		case code == "" || len(code) > maxShiftCodeLength || code != s.Code:
			return invalid(field+".code", "Kode shift harus 1 sampai 20 karakter tanpa spasi di tepi")
		case seen[code]:
			return invalid(field+".code", "Kode shift tidak boleh ganda dalam satu versi")
		case strings.TrimSpace(s.Name) == "" || len(s.Name) > maxShiftNameLength:
			return invalid(field+".name", "Nama shift harus 1 sampai 100 karakter")
		case s.BreakMinutes < 0 || s.BreakMinutes > minutesPerDay:
			return invalid(field+".break_minutes", "Istirahat harus 0 sampai 1440 menit")
		}
		seen[code] = true
		start, end, ok := twoTimes(&s.StartTime, &s.EndTime)
		if !ok {
			return invalid(field, "Jam shift harus berformat HH:MM")
		}
		if s.EndsNextDay && end >= start || !s.EndsNextDay && end <= start {
			return invalid(field+".end_time", "Jam selesai harus setelah jam mulai, atau shift berakhir di hari berikutnya dan selesai sebelum jam mulai")
		}
	}
	return nil
}

// writeBody writes the days of a FIXED or FLEXIBLE version, or the shifts of a new SHIFT version.
func writeBody(ctx context.Context, q *store.Queries, versionID string, patternType contract.SchedulePatternType, b body) error {
	if patternType != contract.SchedulePatternTypeSHIFT {
		for _, d := range b.Days {
			args, err := dayArgs(versionID, patternType, d)
			if err != nil {
				return err
			}
			if err := q.InsertDay(ctx, args); err != nil {
				return fmt.Errorf("insert day %d: %w", d.Weekday, err)
			}
		}
		return nil
	}
	for _, s := range b.Shifts {
		if err := insertShift(ctx, q, versionID, s); err != nil {
			return err
		}
	}
	return nil
}

func dayArgs(versionID string, patternType contract.SchedulePatternType, d contract.ScheduleDay) (store.InsertDayParams, error) {
	args := store.InsertDayParams{
		VersionID: versionID, PatternType: store.SchedulePatternType(patternType), Weekday: int16(d.Weekday), IsDayOff: d.IsDayOff,
		BreakMinutes: int32(d.BreakMinutes), BreakPaid: d.BreakPaid,
	}
	var err error
	for _, f := range []struct {
		src *string
		dst *pgtype.Time
	}{
		{d.StartTime, &args.StartTime}, {d.EndTime, &args.EndTime},
		{d.EarliestStart, &args.EarliestStart}, {d.LatestStart, &args.LatestStart},
		{d.CoreStart, &args.CoreStart}, {d.CoreEnd, &args.CoreEnd},
	} {
		if *f.dst, err = pgTime(f.src); err != nil {
			return args, err
		}
	}
	if d.MinWorkMinutes != nil {
		args.MinWorkMinutes.Int32, args.MinWorkMinutes.Valid = int32(*d.MinWorkMinutes), true
	}
	return args, nil
}

func insertShift(ctx context.Context, q *store.Queries, versionID string, s contract.ScheduleShiftInput) error {
	start, err := pgTime(&s.StartTime)
	if err != nil {
		return err
	}
	end, err := pgTime(&s.EndTime)
	if err != nil {
		return err
	}
	if err := q.InsertShift(ctx, store.InsertShiftParams{
		VersionID: versionID, Code: s.Code, Name: s.Name, StartTime: start, EndTime: end, EndsNextDay: s.EndsNextDay,
		BreakMinutes: int32(s.BreakMinutes), BreakPaid: s.BreakPaid,
	}); err != nil {
		return fmt.Errorf("insert shift %s: %w", s.Code, err)
	}
	return nil
}

// replaceShifts edits the shift list of an unbegun SHIFT version in place (BR2, BR38). A stored shift is matched by
// its code. A used shift (a roster entry in any state refers to it) never changes its code, hours, or break and is
// never removed: that answers 422 SHIFT_IN_USE. The caller holds the company entries lock (data.md → Locks), so no
// entry save slips in between this check and the change (AC82).
func replaceShifts(ctx context.Context, q *store.Queries, versionID string, want []contract.ScheduleShiftInput) error {
	stored, err := q.ListShifts(ctx, versionID)
	if err != nil {
		return fmt.Errorf("list shifts: %w", err)
	}
	byCode := map[string]contract.ScheduleShiftInput{}
	for _, s := range want {
		byCode[s.Code] = s
	}
	kept := map[string]bool{}
	for _, old := range stored {
		next, stays := byCode[old.Code]
		switch {
		case old.Used && (!stays || shiftChanged(old, next)):
			return unprocessable("Shift sudah dipakai dan tidak dapat diubah atau dihapus", codeShiftInUse, []issue{{Field: "shifts", Message: old.Code}})
		case !stays:
			if err := q.DeleteShift(ctx, old.ID); err != nil {
				return fmt.Errorf("delete shift %s: %w", old.Code, err)
			}
		case old.Name != next.Name || shiftChanged(old, next):
			if shiftChanged(old, next) {
				// An unused shift changes its hours: replace the row (the code is the match key).
				if err := q.DeleteShift(ctx, old.ID); err != nil {
					return fmt.Errorf("replace shift %s: %w", old.Code, err)
				}
				continue
			}
			if err := q.UpdateShiftName(ctx, store.UpdateShiftNameParams{ID: old.ID, Name: next.Name}); err != nil {
				return fmt.Errorf("rename shift %s: %w", old.Code, err)
			}
			kept[old.Code] = true
		default:
			kept[old.Code] = true
		}
	}
	for _, s := range want {
		if !kept[s.Code] {
			if err := insertShift(ctx, q, versionID, s); err != nil {
				return err
			}
		}
	}
	return nil
}

func shiftChanged(old store.ListShiftsRow, next contract.ScheduleShiftInput) bool {
	return old.StartTime != next.StartTime || old.EndTime != next.EndTime || old.EndsNextDay != next.EndsNextDay ||
		int(old.BreakMinutes) != next.BreakMinutes || old.BreakPaid != next.BreakPaid
}

// touchesShift reports whether an edit of the shift list could change a used shift or remove one: any SHIFT edit.
func touchesShift(patternType contract.SchedulePatternType) bool {
	return patternType == contract.SchedulePatternTypeSHIFT
}
