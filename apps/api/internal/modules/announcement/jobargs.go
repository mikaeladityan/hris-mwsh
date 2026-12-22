package announcement

import (
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// notifyMaxAttempts is the retry limit of a notify chunk (flow.md → Jobs). A failure leaves the publish as it is (BR21).
const notifyMaxAttempts = 3

// PublishDueArgs is the payload of the periodic job that publishes the due SCHEDULED versions. It has no field.
type PublishDueArgs struct{}

// Kind is the job kind name (platform/jobs).
func (PublishDueArgs) Kind() string { return jobs.KindAnnouncementPublishDue }

// InsertOpts: three attempts, and one run at a time. A finished run does not block the next tick (J03, J05).
func (PublishDueArgs) InsertOpts() river.InsertOpts { return dueInsertOpts() }

func dueInsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts: river.UniqueOpts{ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		}},
	}
}

// ExpireDueArgs is the payload of the periodic job that expires the PUBLISHED versions whose display end passed.
type ExpireDueArgs struct{}

// Kind is the job kind name (platform/jobs).
func (ExpireDueArgs) Kind() string { return jobs.KindAnnouncementExpireDue }

// InsertOpts: see PublishDueArgs.
func (ExpireDueArgs) InsertOpts() river.InsertOpts { return dueInsertOpts() }

// RemindArgs is the payload of the periodic reminder job.
type RemindArgs struct{}

// InsertOpts: see PublishDueArgs.
func (RemindArgs) InsertOpts() river.InsertOpts { return dueInsertOpts() }

// Kind is the job kind name (platform/jobs).
func (RemindArgs) Kind() string { return jobs.KindAnnouncementRemind }

// NotifyArgs is the payload of one notify chunk: the ids only (J04). After is the last recipient id of the previous
// chunk, empty for the first chunk. The unique rule is the args, so one chunk of one version exists once (N8).
type NotifyArgs struct {
	AnnouncementID string `json:"announcement_id"`
	VersionID      string `json:"version_id"`
	After          string `json:"after"`
}

// Kind is the job kind name (platform/jobs).
func (NotifyArgs) Kind() string { return jobs.KindAnnouncementNotify }

// InsertOpts sets the attempts and makes a chunk unique by its args, in every job state, so a retried publish never
// queues a chunk twice (J03).
func (NotifyArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: notifyMaxAttempts, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}
