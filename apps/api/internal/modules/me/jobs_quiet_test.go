package me

import (
	"context"
	"log/slog"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
)

// The window of most cases: 22:00 to 06:00 in Asia/Jakarta (UTC+7, no daylight saving).
const jakartaWindow = `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"Asia/Jakarta"}`

// Wednesday 2026-12-23 23:30 WIB, and the wake time 06:00 WIB of the next day. 6.5 hours (23,400 s) lie between.
var (
	wedNight = time.Date(2026, 12, 23, 16, 30, 0, 0, time.UTC)
	thuWake  = time.Date(2026, 12, 23, 23, 0, 0, 0, time.UTC)
	// Saturday 2026-12-26 23:30 WIB (AC89).
	satNight = time.Date(2026, 12, 26, 16, 30, 0, 0, time.UTC)
)

// seedQuietHours writes the parameter of quiet hours into the test database. An empty value seeds the parameter
// with no version. The schema is open on purpose: a test may store a value that the real schema refuses
// (AC84). Call it before the first run: the reader caches by settings revision, and a direct insert keeps it.
func seedQuietHours(t *testing.T, p *pushJobEnv, value string) {
	t.Helper()
	mustExec(t, p.pool,
		`INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, sensitive, scope_levels, updated_at)
		 VALUES ($1, 'notification', $1, 'object'::settings_value_type, '{}'::jsonb, false, '{global}'::settings_scope_level[], now())`,
		notify.KeyQuietHours.String())
	if value != "" {
		mustExec(t, p.pool,
			`INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
			 VALUES ($1, 'global', $2::jsonb, '2026-01-01', now())`, notify.KeyQuietHours.String(), value)
	}
}

// setAge moves the creation time of the notification, so that the age that the worker reads is `age` (the worker
// reads the age from the database, not from the fake clock).
func setAge(t *testing.T, p *pushJobEnv, notificationID string, age time.Duration) {
	t.Helper()
	mustExec(t, p.pool, `UPDATE notifications SET created_at = localtimestamp(3) - make_interval(secs => $2) WHERE id = $1`,
		notificationID, age.Seconds())
}

// at sets the fake clock of the worker and the "now" that the quiet hours decision takes from the row instant.
func (p *pushJobEnv) at(now time.Time) {
	p.worker.now = func() time.Time { return now }
	p.worker.quietNow = func(_ time.Time, elapsed time.Duration) time.Time { return now.Add(elapsed) }
}

// AC78, BR51, BR52: a push at 23:30 WIB sends no request and snoozes to 06:00 WIB. The run at the wake time
// sends exactly one request, and its TTL header is the TTL that is left (86,400 s minus 6.5 hours).
func TestAPushInsideQuietHoursWaitsForTheWindowEndAndThenSends(t *testing.T) { // AC78
	p := newPushJobEnv(t, &fakeSender{}, "86400", "")
	seedQuietHours(t, p, jakartaWindow)
	nid, sid, _ := p.oneSubscription("qa", 0)

	p.at(wedNight)
	err := p.run(nid, sid)

	wait, snoozed := snoozeOf(err)
	if !snoozed || wait != 6*time.Hour+30*time.Minute {
		t.Fatalf("run 1: err = %v, want a snooze of 6h30m", err)
	}
	if p.sender.count() != 0 {
		t.Fatalf("run 1: %d requests, want none", p.sender.count())
	}

	started := time.Now()
	setAge(t, p, nid, 23400*time.Second)
	p.at(thuWake)
	if err := p.run(nid, sid); err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if p.sender.count() != 1 {
		t.Fatalf("run 2: %d requests, want 1", p.sender.count())
	}
	// The age comes from the database clock, which runs while the test runs: the TTL is 63,000 s minus the real
	// seconds between setAge and the end of the run (rounded up to a whole second). `setAge` rounds the creation time
	// to a millisecond, so a run that starts within a millisecond of it can read an age a hair under 23,400 s, and
	// the header rounds up to 63,001.
	slack := int(math.Ceil(time.Since(started).Seconds()))
	if got := p.sender.calls[0].ttlSeconds; got > 63001 || got < 63000-slack {
		t.Fatalf("run 2: TTL header = %d, want between %d and 63001", got, 63000-slack)
	}
}

