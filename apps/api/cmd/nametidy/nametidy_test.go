package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/app"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "cmdnametidy"))
}

type result struct {
	code        int
	out, errOut string
}

func runCmd(t *testing.T, args ...string) result {
	t.Helper()
	var out bytes.Buffer
	return runWith(t, &out, args...)
}

// runWith runs the command with a given stdout. The result holds what a bytes.Buffer stdout got.
func runWith(t *testing.T, stdout io.Writer, args ...string) result {
	t.Helper()
	var errOut bytes.Buffer
	env := map[string]string{"DATABASE_URL": dbtest.URL(t)}
	code := run(context.Background(), args, func(k string) string { return env[k] }, stdout, &errOut)
	res := result{code: code, errOut: errOut.String()}
	if buf, ok := stdout.(*bytes.Buffer); ok {
		res.out = buf.String()
	}
	return res
}

// failNthWriter fails the n-th Write call (counted from 1) and accepts every other call.
type failNthWriter struct{ n, calls int }

func (w *failNthWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.calls == w.n {
		return 0, errors.New("disk full")
	}
	return len(p), nil
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func syncCatalog(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	reg, err := app.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.SyncCatalog(context.Background(), pool, reg, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
}

// fixture empties the name tables and gives the first value of the rules back. The reset truncates positions with
// CASCADE, which also empties the Settings versions, so the catalog sync runs after it.
func fixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.Pool(t)
	reset := func() {
		dbtest.ResetAccessData(t, pool)
		// employees CASCADE reaches the leave ledger tables, which refuse a plain TRUNCATE (00047).
		dbtest.TruncateCascade(t, pool, `TRUNCATE users, employees CASCADE`)
		syncCatalog(t, pool)
	}
	reset()
	t.Cleanup(func() {
		afterBatch, observeBucket, observeTx = nil, nil, nil
		reset()
	})
	return pool
}

func insertPosition(t *testing.T, pool *pgxpool.Pool, id, name string) {
	t.Helper()
	mustExec(t, pool, `INSERT INTO positions (id, name, slug, updated_at) VALUES ($1::text, $2::text, $1::text, now())`, id, name)
}

var employeeSeq int

func insertEmployee(t *testing.T, pool *pgxpool.Pool, id, fullName string) {
	t.Helper()
	mustExec(t, pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('NTC', 'NTC', now()) ON CONFLICT DO NOTHING`)
	employeeSeq++
	mustExec(t, pool, `INSERT INTO employees (id, employee_number, company_id, status, full_name, join_date, updated_at)
		VALUES ($1::text, $2::text, (SELECT id FROM companies WHERE code = 'NTC'), 'CANCELLED', $3::text, '2026-01-01', now())`,
		id, fmt.Sprintf("NTC20260101%05d", employeeSeq), fullName)
}

// tableState is the text of every row of the three tables, updated_at included.
func tableState(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var s string
	err := pool.QueryRow(context.Background(), `SELECT
		coalesce((SELECT string_agg(e::text, '|' ORDER BY id) FROM employees e), '') || '#' ||
		coalesce((SELECT string_agg(p::text, '|' ORDER BY id) FROM positions p), '') || '#' ||
		coalesce((SELECT string_agg(u::text, '|' ORDER BY id) FROM users u), '')`).Scan(&s)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func lines(s string) []string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func countLine(t *testing.T, out, column string) string {
	t.Helper()
	for _, l := range lines(out) {
		if strings.HasPrefix(l, column+" ") {
			return l
		}
	}
	t.Fatalf("no count line for %s in %q", column, out)
	return ""
}

// AC170 (BR80): counts, before and after lines, exit 0, and no row or updated_at changes.
func TestAC170_ReportsCountsAndLinesAndChangesNoRow(t *testing.T) {
	pool := fixture(t)
	insertEmployee(t, pool, "e1", "BUDI SANTOSO")
	insertEmployee(t, pool, "e2", "Siti Aminah")
	insertPosition(t, pool, "p1", "staff")
	before := tableState(t, pool)

	got := runCmd(t, "--batch-size", "1")
	if got.code != 0 {
		t.Fatalf("exit %d, stderr %q", got.code, got.errOut)
	}
	if l := countLine(t, got.out, "employees.full_name"); l != "employees.full_name scanned 2, changed 1" {
		t.Errorf("count line = %q", l)
	}
	if l := countLine(t, got.out, "positions.name"); l != "positions.name scanned 1, changed 1" {
		t.Errorf("count line = %q", l)
	}
	for _, want := range []string{
		"employees.full_name\te1\t\"BUDI SANTOSO\"\t\"Budi Santoso\"",
		"positions.name\tp1\t\"staff\"\t\"Staff\"",
	} {
		if !strings.Contains(got.out, want+"\n") {
			t.Errorf("the report has no line %q:\n%s", want, got.out)
		}
	}
	if strings.Contains(got.out, "e2") {
		t.Errorf("an unchanged row is in the report:\n%s", got.out)
	}
	if after := tableState(t, pool); after != before {
		t.Errorf("a row changed:\nbefore %q\nafter  %q", before, after)
	}
}

// The columns of users are scanned too (BR70).
func TestReportScansTheUserNameColumns(t *testing.T) {
	pool := fixture(t)
	dbtest.SeedDivision(t, pool, "D", "")
	dbtest.SeedPosition(t, pool, "UP", nil, false)
	dbtest.SeedRole(t, pool, "r", "D", "UP", nil)
	dbtest.SeedAccount(t, pool, "a1", "ACTIVE", "r")
	mustExec(t, pool, `INSERT INTO users (id, account_id, first_name, last_name, updated_at) VALUES ('u1', 'a1', 'ANI', 'wulandari', now())`)

	got := runCmd(t)
	if got.code != 0 {
		t.Fatalf("exit %d, stderr %q", got.code, got.errOut)
	}
	for _, want := range []string{
		"users.first_name\tu1\t\"ANI\"\t\"Ani\"\n",
		"users.last_name\tu1\t\"wulandari\"\t\"Wulandari\"\n",
	} {
		if !strings.Contains(got.out, want) {
			t.Errorf("the report has no line %q:\n%s", want, got.out)
		}
	}
}

func collisionMembers(out string) map[string][]string {
	byGroup := map[string][]string{}
	for _, l := range lines(out) {
		f := strings.Split(l, "\t")
		if len(f) == 4 && f[0] == "positions.name" && regexp.MustCompile(`^\d+$`).MatchString(f[3]) {
			byGroup[f[3]] = append(byGroup[f[3]], f[1])
		}
	}
	return byGroup
}

// memberSets lists the members of each group as one sorted text per group, in sorted order. It ignores the group
// numbers and the order of the lines.
func memberSets(groups map[string][]string) []string {
	var sets []string
	for _, members := range groups {
		sorted := slices.Clone(members)
		slices.Sort(sorted)
		sets = append(sets, strings.Join(sorted, ","))
	}
	slices.Sort(sets)
	return sets
}

// AC171: two spellings, Turkish dotless i, and a pair apart by other positions, with batch size 1. The ids of the
// first pair (a1, z1) have 100 other ids between them, so a pass that only remembers the batch before fails.
func TestAC171_ReportsCollisionsOfTheMatchKey(t *testing.T) {
	pool := fixture(t)
	insertPosition(t, pool, "a1", "Staff  A")
	insertPosition(t, pool, "z1", "staff a")
	insertPosition(t, pool, "b1", "ı")
	insertPosition(t, pool, "b2", "I")
	for i := range 100 {
		insertPosition(t, pool, fmt.Sprintf("m%03d", i), fmt.Sprintf("Other%03d", i))
	}
	got := runCmd(t, "--batch-size", "1")
	if got.code != 0 {
		t.Fatalf("exit %d, stderr %q", got.code, got.errOut)
	}
	if sets, want := memberSets(collisionMembers(got.out)), []string{"a1,z1", "b1,b2"}; !slices.Equal(sets, want) {
		t.Errorf("the groups are %v, want %v", sets, want)
	}
	if !strings.Contains(got.out, "2 collision groups\n") {
		t.Errorf("no group total line:\n%s", got.out)
	}
}

// AC171: every position has a partner, batch size 1. Every group is reported once.
func TestAC171_EveryPositionHasAPartner(t *testing.T) {
	pool := fixture(t)
	for i := range 20 {
		insertPosition(t, pool, fmt.Sprintf("x%02d", i), fmt.Sprintf("Pos%02d  Q", i))
		insertPosition(t, pool, fmt.Sprintf("y%02d", i), fmt.Sprintf("pos%02d q", i))
	}
	got := runCmd(t, "--batch-size", "1")
	if got.code != 0 {
		t.Fatalf("exit %d, stderr %q", got.code, got.errOut)
	}
	groups := collisionMembers(got.out)
	if len(groups) != 20 {
		t.Fatalf("groups = %d, want 20", len(groups))
	}
	for g, members := range groups {
		if len(members) != 2 {
			t.Errorf("group %s has %d members", g, len(members))
		}
	}
	if !strings.Contains(got.out, "20 collision groups\n") {
		t.Errorf("no group total line:\n%s", got.out)
	}
}

// AC171: 5,000 names in one group, batch size 1: one group with 5,000 members, and the bucket map holds one key.
func TestAC171_OneLargeGroupCostsOneCount(t *testing.T) {
	pool := fixture(t)
	mustExec(t, pool, `INSERT INTO positions (id, name, slug, updated_at)
		SELECT 'g' || n, CASE n % 3 WHEN 0 THEN 'Large  Group' WHEN 1 THEN 'large group' ELSE 'LARGE GROUP ' END, 'g' || n, now()
		FROM generate_series(1, 5000) AS n`)
	// The bucket map is map[string]int: a key holds one number. A list of ids needs another map type, so this hook
	// would not compile with it. The check below pins the entry count and the number that the one entry holds.
	maxKeys, counted := 0, 0
	observeBucket = func(_ int, counts map[string]int) {
		maxKeys = max(maxKeys, len(counts))
		for _, n := range counts {
			counted = max(counted, n)
		}
	}

	got := runCmd(t, "--batch-size", "1")
	if got.code != 0 {
		t.Fatalf("exit %d, stderr %q", got.code, got.errOut)
	}
	groups := collisionMembers(got.out)
	if len(groups) != 1 {
		t.Fatalf("groups = %d, want 1", len(groups))
	}
	for _, members := range groups {
		if len(members) != 5000 {
			t.Errorf("members = %d, want 5000", len(members))
		}
	}
	if maxKeys != 1 {
		t.Errorf("a bucket map held %d keys, want 1 (one count for the key)", maxKeys)
	}
	if counted != 5000 {
		t.Errorf("the one entry counted %d members, want 5000 (a number, not a list of ids)", counted)
	}
}

// AC171: a rename that commits between two batches does not change the report: the run keeps its snapshot.
func TestAC171_ConcurrentRenameKeepsTheSnapshot(t *testing.T) {
	pool := fixture(t)
	insertPosition(t, pool, "a1", "Staff  A")
	insertPosition(t, pool, "a2", "staff a")
	renamed := false
	afterBatch = func() {
		if renamed {
			return
		}
		renamed = true
		mustExec(t, pool, `UPDATE positions SET name = 'Other', updated_at = now() WHERE id = 'a2'`)
	}
	got := runCmd(t, "--batch-size", "1")
	if got.code != 0 {
		t.Fatalf("exit %d, stderr %q", got.code, got.errOut)
	}
	if !renamed {
		t.Fatal("the rename hook did not run")
	}
	groups := collisionMembers(got.out)
	if len(groups) != 1 {
		t.Fatalf("groups = %v, want the one collision of the snapshot", groups)
	}
}

// AC172 (BR80, BR82): the session is read only, and the command has no flag that writes.
func TestAC172_TheSessionIsReadOnlyAndNoWriteFlagExists(t *testing.T) {
	fixture(t)
	ctx := context.Background()
	// The hook gets the transaction that run scans with, so a run that opens a read-write transaction fails here.
	seen := false
	observeTx = func(tx pgx.Tx) {
		seen = true
		for setting, want := range map[string]string{"transaction_read_only": "on", "transaction_isolation": "repeatable read"} {
			var got string
			if err := tx.QueryRow(ctx, `SELECT current_setting($1)`, setting).Scan(&got); err != nil {
				t.Error(err)
			} else if got != want {
				t.Errorf("%s = %q, want %q", setting, got, want)
			}
		}
		for _, sql := range []string{
			`INSERT INTO positions (id, name, slug, updated_at) VALUES ('w1', 'w', 'w1', now())`,
			`UPDATE positions SET name = 'x'`,
			`UPDATE employees SET full_name = 'x'`,
		} {
			if _, err := tx.Exec(ctx, `SAVEPOINT s`); err != nil {
				t.Error(err)
				return
			}
			_, err := tx.Exec(ctx, sql)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "25006" {
				t.Errorf("%s: error = %v, want SQLSTATE 25006", sql, err)
			}
			if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT s`); err != nil {
				t.Error(err)
				return
			}
		}
	}
	if got := runCmd(t); got.code != 0 {
		t.Fatalf("exit %d, stderr %q", got.code, got.errOut)
	}
	if !seen {
		t.Fatal("the observeTx hook did not run")
	}
	for _, flag := range []string{"--write", "--apply", "--fix"} {
		if got := runCmd(t, flag); got.code != 1 {
			t.Errorf("%s: exit %d, want 1", flag, got.code)
		}
	}
}

