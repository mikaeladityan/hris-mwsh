package activitylog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// Port of apps/api/src/test/activity-log/route.test.ts, permissions.test.ts, and schema.test.ts.
// The schema cases run against the OpenAPI validator that the route chain uses (ADR 0032).

const (
	listPath  = "/api/app/activity-logs"
	cleanPath = "/api/app/activity-logs/clean"
)

func cleanBody(days int) string {
	return `{"mode":"olderThan","days":` + strconv.Itoa(days) + `}`
}

func TestListRequiresAToken(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.call("GET", listPath, "", ""), 401, "")
}

func TestListRequiresTheReadPermission(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.call("GET", listPath, e.token(t, userPlain), ""), 403, "FORBIDDEN")
	wantStatus(t, e.call("GET", listPath, e.token(t, userCleaner), ""), 403, "FORBIDDEN")
}

func TestListAnswers403BeforeValidation(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.call("GET", listPath+"?take=999", e.token(t, userPlain), ""), 403, "FORBIDDEN")
	wantStatus(t, e.call("GET", listPath+"?take=999", "", ""), 401, "")
}

func TestListAnswersThePaginatedShape(t *testing.T) {
	e := newEnv(t)
	seedLog(t, e.pool, "a@test.local", "LOGIN", "first", time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC))

	rec := e.call("GET", listPath+"?email=a@test.local", e.token(t, userReader), "")
	d := dataOf(t, wantStatus(t, rec, 200, ""))

	items, ok := d["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("items = %v", d["items"])
	}
	item := items[0].(map[string]any)
	if item["email"] != "a@test.local" || item["activity"] != "LOGIN" || item["description"] != "first" || item["created_at"] != "2026-03-01T10:00:00.000Z" {
		t.Fatalf("item = %v", item)
	}
	if _, ok := item["id"].(float64); !ok {
		t.Fatalf("id = %v", item["id"])
	}
	if d["total"] != float64(1) || d["total_capped"] != false || d["page"] != float64(1) || d["take"] != float64(20) {
		t.Fatalf("data = %v", d)
	}
	query, ok := d["query"].(map[string]any)
	if !ok || query["email"] != "a@test.local" || query["page"] != float64(1) || query["take"] != float64(20) {
		t.Fatalf("query echo = %v", d["query"])
	}
}

func TestListSystemAccountPasses(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.call("GET", listPath, e.token(t, userSuper), ""), 200, "")
}

func TestListEmptyItemsIsAnArray(t *testing.T) {
	e := newEnv(t)
	rec := e.call("GET", listPath, e.token(t, userReader), "")
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestListRefusesBadQueries(t *testing.T) {
	e := newEnv(t)
	tok := e.token(t, userReader)
	cases := map[string]string{
		"take over 500":                "?take=999",
		"take zero":                    "?take=0",
		"page zero":                    "?page=0",
		"search over 100 characters":   "?search=" + url.QueryEscape(strings.Repeat("a", 101)),
		"email over 100 characters":    "?email=" + url.QueryEscape(strings.Repeat("a", 101)),
		"unknown activity":             "?activity=NOPE",
		"date_from not a date":         "?date_from=yesterday",
		"date_to not a date":           "?date_to=2026-13-45",
		"page beyond the list window":  "?page=501&take=20",
		"window with the default take": "?page=501",
	}
	for name, q := range cases {
		t.Run(name, func(t *testing.T) {
			body := wantStatus(t, e.call("GET", listPath+q, tok, ""), 422, "VALIDATION_ERROR")
			if body["error"] != "ValidationError" {
				t.Fatalf("body = %v", body)
			}
		})
	}
}

func TestListWindowEdgeIsAccepted(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.call("GET", listPath+"?page=500&take=20", e.token(t, userReader), ""), 200, "")
}

func TestListParsesDatesAndTimestamps(t *testing.T) {
	e := newEnv(t)
	seedLog(t, e.pool, "d@test.local", "LOGIN", "day one", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
	seedLog(t, e.pool, "d@test.local", "LOGIN", "day two", time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))
	tok := e.token(t, userReader)

	byDate := dataOf(t, wantStatus(t, e.call("GET", listPath+"?email=d@test.local&date_from=2026-01-01&date_to=2026-01-02", tok, ""), 200, ""))
	byStamp := dataOf(t, wantStatus(t, e.call("GET", listPath+"?email=d@test.local&date_from="+url.QueryEscape("2026-01-02T00:00:00Z"), tok, ""), 200, ""))
	if byDate["total"] != float64(1) || byStamp["total"] != float64(1) {
		t.Fatalf("by date %v, by timestamp %v", byDate["total"], byStamp["total"])
	}
}