// AC79, BR53: the exact boundary, with a fixed clock and no database. The deadline that equals the window end
// drops the push; one second more defers it.
func TestQuietWaitBoundaryOfTheDeadline(t *testing.T) { // AC79
	window, err := notify.ParseQuietHours([]byte(jakartaWindow))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name     string
		deadline time.Time
		suppress bool
	}{
		{"deadline before the end", thuWake.Add(-time.Second), true},
		{"deadline equals the end", thuWake, true},
		{"deadline one second after the end", thuWake.Add(time.Second), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			wait, suppress := quietWait(window, wedNight, c.deadline)
			if suppress != c.suppress || (!c.suppress && wait != 6*time.Hour+30*time.Minute) || (c.suppress && wait != 0) {
				t.Fatalf("wait = %v, suppress = %v; want suppress %v", wait, suppress, c.suppress)
			}
		})
	}
}

// AC79: the window end and the deadline both come from the one instant of the row read (the clock of the database).
// The clock of the worker is far outside the window (09:30 WIB), so a decision that read it would send at once.
// The row instant is 23:30 WIB, so the push is dropped for a TTL equal to the time to the window end, and deferred
// for a TTL of a full day. A slow connection or a slow answer cannot change either result, because no other
// instant takes part.
func TestTheDecisionUsesTheInstantOfTheRowReadAndNotTheClockOfTheWorker(t *testing.T) { // AC79
	for _, c := range []struct {
		name, ttl string
		suppress  bool
	}{
		{"deadline equals the window end", "23400", true},
		{"deadline after the window end", "86400", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newPushJobEnv(t, &fakeSender{}, c.ttl, "")
			seedQuietHours(t, p, jakartaWindow)
			nid, sid, _ := p.oneSubscription("ql"+c.ttl, 0)
			p.at(wedNight)
			wrong := wedNight.Add(10 * time.Hour)
			p.worker.now = func() time.Time { return wrong }
			var seen time.Time
			p.worker.quietNow = func(rowInstant time.Time, _ time.Duration) time.Time {
				seen = rowInstant
				return wedNight
			}

			err := p.run(nid, sid)

			if seen.IsZero() || time.Since(seen) > time.Minute || time.Since(seen) < -time.Minute {
				t.Fatalf("the row instant = %v, want the database time of the read (about now)", seen)
			}
			if _, snoozed := snoozeOf(err); snoozed == c.suppress || (c.suppress && !isCancel(err)) {
				t.Fatalf("err = %v, want suppress %v", err, c.suppress)
			}
			if p.sender.count() != 0 {
				t.Fatalf("%d requests, want none", p.sender.count())
			}
		})
	}
}

// AC79: the deadline is exact. The row instant and the age are whole microseconds, so a read one microsecond after
// the creation still gives `created_at + ttl` to the microsecond, and the window end equal to it suppresses.
// A float epoch would move the deadline by about 24 ns past the window end and defer instead.
func TestThePushDeadlineIsExactToTheMicrosecond(t *testing.T) { // AC79
	window, err := notify.ParseQuietHours([]byte(jakartaWindow))
	if err != nil {
		t.Fatal(err)
	}
	created := wedNight // 23:30:00 WIB
	rowInstant := created.Add(time.Microsecond)

	deadline, remaining := pushDeadline(rowInstant, 23400, 1)

	if !deadline.Equal(thuWake) {
		t.Fatalf("deadline = %v, want exactly %v", deadline, thuWake)
	}
	if remaining != 23400*time.Second-time.Microsecond {
		t.Fatalf("remaining = %v", remaining)
	}
	if wait, suppress := quietWait(window, rowInstant, deadline); !suppress || wait != 0 {
		t.Fatalf("wait = %v, suppress = %v; want a suppress (the end equals the deadline)", wait, suppress)
	}
}

// clockAdvancingDB wraps the handle of the settings read and records that the query of one key has run.
type clockAdvancingDB struct {
	store.DBTX
	key  string
	seen *bool
}

func (d clockAdvancingDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	rows, err := d.DBTX.Query(ctx, sql, args...)
	for _, a := range args {
		if s, ok := a.(string); ok && s == d.key {
			*d.seen = true
		}
	}
	return rows, err
}