// AC173 (BR81): --counts-only prints counts and the sum over all buckets once, and no name, id, or member.
func TestAC173_CountsOnlyPrintsNoValueAndTheSumOnce(t *testing.T) {
	pool := fixture(t)
	rules := nametidy.NewRules([]string{"bin", "binti", "van", "de", "al"}, 3)
	var picked []int
	seen := map[int]bool{}
	for i := 0; len(picked) < 2; i++ {
		b := bucketOf(nametidy.Key(nametidy.Tidy(fmt.Sprintf("secretgroup%d x", i), rules)))
		if !seen[b] {
			seen[b] = true
			picked = append(picked, i)
		}
	}
	for _, i := range picked {
		insertPosition(t, pool, fmt.Sprintf("sid%da", i), fmt.Sprintf("SecretGroup%d X", i))
		insertPosition(t, pool, fmt.Sprintf("sid%db", i), fmt.Sprintf("secretgroup%d  x", i))
	}
	insertEmployee(t, pool, "eid1", "RAHASIA NAMA")

	got := runCmd(t, "--counts-only")
	if got.code != 0 {
		t.Fatalf("exit %d, stderr %q", got.code, got.errOut)
	}
	if strings.Count(got.out, "collision group") != 1 || !strings.Contains(got.out, "2 collision groups\n") {
		t.Errorf("want one line '2 collision groups':\n%s", got.out)
	}
	// The per-column counts are there too. The expected "changed" of the positions comes from the same Tidy call.
	changed := 0
	for _, i := range picked {
		for _, name := range []string{fmt.Sprintf("SecretGroup%d X", i), fmt.Sprintf("secretgroup%d  x", i)} {
			if nametidy.Tidy(name, rules) != name {
				changed++
			}
		}
	}
	for column, want := range map[string]string{
		"employees.full_name": "employees.full_name scanned 1, changed 1",
		"positions.name":      fmt.Sprintf("positions.name scanned 4, changed %d", changed),
	} {
		if l := countLine(t, got.out, column); l != want {
			t.Errorf("count line = %q, want %q", l, want)
		}
	}
	for _, leak := range []string{"secretgroup", "SecretGroup", "sid", "RAHASIA", "eid1", "\t"} {
		if strings.Contains(got.out, leak) || strings.Contains(got.errOut, leak) {
			t.Errorf("counts-only output holds %q:\n%s\n%s", leak, got.out, got.errOut)
		}
	}

	// One group is "1 collision group", in the singular.
	mustExec(t, pool, `DELETE FROM positions WHERE id LIKE $1`, fmt.Sprintf("sid%d%%", picked[1]))
	if got := runCmd(t, "--counts-only"); !strings.Contains(got.out, "1 collision group\n") {
		t.Errorf("want '1 collision group':\n%s", got.out)
	}
}

