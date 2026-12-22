package me

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/push"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// fakeSender is the push.Sender of these tests (A07, N4). It records each call and answers with reply.
type fakeSender struct {
	mu    sync.Mutex
	calls []fakeCall
	reply func(call int) (push.Result, error)
}

type fakeCall struct {
	sub        push.Subscription
	plaintext  []byte
	ttlSeconds int
}

func (f *fakeSender) Send(_ context.Context, sub push.Subscription, plaintext []byte, ttlSeconds int) (push.Result, error) {
	f.mu.Lock()
	f.calls = append(f.calls, fakeCall{sub, plaintext, ttlSeconds})
	n := len(f.calls)
	f.mu.Unlock()
	if f.reply == nil {
		return push.Result{StatusCode: http.StatusCreated}, nil
	}
	return f.reply(n)
}

func (f *fakeSender) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func answers(status int, retryAfter time.Duration) *fakeSender {
	return &fakeSender{reply: func(int) (push.Result, error) {
		return push.Result{StatusCode: status, RetryAfter: retryAfter}, nil
	}}
}

// pushJobEnv is one send worker over the real database with the fake sender.
type pushJobEnv struct {
	*env
	worker *PushSendWorker
	sender *fakeSender
	logs   *bytes.Buffer
}

// newPushJobEnv seeds the Settings values (an empty string seeds the parameter with no version) and builds the worker.
// Each env has its own Reader: the reader caches by settings revision and a direct insert keeps the revision.
func newPushJobEnv(t *testing.T, sender *fakeSender, ttl, mode string) *pushJobEnv {
	t.Helper()
	e := newEnv(t)
	cleanSettings := func() {
		for _, stmt := range []string{
			`DELETE FROM settings_parameter_versions`, `DELETE FROM settings_parameters`,
			`DELETE FROM river_job WHERE kind IN ('notification_push_fanout', 'notification_push_send')`,
		} {
			mustExec(t, e.pool, stmt)
		}
	}
	cleanSettings()
	t.Cleanup(cleanSettings)
	for _, p := range []struct {
		key    settings.Key
		vtype  string
		schema string
		value  string
	}{
		{notify.KeyPushTTLSeconds, "integer", `{"type":"integer"}`, ttl},
		{notify.KeyPushContentMode, "enum", `{"enum":["generic","full"]}`, mode},
	} {
		mustExec(t, e.pool,
			`INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, sensitive, scope_levels, updated_at)
			 VALUES ($1, 'notification', $1, $2::settings_value_type, $3::jsonb, false, '{global}'::settings_scope_level[], now())`,
			p.key.String(), p.vtype, p.schema)
		if p.value != "" {
			mustExec(t, e.pool,
				`INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
				 VALUES ($1, 'global', $2::jsonb, '2026-01-01', now())`, p.key.String(), p.value)
		}
	}
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))
	return &pushJobEnv{
		env:    e,
		worker: newPushSendWorker(e.pool, settings.NewReader(), sender, vapidPublic, time.UTC, log),
		sender: sender,
		logs:   logs,
	}
}

// seedNotification inserts a notification of the account, created `age` ago.
func seedNotification(t *testing.T, e *env, id, accountID, title, message string, age time.Duration) {
	t.Helper()
	mustExec(t, e.pool, `INSERT INTO notifications (id, slug, account_id, title, message, link, created_at)
		VALUES ($1, 's-'||$1, $2, $3, $4, '/me/inbox', localtimestamp(3) - make_interval(secs => $5))`,
		id, accountID, title, message, age.Seconds())
}

// seedSubscription inserts a subscription row of the account and returns its id.
func seedSubscription(t *testing.T, e *env, accountID, endpoint, vapidKeyIDValue string) string {
	t.Helper()
	req := pushRequest(t, endpoint)
	return scanOne[string](t, e.pool, `INSERT INTO push_subscriptions (account_id, endpoint, endpoint_hash, p256dh, auth, vapid_key_id, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, now()) RETURNING id`,
		accountID, endpoint, endpointHash(endpoint), req.Keys.P256dh, req.Keys.Auth, vapidKeyIDValue)
}

