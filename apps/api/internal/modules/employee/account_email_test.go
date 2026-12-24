package employee_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func (h *httpEnv) setAccountEmail(token, id, email string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(http.MethodPost, createPath+"/"+id+"/account/email", token, map[string]string{"email": email})
}

// placeholderEmployee is an employee with a placeholder account (no email in the create).
func (h *httpEnv) placeholderEmployee() contract.ResponseEmployee {
	h.t.Helper()
	return h.createdAsImport(h.importBody(), employee.CreateExtras{})
}

// actAsToken is an act-as access token of an account with the given permissions.
func (h *httpEnv) actAsToken(perms ...string) string {
	h.t.Helper()
	// One test may ask for several act-as tokens: the sequence keeps each slug, email, and refresh row unique.
	h.seq++
	n := strconv.Itoa(h.seq)
	div := queryString(h.t, h.pool, `INSERT INTO divisions (id, name, slug, updated_at) VALUES (gen_random_uuid()::text, 'Actas Div '||$1::text, 'actas-div-'||$1::text, now()) RETURNING id`, n)
	pos := queryString(h.t, h.pool, `INSERT INTO positions (id, name, slug, rank, is_system, updated_at) VALUES (gen_random_uuid()::text, 'Actas Pos '||$1::text, 'actas-pos-'||$1::text, 20, false, now()) RETURNING id`, n)
	role := queryString(h.t, h.pool, `INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at)
		VALUES (gen_random_uuid()::text, 'actas-role-'||$4::text, $1, $2, $3::text[], now()) RETURNING id`, div, pos, perms, n)
	target := queryString(h.t, h.pool, `INSERT INTO accounts (id, email, password, status, role_id, updated_at)
		VALUES (gen_random_uuid()::text, 'actas-target-'||$2::text||'@test.local', 'x', 'ACTIVE'::"STATUS", $1, now()) RETURNING id`, role, n)
	mustExec(h.t, h.pool, `INSERT INTO users (id, account_id, first_name, updated_at) VALUES (gen_random_uuid()::text, $1, 'Target', now())`, target)
	mustExec(h.t, h.pool, `UPDATE positions SET is_system = true WHERE id = 'pos'`)
	dbtest.SeedRefreshToken(h.t, h.pool, "rt-actas-"+n, "acc", "accfamily", time.Hour, false)
	session, _, err := h.actAs.Start(context.Background(), "acc", target, time.Now())
	if err != nil {
		h.t.Fatal(err)
	}
	tok, err := h.tokens.EncryptAccess(auth.AccessClaims{
		Sub: target, Role: "r", Perms: perms, Email: "actas-target-" + n + "@test.local", Fid: "accfamily",
		Act: &auth.ActClaim{Sub: "acc", Email: "acc@example.test", SID: session.SID},
	}, auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute), ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		h.t.Fatal(err)
	}
	return tok
}

// AC119: the placeholder becomes a real email; sessions end; nothing else of the account changes.
func TestAC119_ThePlaceholderBecomesARealEmail(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.placeholderEmployee()
	account := e.Account.Id
	dbtest.SeedRefreshToken(t, h.pool, "rt-employee", account, "empfamily", time.Hour, false)
	hash := queryString(t, h.pool, `SELECT password FROM accounts WHERE id = $1`, account)

	rec := h.setAccountEmail(h.managerToken(), e.Id, " X@Y.id ")
	wantStatus(t, rec, http.StatusOK)
	var got contract.ResponseEmployee
	strictData(t, rec, &got)
	if got.Account == nil || got.Account.Email == nil || *got.Account.Email != "x@y.id" {
		t.Fatalf("account = %+v, want email x@y.id", got.Account)
	}
	if v := queryString(t, h.pool, `SELECT email FROM accounts WHERE id = $1`, account); v != "x@y.id" {
		t.Fatalf("accounts.email = %q", v)
	}
	if n := queryInt(t, h.pool, `SELECT count(*)::int FROM login_identifiers WHERE account_id = $1 AND kind = 'EMAIL' AND identifier = 'x@y.id'`, account); n != 1 {
		t.Fatalf("EMAIL identifier rows = %d, want 1", n)
	}
	if n := queryInt(t, h.pool, `SELECT count(*)::int FROM login_identifiers WHERE account_id = $1 AND kind = 'EMPLOYEE_NUMBER'`, account); n != 1 {
		t.Fatalf("EMPLOYEE_NUMBER identifier rows = %d, want 1 (the number still logs in)", n)
	}
	if n := queryInt(t, h.pool, `SELECT count(*)::int FROM refresh_tokens WHERE account_id = $1 AND revoked_at IS NULL`, account); n != 0 {
		t.Fatalf("live sessions = %d, want 0", n)
	}
	if v := queryString(t, h.pool, `SELECT password FROM accounts WHERE id = $1`, account); v != hash {
		t.Fatal("the password changed")
	}
	if v := queryString(t, h.pool, `SELECT status::text || ':' || must_change_password::text FROM accounts WHERE id = $1`, account); v != "ACTIVE:true" {
		t.Fatalf("status and flag = %q, want ACTIVE:true", v)
	}
	line := h.lastActivity()
	if !strings.Contains(line, e.Id) || !strings.Contains(line, e.EmployeeNumber) || strings.Contains(strings.ToLower(line), "x@y.id") || strings.Contains(line, "no-email") {
		t.Fatalf("activity line = %q", line)
	}
}