// BR51: the decision reads "now" after the settings read. The job read its row at 21:59:59 WIB, and two seconds
// passed before the decision, so the window that starts at 22:00 applies and the push defers.
func TestAWindowThatStartsDuringTheSettingsReadStillApplies(t *testing.T) { // BR51
	p := newPushJobEnv(t, &fakeSender{}, "86400", "")
	seedQuietHours(t, p, jakartaWindow)
	nid, sid, _ := p.oneSubscription("qn", 0)
	base := time.Date(2026, 12, 23, 14, 59, 59, 0, time.UTC) // 21:59:59 WIB
	p.worker.quietNow = func(_ time.Time, elapsed time.Duration) time.Time { return base.Add(elapsed) }
	// The clock advances inside the settings read: the wrapped handle of the quiet hours read sets the flag when
	// the query of the quiet hours key has run. A decision that took "now" before that query would see 21:59:59
	// and send, wherever the call sits.
	read := false
	p.worker.settingsDB = clockAdvancingDB{DBTX: p.pool, key: notify.KeyQuietHours.String(), seen: &read}
	p.worker.now = func() time.Time {
		if read {
			return base.Add(2 * time.Second)
		}
		return base
	}

	err := p.run(nid, sid)

	if _, snoozed := snoozeOf(err); !snoozed || p.sender.count() != 0 {
		t.Fatalf("err = %v, requests = %d; want a snooze and no request", err, p.sender.count())
	}
}

// AC79: the job resumes after the deadline. The decision defers (the window end is one second before the deadline),
// but the clock is past the wake time and the deadline when the job comes back to send. No request leaves.
func TestAJobThatResumesAfterTheDeadlineSendsNothing(t *testing.T) { // AC79
	p := newPushJobEnv(t, &fakeSender{}, "23401", "")
	seedQuietHours(t, p, jakartaWindow)
	nid, sid, _ := p.oneSubscription("qp", 0)
	p.at(wedNight) // the wall clock of the worker is the fake clock too
	calls := 0
	p.worker.quietNow = func(time.Time, time.Duration) time.Time {
		calls++
		// Calls: 1 deadline anchor, 2 decision, 3 the cut before the snooze. From call 3 the job is late.
		if calls <= 2 {
			return wedNight
		}
		return wedNight.Add(23402 * time.Second) // after the wake (23,400 s) and after the deadline (23,401 s)
	}

	err := p.run(nid, sid)

	if !isCancel(err) || p.sender.count() != 0 {
		t.Fatalf("err = %v, requests = %d; want a cancel and no request", err, p.sender.count())
	}
}

// AC79: the row arrives late. The row instant (the start of the transaction) is 06:00:00 and the deadline is
// 06:00:01, but the wall clock of the worker reads 06:00:02 when the row arrives. No quiet hours apply. "Now" on the
// timeline of the row has not moved (no time passed since the read), so only the wall clock shows that the deadline
// has passed. No request leaves.
func TestARowThatArrivesAfterTheDeadlineSendsNothing(t *testing.T) { // AC79
	p := newPushJobEnv(t, &fakeSender{}, "1", "")
	seedQuietHours(t, p, "") // the key exists with no version: no quiet hours
	nid, sid, _ := p.oneSubscription("qq", 0)
	p.worker.now = func() time.Time { return thuWake.Add(2 * time.Second) }
	p.worker.quietNow = func(_ time.Time, elapsed time.Duration) time.Time { return thuWake.Add(elapsed) }

	err := p.run(nid, sid)

	if !isCancel(err) || p.sender.count() != 0 {
		t.Fatalf("err = %v, requests = %d; want a cancel and no request", err, p.sender.count())
	}
}