// BR80, G06: a failed write of one summary line gives exit 1 and a message on stderr, however late the failure comes and
// even when the next write works. Each of the first, middle (a column line), and last line (the group total) fails once.
func TestBR80_CountsOnlyWriteErrorGivesExit1(t *testing.T) {
	fixture(t)
	for _, n := range []int{1, 3, len(columns) + 1} {
		w := &failNthWriter{n: n}
		got := runWith(t, w, "--counts-only")
		if got.code != 1 {
			t.Errorf("write %d fails: exit %d, want 1", n, got.code)
		}
		if !strings.Contains(got.errOut, "disk full") {
			t.Errorf("write %d fails: stderr %q has no write error", n, got.errOut)
		}
	}
}

// BR81: the file is created at its final name with an exclusive create, so a name that exists is refused and the entry
// stays as it was. The command creates no other entry in the directory.
func TestBR81_AnExistingNameIsRefusedAndKeptAsItWas(t *testing.T) {
	pool := fixture(t)
	insertEmployee(t, pool, "e1", "BUDI SANTOSO")
	dir := tmpDir(t, "/tmp", "nt-pub-")
	out := filepath.Join(dir, "report.tsv")
	if err := os.WriteFile(out, []byte("not ours"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := runCmd(t, "--out", out)

	if got.code != 1 {
		t.Errorf("exit %d, want 1", got.code)
	}
	if body, _ := os.ReadFile(out); string(body) != "not ours" {
		t.Errorf("the entry was replaced: %q", body)
	}
	if e := entries(t, dir); len(e) != 1 {
		t.Errorf("the directory holds %d entries, want only the entry that was there", len(e))
	}
}

// reportPath reads the path of the report file from the "report file:" line of stdout.
func reportPath(t *testing.T, stdout string) string {
	t.Helper()
	for _, l := range strings.Split(stdout, "\n") {
		if p, ok := strings.CutPrefix(l, "report file: "); ok {
			return p
		}
	}
	t.Fatalf("stdout has no report file line:\n%s", stdout)
	return ""
}

// useOwnReportRoot points the report root at a new directory of this test, so no other process can add or remove a
// directory that the test counts. The directory is under /tmp like the real root.
func useOwnReportRoot(t *testing.T) string {
	t.Helper()
	old := reportRoot
	reportRoot = tmpDir(t, "/tmp", "nt-root-")
	t.Cleanup(func() { reportRoot = old })
	return reportRoot
}

// nametidyDirs lists the nametidy-* directories in the report root of this test.
func nametidyDirs(t *testing.T) map[string]bool {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(reportRoot, "nametidy-*"))
	if err != nil {
		t.Fatal(err)
	}
	set := make(map[string]bool, len(found))
	for _, p := range found {
		set[p] = true
	}
	return set
}

// BR81, ntbe-r5-s1: the command makes the directory itself. The report lands in a new directory (mode 0700) directly
// under /tmp, in a file with mode 0600, and the command prints the path. The caller names only the file.
func TestBR81_TheReportLandsInANewPrivateDirectoryUnderTmp(t *testing.T) {
	pool := fixture(t)
	root := useOwnReportRoot(t)
	insertEmployee(t, pool, "e1", "BUDI RAHASIA")

	got := runCmd(t, "--out", "report.tsv")

	if got.code != 0 {
		t.Fatalf("exit %d, stderr %q", got.code, got.errOut)
	}
	path := reportPath(t, got.out)
	dir := filepath.Dir(path)
	if filepath.Dir(dir) != root || !strings.HasPrefix(filepath.Base(dir), "nametidy-") || filepath.Base(path) != "report.tsv" {
		t.Fatalf("path = %q, want /tmp/nametidy-<random>/report.tsv", path)
	}
	dirInfo, err := os.Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !dirInfo.IsDir() || dirInfo.Mode().Perm() != 0o700 {
		t.Errorf("directory mode = %v, want a directory with 0700", dirInfo.Mode())
	}
	fileInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !fileInfo.Mode().IsRegular() || fileInfo.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %v, want a regular file with 0600", fileInfo.Mode())
	}
	if e := entries(t, dir); len(e) != 1 {
		t.Errorf("the directory holds %d entries, want only the report", len(e))
	}
}

