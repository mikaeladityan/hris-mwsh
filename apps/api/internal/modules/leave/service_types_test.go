package leave

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// typeEnv is a ledger environment with the type service and two callers: HR with the access to all companies and a
// manager of one company (the same permission `master-data:manage`, data rule 9).
type typeEnv struct {
	*ledgerEnv
	admin *TypeAdmin
}

func newTypeEnv(t *testing.T) *typeEnv {
	t.Helper()
	l := newLedgerEnv(t)
	return &typeEnv{ledgerEnv: l, admin: NewTypeAdmin(l.pool, l.settings, nil, func() time.Time { return l.now }, time.UTC)}
}

func (e *typeEnv) allCompanies() context.Context {
	return auth.WithUser(context.Background(), auth.User{
		ID: e.actor, Email: "hr@example.test", Perms: []string{"master-data:manage", rbac.CompanyAccessAll},
	})
}

func (e *typeEnv) oneCompany() context.Context {
	return auth.WithUser(context.Background(), auth.User{
		ID: e.actor, Email: "manager@example.test", Perms: []string{"master-data:manage"},
	})
}

const (
	keyA = "11111111-1111-1111-1111-111111111111"
	keyB = "22222222-2222-2222-2222-222222222222"
	keyC = "33333333-3333-3333-3333-333333333333"
	keyD = "44444444-4444-4444-4444-444444444444"
	keyE = "55555555-5555-5555-5555-555555555555"
)

func newType(key, code string) CreateTypeInput {
	return CreateTypeInput{
		IdempotencyKey: key, Code: code, Name: "Cuti " + code, Deducts: "ANNUAL", Paid: true, DocumentRule: "NEVER",
		CountBasis: "WORK_DAYS", AllowsHalfDay: true, ExcusesAttendance: true,
	}
}

