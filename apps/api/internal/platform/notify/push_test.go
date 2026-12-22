package notify_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// today is the business date that the tests pass in. The versions start before it.
var today = time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)

// pushParameters are the three catalog entries of the push job as fixtures: the real entries are
// registered by module me (plan T16). The tests seed them into the tables so the real reader resolves them.
func pushParameters() []settings.Parameter {
	global := []settings.ScopeLevel{settings.LevelGlobal}
	return []settings.Parameter{
		{Key: notify.KeyPushTypes, OwnerModule: "notification", Name: "Types that push", ValueType: settings.ValueObject,
			ValueSchema: json.RawMessage(`{"type":"object"}`), ScopeLevels: global},
		{Key: notify.KeyPushContentMode, OwnerModule: "notification", Name: "Push content mode", ValueType: settings.ValueEnum,
			ValueSchema: json.RawMessage(`{"enum":["generic","full"]}`), Sensitive: true, ScopeLevels: global},
		{Key: notify.KeyPushTTLSeconds, OwnerModule: "notification", Name: "Push TTL", ValueType: settings.ValueInteger, Unit: "seconds",
			ValueSchema: json.RawMessage(`{"type":"integer"}`), ScopeLevels: global},
	}
}

// resetPushTables empties what the push tests write: parameters, versions, and the jobs of the push kinds.
// No other test of this package reads these tables.
func resetPushTables(t *testing.T) {
	t.Helper()
	clear := func() {
		t.Helper()
		for _, stmt := range []string{
			`DELETE FROM settings_parameter_versions`,
			`DELETE FROM settings_parameters`,
			`DELETE FROM river_job WHERE kind IN ('notification_push_fanout', 'notification_push_send')`,
		} {
			if _, err := dbtest.Pool(t).Exec(context.Background(), stmt); err != nil {
				t.Fatalf("%s: %v", stmt, err)
			}
		}
	}
	clear()
	t.Cleanup(clear)
}