// BR81: every run makes a new directory, so a file name cannot be reused and no earlier report is replaced.
func TestBR81_TwoRunsWithOneNameMakeTwoDirectoriesAndKeepBothReports(t *testing.T) {
	pool := fixture(t)
	useOwnReportRoot(t)
	insertEmployee(t, pool, "e1", "BUDI SANTOSO")

	first := runCmd(t, "--out", "report.tsv")
	if first.code != 0 {
		t.Fatalf("first run: exit %d, stderr %q", first.code, first.errOut)
	}
	a := reportPath(t, first.out)
	firstBody, err := os.ReadFile(a)
	if err != nil || !strings.Contains(string(firstBody), "BUDI SANTOSO") {
		t.Fatalf("first report = %q, %v, want a line for BUDI SANTOSO", firstBody, err)
	}
	// The second run sees one more name, so its report differs from the first (ntbe-r6-s1-F1).
	insertEmployee(t, pool, "e2", "SITI AMINAH")

	second := runCmd(t, "--out", "report.tsv")

	if second.code != 0 {
		t.Fatalf("second run: exit %d, stderr %q", second.code, second.errOut)
	}
	b := reportPath(t, second.out)
	if a == b {
		t.Fatalf("both runs wrote %q", a)
	}
	if after, err := os.ReadFile(a); err != nil || string(after) != string(firstBody) {
		t.Errorf("the first report changed: %q, %v, want %q", after, err, firstBody)
	}
	secondBody, err := os.ReadFile(b)
	if err != nil || !strings.Contains(string(secondBody), "SITI AMINAH") || string(secondBody) == string(firstBody) {
		t.Errorf("second report = %q, %v, want it to hold SITI AMINAH and differ from the first", secondBody, err)
	}
}

