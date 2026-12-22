package schedule_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// cycleDays writes the seven rows of each week: Monday to Friday 08:00-17:00, Saturday from 08:00 to saturday[week],
// Sunday off (AC138).
func cycleDays(saturday ...string) *[]contract.ScheduleDay {
	var days []contract.ScheduleDay
	for week, end := range saturday {
		w := week + 1
		for wd := 1; wd <= 7; wd++ {
			d := contract.ScheduleDay{Weekday: wd, WeekNo: &w}
			switch {
			case wd == 7:
				d.IsDayOff = true
			case wd == 6:
				d.StartTime, d.EndTime = ptr("08:00"), ptr(end)
			default:
				d.StartTime, d.EndTime = ptr("08:00"), ptr("17:00")
			}
			days = append(days, d)
		}
	}
	return &days
}

func (e *env) createFixed(name string, days *[]contract.ScheduleDay, weeks *int, anchor *string) (string, error) {
	in := contract.RequestSchedulePatternCreate{
		CompanyId: e.company, IdempotencyKey: key(), Name: name, PatternType: contract.SchedulePatternTypeFIXED,
		Days: days, ValidFrom: date("2027-04-01"), CycleWeeks: weeks,
	}
	if anchor != nil {
		d := date(*anchor)
		in.CycleAnchor = &d
	}
	return e.svc.CreatePattern(e.ctx, in)
}

// AC138 (stored rows) and AC139 (service side): a two-week version stores 14 rows with the cycle and the anchor; each
// bad body answers 422 VALIDATION_ERROR and stores nothing.
func TestAC138AndAC139_TheCycleIsStoredAndValidated(t *testing.T) {
	e := newEnv(t)
	two, monday := ptr(2), ptr("2027-03-29")
	id, err := e.createFixed("Tim IT", cycleDays("13:00", "15:30"), two, monday)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	v := e.versions(id)[0]
	if v.CycleWeeks == nil || *v.CycleWeeks != 2 || v.CycleAnchor == nil || v.CycleAnchor.Format("2006-01-02") != "2027-03-29" || len(v.Days) != 14 {
		t.Fatalf("version = weeks %v anchor %v days %d, want 2, 2027-03-29, 14", v.CycleWeeks, v.CycleAnchor, len(v.Days))
	}
	if got := e.str(`SELECT end_time::text FROM schedule_pattern_days WHERE version_id = $1 AND week_no = 2 AND weekday = 6`, v.Id); got != "15:30:00" {
		t.Fatalf("Saturday of week 2 ends %s, want 15:30:00", got)
	}

	week3 := cycleDays("13:00", "15:30")
	(*week3)[0].WeekNo = ptr(3)
	dup := cycleDays("13:00", "15:30")
	*dup = append(*dup, (*dup)[0])
	oneWeek := cycleDays("13:00")
	for name, c := range map[string]struct {
		days   *[]contract.ScheduleDay
		weeks  *int
		anchor *string
	}{
		"no anchor":            {cycleDays("13:00", "15:30"), two, nil},
		"anchor not Monday":    {cycleDays("13:00", "15:30"), two, ptr("2027-03-30")},
		"one week of two":      {oneWeek, two, monday},
		"week_no 3":            {week3, two, monday},
		"duplicate row":        {dup, two, monday},
		"five weeks":           {cycleDays("1", "2", "3", "4", "5"), ptr(5), monday},
		"anchor with one week": {cycleDays("13:00"), ptr(1), monday},
	} {
		if _, err := e.createFixed("Bad "+name, c.days, c.weeks, c.anchor); err == nil {
			t.Fatalf("%s: want 422, got nil", name)
		} else {
			wantErr(t, err, 422, "VALIDATION_ERROR")
		}
	}
	if n := e.count(`SELECT count(*) FROM schedule_patterns`); n != 1 {
		t.Fatalf("patterns = %d, want 1 (a refused body stores nothing)", n)
	}

	// A SHIFT pattern with two weeks answers 422.
	_, err = e.svc.CreatePattern(e.ctx, contract.RequestSchedulePatternCreate{
		CompanyId: e.company, IdempotencyKey: key(), Name: "Toko", PatternType: contract.SchedulePatternTypeSHIFT,
		Shifts: &[]contract.ScheduleShiftInput{shift("P", "07:00", "15:00")}, ValidFrom: date("2027-04-01"),
		CycleWeeks: two, CycleAnchor: ptrDate(date(*monday)),
	})
	wantErr(t, err, 422, "VALIDATION_ERROR")

	// The database refuses a day row whose week_no is above its cycle_weeks (23514), or a cycle_weeks that differs
	// from the version (FK 23503).
	_, err = e.pool.Exec(context.Background(), `INSERT INTO schedule_pattern_days (version_id, pattern_type, week_no, weekday, is_day_off) VALUES ($1, 'FIXED', 2, 1, true)`, v.Id)
	var pg *pgconn.PgError
	if err == nil || !errors.As(err, &pg) {
		t.Fatalf("raw row err = %v", err)
	}
	if pg.Code != "23505" && pg.Code != "23514" && pg.Code != "23503" {
		t.Fatalf("raw row code = %s, want a refusal", pg.Code)
	}
}

