package user_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// D03 (CODE review b2c-F1): the scope check of a user write runs again under the lock of the target row. A company
// list change that commits while the write waits for that lock turns the write into a 404; the write never
// lands on an account that left the scope.

func TestACScopeLock_AWriteWaitsForAListChangeAndAnswers404WhenTheAccountLeftTheScope(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a")
	token := e.adminToken(ids, "hr-a")

	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// A replace of the company list: the row lock first, then the change (as rbac ReplaceAccountCompanies).
	if _, err := tx.Exec(ctx, `SELECT id FROM accounts WHERE id = $1 FOR UPDATE`, ids["u-a"]); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM account_companies WHERE account_id = $1`, ids["u-a"]); err != nil {
		t.Fatal(err)
	}

	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		done <- e.do(http.MethodPatch, base+"/"+ids["u-a"]+"/profile", token, map[string]any{"first_name": "Late"})
	}()
	select {
	case rec := <-done:
		t.Fatalf("the write finished while the list change was open: status %d", rec.Code)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	select {
	case rec := <-done:
		wantError(t, rec, 404, "NotFoundError", "NOT_FOUND", "")
	case <-time.After(10 * time.Second):
		t.Fatal("the write did not finish after the list change committed")
	}
	if name := queryOne[string](e, `SELECT first_name FROM users WHERE account_id = $1`, ids["u-a"]); name == "Late" {
		t.Fatal("the profile changed although the account left the scope")
	}
}
