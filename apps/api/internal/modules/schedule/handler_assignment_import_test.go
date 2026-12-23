package schedule_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

const (
	apiImportTemplate = apiAssignments + "/import/template"
	apiImportConfig   = apiAssignments + "/import/config"
	apiImportPreview  = apiAssignments + "/import/preview"
	apiImportExecute  = apiAssignments + "/import/execute"
	apiImportStatus   = apiAssignments + "/import/status/"
)

// importHTTPEnv is an httpEnv with the import limits and the pattern "Toko" of company SCA.
func newImportHTTPEnv(t *testing.T, tweak ...func(*deps.Deps)) *httpEnv {
	t.Helper()
	e := newHTTPEnv(t, tweak...)
	e.exec(`DELETE FROM import_runs`)
	e.exec(`DELETE FROM river_job`)
	// The job reads the access list of its owner from the database (S05): the HR actor of these tests has the all scope.
	e.exec(`UPDATE roles SET permissions = ARRAY['company:access:all'] WHERE id = 'role'`)
	e.intSetting(plannedwork.KeyImportMaxRows.String(), 2000)
	e.intSetting(plannedwork.KeyImportMaxFileBytes.String(), 1048576)
	e.createShiftPattern("Toko", "2027-04-01", shift("A", "07:00", "15:00"))
	return e
}

