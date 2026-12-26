package me

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const announcementsPath = "/api/app/me/announcements"

// annEnv is an env with one company and the helpers that seed announcements. The access reset of newEnv truncates
// the accounts with CASCADE, which empties the employees and the announcement tables that reference them.
type annEnv struct {
	*env
	company string
	seq     int
}

func newAnnEnv(t *testing.T) *annEnv {
	t.Helper()
	e := newEnv(t)
	dbtest.TruncateCascade(t, e.pool, `TRUNCATE employees, announcements CASCADE`)
	mustExec(t, e.pool, `DELETE FROM locations`)
	mustExec(t, e.pool, `DELETE FROM companies`)
	e.account("hr")
	company := scanOne[string](t, e.pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('ANC', 'ANC', now()) RETURNING id`)
	return &annEnv{env: e, company: company}
}

// employee seeds an account with an employee row and returns the account id.
func (e *annEnv) employee() string {
	e.t.Helper()
	e.seq++
	id := fmt.Sprintf("emp%d", e.seq)
	e.account(id)
	mustExec(e.t, e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, 'ACTIVE', 'Test Employee', '2026-01-01', now())`, fmt.Sprintf("ANC20260101%04d", e.seq), e.company, id)
	return id
}

// published inserts an announcement with a PUBLISHED first version for the accounts and returns both ids.
func (e *annEnv) published(at time.Time, ackRequired bool, accounts ...string) (announcementID, versionID string) {
	e.t.Helper()
	announcementID = scanOne[string](e.t, e.pool, `INSERT INTO announcements (audience_mode, all_companies, created_by_account_id, created_by_name, updated_at)
		VALUES ('filters', true, 'hr', 'HR Tester', now()) RETURNING id`)
	versionID = e.version(announcementID, 1, ackRequired)
	e.publishAt(versionID, at)
	for _, account := range accounts {
		e.recipient(announcementID, account)
	}
	return announcementID, versionID
}

func (e *annEnv) version(announcementID string, number int, ackRequired bool) string {
	e.t.Helper()
	return scanOne[string](e.t, e.pool, `INSERT INTO announcement_versions (announcement_id, number, title, body, ack_required, updated_at)
		VALUES ($1, $2, $3, 'Isi pengumuman', $4, now()) RETURNING id`, announcementID, number, fmt.Sprintf("Judul %d", number), ackRequired)
}

func (e *annEnv) publishAt(versionID string, at time.Time) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE announcement_versions SET status = 'PUBLISHED', published_at = $2,
		content_hash = encode(sha256(convert_to(jsonb_build_array(title, body)::text, 'UTF8')), 'hex'),
		display_ends_at = $2::timestamptz + interval '14 days', settings_versions = '{}'::jsonb, updated_at = now()
		WHERE id = $1`, versionID, at)
}

func (e *annEnv) recipient(announcementID, account string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO announcement_recipients (announcement_id, employee_id)
		SELECT $1, id FROM employees WHERE account_id = $2`, announcementID, account)
}

func (e *annEnv) hash(versionID string) string {
	e.t.Helper()
	return scanOne[string](e.t, e.pool, `SELECT COALESCE(content_hash, repeat('0', 64)) FROM announcement_versions WHERE id = $1`, versionID)
}

func (e *annEnv) ackRows(announcementID string) int {
	e.t.Helper()
	return scanOne[int](e.t, e.pool, `SELECT count(*)::int FROM announcement_acknowledgements WHERE announcement_id = $1`, announcementID)
}

func announcementAckBody(versionID, hash string) map[string]any {
	return map[string]any{"version_id": versionID, "content_hash": hash}
}

// body decodes the `data` of a success envelope.
func decodeData[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var env struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("envelope: %v (%s)", err, rec.Body.String())
	}
	return env.Data
}

func wantCode(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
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

type ownItem struct {
	ID            string `json:"id"`
	VersionID     string `json:"version_id"`
	VersionNumber int    `json:"version_number"`
	Status        string `json:"status"`
	Pending       bool   `json:"pending"`
}

type ownPage struct {
	Items      []ownItem `json:"items"`
	NextCursor *string   `json:"next_cursor"`
}

func idsOf(items []ownItem) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.ID
	}
	return out
}

