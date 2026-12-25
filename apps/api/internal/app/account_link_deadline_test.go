package app

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// AA-AC33 (plan T16): the password deadline job suspends an account that waits for activation and leaves its live
// link unvoided. While the account is SUSPENDED, the redeem answers the uniform 404 for a weak and a strong password,
// and the link stays unused. After the account is enabled again within the lifetime, the same link works.
//
// The test needs the employee job and the auth redeem route at once, so it runs here (a module test may not import
// another module).
//
// How a broken implementation fails (read from the control flow):
//   - if the job voided the live link, the final redeem answers 404 and the "same link works" assertion fails;
//   - if the redeem did not read the account status before the password policy, the weak password gets 422 while the
//     account is SUSPENDED, and the "uniform 404" assertion fails;
//   - if a redeem used the link while the account was SUSPENDED, the "link stays unused" assertion fails.
func TestAC33_ASuspendedAccountWithALiveLinkAnswers404AndTheLinkWorksAfterReactivation(t *testing.T) {
	h := testHandler(t, nil)
	linkBase(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	id := "deadline-link"
	linkFlaggedAccount(t, id)
	// A catalog test may have emptied the parameter rows before this test ran: the sync puts them back (idempotent), so the
	// result does not depend on the test order (towire-r2-s0-F3).
	reg, err := NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SyncCatalog(ctx, pool, reg, time.Now()); err != nil {
		t.Fatalf("catalog sync: %v", err)
	}
	linkSQL(t, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		SELECT 'employee.password_change.deadline_days', 'global', '30'::jsonb, '2020-01-01', now()
		WHERE NOT EXISTS (SELECT 1 FROM settings_parameter_versions
			WHERE parameter_key = 'employee.password_change.deadline_days' AND scope_level = 'global' AND effective_to IS NULL AND cancelled_at IS NULL)`)
	// The period began 40 days ago, so the job on the real clock finds the account due.
	linkSQL(t, `UPDATE accounts SET default_password_since = now() - interval '40 days' WHERE id = $1`, id)
	link := linkIssue(t, id)

	svc := employee.NewService(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Now, "Asia/Jakarta",
		hrsettings.NewPolicy(settings.NewReader()))
	res, err := svc.DisablePastDeadline(ctx)
	if err != nil || res.Disabled != 1 {
		t.Fatalf("job = %+v, %v, want 1 disabled", res, err)
	}
	if got := linkScan[string](t, `SELECT status::text FROM accounts WHERE id = $1`, id); got != "SUSPENDED" {
		t.Fatalf("account = %s, want SUSPENDED", got)
	}
	if n := linkScan[int](t, `SELECT count(*)::int FROM account_links WHERE id = $1 AND used_at IS NULL AND voided_at IS NULL`, link.ID); n != 1 {
		t.Fatal("the job did not leave the link live")
	}

	for name, password := range map[string]string{"weak": "abc", "strong": "FromLink#Pass1"} {
		rec := linkRequest(t, h, http.MethodPost, linkRedeemPath, "", "198.51.100.30", map[string]string{"token": link.Token, "password": password})
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s password on a SUSPENDED account = %d (%s), want 404", name, rec.Code, rec.Body.String())
		}
		if n := linkScan[int](t, `SELECT count(*)::int FROM account_links WHERE id = $1 AND used_at IS NULL AND voided_at IS NULL`, link.ID); n != 1 {
			t.Fatalf("the %s redeem on a SUSPENDED account changed the link", name)
		}
	}

	if err := accountadmin.Reactivate(ctx, pool, id); err != nil {
		t.Fatal(err)
	}
	rec := linkRequest(t, h, http.MethodPost, linkRedeemPath, "", "198.51.100.31", map[string]string{"token": link.Token, "password": "FromLink#Pass1"})
	if rec.Code != http.StatusOK {
		t.Fatalf("redeem after the reactivation = %d (%s), want 200", rec.Code, rec.Body.String())
	}
	assertPasswordOf(t, id, "FromLink#Pass1", linkTestPassword)
}
