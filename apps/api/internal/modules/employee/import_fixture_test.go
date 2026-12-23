package employee_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// The fixtures of the import tests. The staging service comes in T12, so a test inserts an approved batch and its
// rows directly. The content hash is computed here from the spec text of api.md, not by the code under test.

// uploaderID is the account that uploaded the fixture batch. Its Jabatan holds the keys that its tests give it.
const uploaderID = "uploader"

// fixtureRow is one staged row. The zero value is a READY row of company MDL with the join date of the test clock.
type fixtureRow struct {
	company   string // "MDL" (default) or "FLB"
	email     string // default: a fresh address
	name      string // default "Budi Santoso"
	join      string // default 2026-12-22
	position  string // default: the position of the env
	manager   string // the employee id of the manager; empty for none
	duplicate bool   // a DUPLICATE row: the publish skips it (BR34)

	// The r2 columns of the staging (BR42, BR43, BR46, BR49). An empty value is a null cell.
	noEmail                        bool   // no email: the account gets the placeholder (BR43)
	number                         string // a file number, already upper case (employee_number_value)
	resign                         string // a resign date: the row becomes INACTIVE (BR46)
	religion, marital, blood       string // the mapped values of the fixed lists
	birthPlace                     string
	nik, addressIDCard, addressRes string
	grade, class, jobLevel         string

	// BR50: the row needs a new position (the tidied name) and so a new Jabatan, or only a new Jabatan for the
	// existing position named in position.
	newPosition string
	newJabatan  bool
}

// positionIDOf is the resolved position id of a staged row: none when the row needs a new position.
func positionIDOf(r fixtureRow) string {
	if r.newPosition != "" {
		return ""
	}
	return r.position
}