func currentKeyID(t *testing.T) string {
	t.Helper()
	id, err := vapidKeyID(vapidPublic)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// newFanout builds the fan-out worker with an insert-only River client: the real insert and the real unique rule
// run against the database, with no job context.
func newFanout(t *testing.T, e *env) *PushFanoutWorker {
	t.Helper()
	client, err := jobs.NewInsertOnlyClient(e.pool)
	if err != nil {
		t.Fatal(err)
	}
	fan := NewPushFanoutWorker(e.pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	fan.client = func(context.Context) (*river.Client[pgx.Tx], error) { return client, nil }
	return fan
}

func sendJob(notificationID, subscriptionID string) *river.Job[notify.SendArgs] {
	return &river.Job[notify.SendArgs]{
		JobRow: &rivertype.JobRow{ID: 1},
		Args:   notify.SendArgs{NotificationID: notificationID, SubscriptionID: subscriptionID},
	}
}

func (p *pushJobEnv) run(notificationID, subscriptionID string) error {
	p.t.Helper()
	return p.worker.Work(context.Background(), sendJob(notificationID, subscriptionID))
}

func isCancel(err error) bool {
	var c *rivertype.JobCancelError
	return errors.As(err, &c)
}

func snoozeOf(err error) (time.Duration, bool) {
	var s *rivertype.JobSnoozeError
	if errors.As(err, &s) {
		return s.Duration, true
	}
	return 0, false
}

func subscriptionExists(t *testing.T, e *env, id string) bool {
	t.Helper()
	return scanOne[int](t, e.pool, `SELECT count(*)::int FROM push_subscriptions WHERE id = $1`, id) == 1
}

// oneSubscription seeds an account, a notification, and a current subscription.
func (p *pushJobEnv) oneSubscription(account string, age time.Duration) (notificationID, subscriptionID, endpoint string) {
	p.t.Helper()
	p.account(account)
	endpoint = "https://push.example.test/send/" + account
	seedNotification(p.t, p.env, "n-"+account, account, "Judul rahasia", "Isi rahasia", age)
	return "n-" + account, seedSubscription(p.t, p.env, account, endpoint, currentKeyID(p.t)), endpoint
}

// AC49, BR34: the fan-out job inserts one send job for each subscription of the account of each notification,
// and a second run of the same job inserts none again (J03).
func TestPushFanoutInsertsOneSendJobPerSubscription(t *testing.T) { // AC49
	p := newPushJobEnv(t, &fakeSender{}, "3600", "")
	p.account("fa")
	p.account("fb")
	p.account("fc")
	seedNotification(t, p.env, "n-fa", "fa", "T", "M", 0)
	seedNotification(t, p.env, "n-fb", "fb", "T", "M", 0)
	seedNotification(t, p.env, "n-fc", "fc", "T", "M", 0) // an account with no subscription
	a1 := seedSubscription(t, p.env, "fa", "https://push.example.test/send/fa1", currentKeyID(t))
	a2 := seedSubscription(t, p.env, "fa", "https://push.example.test/send/fa2", currentKeyID(t))
	b1 := seedSubscription(t, p.env, "fb", "https://push.example.test/send/fb1", currentKeyID(t))

	ctx := context.Background()
	fan := newFanout(t, p.env)
	job := &river.Job[notify.FanoutArgs]{JobRow: &rivertype.JobRow{ID: 1}, Args: notify.FanoutArgs{NotificationIDs: []string{"n-fa", "n-fb", "n-fc"}}}

	for run := 1; run <= 2; run++ {
		if err := fan.Work(ctx, job); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		got := sendJobPairs(t, p.env)
		want := []string{"n-fa/" + a1, "n-fa/" + a2, "n-fb/" + b1}
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("run %d: send jobs = %v, want %v", run, got, want)
		}
	}
}

func sendJobPairs(t *testing.T, e *env) []string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(),
		`SELECT args->>'notification_id' || '/' || (args->>'subscription_id') FROM river_job WHERE kind = 'notification_push_send'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

func TestPushFanoutCancelsAnEmptyPayload(t *testing.T) {
	p := newPushJobEnv(t, &fakeSender{}, "3600", "")
	fan := newFanout(t, p.env)

	err := fan.Work(context.Background(),
		&river.Job[notify.FanoutArgs]{JobRow: &rivertype.JobRow{ID: 1}, Args: notify.FanoutArgs{}})

	if !isCancel(err) {
		t.Fatalf("err = %v, want a cancel (J06)", err)
	}
}

// S22, D10: the fan-out query reads at most len(ids) times the device cap. An account with more rows than the
// cap (rows from before a lower cap) gets the first rows only, and the job logs that it reached the bound.
func TestPushFanoutReadsNoMoreThanTheBound(t *testing.T) { // S22
	p := newPushJobEnv(t, &fakeSender{}, "3600", "")
	p.account("fl")
	seedNotification(t, p.env, "n-fl", "fl", "T", "M", 0)
	for i := 0; i < maxPushDevices+2; i++ {
		seedSubscription(t, p.env, "fl", fmt.Sprintf("https://push.example.test/send/fl%d", i), currentKeyID(t))
	}

	if err := newFanout(t, p.env).Work(context.Background(),
		&river.Job[notify.FanoutArgs]{JobRow: &rivertype.JobRow{ID: 1}, Args: notify.FanoutArgs{NotificationIDs: []string{"n-fl"}}}); err != nil {
		t.Fatal(err)
	}

	if got := len(sendJobPairs(t, p.env)); got != maxPushDevices {
		t.Fatalf("send jobs = %d, want the bound %d (1 notification times the cap)", got, maxPushDevices)
	}
}

// J06: a fan-out payload with more ids than the cap is cancelled before any read.
func TestPushFanoutCancelsAPayloadAboveTheCap(t *testing.T) {
	p := newPushJobEnv(t, &fakeSender{}, "3600", "")
	ids := make([]string, notify.MaxFanoutNotifications+1)
	for i := range ids {
		ids[i] = fmt.Sprintf("n-%d", i)
	}

	err := newFanout(t, p.env).Work(context.Background(),
		&river.Job[notify.FanoutArgs]{JobRow: &rivertype.JobRow{ID: 1}, Args: notify.FanoutArgs{NotificationIDs: ids}})

	if !isCancel(err) {
		t.Fatalf("err = %v, want a cancel", err)
	}
}

// AC77, AC51: a missing content mode sends the generic payload: the fixed title and no body.
func TestPushSendWithNoContentModeSendsTheGenericPayload(t *testing.T) { // AC77, AC51
	p := newPushJobEnv(t, &fakeSender{}, "3600", "")
	nID, sID, endpoint := p.oneSubscription("sg", time.Minute)

	if err := p.run(nID, sID); err != nil {
		t.Fatal(err)
	}

	if p.sender.count() != 1 {
		t.Fatalf("sends = %d, want 1", p.sender.count())
	}
	call := p.sender.calls[0]
	if call.sub.Endpoint != endpoint {
		t.Fatalf("endpoint = %q", call.sub.Endpoint)
	}
	var body map[string]any
	if err := json.Unmarshal(call.plaintext, &body); err != nil {
		t.Fatal(err)
	}
	if body["title"] != push.GenericTitle || body["body"] != nil || body["v"] != float64(1) {
		t.Fatalf("payload = %s, want the generic title and no body", call.plaintext)
	}
	if strings.Contains(string(call.plaintext), "rahasia") {
		t.Fatalf("generic payload leaks the text: %s", call.plaintext)
	}
	// The TTL is the time that is left to the deadline: 3600 s minus the age of 60 s.
	if call.ttlSeconds < 3530 || call.ttlSeconds > 3540 {
		t.Fatalf("ttl = %d, want about 3540", call.ttlSeconds)
	}
	if !subscriptionExists(t, p.env, sID) {
		t.Fatal("a sent push removed the row")
	}
}

// AC51: mode full from Settings sends the title and the message of the row.
func TestPushSendWithModeFullSendsTheText(t *testing.T) { // AC51
	p := newPushJobEnv(t, &fakeSender{}, "3600", `"full"`)
	nID, sID, _ := p.oneSubscription("sf", 0)

	if err := p.run(nID, sID); err != nil {
		t.Fatal(err)
	}

	var body map[string]any
	if err := json.Unmarshal(p.sender.calls[0].plaintext, &body); err != nil {
		t.Fatal(err)
	}
	if body["title"] != "Judul rahasia" || body["body"] != "Isi rahasia" || body["link"] != "/me/inbox" {
		t.Fatalf("payload = %s", p.sender.calls[0].plaintext)
	}
}

// AC46: a push service that answers 500 or fails keeps the notification row and the subscription; the worker
// returns a plain error so River retries. At the deadline the job is cancelled and the rows stay.
func TestPushSendKeepsTheRowsWhileThePushServiceFailsUntilTheDeadline(t *testing.T) { // AC46
	for name, sender := range map[string]*fakeSender{
		"500":           answers(http.StatusInternalServerError, 0),
		"network error": {reply: func(int) (push.Result, error) { return push.Result{}, errors.New("push: request failed: timeout") }},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPushJobEnv(t, sender, "3600", "")
			nID, sID, _ := p.oneSubscription("se", time.Minute)

			err := p.run(nID, sID)

			if err == nil || isCancel(err) {
				t.Fatalf("err = %v, want a plain error that River retries", err)
			}
			if _, snoozed := snoozeOf(err); snoozed {
				t.Fatal("a failure snoozed the job")
			}
			// The deadline passes: the notification is older than the TTL.
			mustExec(t, p.pool, `UPDATE notifications SET created_at = localtimestamp(3) - interval '2 hours' WHERE id = $1`, nID)
			calls := p.sender.count()
			if err := p.run(nID, sID); !isCancel(err) {
				t.Fatalf("after the deadline err = %v, want a cancel", err)
			}
			if p.sender.count() != calls {
				t.Fatal("a job past its deadline sent a request")
			}
			if scanOne[int](t, p.pool, `SELECT count(*)::int FROM notifications WHERE id = $1`, nID) != 1 || !subscriptionExists(t, p.env, sID) {
				t.Fatal("the push failure removed the notification row or the subscription")
			}
		})
	}
}

// AC62: 404 and 410 delete the subscription and cancel the job: no retry.
func TestPushSendDeletesTheSubscriptionOn404And410(t *testing.T) { // AC62
	for _, status := range []int{http.StatusNotFound, http.StatusGone} {
		p := newPushJobEnv(t, answers(status, 0), "3600", "")
		nID, sID, _ := p.oneSubscription("sd", 0)

		err := p.run(nID, sID)

		if !isCancel(err) {
			t.Fatalf("%d: err = %v, want a cancel", status, err)
		}
		if subscriptionExists(t, p.env, sID) {
			t.Fatalf("%d: the row stays", status)
		}
	}
}

// AC63: 429 snoozes for Retry-After (60 s without it) and keeps the row; a delay past the deadline cancels.
func TestPushSendSnoozesOn429(t *testing.T) { // AC63
	for _, c := range []struct {
		name       string
		retryAfter time.Duration
		age        time.Duration
		want       time.Duration
		cancel     bool
	}{
		{"Retry-After 90 s", 90 * time.Second, 0, 90 * time.Second, false},
		{"no Retry-After", 0, 0, 60 * time.Second, false},
		{"delay past the deadline", 2 * time.Hour, 0, 0, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newPushJobEnv(t, answers(http.StatusTooManyRequests, c.retryAfter), "3600", "")
			nID, sID, _ := p.oneSubscription("sz", c.age)

			err := p.run(nID, sID)

			if c.cancel {
				if !isCancel(err) {
					t.Fatalf("err = %v, want a cancel", err)
				}
			} else if got, ok := snoozeOf(err); !ok || got != c.want {
				t.Fatalf("err = %v, want a snooze of %v", err, c.want)
			}
			if !subscriptionExists(t, p.env, sID) {
				t.Fatal("a 429 removed the row")
			}
		})
	}
}

// AC64: other 4xx cancel the job and keep the row. The log has the status and the host, never the endpoint.
func TestPushSendCancelsOnOtherClientErrorsAndLogsNoEndpoint(t *testing.T) { // AC64
	for _, status := range []int{http.StatusBadRequest, http.StatusForbidden, http.StatusUnauthorized, http.StatusRequestEntityTooLarge} {
		p := newPushJobEnv(t, answers(status, 0), "3600", "")
		nID, sID, endpoint := p.oneSubscription("sx", 0)

		err := p.run(nID, sID)

		if !isCancel(err) {
			t.Fatalf("%d: err = %v, want a cancel", status, err)
		}
		if !subscriptionExists(t, p.env, sID) {
			t.Fatalf("%d: the row was deleted", status)
		}
		logs := p.logs.String()
		if strings.Contains(logs, endpoint) || strings.Contains(logs, "/send/sx") {
			t.Fatalf("%d: the log carries the endpoint: %s", status, logs)
		}
		if !strings.Contains(logs, "push.example.test") || !strings.Contains(logs, "status=") {
			t.Fatalf("%d: the log has no host or status: %s", status, logs)
		}
	}
}

// AC65: a row with a stale vapid_key_id is deleted and nothing is sent.
func TestPushSendDeletesARowOfAnotherVAPIDKeyAndSendsNothing(t *testing.T) { // AC65
	p := newPushJobEnv(t, &fakeSender{}, "3600", "")
	p.account("sk")
	seedNotification(t, p.env, "n-sk", "sk", "T", "M", 0)
	sID := seedSubscription(t, p.env, "sk", "https://push.example.test/send/sk", "0000-an-older-key")

	err := p.run("n-sk", sID)

	if !isCancel(err) {
		t.Fatalf("err = %v, want a cancel", err)
	}
	if p.sender.count() != 0 {
		t.Fatal("a stale key sent a request")
	}
	if subscriptionExists(t, p.env, sID) {
		t.Fatal("the stale row stays")
	}
}

// AC57: an endpoint whose host resolves to a non-public address is deleted.
func TestPushSendDeletesTheSubscriptionOfABlockedAddress(t *testing.T) { // AC57
	p := newPushJobEnv(t, &fakeSender{reply: func(int) (push.Result, error) { return push.Result{}, push.ErrBlockedAddress }}, "3600", "")
	nID, sID, _ := p.oneSubscription("sb", 0)

	err := p.run(nID, sID)

	if !isCancel(err) {
		t.Fatalf("err = %v, want a cancel", err)
	}
	if subscriptionExists(t, p.env, sID) {
		t.Fatal("the row of a blocked address stays")
	}
}

// AC74, BR38: the endpoint moves to another account between the enqueue and the run. The fan-out job inserts the
// send job; the move comes after it; the send job then sends nothing and the row stays with its new owner.
func TestPushSendOfAMovedSubscriptionSendsNothing(t *testing.T) { // AC74
	p := newPushJobEnv(t, &fakeSender{}, "3600", "")
	p.account("m1")
	p.account("m2")
	seedNotification(t, p.env, "n-m1", "m1", "T", "M", 0)
	sID := seedSubscription(t, p.env, "m1", "https://push.example.test/send/m", currentKeyID(t))
	fan := newFanout(t, p.env)
	if err := fan.Work(context.Background(),
		&river.Job[notify.FanoutArgs]{JobRow: &rivertype.JobRow{ID: 1}, Args: notify.FanoutArgs{NotificationIDs: []string{"n-m1"}}}); err != nil {
		t.Fatal(err)
	}
	if got := sendJobPairs(t, p.env); len(got) != 1 || got[0] != "n-m1/"+sID {
		t.Fatalf("send jobs = %v, want the one queued job", got)
	}

	// The move: the same endpoint, registered by another account (BR38).
	mustExec(t, p.pool, `UPDATE push_subscriptions SET account_id = 'm2' WHERE id = $1`, sID)
	err := p.run("n-m1", sID)

	if !isCancel(err) {
		t.Fatalf("err = %v, want a cancel", err)
	}
	if p.sender.count() != 0 {
		t.Fatal("a queued job sent to a subscription of another account")
	}
	if got := scanOne[string](t, p.pool, `SELECT account_id FROM push_subscriptions WHERE id = $1`, sID); got != "m2" {
		t.Fatalf("owner = %s, want the new owner to keep the row", got)
	}
}

// J06: a job with no value of the TTL cancels (fail closed); a bad payload cancels; a worker with no sender cancels.
func TestPushSendCancelsWhatNoRetryCanFix(t *testing.T) {
	t.Run("missing push_ttl_seconds", func(t *testing.T) {
		p := newPushJobEnv(t, &fakeSender{}, "", "")
		nID, sID, _ := p.oneSubscription("st", 0)

		err := p.run(nID, sID)

		if !isCancel(err) || p.sender.count() != 0 {
			t.Fatalf("err = %v, sends = %d, want a cancel and no send", err, p.sender.count())
		}
		if !subscriptionExists(t, p.env, sID) {
			t.Fatal("a missing TTL removed the row")
		}
	})
	t.Run("empty args", func(t *testing.T) {
		p := newPushJobEnv(t, &fakeSender{}, "3600", "")
		if err := p.run("", ""); !isCancel(err) {
			t.Fatalf("err = %v, want a cancel", err)
		}
	})
	t.Run("no sender (push is off)", func(t *testing.T) {
		p := newPushJobEnv(t, &fakeSender{}, "3600", "")
		nID, sID, _ := p.oneSubscription("sn", 0)
		p.worker.sender = nil
		if err := p.run(nID, sID); !isCancel(err) {
			t.Fatalf("err = %v, want a cancel", err)
		}
		if !subscriptionExists(t, p.env, sID) {
			t.Fatal("a worker with no sender removed the row")
		}
	})
}