func wantIDs(t *testing.T, got []ownItem, want ...string) {
	t.Helper()
	g := idsOf(got)
	if strings.Join(g, ",") != strings.Join(want, ",") {
		t.Fatalf("ids = %v, want %v", g, want)
	}
}

// T02, AC33, S01: the three routes answer 401 without a token and write nothing. They have no RequirePerm, so a
// token with no key is enough for the other tests (S01 exception).
func TestOwnAnnouncementRoutesAnswer401WithoutAToken(t *testing.T) {
	e := newAnnEnv(t)
	account := e.employee()
	id, version := e.published(time.Now().Add(-time.Hour), true, account)
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, announcementsPath, nil},
		{http.MethodGet, announcementsPath + "/" + id, nil},
		{http.MethodPost, announcementsPath + "/" + id + "/acknowledgements", announcementAckBody(version, e.hash(version))},
	} {
		wantCode(t, e.do(c.method, c.path, c.body), http.StatusUnauthorized, "")
	}
	if e.ackRows(id) != 0 {
		t.Fatal("an unauthenticated request stored a row")
	}
}

// AC24, AC28, AC44: the first acknowledgement answers 201 with the row; a repeat answers 200 with the same row; the
// stored row names the token account and the hash; the list shows the row as not pending.
func TestAcknowledgeRouteAnswers201ThenTheSameRowWith200(t *testing.T) {
	e := newAnnEnv(t)
	account := e.employee()
	id, version := e.published(time.Now().Add(-time.Hour), true, account)
	path := announcementsPath + "/" + id + "/acknowledgements"
	tok := e.token(account)

	rec := e.as(tok, http.MethodPost, path, announcementAckBody(version, e.hash(version)))
	wantCode(t, rec, http.StatusCreated, "")
	first := decodeData[struct {
		ID             string `json:"id"`
		AnnouncementID string `json:"announcement_id"`
		VersionID      string `json:"version_id"`
		ContentHash    string `json:"content_hash"`
	}](t, rec)
	if first.AnnouncementID != id || first.VersionID != version || first.ContentHash != e.hash(version) {
		t.Fatalf("row = %+v", first)
	}
	if got := scanOne[string](t, e.pool, `SELECT account_id FROM announcement_acknowledgements WHERE id = $1`, first.ID); got != account {
		t.Fatalf("stored account = %s, want %s", got, account)
	}

	rec = e.as(tok, http.MethodPost, path, announcementAckBody(version, e.hash(version)))
	wantCode(t, rec, http.StatusOK, "")
	if again := decodeData[struct {
		ID string `json:"id"`
	}](t, rec); again.ID != first.ID || e.ackRows(id) != 1 {
		t.Fatalf("repeat id = %s, rows = %d; want %s and 1", again.ID, e.ackRows(id), first.ID)
	}

	page := decodeData[ownPage](t, e.as(tok, http.MethodGet, announcementsPath, nil))
	if len(page.Items) != 1 || page.Items[0].Pending {
		t.Fatalf("list = %+v, want one row that is not pending", page.Items)
	}
}

