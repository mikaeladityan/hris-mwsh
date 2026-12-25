package me

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/push"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// defaultSnooze is the wait after a 429 that has no Retry-After header (flow.md → Send result table).
const defaultSnooze = 60 * time.Second

// PushFanoutWorker turns the new notification rows into one send job for each subscription (BR34).
type PushFanoutWorker struct {
	river.WorkerDefaults[notify.FanoutArgs]
	pool *pgxpool.Pool
	log  *slog.Logger
	// client returns the River client that inserts the send jobs. In the worker process it is the client of the
	// job context; a test replaces it with an insert-only client.
	client func(ctx context.Context) (*river.Client[pgx.Tx], error)
}

// NewPushFanoutWorker builds the fan-out worker.
func NewPushFanoutWorker(pool *pgxpool.Pool, log *slog.Logger) *PushFanoutWorker {
	return &PushFanoutWorker{pool: pool, log: log, client: river.ClientFromContextSafely[pgx.Tx]}
}

// Work inserts the send jobs. The send jobs are unique by args, so a retry of this job inserts none twice (J03).
// An account with no subscription gets no job.
func (w *PushFanoutWorker) Work(ctx context.Context, job *river.Job[notify.FanoutArgs]) error {
	ids := job.Args.NotificationIDs
	if len(ids) == 0 {
		return river.JobCancel(errors.New("me: push fan-out payload has no notification id"))
	}
	if len(ids) > notify.MaxFanoutNotifications {
		return river.JobCancel(fmt.Errorf("me: push fan-out names %d notifications, the most is %d", len(ids), notify.MaxFanoutNotifications))
	}
	// The cap of devices for each account bounds the rows (S22): no job reads more than this many.
	limit := len(ids) * maxPushDevices
	targets, err := store.New(w.pool).ListPushTargets(ctx, store.ListPushTargetsParams{NotificationIds: ids, MaxRows: int64(limit)})
	if err != nil {
		return fmt.Errorf("me: list push targets: %w", err)
	}
	if len(targets) == limit {
		w.log.WarnContext(ctx, "push fan-out reached its row bound", "notifications", len(ids), "bound", limit)
	}
	if len(targets) == 0 {
		w.log.InfoContext(ctx, "push fan-out: no subscription", "notifications", len(ids))
		return nil
	}
	client, err := w.client(ctx)
	if err != nil {
		return fmt.Errorf("me: push fan-out has no River client: %w", err)
	}
	params := make([]river.InsertManyParams, len(targets))
	for i, t := range targets {
		params[i] = river.InsertManyParams{Args: notify.SendArgs{NotificationID: t.NotificationID, SubscriptionID: t.SubscriptionID}}
	}
	if _, err := client.InsertMany(ctx, params); err != nil {
		return fmt.Errorf("me: insert push send jobs: %w", err)
	}
	w.log.InfoContext(ctx, "push fan-out", "notifications", len(ids), "send_jobs", len(targets))
	return nil
}

// PushSendWorker sends one Web Push message to one subscription (BR41).
type PushSendWorker struct {
	river.WorkerDefaults[notify.SendArgs]
	pool   *pgxpool.Pool
	reader *settings.Reader
	// sender is nil when the VAPID settings are missing: the job then cancels.
	sender push.Sender
	// keyID is the id of the configured VAPID public key; a row with another id is stale (BR42).
	keyID string
	zone  *time.Location
	now   func() time.Time
	// quietNow gives the "now" of the quiet hours decision from the database instant of the row read and the time
	// that passed since. Production adds the two; a test maps them to its fake clock, because it cannot move the
	// clock of the database.
	quietNow func(rowInstant time.Time, elapsed time.Duration) time.Time
	// settingsDB is the database handle of the quiet hours settings read. It is the pool; a test wraps it to see
	// when that read completes.
	settingsDB store.DBTX
	log        *slog.Logger
}

func newPushSendWorker(pool *pgxpool.Pool, reader *settings.Reader, sender push.Sender, vapidPublicKey string, zone *time.Location, log *slog.Logger) *PushSendWorker {
	id, _ := vapidKeyID(vapidPublicKey) // an unreadable key gives "": every row is then stale and nothing is sent
	return &PushSendWorker{pool: pool, reader: reader, sender: sender, keyID: id, zone: zone, now: time.Now, quietNow: func(rowInstant time.Time, elapsed time.Duration) time.Time { return rowInstant.Add(elapsed) }, settingsDB: pool, log: log}
}