func TestCleanRequiresAToken(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.call("POST", cleanPath, "", cleanBody(365)), 401, "")
	wantStatus(t, e.call("POST", cleanPath, "", `{"mode":"all"}`), 401, "")
}

func TestCleanRequiresTheCleanPermission(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.call("POST", cleanPath, e.token(t, userPlain), cleanBody(365)), 403, "FORBIDDEN")
	wantStatus(t, e.call("POST", cleanPath, e.token(t, userReader), cleanBody(365)), 403, "FORBIDDEN")
	wantStatus(t, e.call("POST", cleanPath, e.token(t, userPlain), `{"mode":"all"}`), 403, "FORBIDDEN")
}

func queuedJobs(t *testing.T, e *env) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM river_job WHERE kind = $1`, jobs.KindActivityLogCleanup).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// AC8: 202 enqueues a 365-day clean, returns the job id, and writes the audit row.
func TestCleanEnqueuesAJobAndLogsTheStart(t *testing.T) {
	e := newEnv(t)

	rec := e.call("POST", cleanPath, e.token(t, userCleaner), cleanBody(365))
	d := dataOf(t, wantStatus(t, rec, 202, ""))

	jobID, ok := d["jobId"].(string)
	if !ok || jobID == "" {
		t.Fatalf("data = %v", d)
	}
	var kind string
	var args []byte
	var maxAttempts int
	err := e.pool.QueryRow(context.Background(), `SELECT kind, args, max_attempts FROM river_job WHERE id = $1::bigint`, jobID).Scan(&kind, &args, &maxAttempts)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(args, &got); err != nil {
		t.Fatal(err)
	}
	if kind != jobs.KindActivityLogCleanup || got["days"] != float64(365) || got["actorEmail"] != "cleaner@example.test" || maxAttempts != 3 {
		t.Fatalf("kind %s, args %s, max attempts %d", kind, args, maxAttempts)
	}
	var email, activity, description string
	err = e.pool.QueryRow(context.Background(),
		`SELECT email, activity::text, description FROM logging_activities WHERE activity = 'CLEAN' ORDER BY id DESC LIMIT 1`).Scan(&email, &activity, &description)
	if err != nil {
		t.Fatal(err)
	}
	if email != "cleaner@example.test" || !strings.Contains(description, "Memulai pembersihan") || !strings.Contains(description, "365") {
		t.Fatalf("audit = %s %s %q", email, activity, description)
	}
}

// AC9, AC10: a bad body is 422 VALIDATION_ERROR and nothing is enqueued.
func TestCleanRefusesBadBodies(t *testing.T) {
	e := newEnv(t)
	tok := e.token(t, userCleaner)
	cases := map[string]string{
		"days below the 365 floor":     cleanBody(364),
		"days zero":                    cleanBody(0),
		"days above the 36500 ceiling": cleanBody(36501),
		"removed mode all":             `{"mode":"all"}`,
		"unknown mode":                 `{"mode":"wipe","days":365}`,
		"days missing":                 `{"mode":"olderThan"}`,
		"days not an integer":          `{"mode":"olderThan","days":365.5}`,
		"days a string":                `{"mode":"olderThan","days":"365"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			wantStatus(t, e.call("POST", cleanPath, tok, body), 422, "VALIDATION_ERROR")
			if n := queuedJobs(t, e); n != 0 {
				t.Fatalf("%d jobs queued", n)
			}
		})
	}
}

func TestCleanMalformedJSONIs400(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.call("POST", cleanPath, e.token(t, userCleaner), `{"mode":`), 400, "HTTP_EXCEPTION")
}

func TestCleanAcceptsTheCeiling(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.call("POST", cleanPath, e.token(t, userCleaner), cleanBody(36500)), 202, "")
}

