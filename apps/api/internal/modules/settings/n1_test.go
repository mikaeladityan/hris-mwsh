package settings_test

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// statementCounter counts the statements that the pool sends (T09, D09). HRIS has no shared helper, so
// this one is local to the N1 tests. A list that runs a query per row sends more statements for 50 rows
// than for 1; a list with a fixed query count sends the same number.
type statementCounter struct{ n atomic.Int64 }

func (c *statementCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}

func (*statementCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// countedHandler mounts the module on a second pool of the same database, with the counter as tracer.
// Guard, validator, and fixtures stay those of e, so only the pool differs.
func (e *env) countedHandler() (http.Handler, *statementCounter) {
	e.t.Helper()
	cfg, err := pgxpool.ParseConfig(dbtest.URL(e.t))
	if err != nil {
		e.t.Fatal(err)
	}
	counter := &statementCounter{}
	cfg.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(pool.Close)

	d := e.deps
	d.Pool = pool
	d.Guard = middleware.NewGuard(middleware.GuardOptions{DB: pool, Tokens: e.tokens, ActAs: e.actAs})
	mux := httpx.NewRouter()
	settings.Register(mux, d)
	return dbtest.ValidateResponses(e.t, httpx.Base(mux)), counter
}

// The counter must see a query per row, or the N1 test proves nothing.
func TestN1CounterSeesAStatementPerRowOfALoop(t *testing.T) {
	cfg, err := pgxpool.ParseConfig(dbtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	counter := &statementCounter{}
	cfg.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for i := 0; i < 7; i++ {
		var n int
		if err := pool.QueryRow(context.Background(), `SELECT 1`).Scan(&n); err != nil {
			t.Fatal(err)
		}
	}
	if got := counter.n.Load(); got != 7 {
		t.Fatalf("counter = %d, want 7", got)
	}
}

// expiryStatements submits n pending changes of one maker, moves the clock past their start date, runs the
// expiry worker on a counted pool, and returns the statements of that run. It also checks that every
// change expired and the maker got one notification for each.
func expiryStatements(t *testing.T, n int) int64 {
	t.Helper()
	clock := newMovingClock(time.Date(2027, 3, 1, 10, 0, 0, 0, jakarta))
	e := newEnvAt(t, clock.now)
	e.defaultWorkflow()
	maker := e.maker()
	for i := 1; i <= n; i++ {
		key := e.sensitive(fmt.Sprintf("test.n1_expiry_%02d", i), "global")
		e.submitted(maker, key, e.versionBody("global", nil, 5.5, "2027-04-01", "N1"))
	}
	before := e.notificationsOf(maker.ID)
	clock.set(time.Date(2027, 4, 2, 0, 30, 0, 0, jakarta))

	cfg, err := pgxpool.ParseConfig(dbtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	counter := &statementCounter{}
	cfg.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	d := e.deps
	d.Pool = pool

	counter.n.Store(0)
	if err := settings.NewExpireChangesWorker(d).Work(context.Background(), fakeJob(settings.ExpireChangesArgs{})); err != nil {
		t.Fatal(err)
	}
	statements := counter.n.Load()
	if got := e.notificationsOf(maker.ID) - before; got != n {
		t.Fatalf("maker got %d expiry notifications, want %d", got, n)
	}
	return statements
}

func TestN1ExpiryRunsAFixedStatementCountForOneAndFiftyChanges(t *testing.T) { // D09
	small := expiryStatements(t, 1)
	big := expiryStatements(t, 50)
	t.Logf("expiry: %d statements for 1 change, %d for 50", small, big)
	if small < 1 {
		t.Fatal("the counter saw no statement: the tracer is not attached")
	}
	if small != big {
		t.Fatalf("expiry ran %d statements for 1 change and %d for 50; want a fixed count", small, big)
	}
}

// listFixture describes one list: a path, and a function that adds the i-th row (1-based).
type listFixture struct {
	name string
	path func() string
	add  func(e *env, i int)
	// setup runs once before the first row.
	setup func(e *env)
}

// statementsOf sends the request and returns the statements it ran and the rows it returned.
func statementsOf(e *env, h http.Handler, counter *statementCounter, token, path string) (statements int64, rows int) {
	e.t.Helper()
	// A warm-up request first, so a one-time statement of the connection does not count.
	wantStatus(e.t, doOn(e.t, h, http.MethodGet, path, token, nil), http.StatusOK)
	counter.n.Store(0)
	rec := doOn(e.t, h, http.MethodGet, path, token, nil)
	wantStatus(e.t, rec, http.StatusOK)
	statements = counter.n.Load()
	items, _ := data(e.t, rec)["items"].([]any)
	return statements, len(items)
}

func TestN1ListsRunAFixedStatementCountForOneAndFiftyRows(t *testing.T) { // D09, T09
	const large = 50
	var locationCompany, locationType string // set by the locations fixture, one subtest at a time
	fixtures := []listFixture{
		{
			name: "catalog",
			path: func() string { return "/api/app/settings/parameters?take=50" },
			add: func(e *env, i int) {
				e.parameter(fmt.Sprintf("test.n1_param_%02d", i), "integer", `{"type":"integer"}`, `{}`, false, "global")
			},
		},
		{
			name: "versions",
			path: func() string { return versionsPath("test.n1_versions") + "?take=50" },
			setup: func(e *env) {
				e.parameter("test.n1_versions", "integer", `{"type":"integer"}`, `{}`, false, "global")
			},
			add: func(e *env, i int) {
				// One year each, so the periods never overlap (BR8).
				e.version("test.n1_versions", "global", "", "", "5", fmt.Sprintf("%d-01-01", 1999+i), fmt.Sprintf("%d-01-01", 2000+i))
			},
		},
		{
			name: "changes",
			path: func() string { return "/api/app/settings/changes?take=50" },
			setup: func(e *env) {
				e.defaultWorkflow()
			},
			add: func(e *env, i int) {
				key := e.sensitive(fmt.Sprintf("test.n1_change_%02d", i), "global")
				e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2999-01-01", "N1"))
			},
		},
		{
			name: "companies",
			path: func() string { return "/api/app/settings/companies?take=50" },
			add:  func(e *env, i int) { e.company(fmt.Sprintf("N1C%02d", i), fmt.Sprintf("N1 Company %02d", i), true) },
		},
		{
			name: "locations",
			path: func() string { return "/api/app/settings/locations?take=50" },
			setup: func(e *env) {
				locationCompany = e.company("N1LOC", "N1 Location Company", true)
				locationType = e.item("location_type", "N1T", "N1 Type", true)
			},
			add: func(e *env, i int) {
				e.location(locationCompany, locationType, fmt.Sprintf("N1L%02d", i), fmt.Sprintf("N1 Location %02d", i), true)
			},
		},
		{
			name: "reference items",
			path: func() string { return "/api/app/settings/reference-lists/employee_type/items?take=50" },
			add: func(e *env, i int) {
				e.item("employee_type", fmt.Sprintf("N1E%02d", i), fmt.Sprintf("N1 Type %02d", i), true)
			},
		},
	}

	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
			if f.setup != nil {
				f.setup(e)
			}
			reader := e.staff(rbac.SettingsRead, rbac.MasterDataManage, rbac.SettingsManage, rbac.CompanyAccessAll)
			h, counter := e.countedHandler()

			f.add(e, 1)
			small, smallRows := statementsOf(e, h, counter, reader.Token, f.path())
			for i := 2; i <= large; i++ {
				f.add(e, i)
			}
			big, bigRows := statementsOf(e, h, counter, reader.Token, f.path())

			if smallRows < 1 || bigRows < large {
				t.Fatalf("lists returned %d and %d rows, want at least 1 and %d", smallRows, bigRows, large)
			}
			if small < 1 {
				t.Fatal("the counter saw no statement: the tracer is not attached")
			}
			t.Logf("%s: %d statements for %d rows, %d for %d rows", f.name, small, smallRows, big, bigRows)
			if small != big {
				t.Fatalf("%s ran %d statements for %d rows and %d for %d rows; want a fixed count", f.name, small, smallRows, big, bigRows)
			}
		})
	}
}