// AC25, AC47: a recipient with no row for version 1 gets 409 VERSION_NOT_CURRENT that names version 2; a recipient that
// acknowledged version 1 gets 200 and its row. While version 2 is only SCHEDULED, version 1 is current.
func TestAcknowledgeRouteNamesTheCurrentVersionInThe409(t *testing.T) {
	e := newAnnEnv(t)
	done, late := e.employee(), e.employee()
	id, v1 := e.published(time.Now().Add(-2*time.Hour), true, done, late)
	v2 := e.version(id, 2, true)
	mustExec(t, e.pool, `UPDATE announcement_versions SET status = 'SCHEDULED', publish_at = now() + interval '1 day' WHERE id = $1`, v2)
	path := announcementsPath + "/" + id + "/acknowledgements"

	first := e.as(e.token(done), http.MethodPost, path, announcementAckBody(v1, e.hash(v1)))
	wantCode(t, first, http.StatusCreated, "")
	if got := decodeData[ownPage](t, e.as(e.token(late), http.MethodGet, announcementsPath, nil)); got.Items[0].VersionNumber != 1 {
		t.Fatalf("while scheduled the list shows version %d, want 1", got.Items[0].VersionNumber)
	}

	mustExec(t, e.pool, `UPDATE announcement_versions SET status = 'SUPERSEDED', updated_at = now() WHERE id = $1`, v1)
	e.publishAt(v2, time.Now().Add(-time.Minute))

	wantCode(t, e.as(e.token(done), http.MethodPost, path, announcementAckBody(v1, e.hash(v1))), http.StatusOK, "")
	rec := e.as(e.token(late), http.MethodPost, path, announcementAckBody(v1, e.hash(v1)))
	wantCode(t, rec, http.StatusConflict, "VERSION_NOT_CURRENT")
	var body struct {
		Details struct {
			VersionID     string `json:"current_version_id"`
			VersionNumber int    `json:"current_version_number"`
		} `json:"details"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Details.VersionID != v2 || body.Details.VersionNumber != 2 {
		t.Fatalf("409 body = %s, want details that name version 2", rec.Body.String())
	}
	if e.ackRows(id) != 1 {
		t.Fatalf("rows = %d, want 1", e.ackRows(id))
	}
}

// AC26, AC27: a wrong hash, an EXPIRED version, and a version with no flag answer 409 and store no row.
func TestAcknowledgeRouteRefusesAWrongHashAnExpiredAndANotRequiredVersion(t *testing.T) {
	e := newAnnEnv(t)
	account := e.employee()
	tok := e.token(account)
	id, version := e.published(time.Now().Add(-time.Hour), true, account)
	expired, expiredVersion := e.published(time.Now().Add(-2*time.Hour), true, account)
	mustExec(t, e.pool, `UPDATE announcement_versions SET status = 'EXPIRED', ended_at = now(), updated_at = now() WHERE id = $1`, expiredVersion)
	plain, plainVersion := e.published(time.Now().Add(-3*time.Hour), false, account)

	wantCode(t, e.as(tok, http.MethodPost, announcementsPath+"/"+id+"/acknowledgements", announcementAckBody(version, strings.Repeat("a", 64))),
		http.StatusConflict, "VERSION_NOT_CURRENT")
	wantCode(t, e.as(tok, http.MethodPost, announcementsPath+"/"+expired+"/acknowledgements", announcementAckBody(expiredVersion, e.hash(expiredVersion))),
		http.StatusConflict, "VERSION_NOT_CURRENT")
	wantCode(t, e.as(tok, http.MethodPost, announcementsPath+"/"+plain+"/acknowledgements", announcementAckBody(plainVersion, e.hash(plainVersion))),
		http.StatusConflict, "VERSION_NOT_CURRENT")
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM announcement_acknowledgements`); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// AC30: a body with an employee id, an account id, a missing field, or a bad shape answers 422 and stores no row.
func TestAcknowledgeRouteRefusesABodyWithAnEmployeeIDWith422(t *testing.T) {
	e := newAnnEnv(t)
	account := e.employee()
	other := e.employee()
	tok := e.token(account)
	id, version := e.published(time.Now().Add(-time.Hour), true, account, other)
	path := announcementsPath + "/" + id + "/acknowledgements"
	hash := e.hash(version)
	otherEmployee := scanOne[string](t, e.pool, `SELECT id FROM employees WHERE account_id = $1`, other)

	for name, body := range map[string]map[string]any{
		"employee id":  {"version_id": version, "content_hash": hash, "employee_id": otherEmployee},
		"account id":   {"version_id": version, "content_hash": hash, "account_id": other},
		"no hash":      {"version_id": version},
		"no version":   {"content_hash": hash},
		"bad version":  {"version_id": "not-a-guid", "content_hash": hash},
		"bad hash":     {"version_id": version, "content_hash": "xyz"},
		"empty object": {},
	} {
		t.Run(name, func(t *testing.T) {
			wantCode(t, e.as(tok, http.MethodPost, path, body), http.StatusUnprocessableEntity, "")
		})
	}
	if e.ackRows(id) != 0 {
		t.Fatal("a refused request stored a row")
	}
}

// AC31, BR17: during act-as, the acknowledge route answers 403 ACT_AS_BLOCKED and stores no row; the two GET routes
// return the rows of the target.
func TestActAsRefusesTheAcknowledgeAndReadsTheTargetRows(t *testing.T) {
	e := newAnnEnv(t)
	target := e.employee()
	actor := "actor"
	// A system position may act as any account of another position (BR4). The target keeps the base position.
	dbtest.SeedPosition(t, e.pool, "boss", nil, true)
	dbtest.SeedRole(t, e.pool, "bossrole", "unit", "boss", nil)
	e.accountWith(actor, "ACTIVE", "bossrole")
	id, version := e.published(time.Now().Add(-time.Hour), true, target)

	dbtest.SeedRefreshToken(t, e.pool, "rt-actas-ann", actor, "actasfamily", time.Hour, false)
	session, err := startActAs(e, actor, target)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := e.tokens.EncryptAccess(platformauth.AccessClaims{
		Sub: target, Role: "staffrole", Email: target + "@example.test", Fid: "actasfamily",
		Act: &platformauth.ActClaim{Sub: actor, Email: actor + "@example.test", SID: session},
	}, platformauth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute), ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}

	wantCode(t, e.as(tok, http.MethodPost, announcementsPath+"/"+id+"/acknowledgements", announcementAckBody(version, e.hash(version))),
		http.StatusForbidden, "ACT_AS_BLOCKED")
	if e.ackRows(id) != 0 {
		t.Fatal("a blocked request stored a row")
	}
	wantIDs(t, decodeData[ownPage](t, e.as(tok, http.MethodGet, announcementsPath, nil)).Items, id)
	wantCode(t, e.as(tok, http.MethodGet, announcementsPath+"/"+id, nil), http.StatusOK, "")
}