// AC120: a real email, a taken email, the reserved domain, and a race.
func TestAC120_RefusalsAnd409s(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.managerToken()

	real := h.created(h.body()) // an account with a real email
	before := queryString(t, h.pool, `SELECT email FROM accounts WHERE id = $1`, real.Account.Id)
	wantError(t, h.setAccountEmail(token, real.Id, "other@y.id"), http.StatusConflict, "CONFLICT")
	if v := queryString(t, h.pool, `SELECT email FROM accounts WHERE id = $1`, real.Account.Id); v != before {
		t.Fatalf("email = %q, want %q (a real email never changes here)", v, before)
	}

	e := h.placeholderEmployee()
	wantError(t, h.setAccountEmail(token, e.Id, strings.ToUpper(before)), http.StatusConflict, "")
	wantError(t, h.setAccountEmail(token, e.Id, "a@no-email.invalid"), http.StatusUnprocessableEntity, "")
	wantError(t, h.setAccountEmail(token, e.Id, "A@No-Email.Invalid"), http.StatusUnprocessableEntity, "")
	if v := queryString(t, h.pool, `SELECT email FROM accounts WHERE id = $1`, e.Account.Id); !strings.HasSuffix(v, "@no-email.invalid") {
		t.Fatalf("email = %q, want the placeholder still", v)
	}
}

func TestAC120_TwoParallelCallsWithTheSameEmailGiveOne200AndOne409(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.managerToken()
	a, b := h.placeholderEmployee(), h.placeholderEmployee()

	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i, id := range []string{a.Id, b.Id} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = h.setAccountEmail(token, id, "same@y.id").Code
		}()
	}
	wg.Wait()
	if (codes[0] != 200 || codes[1] != 409) && (codes[0] != 409 || codes[1] != 200) {
		t.Fatalf("codes = %v, want one 200 and one 409", codes)
	}
	if n := queryInt(t, h.pool, `SELECT count(*)::int FROM accounts WHERE email = 'same@y.id'`); n != 1 {
		t.Fatalf("accounts with the email = %d, want 1", n)
	}
}

// AC121: 401, 403, 404, act-as 403, own employee 403.
func TestAC121_PermissionScopeActAsAndOwnEmployee(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.placeholderEmployee()

	wantError(t, h.setAccountEmail("", e.Id, "p@y.id"), http.StatusUnauthorized, "")
	wantError(t, h.setAccountEmail(h.readerToken(), e.Id, "p@y.id"), http.StatusForbidden, "")

	h.seedScoped("flb-only", h.companyFLB)
	scoped := h.tokenFor("flb-only", platformrbac.EmployeeRead, platformrbac.EmployeeManage)
	wantError(t, h.setAccountEmail(scoped, e.Id, "p@y.id"), http.StatusNotFound, "")

	wantError(t, h.setAccountEmail(h.actAsToken(platformrbac.EmployeeManage, platformrbac.CompanyAccessAll), e.Id, "p@y.id"),
		http.StatusForbidden, "ACT_AS_BLOCKED")

	own := h.tokenFor(e.Account.Id, platformrbac.EmployeeManage, platformrbac.CompanyAccessAll)
	wantError(t, h.setAccountEmail(own, e.Id, "p@y.id"), http.StatusForbidden, "")

	if v := queryString(t, h.pool, `SELECT email FROM accounts WHERE id = $1`, e.Account.Id); !strings.HasSuffix(v, "@no-email.invalid") {
		t.Fatalf("email = %q, nothing may change", v)
	}
}
