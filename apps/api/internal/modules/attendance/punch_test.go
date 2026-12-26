package attendance_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

func overtimeOrder(start, end time.Time) attendanceports.OvertimeOrder {
	return attendanceports.OvertimeOrder{StartsAt: start.UTC(), EndsAt: end.UTC()}
}

// S01 (A13): the self-service routes answer 401 with no token. An account with no employee gets 403, never a record.
func TestSelfServiceRoutesNeedAnEmployeeAccount(t *testing.T) {
	e := newEnv(t)
	for _, path := range []string{"/me/challenges", "/me/clock-in", "/me/clock-out"} {
		wantStatus(t, e.do(http.MethodPost, apiBase+path, "", nil), http.StatusUnauthorized, "")
	}
	dbtest.SeedAccount(t, e.pool, "acc-noemp", "ACTIVE", "role")
	tok := e.tokenOf("acc-noemp")
	wantStatus(t, e.do(http.MethodPost, apiBase+"/me/challenges", tok, nil), http.StatusForbidden, "")
	w := worker{acc: "acc-noemp", token: tok}
	o := e.newPunch(w)
	o.challenge = strings.Repeat("a", 32)
	wantStatus(t, e.clockIn(o), http.StatusForbidden, "")
	if e.punchCount() != 0 {
		t.Fatal("an account with no employee stored a punch")
	}
}

// BR36: a challenge is bound to the account and lives 120 seconds. Two challenges can be open at once (two parallel punches).
func TestChallengeIsRandomAndBoundToTheAccount(t *testing.T) {
	e := newEnv(t)
	w := e.worker()
	a, b := e.challenge(w.token), e.challenge(w.token)
	if a == b || len(a) < 16 {
		t.Fatalf("challenges = %q, %q: want two distinct values of 16 characters or more", a, b)
	}
	if n := len(e.challengeKeys()); n != 2 {
		t.Fatalf("stored challenges = %d, want 2", n)
	}
	for _, key := range e.challengeKeys() {
		if ttl := e.redis.TTL(context.Background(), key).Val(); ttl <= 0 || ttl > 120*time.Second {
			t.Fatalf("ttl of %s = %v, want at most 120 s", key, ttl)
		}
		if !strings.Contains(key, w.acc) {
			t.Fatalf("key %s is not bound to the account", key)
		}
	}
}

// AC1, BR3: the window opens at the planned start minus 180 minutes, at the second.
func TestClockInWindowAC1(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	e.setNow(local(t, "2027-01-05 05:59:59"))
	rec := e.clockIn(withNote(e.newPunch(w)))
	wantStatus(t, rec, http.StatusUnprocessableEntity, "OUTSIDE_WINDOW")
	if e.punchCount() != 0 || e.storage.count() != 0 {
		t.Fatal("a refused punch stored data")
	}
	e.setNow(local(t, "2027-01-05 06:00:00"))
	res := e.mustIn(withNote(e.newPunch(w)))
	if res.Kind != "CLOCK_IN" || res.OccurrenceNo != 1 {
		t.Fatalf("result = %+v", res)
	}
}

// withNote adds a valid note: the first punch of an account carries NEW_DEVICE and needs one (BR48).
func withNote(o *punchOpts) *punchOpts { o.note = "Catatan absen pertama saya"; return o }