// BR14, ADR 0034 item 5: a clean that is queued or running makes the next one answer 409, and the
// refused call enqueues nothing and writes no audit row.
func TestCleanAnswers409WhileACleanIsPending(t *testing.T) {
	e := newEnv(t)
	tok := e.token(t, userCleaner)
	wantStatus(t, e.call("POST", cleanPath, tok, cleanBody(365)), 202, "")

	body := wantStatus(t, e.call("POST", cleanPath, tok, cleanBody(400)), 409, "CONFLICT")
	if body["message"] != "Pembersihan log sedang berjalan" {
		t.Fatalf("body = %v", body)
	}
	if n := queuedJobs(t, e); n != 1 {
		t.Fatalf("%d jobs queued, want 1", n)
	}
	if n := countRows(t, e.pool, `activity = 'CLEAN'`); n != 1 {
		t.Fatalf("%d CLEAN rows, want 1", n)
	}
}

// A finished clean frees the slot again.
func TestCleanAcceptsANewCleanAfterTheLastOneEnded(t *testing.T) {
	e := newEnv(t)
	tok := e.token(t, userCleaner)
	wantStatus(t, e.call("POST", cleanPath, tok, cleanBody(365)), 202, "")
	if _, err := e.pool.Exec(context.Background(), `UPDATE river_job SET state = 'completed', finalized_at = now()`); err != nil {
		t.Fatal(err)
	}

	wantStatus(t, e.call("POST", cleanPath, tok, cleanBody(365)), 202, "")
}

func TestCleanStatusRequiresAToken(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.call("GET", cleanPath+"/1", "", ""), 401, "")
}

func TestCleanStatusRequiresTheCleanPermission(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.call("GET", cleanPath+"/1", e.token(t, userPlain), ""), 403, "FORBIDDEN")
	wantStatus(t, e.call("GET", cleanPath+"/1", e.token(t, userReader), ""), 403, "FORBIDDEN")
}

func TestCleanStatusAnswers404ForAnUnknownJob(t *testing.T) {
	e := newEnv(t)
	tok := e.token(t, userCleaner)
	for _, id := range []string{"missing", "999999", "-1", "99999999999999999999"} {
		body := wantStatus(t, e.call("GET", cleanPath+"/"+id, tok, ""), 404, "NOT_FOUND")
		if body["message"] != "Job tidak ditemukan" {
			t.Fatalf("id %s: body = %v", id, body)
		}
	}
}

func TestCleanStatusAnswers404ForAJobOfAnotherKind(t *testing.T) {
	e := newEnv(t)
	var id int64
	err := e.pool.QueryRow(context.Background(),
		`INSERT INTO river_job (kind, args, state, max_attempts, queue, priority) VALUES ('refresh_token_cleanup', '{}', 'available', 3, 'default', 1) RETURNING id`).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	wantStatus(t, e.call("GET", cleanPath+"/"+strconv.FormatInt(id, 10), e.token(t, userCleaner), ""), 404, "NOT_FOUND")
}

// The status keeps the BullMQ words of the contract: a queued job is "waiting".
func TestCleanStatusReportsAQueuedJob(t *testing.T) {
	e := newEnv(t)
	tok := e.token(t, userCleaner)
	jobID := dataOf(t, wantStatus(t, e.call("POST", cleanPath, tok, cleanBody(365)), 202, ""))["jobId"].(string)

	d := dataOf(t, wantStatus(t, e.call("GET", cleanPath+"/"+jobID, tok, ""), 200, ""))

	if d["jobId"] != jobID || d["status"] != "waiting" {
		t.Fatalf("data = %v", d)
	}
	if _, has := d["deleted"]; has {
		t.Fatalf("deleted must be absent before completion: %v", d)
	}
}

func TestStatusNameMapsRiverStatesToTheContractWords(t *testing.T) {
	cases := map[string]string{
		"available": "waiting", "pending": "waiting", "running": "active", "completed": "completed",
		"scheduled": "delayed", "retryable": "delayed", "discarded": "failed", "cancelled": "failed",
	}
	for state, want := range cases {
		if got := statusName(state); got != want {
			t.Errorf("statusName(%q) = %q, want %q", state, got, want)
		}
	}
}

func TestPathsKeepTheirMethodPattern(t *testing.T) {
	e := newEnv(t)
	// Hono answers a known path with another method as "not found" (httpx.NewRouter).
	wantStatus(t, e.call(http.MethodDelete, listPath, e.token(t, userSuper), ""), 404, "NOT_FOUND")
}
