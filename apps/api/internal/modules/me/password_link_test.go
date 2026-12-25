package me

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
)

// issueLink makes a live link for the account straight through the platform writer.
func (e *env) issueLink(account string) accountlink.Issued {
	e.t.Helper()
	got, err := accountlink.New().Issue(context.Background(), e.pool, accountlink.IssueInput{
		AccountID: account, IssuedByName: "HR Admin",
		Lifetimes: accountlink.Lifetimes{Activate: 7 * 24 * time.Hour, Reset: time.Hour},
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return got
}

func (e *env) linkState(id string) (voidReason *string, usedAt *time.Time) {
	e.t.Helper()
	row := e.pool.QueryRow(context.Background(), `SELECT void_reason, used_at FROM account_links WHERE id = $1`, id)
	if err := row.Scan(&voidReason, &usedAt); err != nil {
		e.t.Fatal(err)
	}
	return voidReason, usedAt
}

// AA-AC29: the first password change of the owner voids the live ACTIVATE link with PASSWORD_SET, in the same
// transaction. A later redeem of that link then gets the uniform 404 (the flag is off and the row is voided).
func TestChangePasswordVoidsTheLiveActivateLink(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.setPassword("a1")
	e.mustChange("a1")
	link := e.issueLink("a1")
	if link.Purpose != accountlink.PurposeActivate {
		t.Fatalf("purpose = %s, want ACTIVATE", link.Purpose)
	}

	rec := e.as(e.token("a1"), http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"})
	wantStatus(t, rec, 200)

	reason, used := e.linkState(link.ID)
	if reason == nil || *reason != "PASSWORD_SET" || used != nil {
		t.Fatalf("link: void_reason = %v, used_at = %v; want PASSWORD_SET and unused", reason, used)
	}
	if _, err := accountlink.New().Peek(context.Background(), e.pool, link.Token); err == nil {
		t.Fatal("the voided ACTIVATE link is still redeemable")
	}
}

// A change of a password that is not the first one leaves a live RESET link alone (AA-BR7 voids ACTIVATE only).
func TestChangePasswordKeepsALiveResetLink(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.setPassword("a1")
	link := e.issueLink("a1")
	if link.Purpose != accountlink.PurposeReset {
		t.Fatalf("purpose = %s, want RESET", link.Purpose)
	}

	rec := e.as(e.token("a1"), http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"})
	wantStatus(t, rec, 200)

	if reason, used := e.linkState(link.ID); reason != nil || used != nil {
		t.Fatalf("RESET link: void_reason = %v, used_at = %v; want live", reason, used)
	}
}

// A rejected change (wrong current password) voids nothing.
func TestRejectedPasswordChangeKeepsTheActivateLink(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.setPassword("a1")
	e.mustChange("a1")
	link := e.issueLink("a1")

	rec := e.as(e.token("a1"), http.MethodPatch, passwordPath, map[string]any{"current_password": "Wrong-Password1!", "new_password": "NewPassword2@"})
	wantStatus(t, rec, 401)

	if reason, used := e.linkState(link.ID); reason != nil || used != nil {
		t.Fatalf("link: void_reason = %v, used_at = %v; want live", reason, used)
	}
}

// mustChange turns the flag on the way a created account has it: flag on, no activation time yet.
func (e *env) mustChange(id string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE accounts SET must_change_password = true, activated_at = NULL WHERE id = $1`, id)
}
