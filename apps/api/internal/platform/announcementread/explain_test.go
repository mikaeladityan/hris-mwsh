package announcementread_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// explainList is a copy of ListOwnAnnouncements in queries.sql with positional parameters. Change them together.
const explainList = `SELECT feed.announcement_id, feed.version_id, feed.version_number, feed.title, feed.status, feed.ack_required,
       feed.due_date, feed.published_at, feed.acknowledged_at, feed.pending,
       (feed.pending AND feed.due_date IS NOT NULL AND feed.due_date < $1::date)::boolean AS overdue
FROM (
    SELECT r.announcement_id, v.id AS version_id, v.number AS version_number, v.title, v.status::text AS status,
           v.ack_required, v.due_date, v.published_at, a.acknowledged_at,
           (v.status = 'PUBLISHED' AND v.ack_required AND a.id IS NULL)::boolean AS pending
    FROM announcement_recipients r
    CROSS JOIN LATERAL (
        SELECT av.id, av.number, av.title, av.status, av.ack_required, av.due_date, av.published_at
        FROM announcement_versions av
        WHERE av.announcement_id = r.announcement_id
          AND av.status IN ('PUBLISHED', 'EXPIRED', 'ARCHIVED')
        ORDER BY av.number DESC
        LIMIT 1
    ) v
    LEFT JOIN LATERAL (
        SELECT ak.id, ak.acknowledged_at
        FROM announcement_acknowledgements ak
        WHERE ak.recipient_id = r.id AND ak.version_id = v.id
        LIMIT 1
    ) a ON true
    WHERE r.employee_id = $2::text
      AND v.status IN ('PUBLISHED', 'EXPIRED')
) feed
WHERE (NOT $3::boolean OR feed.pending)
  AND (NOT $4::boolean
       OR (feed.pending::int, feed.published_at, feed.announcement_id) < ($5::int, $6::timestamptz, $7::text))
ORDER BY feed.pending DESC, feed.published_at DESC, feed.announcement_id DESC
LIMIT $8`

