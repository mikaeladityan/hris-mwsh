package announcement

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
)

// NotifyChunkSize is the number of recipients of one notify chunk. It is the cap of one push fan-out job, so a chunk
// never names more notification rows than `notify.MaxFanoutNotifications` (S22, AC38).
const NotifyChunkSize = notify.MaxFanoutNotifications

const noDueDate = "-"

// formatDate writes a due date as dd/mm/yyyy for the notification text.
func formatDate(d pgtype.Date) string {
	if !d.Valid {
		return noDueDate
	}
	return d.Time.Format("02/01/2006")
}

// pusher is the notify.Pusher of this run: the client of the worker, the Settings reader, and the VAPID switch.
func (s *Service) pusher(ctx context.Context) *notify.Pusher {
	return &notify.Pusher{Jobs: s.jobsClient(ctx), Reader: s.reader, Enabled: s.pushEnabled}
}

// templateText renders the Settings template of a notification. A template with no version is a Settings gap, so it
// answers an error (fail closed): the caller retries and the text never comes from code (DD3).
func templateText(ctx context.Context, q *store.Queries, key string, on pgtype.Date, values map[string]string) (title, message string, err error) {
	tpl, err := q.GetEffectiveTemplate(ctx, store.GetEffectiveTemplateParams{TemplateKey: key, OnDate: on})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", fmt.Errorf("announcement: the template %s has no version", key)
	}
	if err != nil {
		return "", "", err
	}
	return renderTemplate(tpl.Title, values), renderTemplate(tpl.Body, values), nil
}

// NotifyChunk writes the publish notifications of one chunk of recipients (BR21, flow.md → Jobs, N8). The chunk
// writes its rows, queues the next chunk with InsertTx, and completes its own job with JobCompleteTx in one
// transaction, so a retry never repeats a committed chunk and a failure never leaves a half chunk.
func (s *Service) NotifyChunk(ctx context.Context, job *river.Job[NotifyArgs]) error {
	args := job.Args
	return s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		version, err := q.GetVersion(ctx, store.GetVersionParams{ID: args.VersionID, AnnouncementID: args.AnnouncementID})
		if errors.Is(err, pgx.ErrNoRows) {
			return s.completeChunk(ctx, tx, job)
		}
		if err != nil {
			return err
		}
		// A version that is no longer the PUBLISHED one (superseded, expired, archived) gets no notice.
		if version.Status != store.AnnouncementVersionStatusPUBLISHED {
			return s.completeChunk(ctx, tx, job)
		}

		rows, err := q.ListRecipientAccountIDs(ctx, store.ListRecipientAccountIDsParams{
			AnnouncementID: args.AnnouncementID, AfterRecipientID: args.After, RowLimit: NotifyChunkSize,
		})
		if err != nil {
			return fmt.Errorf("list recipient accounts: %w", err)
		}
		if len(rows) > 0 {
			today := pgDate(businessDateOf(s.now(), s.zone))
			title, message, err := templateText(ctx, q, TemplatePublishedNotice, today, map[string]string{
				"title": version.Title, "due_date": formatDate(version.DueDate),
			})
			if err != nil {
				return err
			}
			accounts := make([]string, len(rows))
			for i, row := range rows {
				accounts[i] = row.AccountID
			}
			link := "/me/announcements/" + args.AnnouncementID
			if err := s.pusher(ctx).InsertAndPush(ctx, tx, today.Time, accounts, title, message, link); err != nil {
				return fmt.Errorf("write notifications: %w", err)
			}
		}
		if len(rows) == NotifyChunkSize {
			client := s.jobsClient(ctx)
			if client == nil {
				return errors.New("announcement: the River client is not set")
			}
			next := NotifyArgs{AnnouncementID: args.AnnouncementID, VersionID: args.VersionID, After: rows[len(rows)-1].RecipientID}
			if _, err := client.InsertTx(ctx, tx, next, nil); err != nil {
				return fmt.Errorf("insert the next notify chunk: %w", err)
			}
		}
		return s.completeChunk(ctx, tx, job)
	})
}

// completeChunk completes the job in the transaction of its writes (J03).
func (s *Service) completeChunk(ctx context.Context, tx pgx.Tx, job *river.Job[NotifyArgs]) error {
	if _, err := river.JobCompleteTx[*riverpgxv5.Driver](ctx, tx, job); err != nil {
		return fmt.Errorf("complete the notify chunk: %w", err)
	}
	return nil
}

// NotifyWorker runs one notify chunk.
type NotifyWorker struct {
	river.WorkerDefaults[NotifyArgs]
	svc *Service
}

// Work writes the chunk. An error makes River retry the chunk (3 attempts); the publish and the rows stay (BR21).
func (w *NotifyWorker) Work(ctx context.Context, job *river.Job[NotifyArgs]) error {
	return w.svc.NotifyChunk(ctx, job)
}