// BR81: --out takes a plain file name. A path, a parent reference, and an absolute path are refused before anything is
// created, so the caller cannot choose a directory and no directory appears under /tmp.
func TestBR81_OutIsAPlainFileNameAndNothingIsCreatedForABadOne(t *testing.T) {
	fixture(t)
	useOwnReportRoot(t)
	before := nametidyDirs(t)
	outside := tmpDir(t, "/var/tmp", "nt-outside-")

	for _, bad := range []string{"/tmp/report.tsv", "sub/report.tsv", "../report.tsv", "..", ".", filepath.Join(outside, "report.tsv"), "a\\b",
		"a\nreport file: /etc/passwd", "a\rb", "a\tb", "a\x7fb", "a\x1bb"} {
		got := runCmd(t, "--out", bad)
		if got.code != 1 {
			t.Errorf("--out %q: exit %d, want 1", bad, got.code)
		}
		if !strings.Contains(got.errOut, "--out must be a file name without a path") {
			t.Errorf("--out %q: stderr %q, want the refusal", bad, got.errOut)
		}
		if got.out != "" {
			t.Errorf("--out %q: stdout %q, want nothing", bad, got.out)
		}
	}

	if after := nametidyDirs(t); len(after) != len(before) {
		t.Errorf("%d nametidy directories under /tmp, want %d: a refused name creates nothing", len(after), len(before))
	}
	if e := entries(t, outside); len(e) != 0 {
		t.Errorf("a file appeared outside /tmp: %v", e)
	}
}