// BR52: the snooze is cut again just before it is returned. One second passes between the decision and the
// snooze, so the wait is one second shorter than the wait of the decision, and the job wakes at the window end.
func TestTheSnoozeIsCutAtTheWindowEndAbsolute(t *testing.T) { // BR52, AC79
	p := newPushJobEnv(t, &fakeSender{}, "86400", "")
	seedQuietHours(t, p, jakartaWindow)
	nid, sid, _ := p.oneSubscription("qo", 0)
	base := time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC) // 05:00:00 WIB; the window ends at 06:00 WIB
	calls := 0
	p.worker.quietNow = func(time.Time, time.Duration) time.Time {
		calls++
		return base.Add(time.Duration(calls) * time.Second) // one second per call: deadline anchor, decision, snooze
	}

	err := p.run(nid, sid)

	wait, snoozed := snoozeOf(err)
	if !snoozed || calls != 3 {
		t.Fatalf("err = %v, quietNow calls = %d; want a snooze after 3 calls", err, calls)
	}
	if want := thuWake.Sub(base.Add(3 * time.Second)); wait != want {
		t.Fatalf("wait = %v, want %v (the window end minus the time of the snooze)", wait, want)
	}
}

// AC79, BR53: the push is dropped when the window end is at or after the TTL deadline. One TTL is far before the
// end, one is well after it. The exact boundary is TestQuietWaitBoundaryOfTheDeadline: the age comes from the
// database clock, so a boundary of one second would depend on the speed of the test.
func TestAPushIsSuppressedWhenTheWindowEndIsNotBeforeTheDeadline(t *testing.T) { // AC79
	for _, c := range []struct {
		ttl      string
		suppress bool
	}{
		{"3600", true},
		{"23400", true}, // the deadline is at most the window end: the age only makes it earlier
		{"23460", false},
	} {
		t.Run("ttl "+c.ttl, func(t *testing.T) {
			p := newPushJobEnv(t, &fakeSender{}, c.ttl, "")
			seedQuietHours(t, p, jakartaWindow)
			nid, sid, _ := p.oneSubscription("qb", 0)
			p.at(wedNight)

			err := p.run(nid, sid)

			if _, snoozed := snoozeOf(err); snoozed == c.suppress || (c.suppress && !isCancel(err)) {
				t.Fatalf("err = %v, want suppress %v", err, c.suppress)
			}
			if p.sender.count() != 0 {
				t.Fatalf("%d requests, want none", p.sender.count())
			}
		})
	}
}

// AC83, BR38, BR42: a wake runs the owner check and the key check again.
func TestAWakeAfterQuietHoursChecksTheOwnerAndTheKeyAgain(t *testing.T) { // AC83
	t.Run("owner moved", func(t *testing.T) {
		p := newPushJobEnv(t, &fakeSender{}, "86400", "")
		seedQuietHours(t, p, jakartaWindow)
		nid, sid, _ := p.oneSubscription("qc", 0)
		p.account("qd")
		p.at(wedNight)
		if _, snoozed := snoozeOf(p.run(nid, sid)); !snoozed {
			t.Fatal("run 1 did not snooze")
		}
		mustExec(t, p.pool, `UPDATE push_subscriptions SET account_id = 'qd' WHERE id = $1`, sid)

		setAge(t, p, nid, 23400*time.Second)
		p.at(thuWake)
		err := p.run(nid, sid)

		if !isCancel(err) || p.sender.count() != 0 {
			t.Fatalf("err = %v, requests = %d; want a cancel and no request", err, p.sender.count())
		}
	})
	t.Run("key changed", func(t *testing.T) {
		p := newPushJobEnv(t, &fakeSender{}, "86400", "")
		seedQuietHours(t, p, jakartaWindow)
		nid, sid, _ := p.oneSubscription("qe", 0)
		p.at(wedNight)
		if _, snoozed := snoozeOf(p.run(nid, sid)); !snoozed {
			t.Fatal("run 1 did not snooze")
		}
		mustExec(t, p.pool, `UPDATE push_subscriptions SET vapid_key_id = 'old-key' WHERE id = $1`, sid)

		setAge(t, p, nid, 23400*time.Second)
		p.at(thuWake)
		err := p.run(nid, sid)

		if !isCancel(err) || p.sender.count() != 0 || subscriptionExists(t, p.env, sid) {
			t.Fatalf("err = %v, requests = %d; want a cancel, no request, and a deleted subscription", err, p.sender.count())
		}
	})
}

