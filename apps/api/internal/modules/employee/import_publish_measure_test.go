package employee_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The d3-F1 measurement (plan T10, flow.md rule 9). It publishes one batch of 500 READY rows over three companies
// (every fifth row has a manager) through the real worker and records the time and the statements per row.
// Run it without -race for the timing:
//
//	go test -count=1 -v -run TestImportPublishMeasure ./internal/modules/employee/...
const (
	measureRows         = 500
	measureMaxSeconds   = 30.0
	measureMaxPerRow    = 40.0
	measureManagerEvery = 5
)

// statementCounter counts every statement that the pool sends (a pgx query tracer).
type statementCounter struct{ n atomic.Int64 }

func (*statementCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return ctx
}

func (c *statementCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {
	c.n.Add(1)
}

func TestImportPublishMeasure(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)

	// Three companies, each with one location, and one manager each.
	locationType := e.item("location_type", "TEST_LT", true)
	companyKLM := e.company("KLM")
	locKLM := e.location(companyKLM, "LKLM", locationType)
	type site struct{ code, company, location, locationCode, manager, managerNumber string }
	sites := []*site{
		{code: "MDL", company: e.companyMDL, location: e.locMDL, locationCode: "LMDL"},
		{code: "FLB", company: e.companyFLB, location: e.locFLB, locationCode: "LFLB"},
		{code: "KLM", company: companyKLM, location: locKLM, locationCode: "LKLM"},
	}
	for _, s := range sites {
		in := e.body()
		in.CompanyId, in.LocationId = s.company, s.location
		out := e.created(in)
		s.manager, s.managerNumber = out.Id, out.EmployeeNumber
	}
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, uploaderID, companyKLM)

	// The batch: 500 READY rows, file order cycling over the three companies.
	var tuples [][]any
	type staged struct {
		cells [15]any
		site  *site
	}
	var rows []staged
	for i := 1; i <= measureRows; i++ {
		s := sites[(i-1)%len(sites)]
		var manager any
		if i%measureManagerEvery == 0 {
			manager = s.managerNumber
		}
		cells := [15]any{
			s.code, fmt.Sprintf("Karyawan Ukur %d", i), nil, fmt.Sprintf("measure%d@test.local", i), "2026-12-22", "1990-05-01", nil,
			"081234567890", fmt.Sprintf("pm%d@test.local", i), e.division, e.position, s.locationCode, "TEST_ET", "FULL_WFO", manager,
		}
		rows = append(rows, staged{cells: cells, site: s})
		tuples = append(tuples, append([]any{i}, cells[:]...))
	}
	hash := testContentHash(tuples)
	batchID := queryString(t, e.pool, `INSERT INTO employee_import_batches (
			reference, source_format, status, uploader_account_id, uploader_name, template_version, content_hash, approved_content_hash,
			total_rows, ready_rows, duplicate_rows, submitted_at, submitted_by, decided_by_account_id, decided_by_name, decided_at, updated_at)
		VALUES ('IMP-' || upper(substr(md5(gen_random_uuid()::text), 1, 8)), 'HRIS_TEMPLATE', 'APPROVED', $1, 'Uploader', 1, $2, $2, $3, $3, 0, now(), $1, 'acc', 'Approver', now(), now()) RETURNING id`,
		uploaderID, hash, measureRows)
	for i, r := range rows {
		var managerID any
		if r.cells[14] != nil {
			managerID = r.site.manager
		}
		mustExec(t, e.pool, `INSERT INTO employee_import_rows (
				batch_id, row_number, state, company_code, full_name, preferred_name, email, join_date, birth_date, gender, phone,
				personal_email, division_name, position_name, location_code, employee_type, work_arrangement, manager_number,
				company_id, division_id, position_id, location_id, employee_type_id, work_arrangement_id, manager_id)
			VALUES ($1, $2, 'READY', $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17,
				$18, $19, $20, $21, $22, $23, $24)`,
			append([]any{batchID, i + 1}, append(r.cells[:], r.site.company, e.division, e.position, r.site.location, e.employeeType, e.workArrangement, managerID)...)...)
	}
	mustExec(t, e.pool, `ANALYZE employee_import_rows`)

	// The real worker on a pool that counts statements.
	counter := &statementCounter{}
	cfg := e.pool.Config().Copy()
	cfg.ConnConfig.Tracer = counter
	traced, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(traced.Close)
	svc := employee.NewService(traced, slog.New(slog.NewTextHandler(io.Discard, nil)), clock, "Asia/Jakarta", defaultPassword,
		hrsettings.NewPolicy(settings.NewReader()))
	svc.SetImportCredentialKey(testCredentialKey)
	worker := employee.NewImportPublishWorker(svc)

	before := counter.n.Load()
	started := time.Now()
	err = worker.Work(context.Background(), &river.Job[employee.ImportPublishArgs]{
		JobRow: &rivertype.JobRow{ID: 1, Attempt: 1, MaxAttempts: 3},
		Args:   employee.ImportPublishArgs{BatchID: batchID},
	})
	elapsed := time.Since(started)
	statements := counter.n.Load() - before
	if err != nil {
		t.Fatalf("publish: %v (batch %+v)", err, e.batchState(batchID))
	}
	perRow := float64(statements) / measureRows

	// Positive control: the 500 employees exist, the batch is PUBLISHED, and the staged rows are gone (rule 12).
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_import_rows WHERE batch_id = $1`, batchID); n != 0 {
		t.Fatalf("%d staged rows remain, want 0", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees WHERE employee_number <> ''`); n != measureRows+len(sites) {
		t.Fatalf("%d employees, want %d (500 and the 3 managers)", n, measureRows+len(sites))
	}
	if got := e.batchState(batchID); got.status != "PUBLISHED" || got.created != measureRows {
		t.Fatalf("batch = %+v, want PUBLISHED with created %d", got, measureRows)
	}

	line := fmt.Sprintf("T10 MEASURE rows=%d elapsed=%.2fs statements=%d per_row=%.2f (limits: %.0fs, %.0f per row)",
		measureRows, elapsed.Seconds(), statements, perRow, measureMaxSeconds, measureMaxPerRow)
	t.Log(line)
	fmt.Println(line)
	if elapsed.Seconds() > measureMaxSeconds {
		t.Errorf("elapsed %.2fs is over the limit of %.0fs", elapsed.Seconds(), measureMaxSeconds)
	}
	if perRow > measureMaxPerRow {
		t.Errorf("%.2f statements per row is over the limit of %.0f", perRow, measureMaxPerRow)
	}
}