// startActAs opens an act-as session of the actor on the target and returns its id.
func startActAs(e *annEnv, actor, target string) (string, error) {
	session, _, err := rbac.NewActAsStore(e.rdb).Start(context.Background(), actor, target, time.Now())
	if err != nil {
		return "", err
	}
	return session.SID, nil
}

// AC32: an account with no employee, an employee who is not a recipient, a draft only, and an unknown id answer the
// same 404 on the read and the acknowledge route; the list of an account with no employee is empty.
func TestOwnAnnouncementRoutesAnswerTheSame404ForARowThatIsNotOwn(t *testing.T) {
	e := newAnnEnv(t)
	owner, stranger := e.employee(), e.employee()
	e.account("noemployee")
	id, version := e.published(time.Now().Add(-time.Hour), true, owner)
	draft := scanOne[string](t, e.pool, `INSERT INTO announcements (audience_mode, all_companies, created_by_account_id, created_by_name, updated_at)
		VALUES ('filters', true, 'hr', 'HR Tester', now()) RETURNING id`)
	draftVersion := e.version(draft, 1, true)
	e.recipient(draft, stranger)
	unknown := "00000000-0000-4000-8000-000000000001"

	var bodies []string
	for _, c := range []struct{ token, announcement, version string }{
		{e.token("noemployee"), id, version},
		{e.token(stranger), id, version},
		{e.token(stranger), draft, draftVersion},
		{e.token(owner), unknown, version},
	} {
		get := e.as(c.token, http.MethodGet, announcementsPath+"/"+c.announcement, nil)
		wantCode(t, get, http.StatusNotFound, "")
		post := e.as(c.token, http.MethodPost, announcementsPath+"/"+c.announcement+"/acknowledgements", announcementAckBody(c.version, e.hash(c.version)))
		wantCode(t, post, http.StatusNotFound, "")
		bodies = append(bodies, stripRequestID(get.Body.String()), stripRequestID(post.Body.String()))
	}
	for _, b := range bodies {
		if b != bodies[0] {
			t.Fatalf("404 bodies differ: %s and %s", b, bodies[0])
		}
	}
	wantIDs(t, decodeData[ownPage](t, e.as(e.token("noemployee"), http.MethodGet, announcementsPath, nil)).Items)
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM announcement_acknowledgements`); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

func stripRequestID(body string) string {
	var m map[string]any
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		return body
	}
	delete(m, "requestId")
	out, _ := json.Marshal(m)
	return string(out)
}

// AC37, AC47: each employee sees only the own rows, pending first, then newest first. A DRAFT is never shown.
func TestListRouteShowsOnlyOwnRowsPendingFirst(t *testing.T) {
	e := newAnnEnv(t)
	one, two := e.employee(), e.employee()
	now := time.Now()
	pending, _ := e.published(now.Add(-3*time.Hour), true, one)
	newest, _ := e.published(now.Add(-1*time.Hour), false, one, two)
	acked, ackedVersion := e.published(now.Add(-2*time.Hour), true, one)
	onlyTwo, _ := e.published(now.Add(-4*time.Hour), true, two)
	draft := scanOne[string](t, e.pool, `INSERT INTO announcements (audience_mode, all_companies, created_by_account_id, created_by_name, updated_at)
		VALUES ('filters', true, 'hr', 'HR Tester', now()) RETURNING id`)
	e.version(draft, 1, true)
	e.recipient(draft, one)
	wantCode(t, e.as(e.token(one), http.MethodPost, announcementsPath+"/"+acked+"/acknowledgements", announcementAckBody(ackedVersion, e.hash(ackedVersion))),
		http.StatusCreated, "")

	wantIDs(t, decodeData[ownPage](t, e.as(e.token(one), http.MethodGet, announcementsPath, nil)).Items, pending, newest, acked)
	wantIDs(t, decodeData[ownPage](t, e.as(e.token(two), http.MethodGet, announcementsPath, nil)).Items, onlyTwo, newest)

	// The detail holds the text and the hash of the visible version.
	rec := e.as(e.token(one), http.MethodGet, announcementsPath+"/"+pending, nil)
	wantCode(t, rec, http.StatusOK, "")
	detail := decodeData[struct {
		Title       string `json:"title"`
		Body        string `json:"body"`
		ContentHash string `json:"content_hash"`
		Pending     bool   `json:"pending"`
	}](t, rec)
	if detail.Title != "Judul 1" || detail.Body != "Isi pengumuman" || len(detail.ContentHash) != 64 || !detail.Pending {
		t.Fatalf("detail = %+v", detail)
	}
}

// AC54: `filter=pending&take=5` returns only own pending rows; an unknown filter, a bad cursor, and a `take` over 20
// answer 422; the cursor pages the filtered list.
func TestListRouteFilterPendingTakeAndCursor(t *testing.T) {
	e := newAnnEnv(t)
	account, other := e.employee(), e.employee()
	now := time.Now()
	var pending []string
	for i := 0; i < 7; i++ {
		id, _ := e.published(now.Add(-time.Duration(i)*time.Minute), true, account)
		pending = append(pending, id)
	}
	e.published(now, false, account) // not required
	e.published(now, true, other)    // not own
	tok := e.token(account)

	first := decodeData[ownPage](t, e.as(tok, http.MethodGet, announcementsPath+"?filter=pending&take=5", nil))
	wantIDs(t, first.Items, pending[:5]...)
	if first.NextCursor == nil {
		t.Fatal("no next cursor")
	}
	second := decodeData[ownPage](t, e.as(tok, http.MethodGet, announcementsPath+"?filter=pending&take=5&cursor="+*first.NextCursor, nil))
	wantIDs(t, second.Items, pending[5:]...)
	if second.NextCursor != nil {
		t.Fatalf("next cursor = %q on the last page", *second.NextCursor)
	}

	for _, q := range []string{"?filter=all", "?cursor=!!!", "?take=21", "?take=0", "?cursor="} {
		wantCode(t, e.as(tok, http.MethodGet, announcementsPath+q, nil), http.StatusUnprocessableEntity, "")
	}
}

// No route takes an employee id or an account id: a query value of that name never changes whose rows the route
// returns.
func TestNoOwnAnnouncementRouteTakesAnEmployeeID(t *testing.T) {
	e := newAnnEnv(t)
	one, two := e.employee(), e.employee()
	e.published(time.Now(), true, one)
	secret, _ := e.published(time.Now(), true, two)
	twoEmployee := scanOne[string](t, e.pool, `SELECT id FROM employees WHERE account_id = $1`, two)

	for _, q := range []string{"?employee_id=" + twoEmployee, "?account_id=" + two} {
		rec := e.as(e.token(one), http.MethodGet, announcementsPath+q, nil)
		if rec.Code == http.StatusOK {
			for _, id := range idsOf(decodeData[ownPage](t, rec).Items) {
				if id == secret {
					t.Fatalf("%s returned a row of another employee", q)
				}
			}
		}
	}
	wantCode(t, e.as(e.token(one), http.MethodGet, announcementsPath+"/"+secret, nil), http.StatusNotFound, "")
}
