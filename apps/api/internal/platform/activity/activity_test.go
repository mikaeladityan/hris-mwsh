package activity_test

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "activity"))
}

// The writer is what the guard needs for the end of an act-as session on the expiry path.
var _ middleware.ActivityWriter = (*activity.Writer)(nil)

type entry struct{ email, activityName, description string }

func newWriter(t *testing.T) (*activity.Writer, *pgxpool.Pool) {
	t.Helper()
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(context.Background(), `TRUNCATE logging_activities`); err != nil {
		t.Fatal(err)
	}
	return activity.New(pool, slog.New(slog.NewTextHandler(io.Discard, nil))), pool
}

func entries(t *testing.T, pool *pgxpool.Pool) []entry {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT email, activity::text, description FROM logging_activities ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []entry
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.email, &e.activityName, &e.description); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func userCtx(u auth.User) context.Context { return auth.WithUser(context.Background(), u) }

func TestLogWritesTheEntryOfTheRequestUser(t *testing.T) {
	w, pool := newWriter(t)

	w.Log(userCtx(auth.User{ID: "u1", Email: "ana@example.test"}), activity.Update, "Changed the role")

	got := entries(t, pool)
	want := entry{"ana@example.test", "UPDATE", "Changed the role"}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("entries = %+v, want [%+v]", got, want)
	}
}

// BR12: in an act-as session the entry names the real actor, and the description names the target.
func TestLogInAnActAsSessionNamesTheRealActorAndPrefixesTheTarget(t *testing.T) {
	w, pool := newWriter(t)
	ctx := userCtx(auth.User{ID: "t1", Email: "target@example.test", Act: &auth.Actor{ID: "a1", Email: "boss@example.test", SID: "sid"}})

	w.Log(ctx, activity.Delete, "Deleted a row")

	got := entries(t, pool)
	want := entry{"boss@example.test", "DELETE", "[act-as target@example.test] Deleted a row"}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("entries = %+v, want [%+v]", got, want)
	}
}

// The column holds 255 characters. A longer description loses its end: 252 characters and "...".
func TestADescriptionOverTheColumnIsCutTo252CharactersAndDots(t *testing.T) {
	w, pool := newWriter(t)
	ctx := userCtx(auth.User{ID: "u1", Email: "ana@example.test"})

	w.Log(ctx, activity.Create, strings.Repeat("x", 300))
	w.Log(ctx, activity.Create, strings.Repeat("y", 255))
	w.Log(ctx, activity.Create, strings.Repeat("é", 256)) // characters, not bytes

	got := entries(t, pool)
	if len(got) != 3 {
		t.Fatalf("entries = %d", len(got))
	}
	if want := strings.Repeat("x", 252) + "..."; got[0].description != want {
		t.Fatalf("cut description = %q", got[0].description)
	}
	if got[1].description != strings.Repeat("y", 255) {
		t.Fatalf("a description of exactly 255 characters changed: %d", len([]rune(got[1].description)))
	}
	if want := strings.Repeat("é", 252) + "..."; got[2].description != want {
		t.Fatalf("multibyte description = %q", got[2].description)
	}
}

// The act-as prefix comes first, so a long description loses its end and keeps the prefix.
func TestThePrefixStaysWhenTheDescriptionIsCut(t *testing.T) {
	w, pool := newWriter(t)
	ctx := userCtx(auth.User{ID: "t1", Email: "target@example.test", Act: &auth.Actor{Email: "boss@example.test"}})

	w.Log(ctx, activity.Update, strings.Repeat("z", 400))

	got := entries(t, pool)
	if len(got) != 1 {
		t.Fatalf("entries = %+v", got)
	}
	d := got[0].description
	if !strings.HasPrefix(d, "[act-as target@example.test] zzz") || !strings.HasSuffix(d, "...") || len([]rune(d)) != 255 {
		t.Fatalf("description = %q (%d characters)", d, len([]rune(d)))
	}
}

func TestLogForNamesTheActorItIsGiven(t *testing.T) {
	w, pool := newWriter(t)

	if err := w.LogFor(context.Background(), "boss@example.test", "LOGOUT", "Selesai act-as sebagai target@example.test"); err != nil {
		t.Fatal(err)
	}

	got := entries(t, pool)
	want := entry{"boss@example.test", "LOGOUT", "Selesai act-as sebagai target@example.test"}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("entries = %+v", got)
	}
}

func TestLogForRefusesAnUnknownActivity(t *testing.T) {
	w, pool := newWriter(t)
	if err := w.LogFor(context.Background(), "a@example.test", "EXPLODE", "x"); err == nil {
		t.Fatal("an activity outside the enum must fail")
	}
	if n := len(entries(t, pool)); n != 0 {
		t.Fatalf("%d entries", n)
	}
}

// Log is fail-safe: a failure never breaks the request. A call with no request user writes nothing.
func TestLogNeverFailsTheRequest(t *testing.T) {
	w, pool := newWriter(t)

	w.Log(context.Background(), activity.Login, "no user in the context")
	if n := len(entries(t, pool)); n != 0 {
		t.Fatalf("%d entries for a context without a user", n)
	}

	closed := activity.New(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	canceled, cancel := context.WithCancel(userCtx(auth.User{Email: "ana@example.test"}))
	cancel()
	closed.Log(canceled, activity.Update, "the database call fails; Log returns")
}

// LogTx writes in the caller's transaction: a rollback removes the entry (two writes in one function).
func TestLogTxJoinsTheCallersTransaction(t *testing.T) {
	w, pool := newWriter(t)
	ctx := userCtx(auth.User{Email: "ana@example.test"})

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.LogTx(ctx, tx, activity.Create, "inside a transaction"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(entries(t, pool)); n != 0 {
		t.Fatalf("%d entries after a rollback", n)
	}

	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.LogTx(ctx, tx, activity.Create, "committed"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if got := entries(t, pool); len(got) != 1 || got[0].description != "committed" {
		t.Fatalf("entries = %+v", got)
	}
}

// S2-F6: a user value such as a Division name may hold a line break. The entry must not carry control
// characters, or a log screen or CSV export shows a forged line.
func TestADescriptionLosesControlCharacters(t *testing.T) {
	w, pool := newWriter(t)
	ctx := userCtx(auth.User{ID: "u1", Email: "ana@example.test"})

	w.Log(ctx, activity.Create, "Created division A\nB\r\x00C\t\u0085D")

	got := entries(t, pool)
	if len(got) != 1 || got[0].description != "Created division ABCD" {
		t.Fatalf("entries = %+v", got)
	}
}

func TestAnActAsTargetEmailLosesControlCharacters(t *testing.T) {
	w, pool := newWriter(t)
	ctx := userCtx(auth.User{ID: "t1", Email: "target@example.test\nforged", Act: &auth.Actor{ID: "a1", Email: "boss@example.test", SID: "sid"}})

	w.Log(ctx, activity.Update, "Changed")

	got := entries(t, pool)
	if len(got) != 1 || got[0].description != "[act-as target@example.testforged] Changed" {
		t.Fatalf("entries = %+v", got)
	}
}
