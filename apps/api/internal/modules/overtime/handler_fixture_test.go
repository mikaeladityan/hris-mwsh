package overtime

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

// Fixture of the route tests (plan T61). The module mounts on its own mux, with the real guard, the real request validator,
// and the response check of the spec. The routes need no Redis: the rate limiter is off in the test environment and no
// test uses an act-as token (the act-as session store is the only Redis user of the guard).

const (
	apiBase     = "/api/app/overtime"
	routeKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
)

type routeEnv struct {
	*lifeEnv
	handler http.Handler
	tokens  *auth.Tokens
	issued  map[string]string
}

func newRouteEnv(t *testing.T) *routeEnv {
	t.Helper()
	tk, err := auth.NewTokens(routeKeyHex, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := contract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	validate, err := middleware.NewRequestValidator(doc)
	if err != nil {
		t.Fatal(err)
	}
	e := &routeEnv{lifeEnv: newLifeEnv(t), tokens: tk, issued: map[string]string{}}
	// The refresh tokens hold foreign keys to the accounts: remove them before the account cleanup (L081, L494).
	t.Cleanup(func() {
		if _, err := e.pool.Exec(context.Background(), `DELETE FROM refresh_tokens WHERE account_id LIKE $1`, e.prefix+"%"); err != nil {
			t.Errorf("cleanup refresh tokens: %v", err)
		}
		if _, err := e.pool.Exec(context.Background(), `DELETE FROM account_companies WHERE account_id LIKE $1`, e.prefix+"%"); err != nil {
			t.Errorf("cleanup account companies: %v", err)
		}
	})
	// The realization, verification, and holiday work rows hold foreign keys to the orders and the employee. Registered after
	// the lifecycle cleanup, so it runs first. A verification row is append-only: the dbtest helper truncates it.
	t.Cleanup(func() {
		dbtest.TruncateCascade(t, e.pool, `TRUNCATE overtime_verifications`)
		ctx := context.Background()
		if _, err := e.pool.Exec(ctx, `DELETE FROM overtime_realizations WHERE order_id IN (SELECT id FROM overtime_orders WHERE company_id = ANY($1))`,
			[]string{e.company, e.company2}); err != nil {
			t.Errorf("cleanup realizations: %v", err)
		}
		if _, err := e.pool.Exec(ctx, `DELETE FROM overtime_holiday_work WHERE employee_id = $1`, e.emp); err != nil {
			t.Errorf("cleanup holiday work: %v", err)
		}
	})
	d := deps.Deps{
		Pool: e.pool, Config: config.Config{BusinessTimeZone: "Asia/Jakarta", Env: "test"}, Tokens: tk,
		Guard:    middleware.NewGuard(middleware.GuardOptions{DB: e.pool, Tokens: tk}),
		Validate: validate, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now: func() time.Time { return orderNow },
	}
	mux := httpx.NewRouter()
	Register(mux, d, e.svc)
	e.handler = dbtest.ValidateResponses(t, httpx.Base(mux))
	return e
}

// tokenOf is an access token of the account with the keys. IsSystem is false, so a missing key is a real 403.
func (e *routeEnv) tokenOf(account string, perms ...string) string {
	e.t.Helper()
	name := account + "|" + strings.Join(perms, ",")
	if tok, ok := e.issued[name]; ok {
		return tok
	}
	n := strconv.Itoa(len(e.issued))
	family := e.prefix + "fam" + n
	dbtest.SeedRefreshToken(e.t, e.pool, e.prefix+"rt"+n, account, family, time.Hour, false)
	tok, err := e.tokens.EncryptAccess(
		auth.AccessClaims{Sub: account, Role: "role", Perms: perms, Email: account + "@example.test", Fid: family},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		e.t.Fatal(err)
	}
	e.issued[name] = tok
	return tok
}

func (e *routeEnv) do(method, path, token string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, apiBase+path, reader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

// data decodes the `data` of a success envelope into dst.
func data(t *testing.T, rec *httptest.ResponseRecorder, dst any) {
	t.Helper()
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("envelope: %v (%s)", err, rec.Body.String())
	}
	if err := json.Unmarshal(envelope.Data, dst); err != nil {
		t.Fatalf("data: %v (%s)", err, envelope.Data)
	}
}

// wantStatus fails unless the response has the status; with a code it also checks the error code.
func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, status, rec.Body.String())
	}
	if code == "" {
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %s", rec.Body.String())
	}
	if body.Code != code {
		t.Fatalf("code = %q, want %q; body %s", body.Code, code, rec.Body.String())
	}
}

// instant is the wire form of a time.
func instant(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// createBody is the body of POST /orders for Reffy from local Jakarta clock times.
func (e *routeEnv) createBody(date, from, to string) map[string]any {
	req := e.request(date, from, to, "")
	return map[string]any{
		"employee_id": e.emp, "window_start": instant(req.WindowStart), "window_end": instant(req.WindowEnd),
		"compensation": req.Compensation, "reason": req.Reason, "idempotency_key": newKey(),
	}
}

// grantCompanies limits an account to the listed companies (the company access list, ADR 0035).
func (e *routeEnv) grantCompanies(account string, companies ...string) {
	e.t.Helper()
	for _, c := range companies {
		e.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, account, c)
	}
}

// orderRowCount counts the order rows of Reffy. The statement is fixed: no table name goes into SQL text (D04).
func (e *routeEnv) orderRowCount() int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM overtime_orders WHERE employee_id = $1`, e.emp).Scan(&n); err != nil {
		e.t.Fatalf("count orders: %v", err)
	}
	return n
}

// realization commits an ACTIVE order of Reffy and its PROPOSED realization (the job of T57 makes the same row).
func (e *routeEnv) realization(date, from, to string, minutes int32) store.OvertimeRealization {
	e.t.Helper()
	o := e.activeOrder(date, from, to)
	r, err := store.New(e.pool).InsertRealization(context.Background(), store.InsertRealizationParams{
		OrderID: o.ID, ProposedMinutes: minutes, WorkedIntervals: []byte(`[]`), Now: pgTime(orderNow),
	})
	if err != nil {
		e.t.Fatalf("insert realization: %v", err)
	}
	return r
}

// holidayRecord commits a PROPOSED ROSTER record of Reffy and returns its id.
func (e *routeEnv) holidayRecord() string {
	e.t.Helper()
	return e.str(`INSERT INTO overtime_holiday_work (employee_id, work_date, source, reference_minutes, worked_minutes, proposed_units, updated_at)
		VALUES ($1, '2027-03-07', 'ROSTER', 480, 480, 2, now()) RETURNING id`, e.emp)
}

// verificationCount counts the verification revisions of a realization.
func (e *routeEnv) verificationCount(realizationID string) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM overtime_verifications WHERE realization_id = $1`, realizationID).Scan(&n); err != nil {
		e.t.Fatalf("count verifications: %v", err)
	}
	return n
}

// holidayStatus reads the status and the proposal revision of a holiday work record.
func (e *routeEnv) holidayStatus(id string) (status string, revision int) {
	e.t.Helper()
	if err := e.pool.QueryRow(context.Background(), `SELECT status, proposal_revision FROM overtime_holiday_work WHERE id = $1`, id).Scan(&status, &revision); err != nil {
		e.t.Fatalf("read holiday work: %v", err)
	}
	return status, revision
}

// activityCount counts the activity lines of an account email that contain the text.
func (e *routeEnv) activityCount(email, contains string) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM logging_activities WHERE email = $1 AND description LIKE '%' || $2 || '%'`, email, contains).Scan(&n); err != nil {
		e.t.Fatalf("count activity: %v", err)
	}
	return n
}
