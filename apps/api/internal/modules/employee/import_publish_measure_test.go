package employee_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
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

// The d3-F1 measurement (plan T10 r2, flow.md rule 9, BR52). It publishes one batch of 1,000 READY rows over three
// companies through the real worker: every fifth row has a manager, every tenth is a resign row, every seventh has no
// email. A query tracer counts the statements and takes two times: the transaction window (BEGIN to COMMIT) and the
// whole job (the hash phase included). Run it without -race for the timing:
//
//	go test -count=1 -v -run TestImportPublishMeasure ./internal/modules/employee/...
const (
	measureRows         = 1000
	measureMaxWindow    = 60.0  // seconds, BEGIN to COMMIT
	measureMaxJob       = 150.0 // seconds, the whole job
	measureMaxPerRow    = 40.0
	measureManagerEvery = 5
	measureResignEvery  = 10
	measureNoEmailEvery = 7
)

// statementCounter counts every statement that the pool sends (a pgx query tracer) and notes when the publish
// transaction began and committed.
type statementCounter struct {
	n                  atomic.Int64
	mu                 sync.Mutex
	firstBegin, commit time.Time
}

func (c *statementCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.EqualFold(strings.TrimSpace(data.SQL), "begin") {
		c.mu.Lock()
		if c.firstBegin.IsZero() {
			c.firstBegin = time.Now()
		}
		c.mu.Unlock()
	}
	return ctx
}

func (c *statementCounter) TraceQueryEnd(_ context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	c.n.Add(1)
	if data.CommandTag.String() == "COMMIT" {
		c.mu.Lock()
		c.commit = time.Now()
		c.mu.Unlock()
	}
}

func (c *statementCounter) window() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.commit.Sub(c.firstBegin)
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
		var email any = fmt.Sprintf("measure%d@test.local", i)
		if i%measureNoEmailEvery == 0 {
			email = nil // the placeholder account (BR43)
		}
		join := "2026-12-22"
		if i%measureResignEvery == 0 {
			join = "2020-01-01" // a resign row ends INACTIVE (BR46)
		}
		cells := [15]any{
			s.code, fmt.Sprintf("Karyawan Ukur %d", i), nil, email, join, "1990-05-01", nil,
			"081234567890", fmt.Sprintf("pm%d@test.local", i), e.division, e.position, s.locationCode, "TEST_ET", "FULL_WFO", manager,
		}
		rows = append(rows, staged{cells: cells, site: s})
		wide := widenCells(cells, fixtureRow{})
		if i%measureResignEvery == 0 {
			wide[6] = "2024-06-30" // the resign_date cell, set by the UPDATE below
		}
		tuples = append(tuples, append([]any{i}, wide...))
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
		if (i+1)%measureResignEvery == 0 {
			mustExec(t, e.pool, `UPDATE employee_import_rows SET resign_date = '2024-06-30', is_resigned = true WHERE batch_id = $1 AND row_number = $2`, batchID, i+1)
		}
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

	window := counter.window()
	line := fmt.Sprintf("T10 MEASURE rows=%d window=%.2fs job=%.2fs statements=%d per_row=%.2f (limits: window %.0fs, job %.0fs, %.0f per row)",
		measureRows, window.Seconds(), elapsed.Seconds(), statements, perRow, measureMaxWindow, measureMaxJob, measureMaxPerRow)
	t.Log(line)
	fmt.Println(line)
	if window <= 0 {
		t.Errorf("the tracer saw no BEGIN and COMMIT of the publish (window %s)", window)
	}
	// The race detector slows the code 5 to 10 times by design, so the two time limits hold only without it. The
	// numbers of record come from the T10 command without -race. The publish and the statement count run always.
	if raceEnabled {
		t.Log("race detector on: the window and whole-job time limits are not checked")
	} else {
		if window.Seconds() > measureMaxWindow {
			t.Errorf("the transaction window %.2fs is over the limit of %.0fs", window.Seconds(), measureMaxWindow)
		}
		if elapsed.Seconds() > measureMaxJob {
			t.Errorf("the whole job %.2fs is over the limit of %.0fs", elapsed.Seconds(), measureMaxJob)
		}
	}
	if perRow > measureMaxPerRow {
		t.Errorf("%.2f statements per row is over the limit of %.0f", perRow, measureMaxPerRow)
	}
}
