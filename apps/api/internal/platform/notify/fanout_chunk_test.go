package notify_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
)

// S22, D10 (T17 finding 2): a write with many recipients makes several fan-out jobs. No job names more
// than notify.MaxFanoutNotifications rows, and together the jobs name every new row once.
func TestInsertAndPushSplitsALargeWriteIntoBoundedFanoutJobs(t *testing.T) {
	n := notify.MaxFanoutNotifications*2 + 7
	accounts := make([]string, n)
	for i := range accounts {
		accounts[i] = fmt.Sprintf("chunk-%03d", i)
	}
	seedAccounts(t, accounts...)
	seedPushOn(t)
	ctx := context.Background()
	tx, err := dbtest.Pool(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if err := newPusher(t, true).InsertAndPush(ctx, tx, today, accounts, "T", "M", "/approvals"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	rows, err := dbtest.Pool(t).Query(ctx, `SELECT args FROM river_job WHERE kind = $1`, jobs.KindNotificationPushFanout)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var sizes []int
	var named []string
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var args notify.FanoutArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			t.Fatal(err)
		}
		sizes = append(sizes, len(args.NotificationIDs))
		named = append(named, args.NotificationIDs...)
	}
	slices.Sort(sizes)
	if want := []int{7, notify.MaxFanoutNotifications, notify.MaxFanoutNotifications}; !slices.Equal(sizes, want) {
		t.Fatalf("ids per fan-out job = %v, want %v", sizes, want)
	}
	slices.Sort(named)
	if want := notificationIDs(t, accounts...); !slices.Equal(named, want) {
		t.Fatalf("the jobs name %d ids, the rows are %d: every row must be named exactly once", len(named), len(want))
	}
}

// A write at the bound makes one job (no empty extra job).
func TestInsertAndPushAtTheBoundMakesOneFanoutJob(t *testing.T) {
	accounts := make([]string, notify.MaxFanoutNotifications)
	for i := range accounts {
		accounts[i] = fmt.Sprintf("bound-%03d", i)
	}
	seedAccounts(t, accounts...)
	seedPushOn(t)
	ctx := context.Background()
	tx, err := dbtest.Pool(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if err := newPusher(t, true).InsertAndPush(ctx, tx, today, accounts, "T", "M", ""); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	if got := jobCount(t, jobs.KindNotificationPushFanout); got != 1 {
		t.Fatalf("fan-out jobs = %d, want 1", got)
	}
}