// AC2, AC46, BR1: a day off, no planned work, and an end of employment give 422 and no record.
func TestClockInWithoutPlannedWorkAC2AndAC46(t *testing.T) {
	e := newEnv(t)
	w := e.worker()
	e.setNow(local(t, "2027-01-05 09:00:00"))
	day := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)

	e.planned.answers[workDay] = plannedwork.Answer{WorkDate: day, Status: plannedwork.StatusDayOff, TimeZone: "Asia/Jakarta"}
	wantStatus(t, e.clockIn(e.newPunch(w)), http.StatusUnprocessableEntity, "DAY_OFF")
	delete(e.planned.answers, workDay)
	wantStatus(t, e.clockIn(e.newPunch(w)), http.StatusUnprocessableEntity, "NO_PLANNED_WORK")
	e.planned.answers[workDay] = plannedwork.Answer{WorkDate: day, Status: plannedwork.StatusNoScheduleMatch, Reason: plannedwork.ReasonOutsideEmployment}
	wantStatus(t, e.clockIn(e.newPunch(w)), http.StatusUnprocessableEntity, "OUTSIDE_EMPLOYMENT")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_records`); n != 0 {
		t.Fatalf("records = %d, want 0", n)
	}
}

// AC3, AC63, BR2: the stored time is the server time. The device zone and the position time change nothing. A body with a
// `time` field is refused (BR46, AC45, AC6: an unknown field is a 422).
func TestServerTimeIsTheOnlyTimeAC3AndAC63(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	e.setNow(local(t, "2027-01-05 09:12:00")) // 02:12:00Z
	o := withNote(e.newPunch(w))
	o.tz = time.FixedZone("JST", 9*3600) // the device reports 11:12 in Tokyo
	res := e.mustIn(o)
	if res.ServerAt != "2027-01-05T02:12:00.000Z" && res.ServerAt != "2027-01-05T02:12:00Z" {
		t.Fatalf("server_at = %s, want 02:12:00Z", res.ServerAt)
	}
	if res.LocalTime == nil || *res.LocalTime != "09:12" || res.LateMinutes != 12 {
		t.Fatalf("result = %+v, want local 09:12 and 12 late minutes", res)
	}
	if d := queryString(t, e.pool, `SELECT work_date::text FROM attendance_records WHERE id = $1`, res.RecordID); d != workDay {
		t.Fatalf("work date = %s, want %s", d, workDay)
	}
}

func TestUnknownFieldsAreRefusedAC6AC45AC59(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	for name, extra := range map[string]map[string]string{
		"time": {"time": "08:00"}, "employee_id": {"employee_id": unknownID}, "inside_zone": {"inside_zone": "true"},
		"zone_result": {"zone_result": "IN_ZONE"}, "flags": {"flags": "OUT_OF_ZONE"}, "period": {"occurrence_no": "2"},
	} {
		o := withNote(e.newPunch(w))
		o.extra = extra
		rec := e.clockIn(o)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: status = %d, want 422; body %s", name, rec.Code, rec.Body.String())
		}
	}
	if e.punchCount() != 0 || e.storage.count() != 0 {
		t.Fatal("a refused request stored data")
	}
}

// AC4, S11: the same key and payload returns the first result with 200. Another key answers 409 and names the first time.
// The same key with another payload answers 409 IDEMPOTENCY_CONFLICT.
func TestClockInIdempotencyAC4(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	o := withNote(e.newPunch(w))
	o.challenge = e.challenge(w.token)
	first := e.mustIn(o)

	replay := *o // the same key, the same challenge, the same photo, the same fields
	rec := e.clockIn(&replay)
	wantStatus(t, rec, http.StatusOK, "")
	var again punchResult
	data(t, rec, &again)
	if !again.Replayed || again.PunchID != first.PunchID || again.RecordID != first.RecordID {
		t.Fatalf("replay = %+v, first = %+v", again, first)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_records`); n != 1 {
		t.Fatalf("records = %d, want 1", n)
	}

	other := withNote(e.newPunch(w)) // a new key
	rec = e.clockIn(other)
	wantStatus(t, rec, http.StatusConflict, "ALREADY_CLOCKED_IN")
	if !strings.Contains(rec.Body.String(), "09:00") {
		t.Fatalf("the 409 must name the first time: %s", rec.Body.String())
	}

	changed := *o
	changed.lat = insideLat + 0.0001 // another payload under the same key
	changed.challenge = e.challenge(w.token)
	wantStatus(t, e.clockIn(&changed), http.StatusConflict, "IDEMPOTENCY_CONFLICT")
	if e.punchCount() != 1 || e.storage.count() != 1 {
		t.Fatalf("punches = %d, objects = %d, want 1 and 1", e.punchCount(), e.storage.count())
	}
}

// AC5, AB2, D03: 20 parallel Clock In requests with 20 keys give one 201, nineteen 409, and one record.
func TestParallelClockInGivesOnePunchAC5(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	const n = 20
	opts := make([]*punchOpts, n)
	for i := range opts {
		opts[i] = withNote(e.newPunch(w))
		opts[i].challenge = e.challenge(w.token)
	}
	codes := make(chan int, n)
	var wg sync.WaitGroup
	for _, o := range opts {
		wg.Add(1)
		go func() { defer wg.Done(); codes <- e.clockIn(o).Code }()
	}
	wg.Wait()
	close(codes)
	created, conflict := 0, 0
	for c := range codes {
		switch c {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			conflict++
		default:
			t.Fatalf("unexpected status %d", c)
		}
	}
	if created != 1 || conflict != n-1 {
		t.Fatalf("created = %d, conflict = %d, want 1 and %d", created, conflict, n-1)
	}
	if e.punchCount() != 1 || queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_records`) != 1 {
		t.Fatalf("punches = %d, want 1", e.punchCount())
	}
	if e.storage.count() != 1 {
		t.Fatalf("selfie objects = %d, want 1: a refused punch stores no selfie", e.storage.count())
	}
}

// AC6, BR5, BR47: the punch keeps the server time, the accuracy, the checksum, the ids of the planned work, the work mode,
// the zone result, and the geofence version. The selfie key is random and holds no employee id.
func TestStoredPunchHoldsTheEvidenceAC6(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	o := withNote(e.newPunch(w))
	res := e.mustIn(o)
	key := queryString(t, e.pool, `SELECT selfie_key FROM attendance_punch_evidence WHERE punch_id = $1`, res.PunchID)
	stored := e.storage.objects[key]
	sum := sha256.Sum256(stored) // the checksum is of the stored pixels (T12b)
	row := struct{ sum, mode, zone, pv, version, ip string }{}
	err := e.pool.QueryRow(context.Background(), `SELECT encode(p.photo_sha256, 'hex'), r.work_mode::text, p.zone_result::text, coalesce(p.pattern_version_id, ''),
		coalesce(p.geofence_version_id, ''), coalesce(p.user_agent, '') FROM attendance_punches p JOIN attendance_records r ON r.id = p.record_id WHERE p.id = $1`, res.PunchID).
		Scan(&row.sum, &row.mode, &row.zone, &row.pv, &row.version, &row.ip)
	if err != nil {
		t.Fatal(err)
	}
	if row.sum != hex.EncodeToString(sum[:]) || row.mode != "WFO" || row.zone != "IN_ZONE" || row.pv != "pv-1" || row.version == "" || row.ip != mobileAgent {
		t.Fatalf("row = %+v", row)
	}
	if acc := queryInt(t, e.pool, `SELECT accuracy_m::int FROM attendance_punches WHERE id = $1`, res.PunchID); acc != 10 {
		t.Fatalf("accuracy = %d", acc)
	}
	if strings.Contains(key, w.emp) || strings.Contains(key, w.acc) || len(key) < 20 {
		t.Fatalf("selfie key %q must be random and hold no employee id", key)
	}
	if len(stored) == 0 || bytes.Equal(stored, o.photo) {
		t.Fatal("the stored object must be the re-encoded selfie, not the upload")
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Attendance clock in%'`); n != 1 {
		t.Fatalf("activity lines = %d, want 1 (S02)", n)
	}
}