// upload sends a multipart body with one file field.
func (e *httpEnv) upload(path, token, csv string) *httptest.ResponseRecorder {
	e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "penetapan.csv")
	if err != nil {
		e.t.Fatal(err)
	}
	_, _ = part.Write([]byte(csv))
	_ = mw.Close()
	req := httptest.NewRequest("POST", path, &body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

// tokenOf is token for another seeded account.
func (e *httpEnv) tokenOf(account string, perms ...string) string {
	e.t.Helper()
	dbtest.SeedAccount(e.t, e.pool, account, "ACTIVE", "role")
	family := "fam-" + account
	dbtest.SeedRefreshToken(e.t, e.pool, "rt-"+family, account, family, time.Hour, false)
	tok, err := e.tokens.EncryptAccess(
		auth.AccessClaims{Sub: account, Role: "r", Perms: perms, Email: account + "@example.test", Fid: family},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

// importStatus is ImportRunStatus with the result type of the assignment import.
type importStatus struct {
	FailedCode *string                                  `json:"failed_code"`
	ImportId   string                                   `json:"import_id"`
	Progress   int                                      `json:"progress"`
	Result     *contract.ScheduleAssignmentImportResult `json:"result"`
	State      string                                   `json:"state"`
	TotalRows  int                                      `json:"total_rows"`
}

func importRoutes() []struct{ method, path, body string } {
	id := "00000000-0000-4000-8000-000000000001"
	return []struct{ method, path, body string }{
		{"GET", apiImportTemplate, ""},
		{"GET", apiImportConfig, ""},
		{"POST", apiImportPreview, ""},
		{"POST", apiImportExecute, `{"import_id":"` + id + `"}`},
		{"GET", apiImportStatus + id, ""},
	}
}

// AC98: each of the five routes answers 401 without a session, and 403 for a holder of `schedule:read` only, of
// `schedule:roster:manage` only, and of no key.
func TestAssignmentImportRoutesRequireAuthenticationAndTheManageKey(t *testing.T) {
	e := newImportHTTPEnv(t)
	for _, r := range importRoutes() {
		if rec := e.send(r.method, r.path, "", r.body); rec.Code != http.StatusUnauthorized {
			t.Errorf("no token: %s %s = %d, want 401", r.method, r.path, rec.Code)
		}
		for name, tok := range map[string]string{
			"no key": e.token(), "schedule:read": e.token("schedule:read"), "schedule:roster:manage": e.token("schedule:roster:manage"),
		} {
			if rec := e.send(r.method, r.path, tok, r.body); rec.Code != http.StatusForbidden {
				t.Errorf("%s: %s %s = %d, want 403", name, r.method, r.path, rec.Code)
			}
		}
	}
}

// AC86 over HTTP, AC93 (config): the template has a BOM, CRLF, and the header row; the config lists the six columns, the
// six levels, and the Settings limits at the call.
func TestAssignmentImportTemplateAndConfig(t *testing.T) {
	e := newImportHTTPEnv(t)
	tok := e.token("schedule:manage", "company:access:all")
	rec := e.do("GET", apiImportTemplate, tok, nil)
	if rec.Code != 200 || !strings.HasPrefix(rec.Body.String(), "\uFEFF"+importHeader+"\r\n") || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("template = %d %q (%s)", rec.Code, rec.Body.String(), rec.Header().Get("Content-Type"))
	}
	e.intSetting(plannedwork.KeyImportMaxRows.String(), 7)
	cfg := decode[contract.ResponseScheduleAssignmentImportConfig](t, e.do("GET", apiImportConfig, tok, nil), 200)
	if cfg.MaxRows != 7 || cfg.MaxFileBytes != 1048576 || len(cfg.Columns) != 6 || len(cfg.TargetLevels) != 6 || cfg.TemplateVersion < 1 {
		t.Fatalf("config = %+v", cfg)
	}
	if cfg.Columns[0].Name != "COMPANY_CODE" || cfg.Columns[5].Name != "VALID_UNTIL" {
		t.Fatalf("columns = %+v, want the order of the template", cfg.Columns)
	}
}

// AC87, AC93, AB13 over HTTP: the preview answers 201 with the counts; 413 for a file over the row cap read from
// Settings and over the byte limit; 400 for a missing header; 415 for a body that is not multipart. Nothing is cached
// for a refused file.
func TestAssignmentImportPreviewOverHTTP(t *testing.T) {
	e := newImportHTTPEnv(t)
	tok := e.token("schedule:manage", "company:access:all")
	rows := strings.Repeat("SCA,Toko,COMPANY,,2027-04-01,\r\n", 1)

	p := decode[contract.ScheduleAssignmentImportPreview](t, e.upload(apiImportPreview, tok, importHeader+"\r\n"+rows+"SCA,Tidak Ada,COMPANY,,2027-04-01,\r\n"), 201)
	wantCounts(t, p, 2, 1, 1)
	runs := e.count(`SELECT count(*) FROM import_runs`)

	e.intSetting(plannedwork.KeyImportMaxRows.String(), 5)
	rec := e.upload(apiImportPreview, tok, importHeader+"\r\n"+strings.Repeat(rows, 6))
	if rec.Code != 413 || !strings.Contains(rec.Body.String(), "IMPORT_ROW_LIMIT") {
		t.Fatalf("6 rows under a cap of 5 = %d %s, want 413 IMPORT_ROW_LIMIT", rec.Code, rec.Body.String())
	}
	e.intSetting(plannedwork.KeyImportMaxRows.String(), 2000)
	e.intSetting(plannedwork.KeyImportMaxFileBytes.String(), 1024)
	rec = e.upload(apiImportPreview, tok, importHeader+"\r\n"+strings.Repeat(rows, 100))
	if rec.Code != 413 || !strings.Contains(rec.Body.String(), "IMPORT_FILE_TOO_LARGE") {
		t.Fatalf("a file over the byte limit = %d %s, want 413 IMPORT_FILE_TOO_LARGE", rec.Code, rec.Body.String())
	}
	e.intSetting(plannedwork.KeyImportMaxFileBytes.String(), 1048576)
	rec = e.upload(apiImportPreview, tok, "COMPANY_CODE,PATTERN_NAME\r\nSCA,Toko\r\n")
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "IMPORT_HEADER_INVALID") {
		t.Fatalf("a missing header = %d %s, want 400 IMPORT_HEADER_INVALID", rec.Code, rec.Body.String())
	}
	if rec := e.do("POST", apiImportPreview, tok, map[string]string{"file": "x"}); rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("a JSON body = %d, want 415", rec.Code)
	}
	if n := e.count(`SELECT count(*) FROM import_runs`); n != runs {
		t.Fatalf("a refused file cached %d run(s)", n-runs)
	}
}

