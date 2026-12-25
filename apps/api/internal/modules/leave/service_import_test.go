package leave

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const adjustImportHeaderLine = "EMPLOYEE_NUMBER,DAYS"

// fixedImportSettings answers leave.adjust_import.max_rows with a fixed number.
type fixedImportSettings struct{ maxRows int }

func (f fixedImportSettings) AdjustImportMaxRows(context.Context) (int, error) { return f.maxRows, nil }

// importEnv is a ledger environment with an importer. The actor is an account of the environment; as() changes it.
type importEnv struct {
	*ledgerEnv
	importer *AdjustImporter
	ctx      context.Context
}

func newImportEnv(t *testing.T) *importEnv {
	t.Helper()
	l := newLedgerEnv(t)
	e := &importEnv{ledgerEnv: l}
	e.importer = NewAdjustImporter(l.pool, fixedImportSettings{maxRows: 2000}, func() time.Time { return l.now }, time.UTC)
	e.as(l.actor, rbac.CompanyAccessAll)
	return e
}

func (e *importEnv) as(account string, perms ...string) {
	e.ctx = auth.WithUser(context.Background(), auth.User{ID: account, Email: account + "@example.test", Perms: perms})
}

// s02-F1 (S02): a preview that stores a run writes one activity line in the same transaction. A preview that fails to
// store writes none.
func TestAdjustImportPreviewWritesActivity(t *testing.T) {
	e := newImportEnv(t)
	emp := e.employee()
	count := func() int {
		return e.countAll(`SELECT count(*) FROM logging_activities WHERE description LIKE 'Pratinjau penyesuaian saldo cuti%'`)
	}
	before := count()
	id := e.preview(e.numberOf(emp) + ",2").ImportId
	if n := count(); n != before+1 {
		t.Fatalf("%d preview activity lines, want %d", n, before+1)
	}
	if n := e.countAll(`SELECT count(*) FROM import_runs WHERE id = '` + id + `'`); n != 1 {
		t.Fatalf("%d stored runs, want 1", n)
	}

	// A rollback of the storing transaction removes the line: the user has no email in the context, so the entry fails.
	e.ctx = auth.WithUser(context.Background(), auth.User{ID: e.actor, Perms: []string{rbac.CompanyAccessAll}})
	if _, err := e.importer.Preview(e.ctx, e.table(e.numberOf(emp)+",2"), goodReason); err == nil {
		t.Fatal("a preview with no request email must fail with its entry")
	}
	if n := count(); n != before+1 {
		t.Fatalf("%d preview activity lines after the failed preview, want %d", n, before+1)
	}
	if n := e.countAll(`SELECT count(*) FROM import_runs WHERE state = 'previewed'`); n != 1 {
		t.Fatalf("%d previewed runs after the failed preview, want 1 (the run rolled back with the entry)", n)
	}
}