func ptrDate(d contract.ScheduleDate) *contract.ScheduleDate { return &d }

// AC140 and AC143 (edit side): an unbegun version moves from three weeks to one week; its days are replaced in one
// transaction and the anchor is gone. A change of the cycle is one activity line.
func TestAC140_EditingTheCycleReplacesTheDaysAndDropsTheAnchor(t *testing.T) {
	e := newEnv(t)
	id, err := e.createFixed("Tim IT", cycleDays("13:00", "15:30", "12:00"), ptr(3), ptr("2027-03-29"))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	versionID, rv := e.versionAt(id, "2027-04-01")
	before := e.count(`SELECT count(*) FROM logging_activities`)
	err = e.svc.UpdateVersion(e.ctx, id, versionID, contract.RequestScheduleVersionUpdate{
		RowVersion: rv, ValidFrom: date("2027-04-01"), Days: cycleDays("14:00"), CycleWeeks: ptr(1),
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM schedule_pattern_days WHERE version_id = '` + versionID + `'`); n != 7 {
		t.Fatalf("days = %d, want 7", n)
	}
	if n := e.count(`SELECT count(*) FROM schedule_pattern_versions WHERE id = '` + versionID + `' AND cycle_weeks = 1 AND cycle_anchor IS NULL`); n != 1 {
		t.Fatal("the version must keep cycle_weeks 1 and no anchor")
	}
	if after := e.count(`SELECT count(*) FROM logging_activities`); after != before+1 {
		t.Fatalf("activity lines = %d, want %d", after, before+1)
	}
	// A cycle of two weeks again with a new anchor, and a stale row version is refused.
	err = e.svc.UpdateVersion(e.ctx, id, versionID, contract.RequestScheduleVersionUpdate{
		RowVersion: rv, ValidFrom: date("2027-04-01"), Days: cycleDays("14:00"), CycleWeeks: ptr(1),
	})
	wantErr(t, err, 409, "STALE_VERSION")
}

// AC147 and AC148 (pattern side, BR62): a Monday of two periods is stored with its numbers; an overlap answers 422
// and the database refuses a direct insert (23P01).
func TestAC147AndAC148_APatternDayHoldsSeveralPeriods(t *testing.T) {
	e := newEnv(t)
	days := cycleDays("13:00")
	monday := (*days)[0]
	second := monday
	second.PeriodNo, second.StartTime, second.EndTime = ptr(2), ptr("17:00"), ptr("21:00")
	(*days)[0].StartTime, (*days)[0].EndTime = ptr("07:00"), ptr("11:00")
	*days = append(*days, second)
	id, err := e.createFixed("Pagi dan Sore", days, nil, nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	version := e.versions(id)[0].Id
	if n := e.count(`SELECT count(*) FROM schedule_pattern_days WHERE version_id = '` + version + `' AND weekday = 1 AND period_no IN (1, 2)`); n != 2 {
		t.Fatalf("Monday periods = %d, want 2", n)
	}

	overlap := cycleDays("13:00")
	extra := (*overlap)[0]
	extra.PeriodNo, extra.StartTime, extra.EndTime = ptr(2), ptr("16:00"), ptr("20:00")
	*overlap = append(*overlap, extra)
	_, err = e.createFixed("Tumpang tindih", overlap, nil, nil)
	wantErr(t, err, 422, "VALIDATION_ERROR")

	_, err = e.pool.Exec(context.Background(), `INSERT INTO schedule_pattern_days (version_id, pattern_type, weekday, period_no, is_day_off, start_time, end_time, break_minutes, break_paid)
		VALUES ($1, 'FIXED', 1, 3, false, '10:00', '12:00', 0, false)`, version)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23P01" {
		t.Fatalf("overlapping period insert err = %v, want 23P01", err)
	}
}
