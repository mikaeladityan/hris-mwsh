package announcement_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

const (
	apiBase       = "/api/app/announcement"
	testKeyHex    = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	unknownID     = "00000000-0000-4000-8000-000000000001"
	announcements = apiBase + "/announcements"
)

// hEnv is a pEnv with the module mounted on a test mux as cmd/api mounts it: Authenticate, RequireActive,
// RequirePerm, the request validator, the handler (internal/modules/doc.go).
type hEnv struct {
	*sEnv
	handler http.Handler
	tokens  *auth.Tokens
	actAs   *rbac.ActAsStore
	issued  map[string]string
}

func newHEnv(t *testing.T, overrides map[string]string) *hEnv {
	t.Helper()
	s := newPEnv(t, overrides)
	tk, err := auth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour)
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
	redis := dbtest.Redis(t, redisSlot)
	actAs := rbac.NewActAsStore(redis)
	client, err := jobs.NewInsertOnlyClient(s.pool)
	if err != nil {
		t.Fatal(err)
	}
	mux := httpx.NewRouter()
	announcement.Register(mux, deps.Deps{
		Pool: s.pool, Redis: redis, Config: config.Config{BusinessTimeZone: "Asia/Jakarta"}, Tokens: tk,
		Guard:    middleware.NewGuard(middleware.GuardOptions{DB: s.pool, Tokens: tk, ActAs: actAs}),
		Validate: validate, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Jobs: client,
		Now: func() time.Time { return time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC) },
	}, settings.NewReader())
	return &hEnv{sEnv: s, handler: dbtest.ValidateResponses(t, httpx.Base(mux)), tokens: tk, actAs: actAs, issued: map[string]string{}}
}

// token is an access token of the seeded account "acc" with the keys. IsSystem is false, so a missing key is a real 403.
func (h *hEnv) token(perms ...string) string {
	h.t.Helper()
	name := strings.Join(perms, ",")
	if tok, ok := h.issued[name]; ok {
		return tok
	}
	// The refresh token id is a counter: a name of four keys is longer than the 64 characters of the column.
	dbtest.SeedRefreshToken(h.t, h.pool, "rt-ann-"+strconv.Itoa(len(h.issued)), "acc", "accfamily", time.Hour, false)
	tok, err := h.tokens.EncryptAccess(
		auth.AccessClaims{Sub: "acc", Role: "role", Perms: perms, Email: "acc@example.test", Fid: "accfamily"},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		h.t.Fatal(err)
	}
	h.issued[name] = tok
	return tok
}

// managerToken holds read and manage with the access to every company.
func (h *hEnv) managerToken() string {
	return h.token(rbac.AnnouncementRead, rbac.AnnouncementManage, rbac.CompanyAccessAll)
}

func (h *hEnv) do(method, path, token string, body any) *httptest.ResponseRecorder {
	h.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			h.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	return rec
}

// data decodes the `data` of a success envelope into dst.
func data(t *testing.T, rec *httptest.ResponseRecorder, dst any) {
	t.Helper()
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("envelope: %v (%s)", err, rec.Body.String())
	}
	if err := json.Unmarshal(env.Data, dst); err != nil {
		t.Fatalf("data: %v (%s)", err, env.Data)
	}
}

// wantStatus fails unless the response has the status; with a code it also checks the error code.
func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d (%s)", rec.Code, status, rec.Body.String())
	}
	if code == "" {
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body.Code != code {
		t.Fatalf("code = %q, want %q (%s)", body.Code, code, rec.Body.String())
	}
}

// createBody is a valid create request for company A.
func (h *hEnv) createBody() map[string]any {
	return map[string]any{
		"title": "Judul", "body": "Isi **tebal**", "ack_required": true,
		"audience_mode": "filters", "company_ids": []string{h.company},
	}
}

func (h *hEnv) created() contract.ResponseAnnouncement {
	h.t.Helper()
	rec := h.do(http.MethodPost, announcements, h.managerToken(), h.createBody())
	wantStatus(h.t, rec, http.StatusCreated, "")
	var out contract.ResponseAnnouncement
	data(h.t, rec, &out)
	return out
}