func (e *importEnv) numberOf(employee string) string {
	e.t.Helper()
	var n string
	if err := e.pool.QueryRow(context.Background(), `SELECT employee_number FROM employees WHERE id = $1`, employee).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// table reads a CSV text (the header line is added) through the platform reader with the limits of the importer.
func (e *importEnv) table(lines ...string) *csvimport.Table {
	e.t.Helper()
	lim, err := e.importer.Limits(e.ctx)
	if err != nil {
		e.t.Fatalf("limits: %v", err)
	}
	tbl, err := csvimport.Read(strings.NewReader(adjustImportHeaderLine+"\r\n"+strings.Join(lines, "\r\n")+"\r\n"), AdjustImportSpec(), lim)
	if err != nil {
		e.t.Fatalf("read: %v", err)
	}
	return tbl
}

func (e *importEnv) preview(lines ...string) contract.LeaveAdjustmentImportPreview {
	e.t.Helper()
	got, err := e.importer.Preview(e.ctx, e.table(lines...), goodReason)
	if err != nil {
		e.t.Fatalf("preview: %v", err)
	}
	return got
}

// issueCodeAt returns the code of the only issue of a source line, or "" when the row has none.
func issueCodeAt(t testing.TB, p contract.LeaveAdjustmentImportPreview, row int) string {
	t.Helper()
	code := ""
	for _, is := range p.Issues {
		if is.RowNumber != row {
			continue
		}
		if code != "" {
			t.Fatalf("row %d has more than one issue: %+v", row, p.Issues)
		}
		code = is.Code
	}
	return code
}

func wantImportCounts(t testing.TB, p contract.LeaveAdjustmentImportPreview, total, valid, invalid int) {
	t.Helper()
	if p.TotalRows != total || p.ValidRows != valid || p.ErrorRows != invalid {
		t.Fatalf("counts = total %d, valid %d, invalid %d; want %d, %d, %d (issues %+v)",
			p.TotalRows, p.ValidRows, p.ErrorRows, total, valid, invalid, p.Issues)
	}
}

func wantFileError(t testing.TB, err error, status int, code string) {
	t.Helper()
	var fe *csvimport.FileError
	if !errors.As(err, &fe) || fe.Status != status || fe.Code != code {
		t.Fatalf("err = %v, want a file error %d %s", err, status, code)
	}
}

// storedPayload reads the payload of the stored run of the actor, as the execute job reads it (T82).
func (e *importEnv) storedPayload(importID, owner string) (importrun.Run, adjustImportPayload) {
	e.t.Helper()
	run, err := importrun.NewStore(e.pool).Get(context.Background(), e.pool,
		importrun.Scope{Module: importModule, ImportType: adjustImportType, OwnerAccountID: owner}, importID)
	if err != nil {
		e.t.Fatalf("stored run: %v", err)
	}
	var payload adjustImportPayload
	if len(run.Payload) > 0 {
		if err := json.Unmarshal(run.Payload, &payload); err != nil {
			e.t.Fatalf("payload: %v", err)
		}
	}
	return run, payload
}

// fileOfSize makes a CSV of exactly n bytes: the header, one data row, and `#` comment rows as padding.
func fileOfSize(t testing.TB, n int, number string) string {
	t.Helper()
	var b strings.Builder
	b.WriteString(adjustImportHeaderLine + "\r\n" + number + ",1\r\n")
	remaining := n - b.Len()
	if remaining < 3 {
		t.Fatalf("size %d is too small", n)
	}
	for remaining > 3000 {
		b.WriteString("#" + strings.Repeat("x", 997) + "\r\n") // 1 + 997 + 2 = 1000 bytes
		remaining -= 1000
	}
	b.WriteString("#" + strings.Repeat("x", remaining-3) + "\r\n")
	if b.Len() != n {
		t.Fatalf("file size = %d, want %d", b.Len(), n)
	}
	return b.String()
}

// BR16: the template has a BOM, CRLF line ends, the two headers, and note rows that start with `#`. The reader skips
// the note rows, so an unedited template imports nothing.
func TestAdjustImportTemplate(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := WriteAdjustImportTemplate(rec); err != nil {
		t.Fatalf("template: %v", err)
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "\uFEFF"+adjustImportHeaderLine+"\r\n#") {
		t.Fatalf("template = %q, want BOM, header row, CRLF, and a # note row", body)
	}
	if strings.Contains(strings.ReplaceAll(body, "\r\n", ""), "\n") {
		t.Fatal("template has a bare LF")
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("content type = %q", ct)
	}
	_, err := csvimport.Read(strings.NewReader(body), AdjustImportSpec(), csvimport.Limits{MaxBytes: adjustImportMaxBytes, MaxRows: 2000})
	wantFileError(t, err, 400, csvimport.CodeFileInvalid) // no data row
}

// AC21: the days cell is a number in steps of 0.5. The parser never uses a float for the step check of a big value.
func TestParseAdjustDays(t *testing.T) {
	cases := []struct {
		cell  string
		units int32
		code  string
	}{
		{"1", 2, ""}, {"0.5", 1, ""}, {"+2.5", 5, ""}, {"-3", -6, ""}, {"-0.5", -1, ""}, {"2.50", 5, ""}, {"0,5", 1, ""},
		{"1000", 2000, ""}, {"-1000", -2000, ""},
		{"10.3", 0, "DAYS_STEP"}, {"0.25", 0, "DAYS_STEP"}, {"0.51", 0, "DAYS_STEP"},
		{"0", 0, "DAYS_ZERO"}, {"-0", 0, "DAYS_ZERO"}, {"0.0", 0, "DAYS_ZERO"}, {"+0", 0, "DAYS_ZERO"},
		{"1000.5", 0, "DAYS_INVALID"}, {"-1000.5", 0, "DAYS_INVALID"}, {"99999999999999999999", 0, "DAYS_INVALID"},
		{"abc", 0, "DAYS_INVALID"}, {"1e3", 0, "DAYS_INVALID"}, {"1.", 0, "DAYS_INVALID"}, {".5", 0, "DAYS_INVALID"},
		{"1,000.5", 0, "DAYS_INVALID"}, {"--1", 0, "DAYS_INVALID"}, {"1 2", 0, "DAYS_INVALID"},
	}
	for _, c := range cases {
		units, code := parseAdjustDays(c.cell)
		if units != c.units || code != c.code {
			t.Errorf("parseAdjustDays(%q) = %d, %q; want %d, %q", c.cell, units, code, c.units, c.code)
		}
	}
}

// AC21, AB6: a file of 5 MiB is accepted and a file of 5 MiB + 1 byte rejects the whole file with 413. The refusal is a
// file error, not a row issue.
func TestAdjustImportSizeLimit_AC21(t *testing.T) {
	imp := NewAdjustImporter(nil, fixedImportSettings{maxRows: 2000}, nil, nil)
	lim, err := imp.Limits(context.Background())
	if err != nil || lim.MaxBytes != 5<<20 {
		t.Fatalf("limits = %+v, %v; want 5 MiB", lim, err)
	}
	if _, err := csvimport.Read(strings.NewReader(fileOfSize(t, 5<<20, "EMP1")), AdjustImportSpec(), lim); err != nil {
		t.Fatalf("5 MiB: %v", err)
	}
	_, err = csvimport.Read(strings.NewReader(fileOfSize(t, 5<<20+1, "EMP1")), AdjustImportSpec(), lim)
	wantFileError(t, err, 413, csvimport.CodeFileTooLarge)
}

// BR17, AB6: the row cap comes from Settings. 2,000 rows are accepted and 2,001 reject the whole file with 413. A cap
// above the platform ceiling is a configuration fault.
func TestAdjustImportCap(t *testing.T) {
	imp := NewAdjustImporter(nil, fixedImportSettings{maxRows: 2000}, nil, nil)
	lim, err := imp.Limits(context.Background())
	if err != nil || lim.MaxRows != 2000 {
		t.Fatalf("limits = %+v, %v; want 2000 rows", lim, err)
	}
	rows := func(n int) string {
		return adjustImportHeaderLine + "\r\n" + strings.Repeat("EMP1,1\r\n", n)
	}
	tbl, err := csvimport.Read(strings.NewReader(rows(2000)), AdjustImportSpec(), lim)
	if err != nil || len(tbl.Rows) != 2000 {
		t.Fatalf("2000 rows: %v", err)
	}
	_, err = csvimport.Read(strings.NewReader(rows(2001)), AdjustImportSpec(), lim)
	wantFileError(t, err, 413, csvimport.CodeRowLimit)

	over := NewAdjustImporter(nil, fixedImportSettings{maxRows: csvimport.CeilingRows + 1}, nil, nil)
	if _, err := over.Limits(context.Background()); err == nil {
		t.Fatal("a cap above the platform ceiling must fail")
	}
}

// AC20, BR16, BR17: five rows give three valid, an unknown number, and a duplicate number. The run is stored as
// `previewed` for the actor with the three valid rows, the reason, and no ledger entry.
func TestAdjustImportPreview_AC20(t *testing.T) {
	e := newImportEnv(t)
	a, b, c, d := e.employee(), e.employee(), e.employee(), e.employee()
	got := e.preview(
		e.numberOf(a)+",2",    // line 2: valid
		e.numberOf(b)+",-0",   // line 3: zero
		"NOPE000000001,1",     // line 4: unknown
		e.numberOf(c)+",1.5",  // line 5: valid
		e.numberOf(a)+",3",    // line 6: duplicate of line 2
		e.numberOf(d)+",+0.5", // line 7: valid
	)
	wantImportCounts(t, got, 6, 3, 3)
	for row, want := range map[int]string{2: "", 3: "DAYS_ZERO", 4: "EMPLOYEE_NOT_FOUND", 5: "", 6: "DUPLICATE_EMPLOYEE", 7: ""} {
		if code := issueCodeAt(t, got, row); code != want {
			t.Errorf("row %d issue = %q, want %q", row, code, want)
		}
	}
	if got.Reason != goodReason || got.IssuesTotal != 3 || len(got.SampleRows) != 3 {
		t.Fatalf("preview = %+v", got)
	}
	if got.Headers[0] != "EMPLOYEE_NUMBER" || got.Headers[1] != "DAYS" {
		t.Fatalf("headers = %v", got.Headers)
	}
	if n := e.countAll(`SELECT count(*) FROM leave_ledger_entries WHERE kind = 'ADJUST'`); n != 0 {
		t.Fatalf("%d ADJUST entries after a preview, want 0", n)
	}

	run, payload := e.storedPayload(got.ImportId, e.actor)
	if run.State != importrun.StatePreviewed || run.TotalRows != 3 || run.ChunkTotal != 1 {
		t.Fatalf("run = %+v, want previewed with 3 rows in 1 chunk", run)
	}
	if payload.Reason != goodReason || len(payload.Items) != 3 {
		t.Fatalf("payload = %+v", payload)
	}
	want := []adjustImportItem{{Row: 2, EmployeeID: a, Units: 4}, {Row: 5, EmployeeID: c, Units: 3}, {Row: 7, EmployeeID: d, Units: 1}}
	for i, w := range want {
		if payload.Items[i] != w {
			t.Errorf("item %d = %+v, want %+v", i, payload.Items[i], w)
		}
	}
}

func (e *importEnv) countAll(sql string) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// AC21, AB6, BR17: a cell that starts with `=` is the row issue FORMULA_CHARACTER, and the formula guard refuses the
// whole file: the run keeps no payload, so execute has no row to write (s29-F2). A sign on the days cell is allowed:
// DAYS is a signed number column.
func TestAdjustImportPreviewFormula_AC21(t *testing.T) {
	e := newImportEnv(t)
	a, b, c := e.employee(), e.employee(), e.employee()
	e.grant(b, 8, "2027-12-31") // the -2 days of line 4 need 4 half-days, or the row is WOULD_GO_NEGATIVE
	got := e.preview(
		"=1+1,2",               // line 2: formula in the number
		e.numberOf(a)+",=1+1",  // line 3: formula in the days
		e.numberOf(b)+",-2",    // line 4: a sign is fine, and the row is valid
		"@"+e.numberOf(c)+",1", // line 5: formula character
	)
	wantImportCounts(t, got, 4, 0, 3)
	for row, want := range map[int]string{2: "FORMULA_CHARACTER", 3: "FORMULA_CHARACTER", 5: "FORMULA_CHARACTER"} {
		if code := issueCodeAt(t, got, row); code != want {
			t.Errorf("row %d issue = %q, want %q", row, code, want)
		}
	}
	// The valid row of line 4 is not stored: the file is refused as a whole.
	if _, payload := e.storedPayload(got.ImportId, e.actor); len(payload.Items) != 0 {
		t.Fatalf("a file with a formula stored %d rows for execute", len(payload.Items))
	}
}

// s29-F2: one formula and one valid row. The valid row is not stored.
func TestAdjustImportPreviewFormulaRefusesTheValidRow_AC21(t *testing.T) {
	e := newImportEnv(t)
	a, b := e.employee(), e.employee()
	got := e.preview(e.numberOf(a)+",1", e.numberOf(b)+",=1+1")
	wantImportCounts(t, got, 2, 0, 1)
	if _, payload := e.storedPayload(got.ImportId, e.actor); len(payload.Items) != 0 {
		t.Fatalf("a file with a formula stored %d rows for execute", len(payload.Items))
	}
}

// s10-F1 (BR17, AC21): one formula row and one row that takes more than the balance. The preview lists both issue codes,
// counts no valid row, and stores no payload.
func TestAdjustImportPreviewFormulaKeepsTheBalanceIssue_AC21(t *testing.T) {
	e := newImportEnv(t)
	a, b := e.employee(), e.employee()
	got := e.preview(e.numberOf(a)+",=1+1", e.numberOf(b)+",-2") // b has no balance
	wantImportCounts(t, got, 2, 0, 2)
	for row, want := range map[int]string{2: "FORMULA_CHARACTER", 3: "WOULD_GO_NEGATIVE"} {
		if code := issueCodeAt(t, got, row); code != want {
			t.Errorf("row %d issue = %q, want %q", row, code, want)
		}
	}
	if _, payload := e.storedPayload(got.ImportId, e.actor); len(payload.Items) != 0 {
		t.Fatalf("a file with a formula stored %d rows for execute", len(payload.Items))
	}
}

// AC21: "10.3" gives DAYS_STEP.
func TestAdjustImportDaysStep_AC21(t *testing.T) {
	e := newImportEnv(t)
	a := e.employee()
	got := e.preview(e.numberOf(a) + ",10.3")
	wantImportCounts(t, got, 1, 0, 1)
	if code := issueCodeAt(t, got, 2); code != "DAYS_STEP" {
		t.Fatalf("issue = %q, want DAYS_STEP", code)
	}
}

// AC21: "0" gives DAYS_ZERO.
func TestAdjustImportDaysZero_AC21(t *testing.T) {
	e := newImportEnv(t)
	a := e.employee()
	got := e.preview(e.numberOf(a) + ",0")
	wantImportCounts(t, got, 1, 0, 1)
	if code := issueCodeAt(t, got, 2); code != "DAYS_ZERO" {
		t.Fatalf("issue = %q, want DAYS_ZERO", code)
	}
}

// AC22, BR17, AB5: the own number of the uploader gives SELF_ADJUST. The row is skipped: it is not in the stored
// payload and no ledger entry exists.
func TestAdjustImportSelfAdjust_AC22(t *testing.T) {
	e := newImportEnv(t)
	own, other := e.employee(), e.employee()
	e.as(e.accountOf(own), rbac.CompanyAccessAll)
	got := e.preview(e.numberOf(own)+",1", e.numberOf(other)+",1")
	wantImportCounts(t, got, 2, 1, 1)
	if code := issueCodeAt(t, got, 2); code != "SELF_ADJUST" {
		t.Fatalf("row 2 issue = %q, want SELF_ADJUST", code)
	}
	_, payload := e.storedPayload(got.ImportId, e.accountOf(own))
	if len(payload.Items) != 1 || payload.Items[0].EmployeeID != other {
		t.Fatalf("payload = %+v, want only the other employee", payload)
	}
	if n := e.countAll(`SELECT count(*) FROM leave_ledger_entries WHERE kind = 'ADJUST'`); n != 0 {
		t.Fatalf("%d ADJUST entries after a preview, want 0", n)
	}
}

// BR17: an inactive employee, and a negative row over the usable balance, each give one issue. A negative row that the
// balance covers stays valid. The usable units leave out held units and lapsed lots.
func TestAdjustImportPreviewBalanceAndStatus(t *testing.T) {
	e := newImportEnv(t)
	inactive, covered, short, held, lapsed := e.employee(), e.employee(), e.employee(), e.employee(), e.employee()
	e.mustExec(`UPDATE employees SET status = 'INACTIVE'::employee_status WHERE id = $1`, inactive)
	e.grant(covered, 4, "2027-12-31")
	e.grant(short, 4, "2027-12-31")
	e.grant(held, 4, "2027-12-31")
	if _, err := e.hold(held, "req-held", 2, "2026-06-01"); err != nil {
		t.Fatal(err)
	}
	e.grant(lapsed, 4, "2026-06-01") // lapses on the business date, so it is not usable

	got := e.preview(
		e.numberOf(inactive)+",1",  // 2
		e.numberOf(covered)+",-2",  // 3: 4 units cover 4 units
		e.numberOf(short)+",-2.5",  // 4: 5 units over 4
		e.numberOf(held)+",-1.5",   // 5: 3 units over 2 free
		e.numberOf(lapsed)+",-0.5", // 6: nothing usable
		e.numberOf(inactive)+",-1", // 7: duplicate comes first
	)
	wantImportCounts(t, got, 6, 1, 5)
	for row, want := range map[int]string{
		2: "EMPLOYEE_INACTIVE", 3: "", 4: "WOULD_GO_NEGATIVE", 5: "WOULD_GO_NEGATIVE", 6: "WOULD_GO_NEGATIVE", 7: "DUPLICATE_EMPLOYEE",
	} {
		if code := issueCodeAt(t, got, row); code != want {
			t.Errorf("row %d issue = %q, want %q", row, code, want)
		}
	}
}

func (e *importEnv) mustExec(sql string, args ...any) {
	e.t.Helper()
	mustExec(e.t, e.pool, sql, args...)
}

// BR17, S05: a number of a company outside the access list of the uploader gives the same issue and the same text as an
// unknown number, so the file does not reveal another company.
func TestAdjustImportScopeSameIssue(t *testing.T) {
	e := newImportEnv(t)
	mine, theirs := e.employee(), e.employee()
	var other string
	if err := e.pool.QueryRow(context.Background(),
		`INSERT INTO companies (code, legal_name, updated_at) VALUES ('LV2', 'LV2', now()) RETURNING id`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	e.mustExec(`UPDATE employees SET company_id = $1 WHERE id = $2`, other, theirs)
	e.mustExec(`INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, e.actor, e.company)
	e.as(e.actor) // no company:access:all: the access list holds the first company only

	got := e.preview(e.numberOf(mine)+",1", e.numberOf(theirs)+",1", "NOPE000000001,1")
	wantImportCounts(t, got, 3, 1, 2)
	var texts []string
	for _, is := range got.Issues {
		if is.Code != "EMPLOYEE_NOT_FOUND" {
			t.Errorf("issue %+v, want EMPLOYEE_NOT_FOUND", is)
		}
		raw, _ := json.Marshal(is)
		texts = append(texts, strings.Replace(string(raw), fmt.Sprintf(`"row_number":%d`, is.RowNumber), "", 1))
	}
	if len(texts) != 2 || texts[0] != texts[1] {
		t.Fatalf("the two issues differ: %v", texts)
	}
}

// BR16: the reason is checked before any work. An empty or short reason gives 422 INVALID_REASON and stores no run.
func TestAdjustImportPreviewReason(t *testing.T) {
	e := newImportEnv(t)
	a := e.employee()
	tbl := e.table(e.numberOf(a) + ",1")
	for _, reason := range []string{"", "pendek", strings.Repeat("x", 1001)} {
		_, err := e.importer.Preview(e.ctx, tbl, reason)
		wantAppError(t, err, 422, "INVALID_REASON")
	}
	if n := e.countAll(`SELECT count(*) FROM import_runs`); n != 0 {
		t.Fatalf("%d runs after a refused reason", n)
	}
}

// A preview with no valid row still stores a run, with no payload and no valid row. Execute refuses it (platform BR12).
func TestAdjustImportPreviewNoValidRow(t *testing.T) {
	e := newImportEnv(t)
	got := e.preview("NOPE000000001,1")
	wantImportCounts(t, got, 1, 0, 1)
	run, payload := e.storedPayload(got.ImportId, e.actor)
	if len(run.Payload) != 0 || len(payload.Items) != 0 || run.TotalRows != 0 {
		t.Fatalf("run = %+v, want no payload", run)
	}
}

// The run keeps the source line of each valid row, because the execute job writes the operation `<import_id>:<row>`.
// Comment rows and blank lines move the line number, and the stored row stays the source line. The run belongs to the
// actor: another actor gets not found.
func TestAdjustImportRowIdentity(t *testing.T) {
	e := newImportEnv(t)
	a, b := e.employee(), e.employee()
	tbl := e.table("#note", "", e.numberOf(a)+",1", "#note", e.numberOf(b)+",-1")
	// The header is line 1, the note is line 2, the blank is line 3, a is line 4, the note is line 5, b is line 6.
	e.grant(b, 4, "2027-12-31")
	got, err := e.importer.Preview(e.ctx, tbl, goodReason)
	if err != nil {
		t.Fatal(err)
	}
	wantImportCounts(t, got, 2, 2, 0)
	if got.SampleRows[0].RowNumber != 4 || got.SampleRows[1].RowNumber != 6 {
		t.Fatalf("sample rows = %+v, want lines 4 and 6", got.SampleRows)
	}
	_, payload := e.storedPayload(got.ImportId, e.actor)
	if len(payload.Items) != 2 || payload.Items[0].Row != 4 || payload.Items[1].Row != 6 || payload.Items[1].Units != -2 {
		t.Fatalf("payload = %+v", payload)
	}
	_, err = importrun.NewStore(e.pool).Get(context.Background(), e.pool,
		importrun.Scope{Module: importModule, ImportType: adjustImportType, OwnerAccountID: "someone-else"}, got.ImportId)
	if !errors.Is(err, importrun.ErrNotFound) {
		t.Fatalf("run of another actor: err = %v, want ErrNotFound", err)
	}
}

// The preview reads the database in a fixed number of batched queries: a file of 60 rows is one preview with no write
// to the ledger (D09). The count of runs is one.
func TestAdjustImportPreviewManyRows(t *testing.T) {
	e := newImportEnv(t)
	lines := make([]string, 0, 60)
	for range 60 {
		lines = append(lines, e.numberOf(e.employee())+",1")
	}
	got := e.preview(lines...)
	wantImportCounts(t, got, 60, 60, 0)
	if len(got.SampleRows) != 10 {
		t.Fatalf("sample rows = %d, want 10", len(got.SampleRows))
	}
	run, payload := e.storedPayload(got.ImportId, e.actor)
	if run.TotalRows != 60 || len(payload.Items) != 60 || run.ChunkTotal != len(importrun.FixedSpans(60, payload.ChunkRows)) {
		t.Fatalf("run = %+v, payload items = %d", run, len(payload.Items))
	}
	if n := e.countAll(`SELECT count(*) FROM import_runs`); n != 1 {
		t.Fatalf("%d runs, want 1", n)
	}
}

// queryCounter counts the statements that a pool sends. It is a pgx query tracer.
type queryCounter struct {
	mu   sync.Mutex
	sqls []string
}

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sqls = append(c.sqls, data.SQL)
	return ctx
}

func (c *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (c *queryCounter) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.sqls)
}

// s31-F2 (D09): one preview of 1 row and one preview of 60 rows send the same number of statements. A lookup per row
// would send 59 more. The data of both files is made before the count starts.
func TestAdjustImportPreviewQueryCountIsFixed(t *testing.T) {
	e := newImportEnv(t)
	one := []string{e.numberOf(e.employee()) + ",1"}
	many := make([]string, 0, 60)
	for range 60 {
		many = append(many, e.numberOf(e.employee())+",1")
	}
	tbl1, tbl60 := e.table(one...), e.table(many...)

	counted := func(tbl *csvimport.Table) int {
		cfg := e.pool.Config()
		counter := &queryCounter{}
		cfg.ConnConfig.Tracer = counter
		pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		importer := NewAdjustImporter(pool, fixedImportSettings{maxRows: 2000}, func() time.Time { return e.now }, time.UTC)
		if _, err := importer.Preview(e.ctx, tbl, goodReason); err != nil {
			t.Fatal(err)
		}
		return counter.count()
	}
	n1, n60 := counted(tbl1), counted(tbl60)
	if n1 == 0 || n1 != n60 {
		t.Fatalf("statements: 1 row = %d, 60 rows = %d; want the same non-zero number", n1, n60)
	}
}