// AC94, AC95, AC102, AB15 over HTTP: execute answers 202 `queued`; the status is 404 for a previewed run, `queued`, then
// `completed` with the result once the job ran; another actor gets 404 on the status and on a repeated execute; a
// second execute answers 409.
func TestAssignmentImportExecuteAndStatusOverHTTP(t *testing.T) {
	e := newImportHTTPEnv(t)
	tok := e.token("schedule:manage", "company:access:all")
	stranger := e.tokenOf("acc2", "schedule:manage", "company:access:all")
	e.bulkEmployees(1000, 3)

	csv := importHeader + "\r\n" + strings.Join(employeeLines([]string{"EMP202601011001", "EMP202601011002", "EMP202601011003"}, "2027-04-01", ""), "\r\n") + "\r\n"
	p := decode[contract.ScheduleAssignmentImportPreview](t, e.upload(apiImportPreview, tok, csv), 201)
	wantCounts(t, p, 3, 3, 0)

	if rec := e.do("GET", apiImportStatus+p.ImportId, tok, nil); rec.Code != 404 {
		t.Fatalf("status of a previewed run = %d, want 404", rec.Code)
	}
	if rec := e.do("POST", apiImportExecute, stranger, map[string]string{"import_id": p.ImportId}); rec.Code != 404 {
		t.Fatalf("execute by another actor = %d, want 404", rec.Code)
	}
	enq := decode[contract.ImportEnqueued](t, e.do("POST", apiImportExecute, tok, map[string]string{"import_id": p.ImportId}), 202)
	if enq.ImportId != p.ImportId || enq.State != contract.ImportRunState("queued") {
		t.Fatalf("enqueued = %+v", enq)
	}
	if rec := e.do("POST", apiImportExecute, tok, map[string]string{"import_id": p.ImportId}); rec.Code != 409 {
		t.Fatalf("second execute = %d, want 409", rec.Code)
	}
	if st := decode[importStatus](t, e.do("GET", apiImportStatus+p.ImportId, tok, nil), 200); st.State != "queued" || st.Result != nil || st.TotalRows != 3 {
		t.Fatalf("queued status = %+v", st)
	}
	if rec := e.do("GET", apiImportStatus+p.ImportId, stranger, nil); rec.Code != 404 {
		t.Fatalf("status by another actor = %d, want 404", rec.Code)
	}

	w := schedule.NewAssignmentImportWorker(deps.Deps{Pool: e.pool, Logger: slog.Default(), Now: func() time.Time { return clock }})
	if err := w.Work(context.Background(), &river.Job[schedule.AssignmentImportArgs]{
		JobRow: &rivertype.JobRow{ID: 1, Attempt: 1, MaxAttempts: 3}, Args: schedule.AssignmentImportArgs{ImportID: p.ImportId, OwnerAccountID: "acc"},
	}); err != nil {
		t.Fatalf("job: %v", err)
	}
	st := decode[importStatus](t, e.do("GET", apiImportStatus+p.ImportId, tok, nil), 200)
	if st.State != "completed" || st.Progress != 100 || st.Result == nil || st.Result.Created != 3 || st.Result.Closed != 0 {
		t.Fatalf("completed status = %+v", st)
	}
	if rec := e.do("GET", apiImportStatus+"not-a-guid", tok, nil); rec.Code != 400 && rec.Code != 404 && rec.Code != 422 {
		t.Fatalf("status of a malformed id = %d", rec.Code)
	}
}

// AC97 over HTTP: execute with a preview that has no valid row answers 400 and inserts no job; an unknown id answers 404.
func TestAssignmentImportExecuteRefusals(t *testing.T) {
	e := newImportHTTPEnv(t)
	tok := e.token("schedule:manage", "company:access:all")
	p := decode[contract.ScheduleAssignmentImportPreview](t, e.upload(apiImportPreview, tok, importHeader+"\r\nSCA,Tidak Ada,COMPANY,,2027-04-01,\r\n"), 201)
	wantCounts(t, p, 1, 0, 1)
	rec := e.do("POST", apiImportExecute, tok, map[string]string{"import_id": p.ImportId})
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "IMPORT_NO_VALID_ROWS") {
		t.Fatalf("execute with no valid row = %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do("POST", apiImportExecute, tok, map[string]string{"import_id": "00000000-0000-4000-8000-0000000000aa"}); rec.Code != 404 {
		t.Fatalf("execute of an unknown id = %d, want 404", rec.Code)
	}
	if n := e.count(`SELECT count(*) FROM river_job WHERE kind = $1`, schedule.KindAssignmentImport); n != 0 {
		t.Fatalf("jobs = %d, want 0", n)
	}
}

// The literal `import` segment does not collide with `/assignments/{id}/end` (net/http prefers the literal), and the
// upload path is listed for the body limit of the app (S06, S19).
func TestAssignmentImportRouteSegmentAndUploadPath(t *testing.T) {
	e := newImportHTTPEnv(t)
	tok := e.token("schedule:manage", "company:access:all")
	for _, path := range []string{apiAssignments + "/import/end", apiAssignments + "/import/cancel"} {
		if rec := e.do("POST", path, tok, map[string]string{"reason": "x"}); rec.Code == 200 || rec.Code == 202 || rec.Code == 201 {
			t.Fatalf("POST %s = %d", path, rec.Code)
		}
	}
	if got := schedule.UploadPaths(); len(got) != 1 || got[0] != apiImportPreview {
		t.Fatalf("upload paths = %v, want %s", got, apiImportPreview)
	}
}