var requestIDField = regexp.MustCompile(`"requestId":"[^"]*"`)

// withoutRequestID drops the id of the request, the one field that differs between two answers of the same error.
func withoutRequestID(body string) string {
	return requestIDField.ReplaceAllString(body, `"requestId":""`)
}

type routeCase struct{ method, path string }

// manageRoutes change data or read the form helpers; readRoutes only read announcements.
func manageRoutes(id string) []routeCase {
	return []routeCase{
		{http.MethodPost, announcements},
		{http.MethodPost, announcements + "/" + id + "/versions"},
		{http.MethodPatch, announcements + "/" + id + "/versions/1"},
		{http.MethodDelete, announcements + "/" + id + "/versions/1"},
		{http.MethodGet, apiBase + "/audience-count?audience_mode=filters"},
		{http.MethodGet, apiBase + "/employee-lookup"},
		{http.MethodGet, apiBase + "/form-config"},
	}
}

func readRoutes(id string) []routeCase {
	return []routeCase{
		{http.MethodGet, announcements},
		{http.MethodGet, announcements + "/" + id},
		{http.MethodGet, announcements + "/" + id + "/versions/1"},
		{http.MethodGet, announcements + "/" + id + "/versions/1/recipients"},
	}
}

// bodyFor gives a route with a body a valid-shaped one, so the answer under test is the guard and not the validator.
func bodyFor(h *hEnv, c routeCase) any {
	switch {
	case c.method == http.MethodPost && c.path == announcements:
		return h.createBody()
	case c.method == http.MethodPatch:
		return map[string]any{"title": "Baru"}
	}
	return nil
}

// T02, S01: every route answers 401 without a token and 403 without its key, before the validator and the service.
func TestEveryRouteAnswers401WithoutATokenAnd403WithoutTheKey(t *testing.T) {
	h := newHEnv(t, nil)
	all := append(manageRoutes(unknownID), readRoutes(unknownID)...)
	for _, c := range all {
		wantStatus(t, h.do(c.method, c.path, "", bodyFor(h, c)), http.StatusUnauthorized, "")
		wantStatus(t, h.do(c.method, c.path, h.token(), bodyFor(h, c)), http.StatusForbidden, "")
	}
	// `announcement:read` alone opens the reads and nothing that changes data or helps the form.
	readOnly := h.token(rbac.AnnouncementRead, rbac.CompanyAccessAll)
	for _, c := range manageRoutes(unknownID) {
		wantStatus(t, h.do(c.method, c.path, readOnly, bodyFor(h, c)), http.StatusForbidden, "")
	}
	// `announcement:manage` alone does not open the reads (the keys are separate rows of the catalog).
	manageOnly := h.token(rbac.AnnouncementManage, rbac.CompanyAccessAll)
	for _, c := range readRoutes(unknownID) {
		wantStatus(t, h.do(c.method, c.path, manageOnly, bodyFor(h, c)), http.StatusForbidden, "")
	}
	if n := queryInt(t, h.pool, `SELECT count(*)::int FROM announcements`); n != 0 {
		t.Fatalf("a refused request created %d announcements", n)
	}
}

