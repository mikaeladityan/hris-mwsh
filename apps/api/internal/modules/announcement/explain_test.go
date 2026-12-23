package announcement_test

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// otherAnnouncements is the number of other announcements with the same ceiling of recipients. They make the version
// under test a fraction of the table, so a sequential scan reads rows beyond the version.
//
// The count must stay high enough that the planner does not choose a sequential scan even when VACUUM leaves the
// visibility map incomplete (a busy whole-suite run). Then the index-only scan costs as much as a plain index scan,
// and with four other announcements a sequential scan (cost 3069) beat it. With 16 a bitmap heap scan wins.
const otherAnnouncements = 16

// The statements below are copies of ListRecipientsForVersion, CountRecipientsForVersion, and CountVersionAcks in
// queries.sql with positional parameters. Change them together with the queries.
const (
	explainList = `SELECT e.id AS employee_id, e.employee_number, e.full_name, e.status AS employee_status,
       k.acknowledged_at,
       ($1::date IS NOT NULL AND $2::date > $1::date AND k.id IS NULL)::boolean AS overdue
FROM announcement_recipients r
JOIN employees e ON e.id = r.employee_id
LEFT JOIN announcement_acknowledgements k ON k.recipient_id = r.id AND k.version_id = $3::text
WHERE r.announcement_id = $4::text
  AND ($5::text IS NULL
       OR ($5::text = 'pending' AND k.id IS NULL)
       OR ($5::text = 'acknowledged' AND k.id IS NOT NULL))
ORDER BY e.employee_number, r.id
LIMIT 500 OFFSET 0`

	explainCount = `SELECT count(*)::int
FROM announcement_recipients r
LEFT JOIN announcement_acknowledgements k ON k.recipient_id = r.id AND k.version_id = $1::text
WHERE r.announcement_id = $2::text
  AND ($3::text IS NULL
       OR ($3::text = 'pending' AND k.id IS NULL)
       OR ($3::text = 'acknowledged' AND k.id IS NOT NULL))`

	explainAcks = `SELECT count(*)::int FROM announcement_acknowledgements WHERE version_id = $1::text`
)

