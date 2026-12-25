package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The three Settings parameters of the push job (BR35). The catalog entries live in module me (plan
// T16); the keys live here because the enqueue step and the send worker both read them. Each key
// literal reaches a Parameter literal of a catalog, as the archtest of BR35 requires.
var (
	// KeyPushTypes is the list of notification types that push: {"types":["GENERAL"]}.
	KeyPushTypes = settings.NewKey("notification.push_types")
	// KeyPushContentMode is "generic" or "full": how much text a push shows. It is sensitive.
	KeyPushContentMode = settings.NewKey("notification.push_content_mode")
	// KeyPushTTLSeconds is how long a push service may hold a message, in seconds.
	KeyPushTTLSeconds = settings.NewKey("notification.push_ttl_seconds")
	// KeyQuietHours is the daily window in which the send worker defers a push (BR49). The window rules
	// are in quiethours.go; the catalog entry of module me sets CheckQuietHours as its Check hook.
	KeyQuietHours = settings.NewKey("notification.quiet_hours")
)

// TypeGeneral is the type of every notification that Insert writes: the column default. It is the value
// that the list of KeyPushTypes must hold for a push (BR35).
const TypeGeneral = "GENERAL"

const (
	fanoutMaxAttempts = 3
	// sendMaxAttempts lets River retry a failed send with its default back-off until the TTL deadline:
	// the worker cancels the job at the deadline (flow.md → Jobs).
	sendMaxAttempts = 25
)

// liveStates are the states in which a unique job blocks a second insert. `completed` is left out.
var liveStates = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateRetryable, rivertype.JobStateScheduled,
}

// MaxFanoutNotifications is the most notification ids that one fan-out job names (S22). The cap of
// subscriptions for each account bounds the rows that the job reads. InsertAndPush splits a larger write
// into several jobs, and the worker cancels a job that names more.
const MaxFanoutNotifications = 100

// FanoutArgs is the payload of the fan-out job: the ids of the new notification rows. Ids only (J04).
type FanoutArgs struct {
	NotificationIDs []string `json:"notification_ids"`
}

// Kind is the job kind name (platform/jobs).
func (FanoutArgs) Kind() string { return jobs.KindNotificationPushFanout }

// InsertOpts sets the attempts. The job only inserts send jobs, and those are unique, so a retry is safe.
func (FanoutArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: fanoutMaxAttempts}
}

// SendArgs is the payload of the send job: one notification and one subscription. Ids only (J04).
type SendArgs struct {
	NotificationID string `json:"notification_id"`
	SubscriptionID string `json:"subscription_id"`
}

// Kind is the job kind name (platform/jobs).
func (SendArgs) Kind() string { return jobs.KindNotificationPushSend }

// InsertOpts makes one push for each notification and subscription (J03).
func (SendArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: sendMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: liveStates},
	}
}

// Pusher adds a push fan-out job to a notification write. Build one per process. A nil Pusher, a
// Pusher with no Jobs client, no Reader, or Enabled false inserts no job: Insert behaviour only.
type Pusher struct {
	// Jobs is the River client that inserts the fan-out job (nil in a process that inserts none).
	Jobs *river.Client[pgx.Tx]
	// Reader reads the Settings parameters.
	Reader *settings.Reader
	// Enabled is true when the VAPID settings are present (config.Config.PushEnabled, BR42).
	Enabled bool
}

// InsertAndPush writes the notifications like Insert, then inserts one fan-out job in the same
// transaction (BR34): a rollback removes the rows and the job. It inserts no job when the VAPID keys
// are missing, the process has no client, or the Settings list of types does not hold GENERAL. It
// also inserts none when that list has no version (fail closed): push stays off until a value exists,
// and a settings problem never fails the change of the writer (BR33). today is the business date.
func (p *Pusher) InsertAndPush(ctx context.Context, tx pgx.Tx, today time.Time, accountIDs []string, title, message, link string) error {
	ids, err := insertRows(ctx, tx, accountIDs, title, message, link)
	if err != nil || len(ids) == 0 {
		return err
	}
	if p == nil || p.Jobs == nil || p.Reader == nil || !p.Enabled {
		return nil
	}
	listed, err := p.typePushes(ctx, tx, today)
	if err != nil || !listed {
		return err
	}
	// One job names at most MaxFanoutNotifications rows, so a job reads a bounded number of subscriptions (S22).
	var params []river.InsertManyParams
	for chunk := range slices.Chunk(ids, MaxFanoutNotifications) {
		params = append(params, river.InsertManyParams{Args: FanoutArgs{NotificationIDs: chunk}})
	}
	if _, err := p.Jobs.InsertManyTx(ctx, tx, params); err != nil {
		return fmt.Errorf("notify: insert the push fan-out jobs: %w", err)
	}
	return nil
}

// typePushes reads the list of types. A missing version or a value of another shape means no push.
func (p *Pusher) typePushes(ctx context.Context, tx pgx.Tx, today time.Time) (bool, error) {
	resolved, err := p.Reader.Resolve(ctx, tx, KeyPushTypes, settings.Subject{}, today)
	if errors.Is(err, settings.ErrNoValue) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("notify: read %s: %w", KeyPushTypes, err)
	}
	var value struct {
		Types []string `json:"types"`
	}
	if err := json.Unmarshal(resolved.Value, &value); err != nil {
		return false, nil // the schema forbids this shape: fail closed, never fail the writer
	}
	return slices.Contains(value.Types, TypeGeneral), nil
}