// AC84, BR54, AB14: no window means one request at once. A disabled value, a key with no version, and a stored
// value that breaks the schema each call the push service exactly once and return no snooze.
func TestAPushIsSentAtOnceWhenNoValidWindowApplies(t *testing.T) { // AC84, AB14
	for _, c := range []struct{ name, value string }{
		{"disabled", `{"enabled":false,"start":"22:00","end":"06:00","time_zone":"Asia/Jakarta"}`},
		{"no version", ""},
		// A valid window plus a forbidden property, written straight into the table. A worker that skips the schema
		// check would defer here.
		{"extra property", `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"Asia/Jakarta","extra":1}`},
		// encoding/json matches names without case; the schema does not (BR54).
		{"property name in another case", `{"ENABLED":true,"start":"22:00","end":"06:00","time_zone":"Asia/Jakarta"}`},
		{"unknown zone", `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"Mars/Base"}`},
		{"equal times", `{"enabled":true,"start":"22:00","end":"22:00","time_zone":"Asia/Jakarta"}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newPushJobEnv(t, &fakeSender{}, "86400", "")
			seedQuietHours(t, p, c.value)
			nid, sid, _ := p.oneSubscription("qf", 0)
			p.at(wedNight)

			err := p.run(nid, sid)

			if _, snoozed := snoozeOf(err); snoozed || err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
			if p.sender.count() != 1 {
				t.Fatalf("%d requests, want 1", p.sender.count())
			}
		})
	}
}

// AC97 (first case), BR59: the window 22:00 to 02:30 in America/New_York skips its end on 2026-03-08. A run at
// 06:30 UTC (01:30 EST) snoozes to the transition instant, 07:00 UTC: exactly 30 minutes.
func TestTheSnoozeEndsAtTheInstantOfASkippedWindowEnd(t *testing.T) { // AC97
	p := newPushJobEnv(t, &fakeSender{}, "86400", "")
	seedQuietHours(t, p, `{"enabled":true,"start":"22:00","end":"02:30","time_zone":"America/New_York"}`)
	nid, sid, _ := p.oneSubscription("qg", 0)
	p.at(time.Date(2026, 3, 8, 6, 30, 0, 0, time.UTC))

	err := p.run(nid, sid)

	if wait, snoozed := snoozeOf(err); !snoozed || wait != 30*time.Minute {
		t.Fatalf("err = %v, want a snooze of exactly 30 minutes", err)
	}
	if p.sender.count() != 0 {
		t.Fatalf("%d requests, want none", p.sender.count())
	}
}

// AC89, BR50: the window repeats every day, so a Saturday night defers like a weekday.
func TestAPushOnASaturdayNightIsDeferred(t *testing.T) { // AC89
	p := newPushJobEnv(t, &fakeSender{}, "86400", "")
	seedQuietHours(t, p, jakartaWindow)
	nid, sid, _ := p.oneSubscription("qh", 0)
	p.at(satNight)

	err := p.run(nid, sid)

	if wait, snoozed := snoozeOf(err); !snoozed || wait != 6*time.Hour+30*time.Minute {
		t.Fatalf("err = %v, want a snooze of 6h30m", err)
	}
	if p.sender.count() != 0 {
		t.Fatalf("%d requests, want none", p.sender.count())
	}
}

// AC90: a 410 after the wake deletes the subscription, as it does outside quiet hours.
func TestA410AfterTheWakeDeletesTheSubscription(t *testing.T) { // AC90
	p := newPushJobEnv(t, answers(410, 0), "86400", "")
	seedQuietHours(t, p, jakartaWindow)
	nid, sid, _ := p.oneSubscription("qi", 0)
	p.at(wedNight)
	if _, snoozed := snoozeOf(p.run(nid, sid)); !snoozed {
		t.Fatal("run 1 did not snooze")
	}

	setAge(t, p, nid, 23400*time.Second)
	p.at(thuWake)
	err := p.run(nid, sid)

	if !isCancel(err) || p.sender.count() != 1 {
		t.Fatalf("err = %v, requests = %d; want a cancel after one request", err, p.sender.count())
	}
	if subscriptionExists(t, p.env, sid) {
		t.Fatal("the subscription stayed after a 410")
	}
}

// AC91, BR55: a defer and a suppress never change the in-app row: the row stays and stays unread.
func TestQuietHoursNeverChangeTheInAppRow(t *testing.T) { // AC91
	for _, c := range []struct {
		name, ttl string
		account   string
		suppress  bool
	}{
		{"suppress", "3600", "qj", true}, // the window end is after the deadline
		{"defer", "86400", "qm", false},  // the window end is before the deadline
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newPushJobEnv(t, &fakeSender{}, c.ttl, "")
			seedQuietHours(t, p, jakartaWindow)
			nid, sid, _ := p.oneSubscription(c.account, 0)
			p.at(wedNight)

			err := p.run(nid, sid)

			if _, snoozed := snoozeOf(err); snoozed == c.suppress || (c.suppress && !isCancel(err)) {
				t.Fatalf("err = %v, want suppress %v", err, c.suppress)
			}
			if n := scanOne[int](t, p.pool, `SELECT count(*)::int FROM notifications WHERE id = $1 AND read_at IS NULL`, nid); n != 1 {
				t.Fatalf("unread rows = %d, want 1", n)
			}
			if n := scanOne[int](t, p.pool, `SELECT count(*)::int FROM notifications WHERE account_id = $1 AND read_at IS NULL`, c.account); n != 1 {
				t.Fatalf("unread count = %d, want 1", n)
			}
		})
	}
}

// loggedRecord is one log call of the worker: the message and every attribute with its value as text.
type loggedRecord struct {
	msg   string
	attrs []loggedAttr // every attribute in order, with duplicates, groups flattened as "group.name"
}

type loggedAttr struct{ name, value string }

// captureSink is the shared list of records of a handler and of every handler that `With` derives from it.
type captureSink struct {
	mu      sync.Mutex
	records []loggedRecord
}

// captureHandler keeps each record, so a test reads the attribute names and values, not a text line. It keeps the
// attributes of `logger.With(...)` and `WithGroup`, and it keeps a repeated name.
type captureHandler struct {
	sink   *captureSink
	prefix string       // the open groups, as "a.b."
	bound  []loggedAttr // attributes of With
}

func newCaptureHandler() *captureHandler { return &captureHandler{sink: &captureSink{}} }

func (h *captureHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *captureHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := *h
	next.bound = append(append([]loggedAttr(nil), h.bound...), flattenAttrs(h.prefix, attrs)...)
	return &next
}
func (h *captureHandler) WithGroup(name string) slog.Handler {
	next := *h
	next.prefix = h.prefix + name + "."
	return &next
}
func (h *captureHandler) Handle(_ context.Context, r slog.Record) error {
	rec := loggedRecord{msg: r.Message, attrs: append([]loggedAttr(nil), h.bound...)}
	var own []slog.Attr
	r.Attrs(func(a slog.Attr) bool {
		own = append(own, a)
		return true
	})
	rec.attrs = append(rec.attrs, flattenAttrs(h.prefix, own)...)
	h.sink.mu.Lock()
	h.sink.records = append(h.sink.records, rec)
	h.sink.mu.Unlock()
	return nil
}

func flattenAttrs(prefix string, attrs []slog.Attr) []loggedAttr {
	var out []loggedAttr
	for _, a := range attrs {
		v := a.Value.Resolve()
		if v.Kind() == slog.KindGroup {
			out = append(out, flattenAttrs(prefix+a.Key+".", v.Group())...)
			continue
		}
		out = append(out, loggedAttr{name: prefix + a.Key, value: v.String()})
	}
	return out
}

// allowedLogAttrs is the closed set of attribute names of a defer and a suppress line.
var allowedLogAttrs = map[string]bool{"job_id": true, "reason": true, "wait_seconds": true}

// leakedAttribute returns the name of the first part of the record that is outside the allowed set or holds a
// secret ("msg" for the message). It returns "" for a clean record. It returns a name only, never a value, so a
// failure cannot print a key into the CI output (S03).
func leakedAttribute(rec loggedRecord, secrets []string) string {
	holds := func(text string) bool {
		for _, secret := range secrets {
			if strings.Contains(text, secret) {
				return true
			}
		}
		return false
	}
	if holds(rec.msg) {
		return "msg"
	}
	for _, a := range rec.attrs {
		if !allowedLogAttrs[a.name] || holds(a.value) {
			return a.name
		}
	}
	return ""
}

// The check itself must fail for a leak: a private key under a new attribute name, a secret inside an allowed
// attribute, a secret inside the message, a leak through `logger.With`, a leak inside a group, and a repeated
// allowed name whose second value holds the secret. Each case goes through a real slog logger and the handler.
func TestTheLogCheckNamesALeakedAttribute(t *testing.T) { // AC92
	secrets := []string{"MARKER-SECRET"}
	for _, c := range []struct {
		name string
		log  func(l *slog.Logger)
		want string
	}{
		{"clean", func(l *slog.Logger) { l.Info("push deferred", "job_id", 7, "wait_seconds", 60) }, ""},
		{"private key under a new name", func(l *slog.Logger) { l.Info("x", "vapidPrivateKey", "MARKER-SECRET") }, "vapidPrivateKey"},
		{"secret in an allowed attribute", func(l *slog.Logger) { l.Info("x", "reason", "a MARKER-SECRET b") }, "reason"},
		{"secret in the message", func(l *slog.Logger) { l.Info("MARKER-SECRET") }, "msg"},
		{"leak through With", func(l *slog.Logger) { l.With("endpoint", "MARKER-SECRET").Info("x", "job_id", 7) }, "endpoint"},
		{"leak through a group", func(l *slog.Logger) { l.Info("x", slog.Group("push", slog.String("auth", "MARKER-SECRET"))) }, "push.auth"},
		// The first value leaks and the second is clean: a handler that keeps only the last value would miss it.
		{"repeated name, first value leaks", func(l *slog.Logger) { l.Info("x", "reason", "MARKER-SECRET", "reason", "fine") }, "reason"},
	} {
		capture := newCaptureHandler()
		c.log(slog.New(capture))
		if len(capture.sink.records) != 1 {
			t.Fatalf("%s: %d records, want 1", c.name, len(capture.sink.records))
		}
		if got := leakedAttribute(capture.sink.records[0], secrets); got != c.want {
			t.Errorf("%s: leakedAttribute = %q, want %q", c.name, got, c.want)
		}
	}
}

// AC92, BR56, S03: a defer and a suppress each write one log line. No line holds the endpoint, a browser key, or the
// VAPID key. No activity row is written.
func TestQuietHoursLogsOneLineAndNoSecret(t *testing.T) { // AC92
	p := newPushJobEnv(t, &fakeSender{}, "86400", "")
	seedQuietHours(t, p, jakartaWindow)
	nid, sid, endpoint := p.oneSubscription("qk", 0)
	p256dh := scanOne[string](t, p.pool, `SELECT p256dh FROM push_subscriptions WHERE id = $1`, sid)
	authKey := scanOne[string](t, p.pool, `SELECT auth FROM push_subscriptions WHERE id = $1`, sid)
	capture := newCaptureHandler()
	p.worker.log = slog.New(capture)
	p.at(wedNight)

	// A defer.
	if _, snoozed := snoozeOf(p.run(nid, sid)); !snoozed {
		t.Fatal("the run did not defer")
	}
	if len(capture.sink.records) != 1 {
		t.Fatalf("a defer wrote %d records, want 1", len(capture.sink.records))
	}

	// A suppress: the same push, with an age that leaves a deadline before the window end.
	setAge(t, p, nid, 86400*time.Second-3600*time.Second)
	if err := p.run(nid, sid); !isCancel(err) {
		t.Fatalf("err = %v, want a suppress", err)
	}
	if len(capture.sink.records) != 2 {
		t.Fatalf("a defer and a suppress wrote %d records, want 2", len(capture.sink.records))
	}
	// The worker never receives the VAPID private key, so the proof is a closed set of attribute names plus a scan
	// of every name, value, and message for the secrets of the fixture. A failure names the attribute only.
	secrets := []string{endpoint, p256dh, authKey, vapidPublic, currentKeyID(t), "push.example.test"}
	for i, rec := range capture.sink.records {
		if name := leakedAttribute(rec, secrets); name != "" {
			t.Fatalf("record %d: the part %q is outside the allowed set or holds a secret", i, name)
		}
	}
	if n := scanOne[int](t, p.pool, `SELECT count(*)::int FROM logging_activities`); n != 0 {
		t.Fatalf("activity rows = %d, want 0", n)
	}
}