// S15, API4: the preview and the execute are rate limited for each account, as the calendar import is. A later call
// in the window answers 429. The status, config, and template routes take no limit (the poll runs every second).
func TestAssignmentImportPreviewAndExecuteAreRateLimited(t *testing.T) {
	e := newImportHTTPEnv(t, func(d *deps.Deps) {
		d.Redis = dbtest.Redis(t, redisSlot)
		d.Config.Env = "development"
	})
	tok := e.token("schedule:manage", "company:access:all")
	csv := importHeader + "\r\nSCA,Toko,COMPANY,,2027-04-01,\r\n"

	limited := false
	for i := 0; i < 30 && !limited; i++ {
		limited = e.upload(apiImportPreview, tok, csv).Code == http.StatusTooManyRequests
	}
	if !limited {
		t.Fatal("no 429 on the preview after 30 calls")
	}
	limited = false
	body := map[string]string{"import_id": "00000000-0000-4000-8000-000000000001"}
	for i := 0; i < 30 && !limited; i++ {
		limited = e.do("POST", apiImportExecute, tok, body).Code == http.StatusTooManyRequests
	}
	if !limited {
		t.Fatal("no 429 on the execute after 30 calls")
	}
	for _, path := range []string{apiImportConfig, apiImportTemplate, apiImportStatus + "00000000-0000-4000-8000-000000000001"} {
		if code := e.do("GET", path, tok, nil).Code; code == http.StatusTooManyRequests {
			t.Fatalf("GET %s = 429, want no limit on the read routes", path)
		}
	}
}

