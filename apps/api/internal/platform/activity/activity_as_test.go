package activity_test

import (
	"context"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// The TypeScript logActivity ran after the response and ignored the request lifetime. A client that
// closes the connection must not lose the entry of a write that already committed (rbac did this).
func TestLogWritesWhenTheRequestContextIsCanceled(t *testing.T) {
	w, pool := newWriter(t)
	ctx, cancel := context.WithCancel(userCtx(auth.User{Email: "ana@example.test"}))
	cancel()

	w.Log(ctx, activity.Update, "written after the client left")

	got := entries(t, pool)
	if len(got) != 1 || got[0].description != "written after the client left" {
		t.Fatalf("entries = %+v, want the entry", got)
	}
}

// LogAs is for a job: it has no request user, only the identity it was queued with (activitylog cleanup).
func TestLogAsNamesTheActorAndThePrefixOfTheTarget(t *testing.T) {
	w, pool := newWriter(t)

	if err := w.LogAs(context.Background(), "boss@example.test", "target@example.test", activity.Clean, "Bersihkan 3 log"); err != nil {
		t.Fatal(err)
	}
	if err := w.LogAs(context.Background(), "system@system.local", "", activity.Clean, "Retensi log"); err != nil {
		t.Fatal(err)
	}

	got := entries(t, pool)
	want := []entry{
		{"boss@example.test", "CLEAN", "[act-as target@example.test] Bersihkan 3 log"},
		{"system@system.local", "CLEAN", "Retensi log"},
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("entries = %+v, want %+v", got, want)
	}
}

func TestLogAsTxJoinsTheCallersTransaction(t *testing.T) {
	w, pool := newWriter(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.LogAsTx(ctx, tx, "ana@example.test", "", activity.Clean, "inside a transaction"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(entries(t, pool)); n != 0 {
		t.Fatalf("%d entries after a rollback", n)
	}
}
