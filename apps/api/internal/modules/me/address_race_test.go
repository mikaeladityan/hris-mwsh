package me

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A delete that commits while a "make default" write waits on the address row: the write finds no row.
// The answer is the 404 of the contract (packages/contract/openapi/paths/me.yaml, /addresses/{id}/default), not 500.

// deleteUncommitted deletes the address in an open transaction. The row stays locked until commit.
func deleteUncommitted(t *testing.T, e *env, id string) (commit func()) {
	t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM addresses WHERE id = $1`, id); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	return func() {
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

// waitForAddressLock waits until a backend waits on a lock for an UPDATE of addresses.
func waitForAddressLock(t *testing.T, e *env) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND query ILIKE '%UPDATE addresses%'`)
		if n > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the request never waited on the address row")
}

func raceDelete(t *testing.T, e *env, id string, send func() *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	t.Helper()
	commit := deleteUncommitted(t, e, id)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- send() }()
	waitForAddressLock(t, e)
	commit()
	select {
	case rec := <-done:
		return rec
	case <-time.After(10 * time.Second):
		t.Fatal("the request did not finish")
		return nil
	}
}

func TestSetDefaultOfAnAddressDeletedMeanwhileIs404(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	a := createAddress(e, tok, newAddress("A"))
	id := a["id"].(string)

	rec := raceDelete(t, e, id, func() *httptest.ResponseRecorder {
		return e.as(tok, http.MethodPatch, addressesPath+"/"+id+"/default", nil)
	})

	wantError(t, rec, 404, "NotFoundError", "")
}

func TestUpdateWithIsDefaultOfAnAddressDeletedMeanwhileIs404(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	a := createAddress(e, tok, newAddress("A"))
	id := a["id"].(string)

	rec := raceDelete(t, e, id, func() *httptest.ResponseRecorder {
		return e.as(tok, http.MethodPatch, addressesPath+"/"+id, map[string]any{"is_default": true})
	})

	wantError(t, rec, 404, "NotFoundError", "")
}
