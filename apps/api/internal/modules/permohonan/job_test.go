package permohonan

// Pure tests of the two jobs (plan T49): the kinds, the schedules, the unique period, and the expire moment of BR18.
// The tests that need the database are in job_expire_db_test.go and job_escalate_db_test.go.

import (
	"context"
	"testing"
	"time"

	"github.com/riverqueue/river"

	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

type noPlacement struct{}

func (noPlacement) EffectivePlacement(context.Context, dbstore.DBTX, string, time.Time) (settings.Placement, bool, error) {
	return settings.Placement{}, false, nil
}

// BR18, AC18 (tobp2-r1-r1-s7-F1): the registration fails at start when the settings reader is missing.
func TestRegisterJobsRefusesNilSettings(t *testing.T) {
	_, err := RegisterJobs(river.NewWorkers(), deps.Deps{}, JobPorts{Ledger: fakeLedger{}, Placement: noPlacement{}})
	if err == nil {
		t.Fatal("RegisterJobs accepted a nil Settings reader")
	}
}

func TestEscalateJobKindAndSchedule(t *testing.T) {
	args := EscalateArgs{}
	if args.Kind() != "permohonan_escalate" || args.Kind() != jobs.KindPermohonanEscalate {
		t.Fatalf("kind %q, want permohonan_escalate", args.Kind())
	}
	opts := args.InsertOpts()
	if opts.UniqueOpts.ByPeriod != 15*time.Minute {
		t.Fatalf("unique period %v, want 15 minutes", opts.UniqueOpts.ByPeriod)
	}
	if opts.MaxAttempts != 3 {
		t.Fatalf("max attempts %d, want 3", opts.MaxAttempts)
	}

	from := time.Date(2027, time.January, 13, 10, 7, 0, 0, time.UTC)
	want := time.Date(2027, time.January, 13, 10, 15, 0, 0, time.UTC)
	if got := EscalateSchedule().Next(from); !got.Equal(want) {
		t.Fatalf("next run after %v is %v, want %v", from, got, want)
	}
	if got := EscalateSchedule().Next(want); !got.Equal(want.Add(15 * time.Minute)) {
		t.Fatalf("the run after %v is %v, want 15 minutes later", want, got)
	}
}

func TestExpireJobKindAndSchedule(t *testing.T) {
	args := ExpireArgs{}
	if args.Kind() != "permohonan_expire" || args.Kind() != jobs.KindPermohonanExpire {
		t.Fatalf("kind %q, want permohonan_expire", args.Kind())
	}
	opts := args.InsertOpts()
	if opts.UniqueOpts.ByPeriod != 24*time.Hour {
		t.Fatalf("unique period %v, want one day", opts.UniqueOpts.ByPeriod)
	}
	if opts.MaxAttempts != 3 {
		t.Fatalf("max attempts %d, want 3", opts.MaxAttempts)
	}

	zone, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	schedule, err := ExpireSchedule("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2027, time.January, 13, 0, 10, 0, 0, zone)
	want := time.Date(2027, time.January, 13, 0, 30, 0, 0, zone)
	if got := schedule.Next(from); !got.Equal(want) {
		t.Fatalf("next run after %v is %v, want %v (00:30 business time)", from, got, want)
	}
	if got := schedule.Next(want); !got.Equal(want.AddDate(0, 0, 1)) {
		t.Fatalf("the run after %v is %v, want the next day at 00:30", want, got)
	}
	if _, err := ExpireSchedule("Not/AZone"); err == nil {
		t.Fatal("an unknown time zone must fail, not fall back to UTC")
	}
}

// BR18, AC18: the dates rule of the expire moment, with a back-dated request on its review window.
func TestExpireDue_BR18(t *testing.T) {
	d := func(m time.Month, day int) time.Time { return time.Date(2027, m, day, 0, 0, 0, 0, time.UTC) }
	cases := []struct {
		name          string
		first, submit time.Time
		window        int
		today         time.Time
		want          bool
	}{
		{"ahead, on the first date", d(time.February, 1), d(time.January, 20), 7, d(time.February, 1), false},
		{"ahead, the day after the first date", d(time.February, 1), d(time.January, 20), 7, d(time.February, 2), true},
		{"one day ahead, on the first date", d(time.February, 1), d(time.January, 31), 7, d(time.February, 1), false},
		{"one day ahead, the day after", d(time.February, 1), d(time.January, 31), 7, d(time.February, 2), true},
		{"submitted on the first date", d(time.February, 1), d(time.February, 1), 7, d(time.February, 1), false},
		{"submitted on the first date, next day", d(time.February, 1), d(time.February, 1), 7, d(time.February, 2), true},
		{"own sick request, day after submit", d(time.January, 11), d(time.January, 13), 7, d(time.January, 14), false},
		{"own sick request, last day of the window", d(time.January, 11), d(time.January, 13), 7, d(time.January, 20), false},
		{"own sick request, the day after the window", d(time.January, 11), d(time.January, 13), 7, d(time.January, 21), true},
		{"HR on behalf, day after submit", d(time.February, 1), d(time.February, 3), 7, d(time.February, 4), false},
		{"HR on behalf, last day of the window", d(time.February, 1), d(time.February, 3), 7, d(time.February, 10), false},
		{"HR on behalf, the day after the window", d(time.February, 1), d(time.February, 3), 7, d(time.February, 11), true},
		{"a window of one day", d(time.February, 1), d(time.February, 3), 1, d(time.February, 5), true},
		{"a window of one day, inside", d(time.February, 1), d(time.February, 3), 1, d(time.February, 4), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := expireDue(c.today, c.first, c.submit, c.window); got != c.want {
				t.Fatalf("expireDue(today %s, first %s, submit %s, window %d) = %v, want %v",
					dateText(c.today), dateText(c.first), dateText(c.submit), c.window, got, c.want)
			}
		})
	}
	if backDated(d(time.February, 1), d(time.February, 1)) || !backDated(d(time.February, 1), d(time.February, 2)) {
		t.Fatal("a request is back-dated only when it is submitted after its first date")
	}
}

// The candidate list uses the latest local date on Earth, so a request in UTC+14 is never missed. The precise test
// of each request uses its own work zone.
func TestLatestLocalDate(t *testing.T) {
	now := time.Date(2027, time.January, 13, 10, 30, 0, 0, time.UTC)
	if got := latestLocalDate(now); !got.Equal(time.Date(2027, time.January, 14, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("latestLocalDate = %v, want 2027-01-14", got)
	}
	early := time.Date(2027, time.January, 13, 9, 59, 0, 0, time.UTC)
	if got := latestLocalDate(early); !got.Equal(time.Date(2027, time.January, 13, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("latestLocalDate = %v, want 2027-01-13", got)
	}
}