// nz is a null cell for an empty string.
func nz(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// importBatch is the fixture that approvedBatch returns.
type importBatch struct {
	id     string
	emails []string
}

// seedUploader makes the uploader account: ACTIVE, with a Jabatan that holds the given keys and access to both
// companies. It also makes the keyed Jabatan of (div, pos-keyed), which holds one key that a Jabatan check needs.
func (e *env) seedUploader(perms ...string) {
	e.t.Helper()
	dbtest.SeedPosition(e.t, e.pool, "pos-upl", nil, false)
	dbtest.SeedRole(e.t, e.pool, "role-upl", "div", "pos-upl", perms)
	dbtest.SeedAccount(e.t, e.pool, uploaderID, "ACTIVE", "role-upl")
	dbtest.SeedPosition(e.t, e.pool, "pos-keyed", nil, false)
	dbtest.SeedRole(e.t, e.pool, "role-keyed", "div", "pos-keyed", []string{"settings:manage"})
	for _, company := range []string{e.companyMDL, e.companyFLB} {
		mustExec(e.t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, uploaderID, company)
	}
	e.ensureImportSettings()
}

// ensureImportSettings writes the first values of the import parameters when the template database was
// migrated before the catalog held them. A deployment gets them from the catalog sync (T8).
func (e *env) ensureImportSettings() {
	e.t.Helper()
	for key, value := range map[string]string{
		"employee.import.max_rows": "1000", "employee.import.expiry_days": "7", "employee.password_change.deadline_days": "30",
		"employee.import.max_new_positions": "20",
	} {
		mustExec(e.t, e.pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
			SELECT $1::text, 'global', $2::jsonb, '2020-01-01', now()
			WHERE NOT EXISTS (SELECT 1 FROM settings_parameter_versions
				WHERE parameter_key = $1::text AND scope_level = 'global' AND effective_to IS NULL AND cancelled_at IS NULL)`, key, value)
	}
}

// approvedBatch inserts an APPROVED batch of the uploader with the rows, in file order. The row number is the source line, from 2: the header is line 1 (BR68).
func (e *env) approvedBatch(rows ...fixtureRow) importBatch {
	e.t.Helper()
	company := map[string]struct{ id, location, locationCode string }{
		"MDL": {e.companyMDL, e.locMDL, "LMDL"}, "FLB": {e.companyFLB, e.locFLB, "LFLB"},
	}
	type staged struct {
		cells [15]any // the raw cells in the order of the spec enum EmployeeImportColumn
		row   fixtureRow
	}
	var all []staged
	var hashed [][]any
	var batch importBatch
	duplicates := 0
	for i := range rows {
		r := rows[i]
		e.seq++
		if r.company == "" {
			r.company = "MDL"
		}
		if r.email == "" {
			r.email = fmt.Sprintf("import%d@test.local", e.seq)
		}
		if r.name == "" {
			r.name = "Budi Santoso"
		}
		if r.join == "" {
			r.join = "2026-12-22"
		}
		if r.position == "" {
			r.position = e.position
		}
		if r.duplicate {
			duplicates++
		}
		var managerNumber any
		if r.manager != "" {
			managerNumber = queryString(e.t, e.pool, `SELECT employee_number FROM employees WHERE id = $1`, r.manager)
		}
		var emailCell any = r.email
		if r.noEmail {
			emailCell = nil
		}
		positionCell := r.position
		if r.newPosition != "" {
			positionCell = r.newPosition
		}
		cells := [15]any{
			r.company, r.name, nil, emailCell, r.join, "1990-05-01", nil, "081234567890", fmt.Sprintf("p%d@test.local", e.seq),
			e.division, positionCell, company[r.company].locationCode, "TEST_ET", "FULL_WFO", managerNumber,
		}
		all = append(all, staged{cells: cells, row: r})
		hashed = append(hashed, append([]any{i + 2}, widenCells(cells, r)...)) // source line: the header is line 1 (BR68)
		batch.emails = append(batch.emails, r.email)
	}
	hash := testContentHash(hashed)

	batch.id = queryString(e.t, e.pool, `INSERT INTO employee_import_batches (
			reference, source_format, status, uploader_account_id, uploader_name, template_version, content_hash, approved_content_hash,
			total_rows, ready_rows, duplicate_rows, submitted_at, submitted_by, decided_by_account_id, decided_by_name,
			decided_at, updated_at)
		VALUES ('IMP-' || upper(substr(md5(gen_random_uuid()::text), 1, 8)), 'HRIS_TEMPLATE', 'APPROVED', $1, 'Uploader', 1, $2, $2, $3, $4, $5, now(), $1, 'acc', 'Approver', now(), now())
		RETURNING id`, uploaderID, hash, len(rows), len(rows)-duplicates, duplicates)

	for i, s := range all {
		c, r := company[s.row.company], s.row
		state := "READY"
		if r.duplicate {
			state = "DUPLICATE"
		}
		var manager any
		if r.manager != "" {
			manager = r.manager
		}
		mustExec(e.t, e.pool, `INSERT INTO employee_import_rows (
				batch_id, row_number, state, company_code, full_name, preferred_name, email, join_date, birth_date, gender, phone,
				personal_email, division_name, position_name, location_code, employee_type, work_arrangement, manager_number,
				company_id, division_id, position_id, location_id, employee_type_id, work_arrangement_id, manager_id,
				creates_position, creates_jabatan)
			VALUES ($1, $2, $3::employee_import_row_state, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18,
				$19, $20, $21, $22, $23, $24, $25, $26, $27)`,
			append([]any{batch.id, i + 2, state}, append(s.cells[:], c.id, e.division, nz(positionIDOf(r)), c.location, e.employeeType, e.workArrangement, manager,
				r.newPosition != "", r.newPosition != "" || r.newJabatan)...)...)
		// The derived and r2 columns, as the staging of T12 writes them: the tidied name and the mapped values.
		mustExec(e.t, e.pool, `UPDATE employee_import_rows SET
				full_name_tidy = full_name, employee_number = $3::text, employee_number_value = $3::text,
				resign_date = $4::text, is_resigned = ($4::text IS NOT NULL), birth_place = $5::text, birth_place_tidy = $5::text,
				religion_value = $6::religion, marital_status_value = $7::marital_status, blood_type_value = $8::blood_type,
				nik = $9::text, address_id_card = $10::text, address_residential = $11::text,
				grade = $12::text, employee_class = $13::text, job_level = $14::text, position_tidy = $15::text
			WHERE batch_id = $1 AND row_number = $2`,
			batch.id, i+2, nz(r.number), nz(r.resign), nz(r.birthPlace), nz(r.religion), nz(r.marital), nz(r.blood),
			nz(r.nik), nz(r.addressIDCard), nz(r.addressRes), nz(r.grade), nz(r.class), nz(r.jobLevel), nz(r.newPosition))
	}
	return batch
}

// widenCells turns the 15 cells that the fixture inserts into the 27 raw cells of the content hash, in the order of
// the spec enum EmployeeImportColumn. The cells that the fixture sets by an UPDATE come from the row; the others
// are null, as in the table.
func widenCells(c [15]any, r fixtureRow) []any {
	return []any{
		c[0], nz(r.number), c[1], c[2], c[3], c[4], nz(r.resign), c[5], nz(r.birthPlace), c[6], nil, nil, nil,
		nz(r.nik), c[7], c[8], nz(r.addressIDCard), nz(r.addressRes), c[9], c[10], c[11], c[12], c[13], c[14],
		nz(r.grade), nz(r.class), nz(r.jobLevel),
	}
}

// testContentHash follows the text of api.md: the SHA-256 of the canonical JSON of the tuples (row number and
// every raw cell as a JSON string or null).
func testContentHash(tuples [][]any) string {
	raw, err := json.Marshal(tuples)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// publishWorker is the real publish worker on the env service. Its limits are the defaults.
func (e *env) publishWorker() *employee.ImportPublishWorker {
	return employee.NewImportPublishWorker(e.svc)
}

// runPublish runs one attempt of the publish job for the batch. The job has three attempts.
func (e *env) runPublish(w *employee.ImportPublishWorker, batchID string, attempt int) error {
	e.t.Helper()
	return w.Work(context.Background(), &river.Job[employee.ImportPublishArgs]{
		JobRow: &rivertype.JobRow{ID: 1, Attempt: attempt, MaxAttempts: 3},
		Args:   employee.ImportPublishArgs{BatchID: batchID},
	})
}

// numberOf returns the employee number of the account with the email, or "" when there is none.
func (e *env) numberOf(email string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT COALESCE((SELECT x.employee_number FROM employees x JOIN accounts a ON a.id = x.account_id
		WHERE a.email = $1), '')`, email)
}

// batchState is the part of the batch row that the tests read.
type batchState struct {
	status, failedCode            string
	failedRow, created, duplicate int
	purged                        bool // rows_purged_at is set (BR36: the staged rows are gone)
}

func (e *env) batchState(id string) batchState {
	e.t.Helper()
	var s batchState
	if err := e.pool.QueryRow(context.Background(), `SELECT status::text, COALESCE(failed_code, ''), COALESCE(failed_row_number, 0),
			created_count, duplicate_rows, rows_purged_at IS NOT NULL FROM employee_import_batches WHERE id = $1`, id).
		Scan(&s.status, &s.failedCode, &s.failedRow, &s.created, &s.duplicate, &s.purged); err != nil {
		e.t.Fatal(err)
	}
	return s
}

// wantNothingCreated proves the all-or-nothing rule (BR32): the failed publish left no employee, account, profile,
// access row, assignment, or history row, and the counters did not move. The one new activity line is the "fail" line.
func (e *env) wantNothingCreated(before rows, counters map[string]int) {
	e.t.Helper()
	after := e.rows()
	if after.activity != before.activity+1 {
		e.t.Fatalf("activity rows = %d, want %d (the one fail line)", after.activity, before.activity+1)
	}
	after.activity = before.activity
	if after != before {
		e.t.Fatalf("rows changed: before %+v, after %+v; want no change", before, after)
	}
	for company, want := range counters {
		if got := e.counter(company); got != want {
			e.t.Fatalf("counter of %s = %d, want %d", company, got, want)
		}
	}
	if n := queryInt(e.t, e.pool, `SELECT count(*)::int FROM employee_import_rows WHERE employee_id IS NOT NULL`); n != 0 {
		e.t.Fatalf("%d staged rows hold an employee, want 0", n)
	}
}