func (e *typeEnv) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestLeaveTypeCRUD(t *testing.T) {
	e := newTypeEnv(t)
	ctx := e.allCompanies()

	created, err := e.admin.Create(ctx, newType(keyA, "STUDY"))
	if err != nil {
		t.Fatal(err)
	}
	ty := created.Type
	if created.Replayed || ty.ID == "" || ty.Code != "STUDY" || !ty.Active || ty.Deducts != "ANNUAL" || !ty.Paid ||
		ty.EligibleGender != "" || ty.SortOrder != 0 {
		t.Fatalf("created = %+v", created)
	}

	// The same key and body replay the first result and write nothing.
	again, err := e.admin.Create(ctx, newType(keyA, "STUDY"))
	if err != nil || !again.Replayed || again.Type.ID != ty.ID {
		t.Fatalf("replay = %+v, %v", again, err)
	}
	// The same key with another body is 409.
	other := newType(keyA, "STUDY")
	other.Name = "Nama lain"
	_, err = e.admin.Create(ctx, other)
	wantAppError(t, err, 409, "IDEMPOTENCY_CONFLICT")
	// Another key with the same code is 409 TYPE_CODE_TAKEN and leaves no row.
	_, err = e.admin.Create(ctx, newType(keyB, "STUDY"))
	wantAppError(t, err, 409, "TYPE_CODE_TAKEN")
	if n := e.count(`SELECT count(*) FROM reference_list_items WHERE kind = 'leave_type'`); n != 1 {
		t.Fatalf("items = %d, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM leave_commands`); n != 1 {
		t.Fatalf("commands = %d, want 1", n)
	}

	// An invalid enum and an invalid code are 422 and leave no row.
	bad := newType(keyC, "BAD")
	bad.Deducts = "MONEY"
	_, err = e.admin.Create(ctx, bad)
	wantAppError(t, err, 422, "INVALID_TYPE")
	bad = newType(keyC, "lower case")
	_, err = e.admin.Create(ctx, bad)
	wantAppError(t, err, 422, "INVALID_TYPE")
	bad = newType(keyC, "WOMEN")
	bad.EligibleGender = "MALE"
	_, err = e.admin.Create(ctx, bad)
	wantAppError(t, err, 422, "INVALID_TYPE")

	got, err := e.admin.Get(ctx, ty.ID)
	if err != nil || got.ID != ty.ID || got.Limits.MaxDaysPerRequest != 0 {
		t.Fatalf("get = %+v, %v", got, err)
	}
	_, err = e.admin.Get(ctx, "00000000-0000-0000-0000-000000000000")
	wantAppError(t, err, 404, "LEAVE_TYPE_NOT_FOUND")

	women := newType(keyD, "WOMEN")
	women.EligibleGender = "FEMALE"
	women.SortOrder = intPtr(5)
	womenType, err := e.admin.Create(ctx, women)
	if err != nil {
		t.Fatal(err)
	}
	page, err := e.admin.List(ctx, ListTypesInput{Page: 1, Take: 10})
	if err != nil || page.Total != 2 || len(page.Items) != 2 || page.Items[0].Code != "STUDY" || page.Items[1].Code != "WOMEN" {
		t.Fatalf("list = %+v, %v", page, err)
	}
	// s35-F2: a page after the last one has no item and keeps the total.
	if past, err := e.admin.List(ctx, ListTypesInput{Page: 2, Take: 2}); err != nil || len(past.Items) != 0 || past.Total != 2 {
		t.Fatalf("list page 2 = %+v, %v; want no item and total 2", past, err)
	}

	// A patch changes the name, the order, and the attributes, and clears the gender. The code stays.
	name, deducts := "Cuti belajar", "NONE"
	patched, err := e.admin.Update(ctx, ty.ID, UpdateTypeInput{
		IdempotencyKey: keyE, Name: &name, SortOrder: intPtr(9), Deducts: &deducts, SetGender: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if p := patched.Type; p.Name != name || p.SortOrder != 9 || p.Deducts != "NONE" || p.Code != "STUDY" || p.EligibleGender != "" {
		t.Fatalf("patched = %+v", p)
	}
	cleared := UpdateTypeInput{IdempotencyKey: keyA, SetGender: true}
	freed, err := e.admin.Update(ctx, womenType.Type.ID, cleared)
	if err != nil || freed.Type.EligibleGender != "" {
		t.Fatalf("clear gender = %+v, %v", freed, err)
	}
	// A patch with no field is 422. A missing type is 404.
	_, err = e.admin.Update(ctx, ty.ID, UpdateTypeInput{IdempotencyKey: keyB})
	wantAppError(t, err, 422, "INVALID_TYPE")
	_, err = e.admin.Update(ctx, "00000000-0000-0000-0000-000000000000", UpdateTypeInput{IdempotencyKey: keyB, Name: &name})
	wantAppError(t, err, 404, "LEAVE_TYPE_NOT_FOUND")

	// Deactivate and activate. A second call with a new key is 409. The replay of the same key is 200.
	off, err := e.admin.Deactivate(ctx, ty.ID, keyB)
	if err != nil || off.Type.Active {
		t.Fatalf("deactivate = %+v, %v", off, err)
	}
	if rep, err := e.admin.Deactivate(ctx, ty.ID, keyB); err != nil || !rep.Replayed {
		t.Fatalf("deactivate replay = %+v, %v", rep, err)
	}
	_, err = e.admin.Deactivate(ctx, ty.ID, keyC)
	wantAppError(t, err, 409, "TYPE_STATE_CONFLICT")
	on, err := e.admin.Activate(ctx, ty.ID, keyD)
	if err != nil || !on.Type.Active {
		t.Fatalf("activate = %+v, %v", on, err)
	}
	_, err = e.admin.Activate(ctx, ty.ID, keyE)
	wantAppError(t, err, 409, "TYPE_STATE_CONFLICT")

	// Every write logged one activity line (S02): 2 creates, 2 patches, 1 deactivate, 1 activate.
	if n := e.count(`SELECT count(*) FROM logging_activities WHERE email = 'hr@example.test'`); n != 6 {
		t.Fatalf("activity lines = %d, want 6", n)
	}
}

func intPtr(n int) *int { return &n }

// Data rule 9, top2-s1-F3: a type is one catalog for all companies, so each write needs the access to all companies.
// A holder of `master-data:manage` with a limited list gets 403 and no row changes. An all-company holder succeeds.
func TestLeaveTypeWritesNeedCompanyAll(t *testing.T) {
	e := newTypeEnv(t)
	hr := e.allCompanies()
	limited := e.oneCompany()
	seeded, err := e.admin.Create(hr, newType(keyA, "BASE"))
	if err != nil {
		t.Fatal(err)
	}
	id := seeded.Type.ID

	snapshot := func() (items, commands int, name string, active bool) {
		items = e.count(`SELECT count(*) FROM reference_list_items WHERE kind = 'leave_type'`)
		commands = e.count(`SELECT count(*) FROM leave_commands`)
		if err := e.pool.QueryRow(context.Background(), `SELECT name, active FROM reference_list_items WHERE id = $1`, id).Scan(&name, &active); err != nil {
			t.Fatal(err)
		}
		return items, commands, name, active
	}
	items, commands, name, active := snapshot()
	activities := e.count(`SELECT count(*) FROM logging_activities`)

	newName := "Diubah"
	_, errCreate := e.admin.Create(limited, newType(keyB, "OTHER"))
	_, errPatch := e.admin.Update(limited, id, UpdateTypeInput{IdempotencyKey: keyB, Name: &newName})
	_, errOff := e.admin.Deactivate(limited, id, keyB)
	_, errOn := e.admin.Activate(limited, id, keyB)
	for _, err := range []error{errCreate, errPatch, errOff, errOn} {
		var app *httpx.AppError
		if !errors.As(err, &app) || app.Status != 403 {
			t.Fatalf("limited holder error = %v, want 403", err)
		}
	}
	items2, commands2, name2, active2 := snapshot()
	if items2 != items || commands2 != commands || name2 != name || active2 != active ||
		e.count(`SELECT count(*) FROM logging_activities`) != activities {
		t.Fatal("a refused write changed data")
	}

	if _, err := e.admin.Create(hr, newType(keyB, "OTHER")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.admin.Update(hr, id, UpdateTypeInput{IdempotencyKey: keyC, Name: &newName}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.admin.Deactivate(hr, id, keyD); err != nil {
		t.Fatal(err)
	}
	if _, err := e.admin.Activate(hr, id, keyE); err != nil {
		t.Fatal(err)
	}
}

// waitForRowLockWaits polls until n backends wait for a row lock of a leave type. It fails after a bounded wait.
func (e *typeEnv) waitForRowLockWaits(n int) {
	e.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if e.count(`SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND query ILIKE '%FOR UPDATE OF i, t%'`) >= n {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	e.t.Fatalf("fewer than %d requests waited for the type row", n)
}

// s37-F1 (S11, D03): two requests with one key pass the replay check before the first one commits. The second one finds
// the new state, retries, and reads the stored result: both answer success, one is a replay, and one activity line is
// written. The same holds for the deactivation.
func TestLeaveTypeToggleSameKeyRace(t *testing.T) {
	for _, active := range []bool{true, false} {
		name := "deactivate"
		if active {
			name = "activate"
		}
		t.Run(name, func(t *testing.T) {
			e := newTypeEnv(t)
			ctx := e.allCompanies()
			created, err := e.admin.Create(ctx, newType(keyA, "RACE"))
			if err != nil {
				t.Fatal(err)
			}
			id := created.Type.ID
			if active { // start from the other state
				if _, err := e.admin.Deactivate(ctx, id, keyB); err != nil {
					t.Fatal(err)
				}
			}
			lines := e.count(`SELECT count(*) FROM logging_activities`)

			hold, err := e.pool.Begin(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = hold.Rollback(context.Background()) }()
			if _, err := hold.Exec(context.Background(), `SELECT 1 FROM reference_list_items WHERE id = $1 FOR UPDATE`, id); err != nil {
				t.Fatal(err)
			}
			type answer struct {
				res TypeResult
				err error
			}
			answers := make(chan answer, 2)
			for range 2 {
				go func() {
					var res TypeResult
					var err error
					if active {
						res, err = e.admin.Activate(ctx, id, keyC)
					} else {
						res, err = e.admin.Deactivate(ctx, id, keyC)
					}
					answers <- answer{res, err}
				}()
			}
			e.waitForRowLockWaits(2)
			if err := hold.Commit(context.Background()); err != nil {
				t.Fatal(err)
			}
			replays := 0
			for range 2 {
				a := <-answers
				if a.err != nil {
					t.Fatalf("one of two equal requests failed: %v", a.err)
				}
				if a.res.Replayed {
					replays++
				}
			}
			if replays != 1 {
				t.Fatalf("replays = %d, want 1", replays)
			}
			if got := e.count(`SELECT count(*) FROM logging_activities`) - lines; got != 1 {
				t.Fatalf("activity lines = %d, want 1", got)
			}
		})
	}
}

// s12-F2 (D03): the page, the total of an empty page, and the numbers of the types read one snapshot. The traced pool
// shows one repeatable-read transaction for the list, and the total and the page statements run inside it.
func TestLeaveTypeListReadsOneSnapshot(t *testing.T) {
	e := newTypeEnv(t)
	pool, tr := e.tracedPool()
	admin := NewTypeAdmin(pool, e.settings, nil, func() time.Time { return e.now }, time.UTC)

	page, err := admin.List(e.allCompanies(), ListTypesInput{Page: 99, Take: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 0 {
		t.Fatalf("page 99 has %d items, want none", len(page.Items))
	}
	if n := tr.count("isolation level repeatable read"); n != 1 {
		t.Fatalf("the list began %d repeatable-read transactions, want 1", n)
	}
	tr.requireInTx(t, "FROM reference_list_items i")
}

// s3-F1 (D03): a page with types reads the numbers of those types on the connection of the page transaction, not on the pool.
// The recording settings keep the DBTX that TypeNumbersFor gets. It must be a transaction, and its backend must be the
// backend that ran the page statement.
func TestLeaveTypeListReadsTheNumbersInsideItsSnapshot(t *testing.T) {
	e := newTypeEnv(t)
	if _, err := e.admin.Create(e.allCompanies(), newType(keyA, "SNAPNUM")); err != nil {
		t.Fatal(err)
	}
	pool, tr := e.tracedPool()
	settings := &dbtxSettings{fixedSettings: e.settings}
	admin := NewTypeAdmin(pool, settings, nil, func() time.Time { return e.now }, time.UTC)

	page, err := admin.List(e.allCompanies(), ListTypesInput{Page: 1, Take: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) == 0 {
		t.Fatal("the page holds no type, so the numbers are not read")
	}
	if len(settings.batchDB) != 1 {
		t.Fatalf("TypeNumbersFor ran %d times, want 1", len(settings.batchDB))
	}
	got := settings.batchDB[0]
	if _, isPool := got.(*pgxpool.Pool); isPool {
		t.Fatal("TypeNumbersFor got the pool, want the transaction of the page")
	}
	if _, ok := got.(pgx.Tx); !ok {
		t.Fatalf("TypeNumbersFor got %T, want a pgx.Tx", got)
	}
	// The marker statement ran on that DBTX inside TypeNumbersFor. The tracer numbers each transaction from BEGIN to COMMIT,
	// so one number for the marker and the page statement means one transaction, and a pool read has number 0 (tobl-r4 s1-F1).
	tr.requireSameTx(t, numbersMarkerSQL, "FROM reference_list_items i")
	tr.requireBegin(t, numbersMarkerSQL, "repeatable read")
}

// BR12, AC15: a request keeps the copy of its type from the submit date. The reader returns a value, so a later
// change of the type does not reach a copy taken before it, and a new read sees the new attributes.
func TestLeaveTypeSnapshot_BR12(t *testing.T) {
	e := newTypeEnv(t)
	ctx := e.allCompanies()
	created, err := e.admin.Create(ctx, newType(keyA, "SNAP"))
	if err != nil {
		t.Fatal(err)
	}
	id := created.Type.ID
	e.settings.numbers = map[string]TypeNumbers{id: {MaxDaysPerRequest: 12, BackdateMaxWorkDays: 1, AttachmentFromDay: 2}}
	reader := NewTypes(e.settings)

	before, err := reader.Get(ctx, e.pool, id, e.now)
	if err != nil {
		t.Fatal(err)
	}
	if before.Deducts != timeoffports.DeductsAnnual || before.AttachmentAllowed || before.MaxDaysPerRequest != 12 {
		t.Fatalf("before = %+v", before)
	}

	deducts, rule := "COMPENSATORY", "ALWAYS"
	if _, err := e.admin.Update(ctx, id, UpdateTypeInput{IdempotencyKey: keyB, Deducts: &deducts, DocumentRule: &rule}); err != nil {
		t.Fatal(err)
	}
	// The day limit changes too, in the Settings map that the reader shares (s36-F1).
	e.settings.numbers[id] = TypeNumbers{MaxDaysPerRequest: 5, BackdateMaxWorkDays: 1, AttachmentFromDay: 2}
	// The copy taken before the change is the same, the limit of 12 days included.
	if before.Deducts != timeoffports.DeductsAnnual || before.AttachmentRequired || before.AttachmentAllowed || before.MaxDaysPerRequest != 12 {
		t.Fatalf("the snapshot changed: %+v", before)
	}
	after, err := reader.Get(ctx, e.pool, id, e.now)
	if err != nil {
		t.Fatal(err)
	}
	if after.Deducts != timeoffports.DeductsCompensatory || !after.AttachmentRequired || after.MaxDaysPerRequest != 5 {
		t.Fatalf("after = %+v, want the new deducts, the document rule, and the limit of 5 days", after)
	}

	// A deactivated type is closed to a new request and keeps its row for history (D11).
	if _, err := e.admin.Deactivate(ctx, id, keyC); err != nil {
		t.Fatal(err)
	}
	_, err = reader.Get(ctx, e.pool, id, e.now)
	if !errors.Is(err, timeoffports.ErrLeaveTypeNotFound) {
		t.Fatalf("Get of a deactivated type: err = %v, want timeoffports.ErrLeaveTypeNotFound", err)
	}
	if n := e.count(`SELECT count(*) FROM leave_types WHERE item_id = $1`, id); n != 1 {
		t.Fatalf("the attributes row is gone")
	}
}