// BR1, BR3, AC44: create answers 201 with the detail; the version is a DRAFT; one activity line holds no text.
func TestCreateAnswers201WithTheDetail(t *testing.T) {
	h := newHEnv(t, nil)
	body := h.createBody()
	body["title"] = "Judul rahasia route"
	rec := h.do(http.MethodPost, announcements, h.managerToken(), body)
	wantStatus(t, rec, http.StatusCreated, "")

	var out contract.ResponseAnnouncement
	data(t, rec, &out)
	if out.CurrentVersion.Status != contract.AnnouncementVersionStatus("DRAFT") || out.CurrentVersion.Number != 1 ||
		out.OpenVersion != nil || len(out.Versions) != 1 || len(out.Audience.Companies) != 1 {
		t.Fatalf("detail = %+v", out)
	}
	if n := h.activityLines(out.Id); n != 1 {
		t.Fatalf("activity lines = %d, want 1", n)
	}
	if n := queryInt(t, h.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE '%rahasia%'`); n != 0 {
		t.Fatal("an activity line holds the title")
	}
}

// BR1, BR26, BR28, BR6: the create body is validated by the contract and by the service; nothing is saved.
func TestCreateRefusesABadBodyWith422(t *testing.T) {
	h := newHEnv(t, nil)
	mutate := func(f func(m map[string]any)) map[string]any {
		m := h.createBody()
		f(m)
		return m
	}
	for name, body := range map[string]map[string]any{
		"unknown key":       mutate(func(m map[string]any) { m["surprise"] = 1 }),
		"empty title":       mutate(func(m map[string]any) { m["title"] = "" }),
		"title over 200":    mutate(func(m map[string]any) { m["title"] = strings.Repeat("a", 201) }),
		"empty body":        mutate(func(m map[string]any) { m["body"] = "" }),
		"missing ack flag":  mutate(func(m map[string]any) { delete(m, "ack_required") }),
		"unknown mode":      mutate(func(m map[string]any) { m["audience_mode"] = "everyone" }),
		"http link":         mutate(func(m map[string]any) { m["body"] = "[x](http://a.id)" }),
		"image":             mutate(func(m map[string]any) { m["body"] = "![x](https://a.id/x.png)" }),
		"due date, no flag": mutate(func(m map[string]any) { m["ack_required"] = false; m["due_date"] = "2026-12-30" }),
		"mixed audience mode": mutate(func(m map[string]any) {
			m["audience_mode"] = "employees"
			m["employee_ids"] = []string{h.employeeIn(h.company)}
			m["division_ids"] = []string{unknownID}
		}),
	} {
		t.Run(name, func(t *testing.T) {
			wantStatus(t, h.do(http.MethodPost, announcements, h.managerToken(), body), http.StatusUnprocessableEntity, "")
		})
	}
	if n := queryInt(t, h.pool, `SELECT count(*)::int FROM announcements`); n != 0 {
		t.Fatalf("a refused create saved %d announcements", n)
	}
}

// BR3, BR1: a patch changes the draft and answers the version; `null` clears a date, a missing key keeps it.
func TestUpdateKeepsAMissingKeyAndClearsANull(t *testing.T) {
	h := newHEnv(t, nil)
	body := h.createBody()
	body["due_date"] = "2026-12-30"
	rec := h.do(http.MethodPost, announcements, h.managerToken(), body)
	wantStatus(t, rec, http.StatusCreated, "")
	var created contract.ResponseAnnouncement
	data(t, rec, &created)
	path := announcements + "/" + created.Id + "/versions/1"

	rec = h.do(http.MethodPatch, path, h.managerToken(), map[string]any{"title": "Judul baru"})
	wantStatus(t, rec, http.StatusOK, "")
	var v contract.ResponseAnnouncementVersion
	data(t, rec, &v)
	if v.Title != "Judul baru" || v.DueDate == nil || v.DueDate.Format("2006-01-02") != "2026-12-30" {
		t.Fatalf("after a patch without due_date: %+v", v)
	}

	rec = h.do(http.MethodPatch, path, h.managerToken(), map[string]any{"due_date": nil})
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &v)
	if v.DueDate != nil || v.Title != "Judul baru" {
		t.Fatalf("after due_date null: %+v", v)
	}

	wantStatus(t, h.do(http.MethodPatch, path, h.managerToken(), map[string]any{}), http.StatusUnprocessableEntity, "")
	wantStatus(t, h.do(http.MethodPatch, path, h.managerToken(), map[string]any{"title": ""}), http.StatusUnprocessableEntity, "")
	wantStatus(t, h.do(http.MethodPatch, announcements+"/"+created.Id+"/versions/9", h.managerToken(), map[string]any{"title": "x"}),
		http.StatusNotFound, "")
}

// BR3, BR10: a version that is not a DRAFT answers 409 NOT_DRAFT and keeps its text; the audience is locked after
// the first publish.
func TestUpdateAndDeleteOfAPublishedVersionAnswer409(t *testing.T) {
	h := newHEnv(t, nil)
	created := h.created()
	mustExec(t, h.pool, `UPDATE announcements SET recipients_fixed_at = now(), recipients_fixed_date = '2026-12-23' WHERE id = $1`, created.Id)
	h.publishDirect(announcement.DraftRef{AnnouncementID: created.Id, VersionID: created.CurrentVersion.Id, Number: 1})
	path := announcements + "/" + created.Id + "/versions/1"

	wantStatus(t, h.do(http.MethodPatch, path, h.managerToken(), map[string]any{"title": "x"}), http.StatusConflict, announcement.CodeNotDraft)
	wantStatus(t, h.do(http.MethodDelete, path, h.managerToken(), nil), http.StatusConflict, announcement.CodeNotDraft)
	if title, _ := h.versionText(created.CurrentVersion.Id); title != "Judul" {
		t.Fatalf("title = %q, the refused patch changed it", title)
	}

	corr := h.do(http.MethodPost, announcements+"/"+created.Id+"/versions", h.managerToken(), nil)
	wantStatus(t, corr, http.StatusCreated, "")
	wantStatus(t, h.do(http.MethodPatch, announcements+"/"+created.Id+"/versions/2", h.managerToken(),
		map[string]any{"audience_mode": "filters", "company_ids": []string{h.companyB}}), http.StatusConflict, announcement.CodeAudienceLocked)
}

// BR4: a correction answers 201 with version 2; a second one answers 409 DRAFT_EXISTS; an announcement with no
// published version answers 409 NO_PUBLISHED_VERSION.
func TestCorrectionRoute(t *testing.T) {
	h := newHEnv(t, nil)
	created := h.created()
	wantStatus(t, h.do(http.MethodPost, announcements+"/"+created.Id+"/versions", h.managerToken(), nil),
		http.StatusConflict, announcement.CodeNoPublishedVersion)

	h.publishDirect(announcement.DraftRef{AnnouncementID: created.Id, VersionID: created.CurrentVersion.Id, Number: 1})
	rec := h.do(http.MethodPost, announcements+"/"+created.Id+"/versions", h.managerToken(), nil)
	wantStatus(t, rec, http.StatusCreated, "")
	var v contract.ResponseAnnouncementVersion
	data(t, rec, &v)
	if v.Number != 2 || v.Status != contract.AnnouncementVersionStatus("DRAFT") {
		t.Fatalf("correction = %+v", v)
	}
	wantStatus(t, h.do(http.MethodPost, announcements+"/"+created.Id+"/versions", h.managerToken(), nil),
		http.StatusConflict, announcement.CodeDraftExists)
}

// BR3: deleting the first draft removes the announcement; the answer is 204 and a later read answers 404.
func TestDeleteOfTheFirstDraftAnswers204(t *testing.T) {
	h := newHEnv(t, nil)
	created := h.created()
	rec := h.do(http.MethodDelete, announcements+"/"+created.Id+"/versions/1", h.managerToken(), nil)
	wantStatus(t, rec, http.StatusNoContent, "")
	if rec.Body.Len() != 0 {
		t.Fatalf("a 204 has a body: %q", rec.Body.String())
	}
	wantStatus(t, h.do(http.MethodGet, announcements+"/"+created.Id, h.managerToken(), nil), http.StatusNotFound, "")
}

// BR7, BR24, AB8, AC46: out of the company scope and unknown give the same 404 body on every route; nothing changes.
func TestOutOfScopeAnswersTheSame404OnEveryRoute(t *testing.T) {
	h := newHEnv(t, nil)
	in := h.createBody()
	in["company_ids"] = []string{h.companyB}
	rec := h.do(http.MethodPost, announcements, h.managerToken(), in)
	wantStatus(t, rec, http.StatusCreated, "")
	var inB contract.ResponseAnnouncement
	data(t, rec, &inB)

	h.scopedCtx(h.company) // the access list of "acc": company A only
	scoped := h.token(rbac.AnnouncementRead, rbac.AnnouncementManage)
	all := append(manageRoutes(inB.Id), readRoutes(inB.Id)...)
	for _, c := range all {
		if !strings.Contains(c.path, inB.Id) {
			continue
		}
		known := h.do(c.method, c.path, scoped, bodyFor(h, c))
		unknown := h.do(c.method, strings.ReplaceAll(c.path, inB.Id, unknownID), scoped, bodyFor(h, c))
		wantStatus(t, known, http.StatusNotFound, "")
		if a, b := withoutRequestID(known.Body.String()), withoutRequestID(unknown.Body.String()); a != b {
			t.Fatalf("%s %s: out-of-scope body %s, unknown body %s", c.method, c.path, a, b)
		}
	}
	// A company outside the list in a create body answers the same 404 as an unknown company.
	body := h.createBody()
	body["company_ids"] = []string{h.companyB}
	wantStatus(t, h.do(http.MethodPost, announcements, scoped, body), http.StatusNotFound, "")
	if title, _ := h.versionText(inB.CurrentVersion.Id); title != "Judul" {
		t.Fatal("a refused request changed the version")
	}
}

// DD5, BR17: an act-as session answers 403 ACT_AS_BLOCKED on a route that changes data, and nothing changes.
func TestDuringActAsAWriteAnswers403ActAsBlocked(t *testing.T) {
	h := newHEnv(t, nil)
	perms := []string{rbac.AnnouncementRead, rbac.AnnouncementManage, rbac.CompanyAccessAll}
	div := queryString(t, h.pool, `INSERT INTO divisions (id, name, slug, updated_at) VALUES (gen_random_uuid()::text, 'Actas Div', 'actas-div', now()) RETURNING id`)
	pos := queryString(t, h.pool, `INSERT INTO positions (id, name, slug, rank, is_system, updated_at) VALUES (gen_random_uuid()::text, 'Actas Pos', 'actas-pos', 20, false, now()) RETURNING id`)
	role := queryString(t, h.pool, `INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at)
		VALUES (gen_random_uuid()::text, 'actas-role', $1, $2, $3::text[], now()) RETURNING id`, div, pos, perms)
	// A system position may act as any account (BR4); the reset of the next test seeds the position again.
	mustExec(t, h.pool, `UPDATE positions SET is_system = true WHERE id = 'pos'`)
	target := queryString(t, h.pool, `INSERT INTO accounts (id, email, password, status, role_id, updated_at)
		VALUES (gen_random_uuid()::text, 'actas-target@test.local', 'x', 'ACTIVE'::"STATUS", $1, now()) RETURNING id`, role)
	mustExec(t, h.pool, `INSERT INTO users (id, account_id, first_name, updated_at) VALUES (gen_random_uuid()::text, $1, 'Target', now())`, target)
	dbtest.SeedRefreshToken(t, h.pool, "rt-actas", "acc", "accfamily", time.Hour, false)
	session, _, err := h.actAs.Start(context.Background(), "acc", target, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	tok, err := h.tokens.EncryptAccess(auth.AccessClaims{
		Sub: target, Role: "role", Perms: perms, Email: "actas-target@test.local", Fid: "accfamily",
		Act: &auth.ActClaim{Sub: "acc", Email: "acc@example.test", SID: session.SID},
	}, auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute), ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}

	wantStatus(t, h.do(http.MethodPost, announcements, tok, h.createBody()), http.StatusForbidden, "ACT_AS_BLOCKED")
	wantStatus(t, h.do(http.MethodPost, announcements+"/"+unknownID+"/versions", tok, nil), http.StatusForbidden, "ACT_AS_BLOCKED")
	wantStatus(t, h.do(http.MethodPatch, announcements+"/"+unknownID+"/versions/1", tok, map[string]any{"title": "x"}), http.StatusForbidden, "ACT_AS_BLOCKED")
	wantStatus(t, h.do(http.MethodDelete, announcements+"/"+unknownID+"/versions/1", tok, nil), http.StatusForbidden, "ACT_AS_BLOCKED")
	if n := queryInt(t, h.pool, `SELECT count(*)::int FROM announcements`); n != 0 {
		t.Fatalf("a blocked create saved %d announcements", n)
	}
	// The reads follow the keys of the target.
	wantStatus(t, h.do(http.MethodGet, announcements, tok, nil), http.StatusOK, "")
}