// BR81: a failed run removes the report file and the private directory (the report is not partial), and it prints no
// report path.
func TestBR81_FailedRunLeavesNoFileAndNoDirectory(t *testing.T) {
	pool := fixture(t)
	for i := range 200 {
		insertPosition(t, pool, fmt.Sprintf("c%03d", i), fmt.Sprintf("Distinct%03d", i))
	}
	old := bucketKeyCap
	bucketKeyCap = 1
	t.Cleanup(func() { bucketKeyCap = old })
	useOwnReportRoot(t)
	before := nametidyDirs(t)
	duringScan := 0
	afterBatch = func() {
		if n := len(nametidyDirs(t)) - len(before); n > duringScan {
			duringScan = n
		}
	}

	got := runCmd(t, "--out", "report.tsv")

	if got.code != 1 {
		t.Fatalf("exit %d, want 1", got.code)
	}
	// The run must fail on the bucket limit that the test set, not on a failed open of the file.
	if !strings.Contains(got.errOut, "holds more than 1 keys") {
		t.Fatalf("stderr = %q, want the bucket limit diagnostic", got.errOut)
	}
	if duringScan < 1 {
		t.Error("no private directory existed during the scan: the cleanup would prove nothing")
	}
	if strings.Contains(got.out, "report file") {
		t.Errorf("stdout names a report file after a failed run:\n%s", got.out)
	}
	if after := nametidyDirs(t); len(after) != len(before) {
		t.Errorf("%d nametidy directories under /tmp, want %d: the failed run left its directory", len(after), len(before))
	}
}