func (e *env) explain(sql string, args ...any) string {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), "EXPLAIN (ANALYZE, BUFFERS) "+sql, args...)
	if err != nil {
		e.t.Fatalf("explain: %v", err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			e.t.Fatal(err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

// Required plan check (data.md → Required plan checks, S22, plan N11): ListOwnAnnouncements with a cursor, over a
// table of 3,000 announcements where one employee has 600 recipient rows (a large feed) and 1,000 other employees have
// 30 each (30,600 rows). The own rows must come from `announcement_recipients_employee_id_announcement_id_idx`, no table scan may read the rows of
// other employees, the visible version must come from an index, and the order key (it holds the computed `pending`)
// must sort in memory and keep only the first rows of the page (top-N), never the whole feed and never on disk.
// The test logs the plans for the ledger.
func TestExplainOwnListWithACursor(t *testing.T) {
	const (
		announcementsTotal = 3000
		targetRows         = 600 // every fifth announcement
		otherEmployees     = 1000
	)
	e := newEnv(t)
	target := e.employee()
	mustExec(t, e.pool, `INSERT INTO accounts (id, email, password, status, role_id, updated_at)
		SELECT 'xacc' || g, 'xacc' || g || '@example.test', 'x', 'ACTIVE', 'role', now() FROM generate_series(1, $1::int) g`, otherEmployees)
	mustExec(t, e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		SELECT 'ANC9' || lpad(g::text, 11, '0'), $2::text, 'xacc' || g, 'ACTIVE', 'Karyawan ' || g, '2026-01-01', now()
		FROM generate_series(1, $1::int) g`, otherEmployees, e.company)

	mustExec(t, e.pool, `INSERT INTO announcements (id, audience_mode, all_companies, created_by_account_id, created_by_name, updated_at)
		SELECT 'ann' || g, 'filters', true, 'acc', 'HR Tester', now() FROM generate_series(1, $1::int) g`, announcementsTotal)
	// Six of seven announcements require acknowledgement, so the acknowledgement table is large enough that a scan of it
	// would read many rows of other employees.
	mustExec(t, e.pool, `INSERT INTO announcement_versions (announcement_id, number, title, body, ack_required, updated_at)
		SELECT 'ann' || g, 1, 'Judul ' || g, 'Isi', g % 7 <> 0, now() FROM generate_series(1, $1::int) g`, announcementsTotal)
	mustExec(t, e.pool, `UPDATE announcement_versions SET status = 'PUBLISHED',
		published_at = $1::timestamptz - (substring(announcement_id from 4)::int || ' minutes')::interval,
		content_hash = encode(sha256(convert_to(jsonb_build_array(title, body)::text, 'UTF8')), 'hex'),
		display_ends_at = $1::timestamptz + interval '14 days', settings_versions = '{}'::jsonb, updated_at = now()`, base)
	mustExec(t, e.pool, `INSERT INTO announcement_recipients (announcement_id, employee_id)
		SELECT a.id, $1::text FROM announcements a WHERE substring(a.id from 4)::int % 5 = 0`, target.employeeID)
	// Each other employee receives the 30 announcements with (number + employee index) divisible by 100.
	mustExec(t, e.pool, `INSERT INTO announcement_recipients (announcement_id, employee_id)
		SELECT a.id, p.id
		FROM announcements a
		JOIN (SELECT id, row_number() OVER (ORDER BY employee_number) AS n FROM employees WHERE id <> $1) p
		  ON (substring(a.id from 4)::int + p.n) % 100 = 0`, target.employeeID)
	// Half of the required rows of every employee are acknowledged (an even announcement number).
	mustExec(t, e.pool, `INSERT INTO announcement_acknowledgements (announcement_id, version_id, recipient_id, employee_id, account_id, content_hash)
		SELECT r.announcement_id, v.id, r.id, p.id, p.account_id, v.content_hash
		FROM announcement_recipients r
		JOIN employees p ON p.id = r.employee_id
		JOIN announcement_versions v ON v.announcement_id = r.announcement_id AND v.ack_required
		WHERE substring(r.announcement_id from 4)::int % 2 = 0`)
	// VACUUM sets the visibility map and the statistics, as autovacuum does on a live table.
	for _, table := range []string{"announcements", "announcement_versions", "announcement_recipients", "announcement_acknowledgements"} {
		mustExec(t, e.pool, `VACUUM (ANALYZE) `+table)
	}
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM announcement_recipients WHERE employee_id = $1`, target.employeeID); got != targetRows {
		t.Fatalf("recipient rows of the target = %d, want %d", got, targetRows)
	}
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM announcement_recipients`); got < 30_000 {
		t.Fatalf("recipient rows = %d, want at least 30,000", got)
	}

	today := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	cursorAt := base.Add(-1500 * time.Minute)
	plans := map[string]string{
		"ListOwnAnnouncements first page":          e.explain(explainList, today, target.employeeID, false, false, 0, cursorAt, "", 11),
		"ListOwnAnnouncements with cursor":         e.explain(explainList, today, target.employeeID, false, true, 0, cursorAt, "ann1500", 11),
		"ListOwnAnnouncements pending with cursor": e.explain(explainList, today, target.employeeID, true, true, 1, cursorAt, "ann1498", 6),
	}
	for name, plan := range plans {
		t.Logf("PLAN %s\n%s", name, plan)
		if !strings.Contains(plan, "announcement_recipients_employee_id_announcement_id_idx") {
			t.Errorf("%s: the own rows do not come from the (employee_id, announcement_id) index", name)
		}
		for _, table := range []string{"announcement_recipients", "announcement_versions", "announcement_acknowledgements"} {
			if strings.Contains(plan, "Seq Scan on "+table) {
				t.Errorf("%s: sequential scan of %s beyond the own rows", name, table)
			}
		}
		if strings.Contains(plan, "Sort Method: external") {
			t.Errorf("%s: the sort spills to disk", name)
		}
		// The sort must be a top-N heapsort under the Limit node: it keeps only the rows of the page. Any other method
		// (quicksort, for example) sorts every own row (qt14-F1).
		if !strings.Contains(plan, "Sort Method: top-N heapsort") {
			t.Errorf("%s: no top-N heapsort in the plan", name)
		}
		if strings.Contains(plan, "Sort Method: quicksort") || strings.Contains(plan, "Sort Method: external") {
			t.Errorf("%s: the whole feed is sorted; want a top-N sort", name)
		}
	}

	// Structure check on the JSON plan: the Limit node has a direct child Sort node with the method top-N heapsort. A
	// text search cannot show this, because a parent prints before its child anyway.
	for _, c := range []struct {
		name string
		args []any
	}{
		{"first page", []any{today, target.employeeID, false, false, 0, cursorAt, "", 11}},
		{"with cursor", []any{today, target.employeeID, false, true, 0, cursorAt, "ann1500", 11}},
		{"pending with cursor", []any{today, target.employeeID, true, true, 1, cursorAt, "ann1498", 6}},
	} {
		root := e.explainJSON(explainList, c.args...)
		if !limitHasTopNSortChild(root) {
			t.Errorf("%s: no Limit node whose child is a Sort node with Sort Method top-N heapsort", c.name)
		}
	}
}

// explainJSON runs EXPLAIN (ANALYZE, FORMAT JSON) and returns the root plan node.
func (e *env) explainJSON(sql string, args ...any) map[string]any {
	e.t.Helper()
	var raw []byte
	if err := e.pool.QueryRow(context.Background(), "EXPLAIN (ANALYZE, FORMAT JSON) "+sql, args...).Scan(&raw); err != nil {
		e.t.Fatalf("explain json: %v", err)
	}
	var doc []struct {
		Plan map[string]any `json:"Plan"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc) != 1 {
		e.t.Fatalf("explain json: %v (%s)", err, raw)
	}
	return doc[0].Plan
}

// limitHasTopNSortChild walks the plan tree and reports whether a Limit node has a direct child Sort node that ran as a
// top-N heapsort.
func limitHasTopNSortChild(node map[string]any) bool {
	children, _ := node["Plans"].([]any)
	if node["Node Type"] == "Limit" {
		for _, c := range children {
			child, _ := c.(map[string]any)
			if child["Node Type"] == "Sort" && child["Sort Method"] == "top-N heapsort" {
				return true
			}
		}
	}
	for _, c := range children {
		if child, ok := c.(map[string]any); ok && limitHasTopNSortChild(child) {
			return true
		}
	}
	return false
}