func seedPushParameters(t *testing.T) {
	t.Helper()
	for _, p := range pushParameters() {
		_, err := dbtest.Pool(t).Exec(context.Background(),
			`INSERT INTO settings_parameters (key, owner_module, name, value_type, unit, value_schema, sensitive, scope_levels, updated_at)
			 VALUES ($1, $2, $3, $4::settings_value_type, NULLIF($5, ''), $6::jsonb, $7, $8::text[]::settings_scope_level[], now())`,
			p.Key.String(), p.OwnerModule, p.Name, string(p.ValueType), p.Unit, string(p.ValueSchema), p.Sensitive, []string{"global"})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// setGlobalValue gives a key one global version that started before today.
func setGlobalValue(t *testing.T, key settings.Key, value string) {
	t.Helper()
	_, err := dbtest.Pool(t).Exec(context.Background(),
		`INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		 VALUES ($1, 'global', $2::jsonb, '2026-01-01', now())`, key.String(), value)
	if err != nil {
		t.Fatal(err)
	}
}

// seedPushOn seeds the parameters and the list of types that push for GENERAL.
func seedPushOn(t *testing.T) {
	t.Helper()
	resetPushTables(t)
	seedPushParameters(t)
	setGlobalValue(t, notify.KeyPushTypes, `{"types":["GENERAL"]}`)
}

func newPusher(t *testing.T, enabled bool) *notify.Pusher {
	t.Helper()
	client, err := jobs.NewInsertOnlyClient(dbtest.Pool(t))
	if err != nil {
		t.Fatal(err)
	}
	return &notify.Pusher{Jobs: client, Reader: settings.NewReader(), Enabled: enabled}
}

func jobCount(t *testing.T, kind string) int {
	t.Helper()
	var n int
	if err := dbtest.Pool(t).QueryRow(context.Background(), `SELECT count(*) FROM river_job WHERE kind = $1`, kind).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func notificationIDs(t *testing.T, accountIDs ...string) []string {
	t.Helper()
	rows, err := dbtest.Pool(t).Query(context.Background(), `SELECT id FROM notifications WHERE account_id = ANY($1)`, accountIDs)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(ids)
	return ids
}

// AC48, BR34: the rows and the fan-out job share the caller's transaction, so a rollback removes both.
func TestInsertAndPushRollsBackTheRowsAndTheJob(t *testing.T) {
	seedAccounts(t, "a1")
	seedPushOn(t)
	ctx := context.Background()
	tx, err := dbtest.Pool(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if err := newPusher(t, true).InsertAndPush(ctx, tx, today, []string{"a1"}, "T", "M", "/approvals"); err != nil {
		t.Fatal(err)
	}
	var inside int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE kind = $1`, jobs.KindNotificationPushFanout).Scan(&inside); err != nil || inside != 1 {
		t.Fatalf("jobs inside the transaction = %d (err %v), want 1: the test must prove that a job existed before the rollback", inside, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	if got := count(t, "a1"); got != 0 {
		t.Fatalf("notification rows after rollback = %d, want 0", got)
	}
	if got := jobCount(t, jobs.KindNotificationPushFanout); got != 0 {
		t.Fatalf("fan-out jobs after rollback = %d, want 0", got)
	}
}

// AC49 (enqueue part), AC37: a commit inserts one fan-out job that names every new row; an account
// passed twice has one row.
func TestInsertAndPushCommitInsertsOneFanoutJobWithTheRowIds(t *testing.T) {
	seedAccounts(t, "a1", "a2")
	seedPushOn(t)
	ctx := context.Background()
	tx, err := dbtest.Pool(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if err := newPusher(t, true).InsertAndPush(ctx, tx, today, []string{"a1", "a2", "a1"}, "T", "M", "/approvals"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	if count(t, "a1") != 1 || count(t, "a2") != 1 {
		t.Fatalf("rows = %d and %d, want one row for each account", count(t, "a1"), count(t, "a2"))
	}
	if got := jobCount(t, jobs.KindNotificationPushFanout); got != 1 {
		t.Fatalf("fan-out jobs = %d, want 1", got)
	}
	var raw []byte
	if err := dbtest.Pool(t).QueryRow(ctx, `SELECT args FROM river_job WHERE kind = $1`, jobs.KindNotificationPushFanout).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var args notify.FanoutArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		t.Fatal(err)
	}
	slices.Sort(args.NotificationIDs)
	if want := notificationIDs(t, "a1", "a2"); !slices.Equal(args.NotificationIDs, want) || len(want) != 2 {
		t.Fatalf("job notification_ids = %v, want the two row ids %v", args.NotificationIDs, want)
	}
}

// AC47, AC50, BR33, BR35, BR42: when push is off the row exists and no job exists.
func TestInsertAndPushWritesNoJobWhenPushIsOff(t *testing.T) {
	cases := map[string]struct {
		arrange func(t *testing.T)
		pusher  func(t *testing.T) *notify.Pusher
	}{
		"VAPID keys not set (AC47)": {
			arrange: seedPushOn,
			pusher:  func(t *testing.T) *notify.Pusher { return newPusher(t, false) },
		},
		"list of types is empty (AC50)": {
			arrange: func(t *testing.T) {
				resetPushTables(t)
				seedPushParameters(t)
				setGlobalValue(t, notify.KeyPushTypes, `{"types":[]}`)
			},
			pusher: func(t *testing.T) *notify.Pusher { return newPusher(t, true) },
		},
		"GENERAL is not in the list": {
			arrange: func(t *testing.T) {
				resetPushTables(t)
				seedPushParameters(t)
				setGlobalValue(t, notify.KeyPushTypes, `{"types":["APPROVAL"]}`)
			},
			pusher: func(t *testing.T) *notify.Pusher { return newPusher(t, true) },
		},
		"push_types has no version, ErrNoValue (fail closed)": {
			arrange: func(t *testing.T) {
				resetPushTables(t)
				seedPushParameters(t)
			},
			pusher: func(t *testing.T) *notify.Pusher { return newPusher(t, true) },
		},
		"push_types holds a value that is not the expected object": {
			arrange: func(t *testing.T) {
				resetPushTables(t)
				seedPushParameters(t)
				setGlobalValue(t, notify.KeyPushTypes, `["GENERAL"]`)
			},
			pusher: func(t *testing.T) *notify.Pusher { return newPusher(t, true) },
		},
		"process has no River client": {
			arrange: seedPushOn,
			pusher: func(t *testing.T) *notify.Pusher {
				return &notify.Pusher{Reader: settings.NewReader(), Enabled: true}
			},
		},
		"process has no reader": {
			arrange: seedPushOn,
			pusher: func(t *testing.T) *notify.Pusher {
				p := newPusher(t, true)
				p.Reader = nil
				return p
			},
		},
		"no pusher at all": {
			arrange: seedPushOn,
			pusher:  func(t *testing.T) *notify.Pusher { return nil },
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			seedAccounts(t, "a1")
			c.arrange(t)
			ctx := context.Background()
			tx, err := dbtest.Pool(t).Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}

			err = c.pusher(t).InsertAndPush(ctx, tx, today, []string{"a1"}, "T", "M", "")
			if err != nil {
				t.Fatalf("InsertAndPush: %v, want no error: a push setting must not fail the writer's change", err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}

			if got := count(t, "a1"); got != 1 {
				t.Fatalf("rows = %d, want the row to exist", got)
			}
			if got := jobCount(t, jobs.KindNotificationPushFanout); got != 0 {
				t.Fatalf("fan-out jobs = %d, want none", got)
			}
		})
	}
}

// An empty list writes nothing and inserts no job, as Insert does.
func TestInsertAndPushWithAnEmptyListWritesNothing(t *testing.T) {
	seedAccounts(t, "a1")
	seedPushOn(t)
	ctx := context.Background()
	tx, err := dbtest.Pool(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if err := newPusher(t, true).InsertAndPush(ctx, tx, today, nil, "T", "M", ""); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	if got := jobCount(t, jobs.KindNotificationPushFanout); got != 0 {
		t.Fatalf("fan-out jobs = %d, want 0", got)
	}
}

// An unknown account fails the call and inserts no job: the foreign key refuses the row first.
func TestInsertAndPushFailsForAnUnknownAccount(t *testing.T) {
	seedAccounts(t, "a1")
	seedPushOn(t)
	ctx := context.Background()
	tx, err := dbtest.Pool(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // the transaction is aborted by the failed insert

	if err := newPusher(t, true).InsertAndPush(ctx, tx, today, []string{"missing"}, "T", "M", ""); err == nil {
		t.Fatal("an unknown account must fail the call")
	}
}

// The business date picks the version: a list that starts after the date is not yet in force.
func TestInsertAndPushReadsTheListOfTheBusinessDate(t *testing.T) {
	seedAccounts(t, "a1")
	resetPushTables(t)
	seedPushParameters(t)
	if _, err := dbtest.Pool(t).Exec(context.Background(),
		`INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		 VALUES ($1, 'global', '{"types":["GENERAL"]}'::jsonb, '2027-01-01', now())`, notify.KeyPushTypes.String()); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	tx, err := dbtest.Pool(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if err := newPusher(t, true).InsertAndPush(ctx, tx, today, []string{"a1"}, "T", "M", ""); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	if got := jobCount(t, jobs.KindNotificationPushFanout); got != 0 {
		t.Fatalf("fan-out jobs = %d, want 0 for a list that starts in 2027", got)
	}
}

// J07: a kind name is stored in river_job and never changes. J04: the args carry ids only.
func TestPushJobKindsAndOptions(t *testing.T) {
	if jobs.KindNotificationPushFanout != "notification_push_fanout" || jobs.KindNotificationPushSend != "notification_push_send" {
		t.Fatalf("kinds = %q, %q", jobs.KindNotificationPushFanout, jobs.KindNotificationPushSend)
	}
	if notify.FanoutArgs.Kind(notify.FanoutArgs{}) != jobs.KindNotificationPushFanout || notify.SendArgs.Kind(notify.SendArgs{}) != jobs.KindNotificationPushSend {
		t.Fatal("the args types must use the kind constants")
	}
	sendArgs := notify.SendArgs{NotificationID: "n1", SubscriptionID: "s1"}
	send := sendArgs.InsertOpts()
	if !send.UniqueOpts.ByArgs {
		t.Fatal("a send job must be unique by args: one push for each notification and subscription (J03)")
	}
	if slices.Contains(send.UniqueOpts.ByState, rivertype.JobStateCompleted) {
		t.Fatal("unique ByState must leave out completed (backend-jobs checklist)")
	}
	if send.MaxAttempts < 1 || notify.FanoutArgs.InsertOpts(notify.FanoutArgs{}).MaxAttempts < 1 {
		t.Fatal("both kinds must set MaxAttempts (J05)")
	}
	raw, err := json.Marshal(sendArgs)
	if err != nil || string(raw) != `{"notification_id":"n1","subscription_id":"s1"}` {
		t.Fatalf("send args = %s (err %v), want ids only", raw, err)
	}
}

func TestPushParameterKeysAreTheCatalogNames(t *testing.T) {
	got := []string{notify.KeyPushTypes.String(), notify.KeyPushContentMode.String(), notify.KeyPushTTLSeconds.String()}
	want := []string{"notification.push_types", "notification.push_content_mode", "notification.push_ttl_seconds"}
	if !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
}

var (
	_ river.JobArgs = notify.FanoutArgs{}
	_ river.JobArgs = notify.SendArgs{}
)