// AC7, AC53, BR6, BR40: 50 m passes, 51 m is refused and writes an attempt, no selfie, no punch. A bad file is refused.
func TestAccuracyAndPhotoRulesAC7(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	bad := withNote(e.newPunch(w))
	bad.accuracy = 51
	wantStatus(t, e.clockIn(bad), http.StatusUnprocessableEntity, "LOW_ACCURACY")
	if e.punchCount() != 0 || e.storage.count() != 0 || e.attemptCount("LOW_ACCURACY") != 1 {
		t.Fatalf("punches = %d, objects = %d, attempts = %d", e.punchCount(), e.storage.count(), e.attemptCount("LOW_ACCURACY"))
	}
	gif := withNote(e.newPunch(w))
	gif.photo = []byte("GIF89a not a jpeg")
	wantStatus(t, e.clockIn(gif), http.StatusUnprocessableEntity, "")
	script := withNote(e.newPunch(w))
	script.photo = []byte("<script>alert(1)</script>")
	wantStatus(t, e.clockIn(script), http.StatusUnprocessableEntity, "")
	big := withNote(e.newPunch(w))
	big.photo = jpeg(strings.Repeat("x", 2*1024*1024))
	wantStatus(t, e.clockIn(big), http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE")
	if e.storage.count() != 0 {
		t.Fatal("a refused photo was stored")
	}
	ok := withNote(e.newPunch(w))
	ok.accuracy = 50
	e.mustIn(ok)
}

// AC53: a low accuracy and an expired challenge stay refused when every flag action is FLAG.
func TestProtocolRefusalsIgnoreTheFlagActionsAC53(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	o := withNote(e.newPunch(w))
	o.challenge = e.challenge(w.token)
	e.setNow(local(t, "2027-01-05 09:02:01")) // 121 s after the challenge
	wantStatus(t, e.clockIn(o), http.StatusUnprocessableEntity, "CHALLENGE_INVALID")
	if e.attemptCount("CHALLENGE_INVALID") != 1 || e.punchCount() != 0 {
		t.Fatalf("attempts = %d, punches = %d", e.attemptCount("CHALLENGE_INVALID"), e.punchCount())
	}
}

// AC47, AB13: a challenge works until 120 seconds, only once, and only for its account.
func TestChallengeRulesAC47(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	other := e.worker()

	foreign := withNote(e.newPunch(w))
	foreign.challenge = e.challenge(other.token)
	wantStatus(t, e.clockIn(foreign), http.StatusUnprocessableEntity, "CHALLENGE_INVALID")

	o := withNote(e.newPunch(w))
	o.challenge = e.challenge(w.token) // issued 09:00:00
	e.setNow(local(t, "2027-01-05 09:01:59"))
	e.mustIn(o)

	again := withNote(e.newPunch(w))
	again.challenge = o.challenge // used already
	wantStatus(t, e.clockOut(again), http.StatusUnprocessableEntity, "CHALLENGE_INVALID")
}

// BR12, BR8, AC9, AC10, AC78: WFA has no zone check. GPS and selfie are stored, accuracy still counts, and no note is
// asked for. The area is a label.
// Review of the QA fixes: a missing mode is WFO (the zone rule refuses a far punch), WFA keeps no zone check, and a
// non-empty mode that attendance does not know is an error, never a silent WFO.
func TestWorkModeRulesOfTheQAFix(t *testing.T) {
	t.Run("missing mode is judged as WFO", func(t *testing.T) {
		e := newEnv(t)
		e.plan(workDay, "", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
		e.geofence(insideLat, insideLng, 100)
		e.setSetting("attendance.flag.action", refuse("OUT_OF_ZONE"))
		e.setNow(local(t, "2027-01-05 09:00:00"))
		far := withNote(e.newPunch(e.worker()))
		far.lat = insideLat + 0.36
		wantStatus(t, e.clockIn(far), http.StatusUnprocessableEntity, "SUSPICIOUS_PUNCH")
	})
	t.Run("WFA keeps no zone check", func(t *testing.T) {
		e := newEnv(t)
		e.plan(workDay, "WFA", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
		e.geofence(insideLat, insideLng, 100)
		e.setSetting("attendance.flag.action", refuse("OUT_OF_ZONE"))
		e.setNow(local(t, "2027-01-05 09:00:00"))
		far := withNote(e.newPunch(e.worker()))
		far.lat = insideLat + 0.36
		if res := e.mustIn(far); res.ZoneResult != "NOT_CHECKED" || res.WorkMode != "WFA" {
			t.Fatalf("result = %+v", res)
		}
	})
	t.Run("an unknown mode is an error", func(t *testing.T) {
		e := newEnv(t)
		e.plan(workDay, "WFH", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
		e.geofence(insideLat, insideLng, 100)
		e.setNow(local(t, "2027-01-05 09:00:00"))
		w := e.worker()
		wantStatus(t, e.clockIn(withNote(e.newPunch(w))), http.StatusInternalServerError, "INTERNAL_SERVER_ERROR")
		if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_records`); n != 0 {
			t.Fatalf("records = %d, want 0", n)
		}
		if _, err := e.svc().Today(context.Background(), w.acc); err == nil {
			t.Fatal("today answered with an unknown work mode")
		}
	})
}

// The tomorrow fallback of /me/today returns the read error of tomorrow and does not hide it.
func TestTodayFallbackPropagatesAReadError(t *testing.T) {
	e := newEnv(t)
	e.setSetting("attendance.clock_in.window_before_minutes", "180")
	e.plan("2027-01-06", "WFH", [2]string{"2027-01-06 00:30:00", "2027-01-06 08:30:00"})
	w := e.worker()
	e.setNow(local(t, "2027-01-05 22:00:00"))
	if _, err := e.svc().Today(context.Background(), w.acc); err == nil {
		t.Fatal("today hid the read error of tomorrow")
	}
}

// Every refusal after the target is known keeps the work date of the occurrence in its attempt row.
func TestEveryRefusalKeepsTheWorkDate(t *testing.T) {
	cases := []struct {
		name   string
		reason string
		make   func(e *env, w worker) *punchOpts
	}{
		{"low accuracy", "LOW_ACCURACY", func(e *env, w worker) *punchOpts { o := e.newPunch(w); o.accuracy = 51; return o }},
		{"challenge invalid", "CHALLENGE_INVALID", func(e *env, w worker) *punchOpts { o := e.newPunch(w); o.challenge = "no-such-challenge"; return o }},
		{"suspicious punch", "SUSPICIOUS_PUNCH", func(e *env, w worker) *punchOpts {
			e.setSetting("attendance.flag.action", refuse("OUT_OF_ZONE"))
			o := withNote(e.newPunch(w))
			o.lat = insideLat + 0.36
			return o
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
			e.geofence(insideLat, insideLng, 100)
			e.setNow(local(t, "2027-01-05 09:00:00"))
			e.clockIn(c.make(e, e.worker()))
			if got := queryString(t, e.pool, `SELECT COALESCE(work_date::text, 'null') FROM attendance_attempts WHERE reason::text = $1`, c.reason); got != workDay {
				t.Fatalf("attempt work date = %q, want %s", got, workDay)
			}
		})
	}
}

// A failure of the rebuild inside the punch transaction rolls back the punch, the record, the evidence row, and the
// object that was stored. The seam is the planned work reader: a Clock In reads the next planned start only in the rebuild.
func TestRebuildFailureRollsBackTheClockIn(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
	e.geofence(insideLat, insideLng, 100)
	e.setNow(local(t, "2027-01-05 09:00:00"))
	w := e.worker()
	e.planned.nextErr = errors.New("planned work reader is down")
	wantStatus(t, e.clockIn(withNote(e.newPunch(w))), http.StatusInternalServerError, "INTERNAL_SERVER_ERROR")
	for _, table := range []string{"attendance_records", "attendance_punches", "attendance_punch_evidence", "attendance_anomalies"} {
		if n := queryInt(t, e.pool, `SELECT count(*)::int FROM `+table); n != 0 {
			t.Fatalf("%s rows = %d, want 0 after the rollback", table, n)
		}
	}
	if n := e.storage.count(); n != 0 {
		t.Fatalf("stored selfies = %d, want 0 (the object of a failed punch is deleted)", n)
	}
	e.planned.nextErr = nil
	e.mustIn(withNote(e.newPunch(w))) // the employee can punch again
}

// QA Q4, BR19: each live write sets the anomalies of the day at once. The 15-minute job is not needed for them.
func TestLiveWritesSetTheAnomaliesAtOnceQ4(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
	e.geofence(insideLat, insideLng, 100)
	w := e.worker()
	ctx := context.Background()
	anomalies := func() string {
		return queryString(t, e.pool, `SELECT COALESCE(string_agg(kind::text, ',' ORDER BY kind::text), '') FROM attendance_anomalies WHERE resolved_at IS NULL`)
	}
	e.setNow(local(t, "2027-01-05 09:00:00"))
	far := withNote(e.newPunch(w))
	far.lat = insideLat + 0.36
	e.mustIn(far)
	if got := anomalies(); got != "OUT_OF_ZONE" {
		t.Fatalf("after a flagged Clock In: %q, want OUT_OF_ZONE", got)
	}
	e.setNow(local(t, "2027-01-05 12:00:00"))
	if _, _, err := e.svc().StartBreak(ctx, w.acc, e.key9()); err != nil {
		t.Fatal(err)
	}
	e.setNow(local(t, "2027-01-05 12:50:00")) // 50 minutes against an allowance of 45
	if _, _, err := e.svc().EndBreak(ctx, w.acc, e.key9()); err != nil {
		t.Fatal(err)
	}
	if got := anomalies(); got != "BREAK_OVER,OUT_OF_ZONE" {
		t.Fatalf("after a long break: %q, want BREAK_OVER,OUT_OF_ZONE", got)
	}
	e.setNow(local(t, "2027-01-05 16:00:00"))
	e.mustOut(withNote(e.newPunch(w)))
	if got := anomalies(); got != "BREAK_OVER,EARLY_LEAVE,OUT_OF_ZONE" {
		t.Fatalf("after an early Clock Out: %q, want BREAK_OVER,EARLY_LEAVE,OUT_OF_ZONE", got)
	}
}

// QA Q1, BR47: the reader may answer no work mode (an arrangement with no entry in schedule.work_mode.by_arrangement).
// Attendance treats it as WFO: the zone is checked, the record holds WFO, and no empty enum reaches the database.
func TestMissingWorkModeIsTreatedAsWFOQ1(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
	e.geofence(insideLat, insideLng, 100)
	e.setNow(local(t, "2027-01-05 09:00:00"))
	w := e.worker()
	in := e.mustIn(withNote(e.newPunch(w)))
	if in.WorkMode != "WFO" || in.ZoneResult != "IN_ZONE" {
		t.Fatalf("clock in = %+v, want WFO and IN_ZONE", in)
	}
	if got := queryString(t, e.pool, `SELECT work_mode::text FROM attendance_records WHERE id = $1`, in.RecordID); got != "WFO" {
		t.Fatalf("record work mode = %q", got)
	}
	e.setNow(local(t, "2027-01-05 17:30:00"))
	if out := e.mustOut(e.newPunch(w)); out.WorkMode != "WFO" {
		t.Fatalf("clock out = %+v", out)
	}
	today, err := e.svc().Today(context.Background(), w.acc)
	if err != nil || today.WorkMode == nil || *today.WorkMode != "WFO" {
		t.Fatalf("today = %+v, err = %v, want work mode WFO", today.WorkMode, err)
	}
}

func TestWorkFromAnywhereAC9AC10AC78(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFA", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
	a := e.planned.answers[workDay]
	a.WfaAreaID, a.Occurrences[0].WfaAreaID = "area-1", "area-1"
	e.planned.answers[workDay] = a
	e.setNow(local(t, "2027-01-05 09:00:00"))
	w := e.worker()

	far := withNote(e.newPunch(w))
	far.lat = insideLat + 0.36 // about 40 km away
	far.accuracy = 51
	wantStatus(t, e.clockIn(far), http.StatusUnprocessableEntity, "LOW_ACCURACY")

	far = withNote(e.newPunch(w))
	far.lat = insideLat + 0.36
	res := e.mustIn(far)
	if res.ZoneResult != "NOT_CHECKED" || res.WorkMode != "WFA" {
		t.Fatalf("result = %+v", res)
	}
	if fl := e.flagsOf(res.PunchID); strings.Contains(fl, "OUT_OF_ZONE") {
		t.Fatalf("flags = %q, want no OUT_OF_ZONE", fl)
	}
	if area := queryString(t, e.pool, `SELECT wfa_area_id FROM attendance_records WHERE id = $1`, res.RecordID); area != "area-1" {
		t.Fatalf("area = %q", area)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_punch_evidence`); n != 1 {
		t.Fatalf("evidence rows = %d, want 1: GPS and selfie are stored for WFA", n)
	}
}

// BR12, BR11, AC13: a WFO day needs a version or an active exception. An exception means no zone check.
func TestWorkFromOfficeNeedsAGeofenceOrAnException(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
	e.setNow(local(t, "2027-01-05 09:00:00"))
	w := e.worker()
	wantStatus(t, e.clockIn(withNote(e.newPunch(w))), http.StatusUnprocessableEntity, "NO_GEOFENCE")

	mustExec(t, e.pool, `INSERT INTO attendance_geofence_exceptions (employee_id, valid_from, valid_until, reason, created_by_account_id, updated_at)
		VALUES ($1, '2027-01-04', '2027-01-08', 'Kerja fleksibel dengan persetujuan', 'acc', now())`, w.emp)
	far := withNote(e.newPunch(w))
	far.lat = insideLat + 0.045 // 5 km away
	res := e.mustIn(far)
	if res.ZoneResult != "NOT_CHECKED" || strings.Contains(e.flagsOf(res.PunchID), "OUT_OF_ZONE") {
		t.Fatalf("result = %+v flags %q: an exception means no zone check", res, e.flagsOf(res.PunchID))
	}
}

// AC11, AC68, AC69, AC70, BR10, BR48: an out-of-zone punch needs a note. The first send stores nothing and keeps the
// challenge. The second send with a note stores the flag and opens one request.
func TestOutOfZoneNeedsANoteAC11AC68(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	o := e.newPunch(w)
	o.lat = insideLat + 0.009 // about 1 km
	o.challenge = e.challenge(w.token)
	rec := e.clockIn(o)
	wantStatus(t, rec, http.StatusUnprocessableEntity, "NOTE_REQUIRED")
	if e.punchCount() != 0 || e.storage.count() != 0 || len(e.challengeKeys()) != 1 || e.attemptCount("") != 0 {
		t.Fatalf("punches = %d, objects = %d, challenges = %d, attempts = %d: nothing may be stored and the challenge stays",
			e.punchCount(), e.storage.count(), len(e.challengeKeys()), e.attemptCount(""))
	}
	_, _, raw := errBody(rec)
	// Issue #134, AC68, AC70: the body names the zone result, as the only data, and no flag.
	if zone, present := noteRequiredZone(rec); !present || zone != "OUT_OF_ZONE" {
		t.Fatalf("the NOTE_REQUIRED details zone_result = %q (present %v), want OUT_OF_ZONE: %s", zone, present, raw)
	}
	for _, word := range []string{"flag", "NEW_DEVICE", "duplikat", "DUPLICATE", "SHARED", "STALE"} {
		if strings.Contains(strings.ToLower(raw), strings.ToLower(word)) {
			t.Fatalf("the NOTE_REQUIRED body names %q: %s", word, raw)
		}
	}

	o.note = "Rapat di luar kantor"
	res := e.mustIn(o)
	if res.ZoneResult != "OUT_OF_ZONE" || !strings.Contains(e.flagsOf(res.PunchID), "OUT_OF_ZONE") {
		t.Fatalf("result = %+v flags %q", res, e.flagsOf(res.PunchID))
	}
	if note := queryString(t, e.pool, `SELECT note FROM attendance_punches WHERE id = $1`, res.PunchID); note != o.note {
		t.Fatalf("note = %q", note)
	}
	if len(e.opener.calls) != 1 || e.opener.calls[0].Kind != "OUT_OF_ZONE_REVIEW" || e.opener.calls[0].PunchID != res.PunchID {
		t.Fatalf("requests = %+v, want one OUT_OF_ZONE_REVIEW for the punch", e.opener.calls)
	}
}

// Issue #134, AC70, ui.md "Status header": /me/today answers READY before a punch and the zone result of the last punch
// after it. The card names the result only, never a flag.
func TestTodayZoneStateFollowsTheLastPunch(t *testing.T) {
	zoneState := func(e *env, token string) string {
		t.Helper()
		rec := e.do(http.MethodGet, apiBase+"/me/today", token, nil)
		wantStatus(t, rec, http.StatusOK, "")
		var today contract.ResponseAttendanceToday
		data(t, rec, &today)
		if today.ZoneState == nil {
			return ""
		}
		return string(*today.ZoneState)
	}

	inside := newEnv(t)
	w := inside.office()
	if got := zoneState(inside, w.token); got != "READY" {
		t.Fatalf("zone state before a punch = %q, want READY", got)
	}
	inside.mustIn(withNote(inside.newPunch(w)))
	if got := zoneState(inside, w.token); got != "IN_ZONE" {
		t.Fatalf("zone state after an inside punch = %q, want IN_ZONE", got)
	}

	outside := newEnv(t)
	ow := outside.office()
	o := withNote(outside.newPunch(ow))
	o.lat = insideLat + 0.009 // about 1 km
	outside.mustIn(o)
	if got := zoneState(outside, ow.token); got != "OUT_OF_ZONE" {
		t.Fatalf("zone state after an outside punch = %q, want OUT_OF_ZONE", got)
	}
}

// Issue #134 finding s0-F1, AC20: the zone line of a date follows the local date of the punch time. A night shift Clock Out
// at 06:10 on 5 January has the work date 4 January, but it is the last punch of 5 January.
func TestTodayZoneStateOfANightShiftAC20(t *testing.T) {
	e := newEnv(t)
	e.plan("2027-01-04", "WFO", [2]string{"2027-01-04 22:00:00", "2027-01-05 06:00:00"})
	e.plan("2027-01-05", "WFO", [2]string{"2027-01-05 22:00:00", "2027-01-06 06:00:00"})
	e.geofence(insideLat, insideLng, 100)
	w := e.worker()
	zoneState := func() string {
		t.Helper()
		rec := e.do(http.MethodGet, apiBase+"/me/today", w.token, nil)
		wantStatus(t, rec, http.StatusOK, "")
		var today contract.ResponseAttendanceToday
		data(t, rec, &today)
		if today.ZoneState == nil {
			return ""
		}
		return string(*today.ZoneState)
	}

	e.setNow(local(t, "2027-01-04 22:03:00"))
	e.mustIn(withNote(e.newPunch(w))) // inside the zone
	if got := zoneState(); got != "IN_ZONE" {
		t.Fatalf("zone state of 4 January after the Clock In = %q, want IN_ZONE", got)
	}

	e.setNow(local(t, "2027-01-05 06:10:00"))
	out := withNote(e.newPunch(w))
	out.lat = insideLat + 0.009 // about 1 km
	e.mustOut(out)
	if got := zoneState(); got != "OUT_OF_ZONE" {
		t.Fatalf("zone state of 5 January after the night shift Clock Out = %q, want OUT_OF_ZONE", got)
	}
}

// AC69: the note is 10 to 500 characters, stored as text.
func TestNoteLengthAC69(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	for _, n := range []int{9, 501} {
		o := e.newPunch(w)
		o.note = strings.Repeat("x", n)
		wantStatus(t, e.clockIn(o), http.StatusUnprocessableEntity, "")
	}
	o := e.newPunch(w)
	o.note = "<script>alert(1)</script>" + strings.Repeat("x", 475) // 500 characters
	res := e.mustIn(o)
	if got := queryString(t, e.pool, `SELECT note FROM attendance_punches WHERE id = $1`, res.PunchID); got != o.note {
		t.Fatal("the note was changed")
	}
}

// AC36, BR26: the privacy gate is the real reader's answer.
func TestPrivacyGateAC36(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	e.privacy.compliant = false
	wantStatus(t, e.clockIn(withNote(e.newPunch(w))), http.StatusUnprocessableEntity, "PRIVACY_NOT_ACKNOWLEDGED")
	if e.punchCount() != 0 {
		t.Fatal("a refused punch was stored")
	}
	e.privacy.compliant = true
	e.mustIn(withNote(e.newPunch(w)))
}

// AC48, AB13: a position older than the challenge sets STALE_LOCATION, which needs a note under the first policy.
func TestStaleLocationFlagAC48(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	o := e.newPunch(w)
	o.challenge = e.challenge(w.token)
	e.setNow(local(t, "2027-01-05 09:00:20"))
	o.position = local(t, "2027-01-05 08:59:50") // older than the challenge
	rec := e.clockIn(o)
	wantStatus(t, rec, http.StatusUnprocessableEntity, "NOTE_REQUIRED")
	// AC70: a hidden flag gives no zone result, so the screen shows the generic note text.
	if zone, present := noteRequiredZone(rec); present {
		t.Fatalf("the NOTE_REQUIRED details of a STALE_LOCATION punch name a zone result %q: %s", zone, rec.Body.String())
	}
	o.note = "Lokasi lama terbaca"
	res := e.mustIn(o)
	if !strings.Contains(e.flagsOf(res.PunchID), "STALE_LOCATION") {
		t.Fatalf("flags = %q", e.flagsOf(res.PunchID))
	}
}

// AC49, BR37: the same photo on another account flags the later punch only. Both stay.
func TestDuplicatePhotoAC49AC70(t *testing.T) {
	e := newEnv(t)
	reffy := e.office()
	ragel := e.worker()
	shared := jpeg("one photo for two people")
	first := withNote(e.newPunch(reffy))
	first.photo = shared
	r1 := e.mustIn(first)
	second := e.newPunch(ragel)
	second.photo = shared
	second.note = "Foto yang sama"
	r2 := e.mustIn(second)
	if strings.Contains(e.flagsOf(r1.PunchID), "DUPLICATE_PHOTO") || !strings.Contains(e.flagsOf(r2.PunchID), "DUPLICATE_PHOTO") {
		t.Fatalf("flags = %q and %q", e.flagsOf(r1.PunchID), e.flagsOf(r2.PunchID))
	}
	if e.punchCount() != 2 {
		t.Fatalf("punches = %d, want 2", e.punchCount())
	}
}

// AC50, BR38: the first punch from a device is NEW_DEVICE. A device of two accounts is SHARED_DEVICE. The store holds a hash.
func TestDeviceFlagsAC50(t *testing.T) {
	e := newEnv(t)
	reffy := e.office()
	ragel := e.worker()
	const device = "shared-device-id-0000"
	in := withNote(e.newPunch(reffy))
	in.device = device
	r1 := e.mustIn(in)
	if !strings.Contains(e.flagsOf(r1.PunchID), "NEW_DEVICE") || strings.Contains(e.flagsOf(r1.PunchID), "SHARED_DEVICE") {
		t.Fatalf("first punch flags = %q", e.flagsOf(r1.PunchID))
	}
	e.setNow(local(t, "2027-01-05 12:00:00"))
	out := e.newPunch(reffy)
	out.device = device
	r2 := e.mustOut(out)
	if e.flagsOf(r2.PunchID) != "" {
		t.Fatalf("second punch flags = %q, want none", e.flagsOf(r2.PunchID))
	}
	rg := e.newPunch(ragel)
	rg.device = device
	rg.note = "Pakai ponsel yang sama"
	r3 := e.mustIn(rg)
	if f := e.flagsOf(r3.PunchID); !strings.Contains(f, "NEW_DEVICE") || !strings.Contains(f, "SHARED_DEVICE") {
		t.Fatalf("Ragel flags = %q", f)
	}
	sum := sha256.Sum256([]byte(device))
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_devices WHERE encode(device_hash, 'hex') = $1`, hex.EncodeToString(sum[:])); n != 2 {
		t.Fatalf("device rows with the hash = %d, want 2 (one for each account)", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_devices WHERE convert_from(device_hash, 'LATIN1') LIKE '%shared-device%'`); n != 0 {
		t.Fatal("the device id is stored in the clear")
	}
}

// S06, security review T20: the columns user_agent hold 500 characters. A longer User-Agent header must not turn a punch
// into a 500. The service cuts it.
func TestLongUserAgentIsCutNotRefused(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	o := withNote(e.newPunch(w))
	o.agent = mobileAgent + strings.Repeat("x", 700)
	res := e.mustIn(o)
	if n := queryInt(t, e.pool, `SELECT char_length(user_agent) FROM attendance_punches WHERE id = $1`, res.PunchID); n != 500 {
		t.Fatalf("stored user agent = %d characters, want 500", n)
	}
	if n := queryInt(t, e.pool, `SELECT max(char_length(user_agent)) FROM attendance_devices`); n != 500 {
		t.Fatalf("stored device user agent = %d characters, want 500", n)
	}
}

// AC51, BR39, BR40: a desktop agent sets NON_MOBILE_AGENT. FLAG keeps the punch, REFUSE answers 422 naming the flag.
func TestNonMobileAgentAC51(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	o := withNote(e.newPunch(w))
	o.agent = desktopAgent
	res := e.mustIn(o)
	if !strings.Contains(e.flagsOf(res.PunchID), "NON_MOBILE_AGENT") {
		t.Fatalf("flags = %q", e.flagsOf(res.PunchID))
	}
}

// AC51, AC78, issue #131: the BFF is the HTTP client, so User-Agent is "node". The punch stores the browser agent of
// X-Client-User-Agent and sets no NON_MOBILE_AGENT flag for a phone.
func TestPunchStoresClientAgentAC51(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	o := withNote(e.newPunch(w))
	o.agent = mobileAgent
	res := e.mustIn(o)
	if f := e.flagsOf(res.PunchID); strings.Contains(f, "NON_MOBILE_AGENT") {
		t.Fatalf("flags = %q, want no NON_MOBILE_AGENT for a phone agent", f)
	}
	if got := queryString(t, e.pool, `SELECT user_agent FROM attendance_punches WHERE id = $1`, res.PunchID); got != mobileAgent {
		t.Fatalf("stored user agent = %q, want %q", got, mobileAgent)
	}
}

func TestNonMobileAgentRefusedAC51(t *testing.T) {
	e := newEnv(t)
	e.setSetting("attendance.flag.action", refuse("NON_MOBILE_AGENT"))
	w := e.office()
	o := withNote(e.newPunch(w))
	o.agent = desktopAgent
	rec := e.clockIn(o)
	wantStatus(t, rec, http.StatusUnprocessableEntity, "SUSPICIOUS_PUNCH")
	if !strings.Contains(rec.Body.String(), "NON_MOBILE_AGENT") {
		t.Fatalf("the body must name the flag: %s", rec.Body.String())
	}
	if e.punchCount() != 0 || e.storage.count() != 0 || e.attemptCount("SUSPICIOUS_PUNCH") != 1 {
		t.Fatalf("punches = %d, objects = %d, attempts = %d", e.punchCount(), e.storage.count(), e.attemptCount("SUSPICIOUS_PUNCH"))
	}
	if f := queryString(t, e.pool, `SELECT flag FROM attendance_attempts`); f != "NON_MOBILE_AGENT" {
		t.Fatalf("attempt flag = %q", f)
	}
}

// refuse is the value of attendance.flag.action with REFUSE for the given flags and FLAG for the others.
func refuse(flags ...string) string {
	value := map[string]string{
		"OUT_OF_ZONE": "FLAG", "STALE_LOCATION": "FLAG", "IMPLAUSIBLE_TRAVEL": "FLAG", "DUPLICATE_PHOTO": "FLAG",
		"NEW_DEVICE": "FLAG", "SHARED_DEVICE": "FLAG", "NON_MOBILE_AGENT": "FLAG",
	}
	for _, f := range flags {
		value[f] = "REFUSE"
	}
	var b strings.Builder
	b.WriteString("{")
	first := true
	for k, v := range value {
		if !first {
			b.WriteString(",")
		}
		first = false
		b.WriteString(`"` + k + `":"` + v + `"`)
	}
	b.WriteString("}")
	return b.String()
}

// AC52, AC43, AB9: two punches 30 km apart in 10 minutes. REFUSE gives 422, an attempt, and no selfie. FLAG keeps it.
func TestImplausibleTravelAC52(t *testing.T) {
	for _, action := range []string{"REFUSE", "FLAG"} {
		t.Run(action, func(t *testing.T) {
			e := newEnv(t)
			if action == "REFUSE" {
				e.setSetting("attendance.flag.action", refuse("IMPLAUSIBLE_TRAVEL"))
			}
			w := e.office()
			e.mustIn(withNote(e.newPunch(w)))
			e.setNow(local(t, "2027-01-05 09:10:00"))
			far := e.newPunch(w)
			far.lat = insideLat + 0.27 // about 30 km
			far.note = "Pindah lokasi kerja"
			rec := e.clockOut(far)
			if action == "REFUSE" {
				wantStatus(t, rec, http.StatusUnprocessableEntity, "SUSPICIOUS_PUNCH")
				if e.punchCount() != 1 || e.storage.count() != 1 || e.attemptCount("SUSPICIOUS_PUNCH") != 1 {
					t.Fatalf("punches = %d, objects = %d, attempts = %d", e.punchCount(), e.storage.count(), e.attemptCount("SUSPICIOUS_PUNCH"))
				}
				return
			}
			wantStatus(t, rec, http.StatusCreated, "")
			var res punchResult
			data(t, rec, &res)
			if !strings.Contains(e.flagsOf(res.PunchID), "IMPLAUSIBLE_TRAVEL") {
				t.Fatalf("flags = %q", e.flagsOf(res.PunchID))
			}
		})
	}
}

// AC71: a REFUSE action for DUPLICATE_PHOTO gives 422 SUSPICIOUS_PUNCH and one attempt, with no note path.
func TestDuplicatePhotoRefusedAC71(t *testing.T) {
	e := newEnv(t)
	e.setSetting("attendance.flag.action", refuse("DUPLICATE_PHOTO"))
	reffy := e.office()
	ragel := e.worker()
	shared := jpeg("same photo")
	first := withNote(e.newPunch(reffy))
	first.photo = shared
	e.mustIn(first)
	second := withNote(e.newPunch(ragel))
	second.photo = shared
	wantStatus(t, e.clockIn(second), http.StatusUnprocessableEntity, "SUSPICIOUS_PUNCH")
	if e.attemptCount("SUSPICIOUS_PUNCH") != 1 || e.punchCount() != 1 {
		t.Fatalf("attempts = %d, punches = %d", e.attemptCount("SUSPICIOUS_PUNCH"), e.punchCount())
	}
}

// AC76, BR18: a day off is closed unless an approved order exists. The order window opens 180 minutes before its start.
func TestDayOffWithAnOvertimeOrderAC76(t *testing.T) {
	e := newEnv(t)
	day := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	e.planned.answers[workDay] = plannedwork.Answer{WorkDate: day, Status: plannedwork.StatusDayOff, TimeZone: "Asia/Jakarta"}
	e.geofence(insideLat, insideLng, 100)
	w := e.worker()
	e.setNow(local(t, "2027-01-05 18:30:00"))
	wantStatus(t, e.clockIn(withNote(e.newPunch(w))), http.StatusUnprocessableEntity, "DAY_OFF")

	e.windows.byDate[workDay] = []attendanceports.OvertimeOrder{overtimeOrder(local(t, "2027-01-05 18:00:00"), local(t, "2027-01-05 20:00:00"))}
	e.setNow(local(t, "2027-01-05 14:59:59"))
	wantStatus(t, e.clockIn(withNote(e.newPunch(w))), http.StatusUnprocessableEntity, "DAY_OFF")
	e.setNow(local(t, "2027-01-05 15:00:00"))
	e.mustIn(withNote(e.newPunch(w)))
}
