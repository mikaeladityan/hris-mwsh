package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/activitylog"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
)

// BR42: the worker builds a sender only when the VAPID settings are present.
func TestBuildPushSenderIsNilWithoutVAPIDSettings(t *testing.T) {
	sender, err := buildPushSender(config.Config{})
	if err != nil || sender != nil {
		t.Fatalf("sender = %v, err = %v, want nil and nil while push is off", sender, err)
	}
}

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "cmdworker"))
}

// noStorage is the object storage of a test that stores nothing.
type noStorage struct{}

func (noStorage) Put(context.Context, string, []byte, string) error                 { return nil }
func (noStorage) Delete(context.Context, string) error                              { return nil }
func (noStorage) PresignGet(context.Context, string, time.Duration) (string, error) { return "", nil }

// strangerArgs is a job kind that no module registered.
type strangerArgs struct{}

func (strangerArgs) Kind() string { return "stranger" }

// towire-r1-s0-F1 (J01, J09): each periodic job of the time off modules is registered once, by its own ID. A count alone
// passes when one module's schedules replace another's. RemoveByID reports whether the client held the ID, so a second
// removal of the same ID must fail.
func TestWorkerRegistersEachTimeOffPeriodicJobOnce(t *testing.T) {
	pool := dbtest.Pool(t)
	workers, periodic, err := buildJobs(config.Config{RefreshTokenRetentionDays: 30}, pool, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, noStorage{})
	if err != nil {
		t.Fatal(err)
	}
	client, err := jobs.NewWorkerClient(pool, workers, periodic)
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{
		"leave-annual-grant", "leave-lot-expiry",
		"permohonan-expire-cron", "permohonan-escalate-cron",
		"overtime-order-expire", "overtime-order-escalate", "overtime-realization", "overtime-holiday-propose",
	} {
		if !client.PeriodicJobs().RemoveByID(id) {
			t.Errorf("periodic job %q is not registered", id)
		}
		if client.PeriodicJobs().RemoveByID(id) {
			t.Errorf("periodic job %q is registered more than once", id)
		}
	}
}

// ADR 0034: cmd/worker registers the worker of every job kind and the periodic job of each cleanup.
// River refuses an insert of a kind that has no worker, so an insert proves the registration.
func TestWorkerRegistersEveryJobKind(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	if err := jobs.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{RefreshTokenRetentionDays: 30}
	workers, periodic, err := buildJobs(cfg, pool, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, noStorage{})
	if err != nil {
		t.Fatal(err)
	}
	if len(periodic) != 25 {
		t.Fatalf("periodic jobs = %d, want 25 (overtime order expire, overtime order escalate, overtime realization, overtime holiday propose, permohonan expire, permohonan escalate, leave annual grant, leave lot expiry,refresh token cleanup, activity log retention, settings expiry, employee start, employee import cleanup, employee password deadline, Jabatan sync, contract expiry, announcement publish due, announcement expire due, announcement remind, calendar expiry, calendar source sync, import run cleanup, attendance status rebuild, attendance evidence retention, attendance attempts cleanup)", len(periodic))
	}
	client, err := jobs.NewWorkerClient(pool, workers, periodic)
	if err != nil {
		t.Fatal(err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, tc := range []struct {
		name    string
		args    river.JobArgs
		wantErr bool
	}{
		{"refresh token cleanup", auth.CleanupArgs{}, false},
		{"activity log cleanup", activitylog.CleanArgs{Days: 400, ActorEmail: "a@example.test"}, false},
		{"settings step escalation", settings.StepEscalationArgs{ChangeID: "c1", StepOrder: 1}, false},
		{"settings expiry", settings.ExpireChangesArgs{}, false},
		{"calendar step escalation", calendar.StepEscalationArgs{ChangeID: "c1", StepOrder: 1}, false},
		{"calendar expiry", calendar.ExpireChangesArgs{}, false},
		{"calendar source sync", calendar.SourceSyncArgs{RunID: "r1"}, false},
		{"employee start", employee.StartArgs{}, false},
		{"employee import cleanup", employee.ImportCleanupArgs{}, false},
		{"employee password deadline", employee.PasswordDeadlineArgs{}, false},
		{"organization Jabatan sync", organization.JabatanSyncArgs{}, false},
		{"organization contract expiry", organization.ExpiryArgs{}, false},
		{"announcement publish due", announcement.PublishDueArgs{}, false},
		{"announcement expire due", announcement.ExpireDueArgs{}, false},
		{"announcement notify chunk", announcement.NotifyArgs{AnnouncementID: "a1", VersionID: "v1"}, false},
		{"announcement remind", announcement.RemindArgs{}, false},
		{"privacy notice publish notify", privacynotice.PublishNotifyArgs{VersionID: "v1"}, false},
		{"privacy notice step escalation", privacynotice.StepEscalationArgs{VersionID: "v1", Round: 1, StepOrder: 1}, false},
		{"push fan-out", notify.FanoutArgs{NotificationIDs: []string{"n1"}}, false},
		{"push send", notify.SendArgs{NotificationID: "n1", SubscriptionID: "s1"}, false},
		{"import run cleanup", importrun.CleanupArgs{}, false},
		{"attendance status rebuild", attendance.StatusRebuildArgs{}, false},
		{"attendance evidence retention", attendance.EvidenceRetentionArgs{RunDate: "2027-01-05"}, false},
		{"attendance attempts cleanup", attendance.AttemptsCleanupArgs{RunDate: "2027-01-05"}, false},
		{"leave annual grant", leave.GrantArgs{RunDate: "2027-01-05"}, false},
		{"leave lot expiry", leave.ExpiryArgs{RunDate: "2027-01-05"}, false},
		{"leave adjustment import", leave.AdjustImportArgs{ImportID: "i1", OwnerAccountID: "a1"}, false},
		{"permohonan expire", permohonan.ExpireArgs{}, false},
		{"permohonan escalate", permohonan.EscalateArgs{}, false},
		{"a kind nobody registered", strangerArgs{}, true},
	} {
		sp, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, err = client.InsertTx(ctx, sp, tc.args, nil)
		_ = sp.Rollback(ctx)
		if (err != nil) != tc.wantErr {
			t.Errorf("%s: insert error = %v, wantErr %v", tc.name, err, tc.wantErr)
		}
	}
}