// explain runs EXPLAIN (ANALYZE, BUFFERS) and returns the plan text.
func (s *sEnv) explain(sql string, args ...any) string {
	s.t.Helper()
	rows, err := s.pool.Query(context.Background(), "EXPLAIN (ANALYZE, BUFFERS) "+sql, args...)
	if err != nil {
		s.t.Fatalf("explain: %v", err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			s.t.Fatal(err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		s.t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

var (
	recipientScanNode = regexp.MustCompile(`(Index Scan|Index Only Scan|Bitmap Heap Scan|Bitmap Index Scan)\b.*announcement_recipients`)
	actualRows        = regexp.MustCompile(`actual time=\S+ rows=(\d+(?:\.\d+)?) loops=(\d+)`)
)

// recipientScanRows returns the number of index and bitmap scan nodes on announcement_recipients in the plan, and the
// most rows (rows x loops) that one of them returned. A sequential scan has no such node: its rows are filtered.
func recipientScanRows(plan string) (scans int, maxRows int) {
	for _, line := range strings.Split(plan, "\n") {
		if !recipientScanNode.MatchString(line) {
			continue
		}
		m := actualRows.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		// Postgres prints the rows of a node per loop and rounded, for example 500.00 or 6666.67.
		rows, _ := strconv.ParseFloat(m[1], 64)
		loops, _ := strconv.ParseFloat(m[2], 64)
		scans++
		maxRows = max(maxRows, int(math.Round(rows*loops)))
	}
	return scans, maxRows
}

// Required plan check (ADR 0026, data.md → Required plan checks, S22): one version with the ceiling of 20,000
// recipients and about half acknowledged. The plans of the recipient list at take = 500 for `pending` and
// `acknowledged`, of its count, and of CountVersionAcks must not scan announcement_recipients beyond the rows of the
// version, and the sort must not spill to disk. Sixteen other announcements hold 20,000 recipient rows each, so a
// sequential scan of the table would read rows beyond the version. The test logs the plans for the ledger.
func TestExplainRecipientListPlans(t *testing.T) {
	const ceiling = 20_000
	// The bulk rows stay in the clone of the package: every test starts with newEnv, which truncates the tables.
	s := newSEnv(t, map[string]string{"announcement.max_recipients": "20000"})
	code := queryString(t, s.pool, `SELECT code FROM companies WHERE id = $1`, s.company)

	mustExec(t, s.pool, `INSERT INTO accounts (id, email, password, status, role_id, updated_at)
		SELECT 'xacc' || g, 'xacc' || g || '@example.test', 'x', 'ACTIVE', 'role', now() FROM generate_series(1, $1::int) g`, ceiling)
	mustExec(t, s.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		SELECT $2::text || '9' || lpad(g::text, 11, '0'), $3::text, 'xacc' || g, 'ACTIVE', 'Karyawan ' || g, '2026-01-01', now()
		FROM generate_series(1, $1::int) g`, ceiling, code, s.company)

	due := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	businessDate := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	in := s.input()
	in.DueDate = &due
	target := s.mustCreate(in)
	s.publishDirect(target)
	announcements := []string{target.AnnouncementID}
	for i := 0; i < otherAnnouncements; i++ {
		announcements = append(announcements, s.mustCreate(s.input()).AnnouncementID)
	}
	mustExec(t, s.pool, `UPDATE announcements SET recipients_fixed_at = now(), recipients_fixed_date = '2026-12-23' WHERE id = ANY ($1::text[])`,
		announcements)
	for _, id := range announcements {
		mustExec(t, s.pool, `INSERT INTO announcement_recipients (announcement_id, employee_id)
			SELECT $1::text, id FROM employees WHERE employee_number LIKE $3::text || '9%' ORDER BY employee_number LIMIT $2::int`,
			id, ceiling, code)
	}
	mustExec(t, s.pool, `INSERT INTO announcement_acknowledgements (announcement_id, version_id, recipient_id, employee_id, account_id, content_hash)
		SELECT r.announcement_id, v.id, r.id, e.id, e.account_id, v.content_hash
		FROM (SELECT *, row_number() OVER (ORDER BY id) AS n FROM announcement_recipients WHERE announcement_id = $1) r
		JOIN employees e ON e.id = r.employee_id
		JOIN announcement_versions v ON v.id = $2
		WHERE r.n % 2 = 0`, target.AnnouncementID, target.VersionID)
	// VACUUM sets the visibility map, as autovacuum does on a live table: the unique key
	// (announcement_id, id, employee_id) then serves the recipient scan as an index-only scan.
	mustExec(t, s.pool, `VACUUM (ANALYZE) announcement_recipients`)
	mustExec(t, s.pool, `VACUUM (ANALYZE) announcement_acknowledgements`)
	mustExec(t, s.pool, `VACUUM (ANALYZE) employees`)

	if got := queryInt(t, s.pool, `SELECT count(*)::int FROM announcement_acknowledgements WHERE version_id = $1`, target.VersionID); got != ceiling/2 {
		t.Fatalf("acknowledgements = %d, want %d", got, ceiling/2)
	}

	plans := map[string]string{
		"ListRecipientsForVersion pending": s.explain(explainList, due, businessDate, target.VersionID, target.AnnouncementID, "pending"),
		"ListRecipientsForVersion acknowledged": s.explain(explainList, due, businessDate, target.VersionID,
			target.AnnouncementID, "acknowledged"),
		"CountRecipientsForVersion pending": s.explain(explainCount, target.VersionID, target.AnnouncementID, "pending"),
		"CountVersionAcks":                  s.explain(explainAcks, target.VersionID),
	}
	for name, plan := range plans {
		t.Logf("PLAN %s\n%s", name, plan)
		if strings.Contains(plan, "Seq Scan on announcement_recipients") {
			t.Errorf("%s: sequential scan of announcement_recipients beyond the version's rows", name)
		}
		scans, maxRows := recipientScanRows(plan)
		if strings.Contains(plan, "announcement_recipients") && scans == 0 {
			t.Errorf("%s: the plan reads announcement_recipients without an index or bitmap scan node", name)
		}
		if maxRows > ceiling {
			t.Errorf("%s: a scan of announcement_recipients returns %d rows, more than the %d rows of the version", name, maxRows, ceiling)
		}
		if strings.Contains(plan, "Sort Method: external") {
			t.Errorf("%s: the sort spills to disk", name)
		}
	}
}