// vapidKeyID is the id that a row stores for a VAPID public key: the lower-case hex SHA-256 of its bytes.
func vapidKeyID(configured string) (string, error) {
	if configured == "" {
		return "", errors.New("me: the VAPID public key is empty")
	}
	raw, err := decodeBase64URL(configured)
	if err != nil {
		return "", fmt.Errorf("me: the VAPID public key is not base64url: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// Work sends the push. The result of the push service maps to an action (flow.md → Send result table).
// A payload or a state that no retry can fix is cancelled (J06). The log never carries the endpoint or a key (S03).
func (w *PushSendWorker) Work(ctx context.Context, job *river.Job[notify.SendArgs]) error {
	args := job.Args
	if args.NotificationID == "" || args.SubscriptionID == "" {
		return river.JobCancel(errors.New("me: push send payload is not valid"))
	}
	if w.sender == nil {
		return w.cancel(ctx, job, "push is off: the VAPID settings are missing")
	}
	q := store.New(w.pool)

	// The owner check: the join reads the subscription only for the account of the notification (BR38, AC74).
	row, err := q.GetPushSendRow(ctx, store.GetPushSendRowParams{NotificationID: args.NotificationID, SubscriptionID: args.SubscriptionID})
	if errors.Is(err, pgx.ErrNoRows) {
		return w.cancel(ctx, job, "the subscription moved to another account or is gone")
	}
	if err != nil {
		return fmt.Errorf("me: read push send row: %w", err)
	}
	readAt := w.now() // the zero of the elapsed time since the row read

	ttl, found, err := w.ttlSeconds(ctx)
	if err != nil {
		return err
	}
	if !found {
		return w.cancel(ctx, job, "notification.push_ttl_seconds has no value")
	}
	// The deadline sits on the same timeline as "now" (quietNow with no time elapsed): the database instant itself.
	deadline, remaining := pushDeadline(w.quietNow(row.DbNow.Time, 0), ttl, row.AgeMicros)
	if remaining <= 0 {
		return w.cancel(ctx, job, "the job is past its deadline")
	}

	if row.VapidKeyID != w.keyID {
		if _, err := q.DeleteStalePushSubscription(ctx, store.DeleteStalePushSubscriptionParams{ID: args.SubscriptionID, VapidKeyID: row.VapidKeyID}); err != nil {
			return fmt.Errorf("me: delete a stale push subscription: %w", err)
		}
		return w.cancel(ctx, job, "the subscription holds another VAPID key; it is deleted")
	}

	// Quiet hours come after the owner, deadline, and key checks, so a wake runs them again (BR52, AC83).
	// The deadline is absolute and exact: the database instant of the row read minus the age plus the TTL (AC79).
	// "Now" is that instant plus the time that passed since the read, measured by the monotonic clock of the worker.
	// The decision reads "now" after the settings read (BR51), and the wait is cut again just before the snooze.
	// The edge of the window may be off by the job latency (seconds): an accepted low risk (user decision 2026-12-25).
	rowInstant := row.DbNow.Time
	nowAt := func() time.Time { return w.quietNow(rowInstant, w.now().Sub(readAt)) }
	wake, suppress, err := w.quietDecision(ctx, nowAt, deadline)
	if err != nil {
		return err
	}
	if suppress {
		return w.cancel(ctx, job, "quiet hours end at or after the deadline; the push is dropped")
	}
	if !wake.IsZero() {
		if wait := wake.Sub(nowAt()); wait > 0 {
			w.log.InfoContext(ctx, "push deferred by quiet hours", "job_id", job.ID, "wait_seconds", int64(wait/time.Second))
			return river.JobSnooze(wait)
		}
		// The window ended while the job read its settings: send now.
	}

	mode, err := w.contentMode(ctx)
	if err != nil {
		return err
	}
	plaintext, err := push.BuildPayload(mode, push.Content{Title: row.Title, Message: row.Message, Link: row.Link.String})
	if err != nil {
		return w.cancel(ctx, job, "the payload cannot be built")
	}

	// Never send after the deadline: the job may have waited (a snooze that resumed late, a slow read). The TTL
	// header is what is left now (AC79). This check takes the later of "now" on the timeline of the row and the
	// wall clock of the worker: `db_now` is the start of the transaction, so the first can run behind real time,
	// and the check must never run behind it.
	checkAt := nowAt()
	if wall := w.now(); wall.After(checkAt) {
		checkAt = wall
	}
	left := deadline.Sub(checkAt)
	if left <= 0 {
		return w.cancel(ctx, job, "the job is past its deadline")
	}

	result, err := w.sender.Send(ctx, push.Subscription{Endpoint: row.Endpoint, P256dh: row.P256dh, Auth: row.Auth},
		plaintext, int(math.Ceil(left.Seconds())))
	switch {
	case errors.Is(err, push.ErrBlockedAddress):
		if _, derr := q.DeletePushSubscriptionByID(ctx, args.SubscriptionID); derr != nil {
			return fmt.Errorf("me: delete a push subscription of a blocked address: %w", derr)
		}
		return w.cancel(ctx, job, "the host resolves to a non-public address; the subscription is deleted")
	case errors.Is(err, push.ErrRedirectRefused):
		return w.cancel(ctx, job, "the push service answered with a redirect", "host", hostOf(row.Endpoint))
	case err != nil:
		return err // the sender strips the endpoint; River retries with back-off until the deadline
	}
	return w.judge(ctx, job, q, row.Endpoint, result, remaining)
}

// judge maps the status of the push service to an action.
func (w *PushSendWorker) judge(ctx context.Context, job *river.Job[notify.SendArgs], q *store.Queries, endpoint string, res push.Result, remaining time.Duration) error {
	status := res.StatusCode
	switch {
	case status >= 200 && status < 300:
		w.log.InfoContext(ctx, "push sent", "job_id", job.ID, "status", status)
		return nil
	case status == 404 || status == 410:
		if _, err := q.DeletePushSubscriptionByID(ctx, job.Args.SubscriptionID); err != nil {
			return fmt.Errorf("me: delete an expired push subscription: %w", err)
		}
		return w.cancel(ctx, job, "the push service says the subscription is gone; it is deleted", "status", status)
	case status == 429:
		wait := res.RetryAfter
		if wait <= 0 {
			wait = defaultSnooze
		}
		if wait >= remaining {
			return w.cancel(ctx, job, "the push service asked for a delay past the deadline", "status", status)
		}
		return river.JobSnooze(wait)
	case status >= 500:
		return fmt.Errorf("me: the push service answered %d", status) // River retries until the deadline
	default:
		return w.cancel(ctx, job, "the push service refused the message", "status", status, "host", hostOf(endpoint))
	}
}

// cancel logs one line with no endpoint and returns the cancel error (J05, J06).
func (w *PushSendWorker) cancel(ctx context.Context, job *river.Job[notify.SendArgs], reason string, attrs ...any) error {
	w.log.WarnContext(ctx, "push send cancelled", append([]any{"job_id", job.ID, "reason", reason}, attrs...)...)
	return river.JobCancel(errors.New("me: push send cancelled: " + reason))
}

// hostOf is the host of an endpoint. It is the only part of the endpoint that a log line may carry.
func hostOf(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// today is the business date of the settings reads.
func (w *PushSendWorker) today() time.Time { return businessDay(w.now(), w.zone) }

// businessDay is the date of now in the zone, as a UTC midnight.
func businessDay(now time.Time, zone *time.Location) time.Time {
	local := now.In(zone)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}

// ttlSeconds reads notification.push_ttl_seconds. found is false while the key has no version (fail closed).
func (w *PushSendWorker) ttlSeconds(ctx context.Context) (int, bool, error) {
	resolved, err := w.reader.Resolve(ctx, w.pool, notify.KeyPushTTLSeconds, settings.Subject{}, w.today())
	if errors.Is(err, settings.ErrNoValue) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("me: read %s: %w", notify.KeyPushTTLSeconds, err)
	}
	var ttl int
	if err := json.Unmarshal(resolved.Value, &ttl); err != nil || ttl < 1 {
		return 0, false, nil // the schema forbids this value: fail closed
	}
	return ttl, true, nil
}

// quietDecision applies quiet hours to a push that is about to be sent (BR51 to BR54). It returns the wake time (an
// absolute instant on the clock of `nowAt`) when the push falls inside the window and the window end is before the
// deadline, and suppress when the end is at or after the deadline. A zero wake and no suppress mean: send now. A key
// with no version, a disabled window, and a stored value that the rules refuse each mean send now (fail open, BR54,
// AB14): a settings problem never drops a push. `nowAt` is called after the settings read, so a window that starts
// during the read still applies (BR51).
func (w *PushSendWorker) quietDecision(ctx context.Context, nowAt func() time.Time, deadline time.Time) (wake time.Time, suppress bool, err error) {
	resolved, err := w.reader.Resolve(ctx, w.settingsDB, notify.KeyQuietHours, settings.Subject{}, w.today())
	if errors.Is(err, settings.ErrNoValue) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("me: read %s: %w", notify.KeyQuietHours, err)
	}
	window, err := notify.ParseQuietHours(resolved.Value)
	if err != nil {
		// The error text names no stored value (S03).
		w.log.WarnContext(ctx, "quiet hours value is not valid; the push is sent", "reason", err.Error())
		return time.Time{}, false, nil
	}
	now := nowAt()
	wait, suppress := quietWait(window, now, deadline)
	if suppress {
		return time.Time{}, true, nil
	}
	if wait > 0 {
		return now.Add(wait), false, nil
	}
	return time.Time{}, false, nil
}

// pushDeadline is the absolute deadline of a push (`created_at + ttl`) and the time that is left at the read. Both
// come from exact values: the database instant and the age in whole microseconds (AC79).
func pushDeadline(rowInstant time.Time, ttlSeconds int, ageMicros int64) (deadline time.Time, remaining time.Duration) {
	remaining = time.Duration(ttlSeconds)*time.Second - time.Duration(ageMicros)*time.Microsecond
	return rowInstant.Add(remaining), remaining
}

// quietWait is the pure part of quietDecision: the wait or the suppress for a run at `now` with an absolute
// `deadline`. A window end equal to the deadline suppresses (AC79).
func quietWait(window notify.QuietHours, now, deadline time.Time) (wait time.Duration, suppress bool) {
	if !window.InWindow(now) {
		return 0, false
	}
	end, ok := window.WindowEnd(now)
	if !ok || !end.After(now) {
		return 0, false
	}
	if !end.Before(deadline) {
		return 0, true
	}
	return end.Sub(now), false
}

// contentMode reads notification.push_content_mode. A key with no version gives the generic mode: a security
// invariant of the code, not a business value (AC77).
func (w *PushSendWorker) contentMode(ctx context.Context) (push.ContentMode, error) {
	resolved, err := w.reader.Resolve(ctx, w.pool, notify.KeyPushContentMode, settings.Subject{}, w.today())
	if errors.Is(err, settings.ErrNoValue) {
		return push.ModeGeneric, nil
	}
	if err != nil {
		return "", fmt.Errorf("me: read %s: %w", notify.KeyPushContentMode, err)
	}
	var mode string
	if err := json.Unmarshal(resolved.Value, &mode); err != nil {
		return push.ModeGeneric, nil
	}
	return push.ParseContentMode(mode), nil
}

// RegisterJobs adds the push workers to workers (J01). The worker process builds the sender once and passes it
// here; a nil sender (no VAPID settings) makes every send job cancel. The send worker has its own Settings
// reader: the worker process has no Pusher.
func RegisterJobs(workers *river.Workers, d deps.Deps, sender push.Sender) error {
	zone := pushZone(d.Config.BusinessTimeZone)
	log := d.Logger
	if log == nil {
		log = slog.Default()
	}
	if err := river.AddWorkerSafely(workers, NewPushFanoutWorker(d.Pool, log)); err != nil {
		return fmt.Errorf("me: register push fan-out worker: %w", err)
	}
	send := newPushSendWorker(d.Pool, settings.NewReader(), sender, d.Config.VAPIDPublicKey, zone, log)
	if d.Now != nil {
		send.now = d.Now
	}
	if err := river.AddWorkerSafely(workers, send); err != nil {
		return fmt.Errorf("me: register push send worker: %w", err)
	}
	return nil
}
