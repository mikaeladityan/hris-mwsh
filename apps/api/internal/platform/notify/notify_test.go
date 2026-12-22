package notify_test

import (
	"context"
	"os"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "notify"))
}

func seedAccounts(t *testing.T, ids ...string) {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	rank := 10
	dbtest.SeedDivision(t, pool, "div", "")
	dbtest.SeedPosition(t, pool, "pos", &rank, false)
	dbtest.SeedRole(t, pool, "role", "div", "pos", nil)
	for _, id := range ids {
		dbtest.SeedAccount(t, pool, id, "ACTIVE", "role")
	}
}

func count(t *testing.T, accountID string) int {
	t.Helper()
	var n int
	if err := dbtest.Pool(t).QueryRow(context.Background(),
		`SELECT count(*) FROM notifications WHERE account_id = $1`, accountID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// BR25: one row per account, with the title, message, link, and the unread state.
func TestInsertWritesOneRowPerAccount(t *testing.T) {
	seedAccounts(t, "a1", "a2")
	if err := notify.Insert(context.Background(), dbtest.Pool(t), []string{"a1", "a2"}, "Title", "Message", "/approvals"); err != nil {
		t.Fatal(err)
	}
	var title, message, link string
	var unread bool
	if err := dbtest.Pool(t).QueryRow(context.Background(),
		`SELECT title, message, link, read_at IS NULL FROM notifications WHERE account_id = 'a1'`).Scan(&title, &message, &link, &unread); err != nil {
		t.Fatal(err)
	}
	if title != "Title" || message != "Message" || link != "/approvals" || !unread {
		t.Fatalf("row = %q %q %q unread=%v", title, message, link, unread)
	}
	if count(t, "a1") != 1 || count(t, "a2") != 1 {
		t.Fatal("want one row for each account")
	}
}

// An account named twice gets one notification. An empty list writes nothing and is not an error.
func TestInsertDedupesAndAcceptsAnEmptyList(t *testing.T) {
	seedAccounts(t, "a1")
	ctx := context.Background()
	if err := notify.Insert(ctx, dbtest.Pool(t), []string{"a1", "a1"}, "T", "M", ""); err != nil {
		t.Fatal(err)
	}
	if got := count(t, "a1"); got != 1 {
		t.Fatalf("rows = %d, want 1", got)
	}
	if err := notify.Insert(ctx, dbtest.Pool(t), nil, "T", "M", ""); err != nil {
		t.Fatal(err)
	}
}

// An empty link is stored as NULL, the shape that the me routes return as no link.
func TestInsertStoresAnEmptyLinkAsNull(t *testing.T) {
	seedAccounts(t, "a1")
	if err := notify.Insert(context.Background(), dbtest.Pool(t), []string{"a1"}, "T", "M", ""); err != nil {
		t.Fatal(err)
	}
	var isNull bool
	if err := dbtest.Pool(t).QueryRow(context.Background(),
		`SELECT link IS NULL FROM notifications WHERE account_id = 'a1'`).Scan(&isNull); err != nil {
		t.Fatal(err)
	}
	if !isNull {
		t.Fatal("link must be NULL")
	}
}

// ADR 0036 §5: the insert runs inside the caller's transaction, so a rollback removes it.
func TestInsertFollowsTheCallerTransaction(t *testing.T) {
	seedAccounts(t, "a1")
	ctx := context.Background()
	tx, err := dbtest.Pool(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := notify.Insert(ctx, tx, []string{"a1"}, "T", "M", ""); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if got := count(t, "a1"); got != 0 {
		t.Fatalf("rows after rollback = %d, want 0", got)
	}
}

// An unknown account fails the call: the foreign key refuses the row.
func TestInsertFailsForAnUnknownAccount(t *testing.T) {
	seedAccounts(t)
	if err := notify.Insert(context.Background(), dbtest.Pool(t), []string{"nobody"}, "T", "M", ""); err == nil {
		t.Fatal("want an error for an unknown account")
	}
}