// S15 (code review s15-F1): the preview and the execute are also limited for each client IP. Several accounts that
// share one IP stay below the limit of each account, and the IP limit answers 429 for all of them.
func TestAssignmentImportPreviewAndExecuteAreRateLimitedPerIP(t *testing.T) {
	e := newImportHTTPEnv(t, func(d *deps.Deps) {
		d.Redis = dbtest.Redis(t, redisSlot)
		d.Config.Env = "development"
	})
	csv := importHeader + "\r\nSCA,Toko,COMPANY,,2027-04-01,\r\n"
	newToken := func(n int) string {
		id := fmt.Sprintf("acc-ip-%d", n)
		dbtest.SeedAccount(t, e.pool, id, "ACTIVE", "role")
		dbtest.SeedRefreshToken(t, e.pool, "rt-"+id, id, "fam-"+id, time.Hour, false)
		tok, err := e.tokens.EncryptAccess(
			auth.AccessClaims{Sub: id, Role: "r", Perms: []string{"schedule:manage", "company:access:all"}, Email: id + "@example.test", Fid: "fam-" + id},
			auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
		)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	tokens := make([]string, 12)
	for n := range tokens {
		tokens[n] = newToken(n)
	}
	accountToken := func(n int) string { return tokens[n] }

	// 12 accounts with 6 calls each: each account stays below the limit of 20, the 72 calls together pass the IP limit.
	limited := false
	for call := 0; call < 6 && !limited; call++ {
		for n := 0; n < 12 && !limited; n++ {
			limited = e.upload(apiImportPreview, accountToken(n), csv).Code == http.StatusTooManyRequests
		}
	}
	if !limited {
		t.Fatal("no 429 on the preview from one IP with 72 calls of 12 accounts")
	}
	limited = false
	body := map[string]string{"import_id": "00000000-0000-4000-8000-000000000001"}
	for call := 0; call < 6 && !limited; call++ {
		for n := 0; n < 12 && !limited; n++ {
			limited = e.do("POST", apiImportExecute, accountToken(n), body).Code == http.StatusTooManyRequests
		}
	}
	if !limited {
		t.Fatal("no 429 on the execute from one IP with 72 calls of 12 accounts")
	}
}

// ipEnv is an import HTTP env with the limiter on and `tokens`, one for each of five accounts. Each account stays under
// its own limit of 20, so only the limit for each IP can answer 429.
type ipEnv struct {
	e      *httpEnv
	tokens []string
}

func newIPEnv(t *testing.T) *ipEnv {
	t.Helper()
	e := newImportHTTPEnv(t, func(d *deps.Deps) {
		d.Redis = dbtest.Redis(t, redisSlot)
		d.Config.Env = "development"
	})
	out := &ipEnv{e: e}
	for n := 0; n < 5; n++ {
		id := fmt.Sprintf("acc-ipx-%d", n)
		dbtest.SeedAccount(t, e.pool, id, "ACTIVE", "role")
		dbtest.SeedRefreshToken(t, e.pool, "rt-"+id, id, "fam-"+id, time.Hour, false)
		tok, err := e.tokens.EncryptAccess(
			auth.AccessClaims{Sub: id, Role: "r", Perms: []string{"schedule:manage", "company:access:all"}, Email: id + "@example.test", Fid: "fam-" + id},
			auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
		)
		if err != nil {
			t.Fatal(err)
		}
		out.tokens = append(out.tokens, tok)
	}
	return out
}

// execute posts an execute call as account n through h, with the socket address and the headers given. The import id
// is unknown, so a call that passes the limiters answers 404.
func (x *ipEnv) execute(h http.Handler, n int, remoteAddr string, header map[string]string) int {
	x.e.t.Helper()
	req := httptest.NewRequest("POST", apiImportExecute, strings.NewReader(`{"import_id":"00000000-0000-4000-8000-000000000001"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+x.tokens[n])
	req.RemoteAddr = remoteAddr
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

// exhaust sends calls from the accounts 0 to 3 in turn, with 17 calls for each (under the limit of 20 for an account,
// over the limit of 60 for an IP). It answers whether a call got 429. header is called with the call number.
func (x *ipEnv) exhaust(h http.Handler, remoteAddr string, header func(call int) map[string]string) bool {
	x.e.t.Helper()
	for call := 0; call < 68; call++ {
		var hd map[string]string
		if header != nil {
			hd = header(call)
		}
		if x.execute(h, call%4, remoteAddr, hd) == http.StatusTooManyRequests {
			return true
		}
	}
	return false
}

// S15: behind the BFF the bucket is the X-Client-IP that the BFF sent, not the socket address (which is the BFF
// itself). An IP that is limited does not limit another IP.
func TestAssignmentImportIPLimitKeysOnTheTrustedBFFClientIP(t *testing.T) {
	x := newIPEnv(t)
	h := middleware.BFFCredential("test-secret")(middleware.ClientIP()(x.e.handler))
	bff := func(ip string) func(int) map[string]string {
		return func(int) map[string]string {
			return map[string]string{middleware.HeaderBFFSecret: "test-secret", middleware.HeaderClientIP: ip}
		}
	}
	const socket = "10.0.0.1:4000" // the BFF host, the same for every client

	if !x.exhaust(h, socket, bff("203.0.113.7")) {
		t.Fatal("no 429 for one client IP sent by the BFF")
	}
	if code := x.execute(h, 4, socket, bff("203.0.113.8")(0)); code == http.StatusTooManyRequests {
		t.Fatal("another client IP behind the same BFF socket is limited: the bucket is the socket address")
	}
}

// S15: without the BFF headers the bucket is the socket address (RemoteAddr), and another address has its own bucket.
func TestAssignmentImportIPLimitFallsBackToRemoteAddr(t *testing.T) {
	x := newIPEnv(t)
	if !x.exhaust(x.e.handler, "198.51.100.1:5000", nil) {
		t.Fatal("no 429 for one socket address")
	}
	if code := x.execute(x.e.handler, 4, "198.51.100.2:5000", nil); code == http.StatusTooManyRequests {
		t.Fatal("another socket address is limited with the first")
	}
	// The port is not part of the bucket: a new connection of the same host stays limited.
	if code := x.execute(x.e.handler, 4, "198.51.100.1:5999", nil); code != http.StatusTooManyRequests {
		t.Fatalf("same host, new port = %d, want 429", code)
	}
}

// S15: a caller cannot choose its own bucket. X-Forwarded-For and X-Real-IP are never read, and X-Client-IP counts only
// after the BFF credential passed (the platform ClientIP middleware).
func TestAssignmentImportIPLimitCannotBeEvadedWithForgedHeaders(t *testing.T) {
	x := newIPEnv(t)
	// ClientIP alone, as a call that has not passed BFFCredential: the header is not trusted.
	h := middleware.ClientIP()(x.e.handler)
	forged := func(call int) map[string]string {
		ip := fmt.Sprintf("192.0.2.%d", call+1)
		return map[string]string{"X-Forwarded-For": ip, "X-Real-IP": ip, "Forwarded": "for=" + ip, middleware.HeaderClientIP: ip}
	}
	if !x.exhaust(h, "198.51.100.9:6000", forged) {
		t.Fatal("a new forged address on each call evaded the IP limit")
	}
	// And on the bare handler (no ClientIP middleware at all) the forwarded headers change nothing.
	if x2 := newIPEnv(t); !x2.exhaust(x2.e.handler, "198.51.100.10:6000", forged) {
		t.Fatal("a forged header evaded the IP limit without the middleware")
	}
}
