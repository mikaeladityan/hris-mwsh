package announcement

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

const (
	remindJobID = "announcement-remind"

	// remindBatchSize bounds the reminders of one run. The rest waits for the next hourly run (S22).
	remindBatchSize = 500
)

// RemindResult counts what one run of the reminder job did.
type RemindResult struct {
	Sent    int // reminders written
	Early   bool
	Skipped int // rows that another run sent first
}

// settingJSON reads a Settings value as JSON. A key with no version answers an error, so the job fails closed (BR25).
func (s *Service) settingJSON(ctx context.Context, d store.DBTX, key settings.Key, into any) error {
	got, err := s.reader.Resolve(ctx, d, key, settings.Subject{}, s.businessDate())
	if errors.Is(err, settings.ErrNoValue) {
		return fmt.Errorf("announcement: the parameter %s has no value in Settings", key)
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(got.Value, into); err != nil {
		return fmt.Errorf("announcement: read %s: %w", key, err)
	}
	return nil
}

// RemindDue sends the acknowledgement reminders that are due (BR22, DD7, AC40, AC41, AC56). A run does nothing
// before `announcement.reminder_hour` of the day. At or after that hour it sends, for each PUBLISHED version with a due
// date and each offset of `announcement.reminder_offsets`, one reminder to each ACTIVE recipient that has not
// acknowledged, on the day that is `offset` days before the due date. A run that missed the hour sends later the same
// day. The reminder row is the guard: it commits with the notification, so a rerun or a parallel run sends nothing twice.
func (s *Service) RemindDue(ctx context.Context) (RemindResult, error) {
	var offsets struct {
		Days []int32 `json:"days"`
	}
	if err := s.settingJSON(ctx, s.pool, KeyReminderOffsets, &offsets); err != nil {
		return RemindResult{}, err
	}
	var hour int
	if err := s.settingJSON(ctx, s.pool, KeyReminderHour, &hour); err != nil {
		return RemindResult{}, err
	}
	if s.now().In(s.zone).Hour() < hour {
		return RemindResult{Early: true}, nil
	}
	if len(offsets.Days) == 0 {
		return RemindResult{}, nil
	}

	var res RemindResult
	err := s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		today := pgDate(businessDateOf(s.now(), s.zone))
		rows, err := q.ListDueReminders(ctx, store.ListDueRemindersParams{Offsets: offsets.Days, BusinessDate: today, RowLimit: remindBatchSize})
		if err != nil {
			return fmt.Errorf("list due reminders: %w", err)
		}
		type group struct {
			announcementID string
			title, due     string
			accounts       []string
		}
		var order []string
		groups := map[string]*group{}
		for _, row := range rows {
			n, err := q.InsertReminder(ctx, store.InsertReminderParams{VersionID: row.VersionID, RecipientID: row.RecipientID, OffsetDays: row.OffsetDays})
			if err != nil {
				return fmt.Errorf("insert reminder: %w", err)
			}
			if n == 0 {
				res.Skipped++ // a parallel run owns this reminder
				continue
			}
			g := groups[row.VersionID]
			if g == nil {
				g = &group{announcementID: row.AnnouncementID, title: row.Title, due: formatDate(row.DueDate)}
				groups[row.VersionID] = g
				order = append(order, row.VersionID)
			}
			g.accounts = append(g.accounts, row.AccountID)
			res.Sent++
		}
		for _, versionID := range order {
			g := groups[versionID]
			title, message, err := templateText(ctx, q, TemplateReminderNotice, today, map[string]string{"title": g.title, "due_date": g.due})
			if err != nil {
				return err
			}
			if err := s.pusher(ctx).InsertAndPush(ctx, tx, today.Time, g.accounts, title, message, "/me/announcements/"+g.announcementID); err != nil {
				return fmt.Errorf("write reminders: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return RemindResult{}, err
	}
	return res, nil
}

// RemindWorker runs the hourly reminder job.
type RemindWorker struct {
	river.WorkerDefaults[RemindArgs]
	svc *Service
}

// Work sends the due reminders. An error makes River retry the run; the reminder rows make the retry safe.
func (w *RemindWorker) Work(ctx context.Context, _ *river.Job[RemindArgs]) error {
	res, err := w.svc.RemindDue(ctx)
	if err != nil {
		return err
	}
	if recErr := river.RecordOutput(ctx, res); recErr != nil {
		w.svc.logWarn(ctx, "announcement remind: record output", "error", recErr.Error())
	}
	return nil
}

// hourlySchedule runs at minute 0 of every hour (J09). The reminder hour is a Settings value that each run reads, so
// the schedule holds no business value.
type hourlySchedule struct{}

// Next returns the first full hour after current.
func (hourlySchedule) Next(current time.Time) time.Time {
	return current.Truncate(time.Hour).Add(time.Hour)
}