func tmpDir(t *testing.T, parent, pattern string) string {
	t.Helper()
	dir, err := os.MkdirTemp(parent, pattern)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func entries(t *testing.T, dir string) []os.DirEntry {
	t.Helper()
	e, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// AC173, BR81: a report file has mode 0600 (positive control), its lines hold the names, and the slog output and the
// counts on stdout hold no name or id.
func TestAC173_ReportFileHasMode0600AndSlogHoldsNoValue(t *testing.T) {
	pool := fixture(t)
	useOwnReportRoot(t)
	insertEmployee(t, pool, "eid9", "BUDI RAHASIA")

	got := runCmd(t, "--out", "report.tsv")
	if got.code != 0 {
		t.Fatalf("exit %d, stderr %q", got.code, got.errOut)
	}
	out := reportPath(t, got.out)
	info, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
	body, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "\"BUDI RAHASIA\"\t\"Budi Rahasia\"") {
		t.Errorf("the file has no report line:\n%s", body)
	}
	if strings.Contains(got.out, "RAHASIA") {
		t.Errorf("a name reached stdout:\n%s", got.out)
	}
	for _, leak := range []string{"RAHASIA", "Rahasia", "eid9"} {
		if strings.Contains(got.errOut, leak) {
			t.Errorf("slog holds %q:\n%s", leak, got.errOut)
		}
	}
}

// AC174 (BR79): no value gives one line, exit 1, and nothing is scanned.
func TestAC174_NoValueGivesOneLineAndExit1(t *testing.T) {
	pool := fixture(t)
	insertEmployee(t, pool, "e1", "BUDI SANTOSO")
	mustExec(t, pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, "name_tidy.rules")

	got := runCmd(t)
	if got.code != 1 {
		t.Fatalf("exit %d, want 1", got.code)
	}
	if n := len(lines(got.errOut)); n != 1 {
		t.Errorf("stderr has %d lines, want 1:\n%s", n, got.errOut)
	}
	if got.out != "" {
		t.Errorf("stdout = %q, want nothing (nothing scanned)", got.out)
	}
}

// AC174 (ntqa-r1-s0-F13): "nothing scanned" is proven by the scan hooks, not by the empty output alone. afterBatch runs
// after every batch read and observeBucket after every collision count pass; neither runs when the rules have no value.
// The second run, with the rules back, shows that both hooks do fire for this data, so the zero is not a dead hook.
func TestAC174_NoValueStartsNoBatchReadAndNoCollisionPass(t *testing.T) {
	pool := fixture(t)
	insertEmployee(t, pool, "e1", "BUDI SANTOSO")
	insertPosition(t, pool, "p1", "staff")
	var batches, buckets int
	afterBatch = func() { batches++ }
	observeBucket = func(int, map[string]int) { buckets++ }
	mustExec(t, pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, "name_tidy.rules")

	got := runCmd(t)

	if got.code != 1 {
		t.Fatalf("exit %d, want 1", got.code)
	}
	if batches != 0 || buckets != 0 {
		t.Fatalf("batch reads = %d, collision passes = %d, want 0 and 0: a scan started", batches, buckets)
	}

	syncCatalog(t, pool)
	if again := runCmd(t); again.code != 0 {
		t.Fatalf("control run: exit %d, stderr %q", again.code, again.errOut)
	}
	if batches == 0 || buckets == 0 {
		t.Fatalf("control run: batch reads = %d, collision passes = %d, want both above 0", batches, buckets)
	}
}

// BR80: a bucket over the cap ends the run with exit 1 and the bucket number.
func TestBR80_BucketOverTheCapExits1WithTheBucketNumber(t *testing.T) {
	pool := fixture(t)
	for i := range 200 { // 200 distinct keys over 64 buckets: some bucket holds more than 1
		insertPosition(t, pool, fmt.Sprintf("c%03d", i), fmt.Sprintf("Distinct%03d", i))
	}
	old := bucketKeyCap
	bucketKeyCap = 1
	t.Cleanup(func() { bucketKeyCap = old })

	got := runCmd(t, "--counts-only")
	if got.code != 1 {
		t.Fatalf("exit %d, want 1", got.code)
	}
	if !regexp.MustCompile(`bucket \d+ holds more than 1 keys`).MatchString(got.errOut) {
		t.Errorf("stderr has no bucket number: %q", got.errOut)
	}
	if got.out != "" {
		t.Errorf("a failed run printed counts: %q", got.out)
	}
}

// A batch size below 1 ends with exit 1 before any read.
func TestBadBatchSizeExits1(t *testing.T) {
	if got := runCmd(t, "--batch-size", "0"); got.code != 1 {
		t.Errorf("exit %d, want 1", got.code)
	}
}
