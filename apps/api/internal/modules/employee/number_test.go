package employee_test

import (
	"net/http"
	"sort"
	"sync"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// ---- E-AC4: the format and the per-company sequence ---------------------------------------------------------------

func TestE_AC4_TheNumberIsTheCompanyCodeTheJoinDateAndTheNextSequenceOfTheCompany(t *testing.T) {
	e := newEnv(t)
	e.setCounter(e.companyMDL, 41)

	mdl := e.created(e.body())

	if mdl.EmployeeNumber != "MDL202612220042" {
		t.Fatalf("MDL number = %s, want MDL202612220042", mdl.EmployeeNumber)
	}

	flb := e.body()
	flb.CompanyId, flb.LocationId = e.companyFLB, e.locFLB
	got := e.created(flb)
	if got.EmployeeNumber != "FLB202612220001" {
		t.Fatalf("FLB number = %s, want FLB202612220001", got.EmployeeNumber)
	}
	if c := e.counter(e.companyMDL); c != 42 {
		t.Fatalf("MDL counter = %d, want 42 (the FLB create does not move it)", c)
	}
}

func TestE_AC4_TheDateInTheNumberIsTheJoinDateNotToday(t *testing.T) {
	e := newEnv(t)
	in := e.body()
	in.JoinDate = date("2027-02-01")

	out := e.created(in)

	if out.EmployeeNumber != "MDL202702010001" {
		t.Fatalf("number = %s, want MDL202702010001", out.EmployeeNumber)
	}
}

// ---- E-AC5: two parallel creates in one company -------------------------------------------------------------------

func TestE_AC5_TwoParallelCreatesInOneCompanyGetTwoConsecutiveNumbers(t *testing.T) {
	e := newEnv(t)
	bodies := []contract.RequestEmployeeCreate{e.body(), e.body(), e.body()}
	numbers := make([]string, len(bodies))
	errs := make([]error, len(bodies))

	var wg sync.WaitGroup
	for i := range bodies {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := e.create(bodies[i])
			numbers[i], errs[i] = out.EmployeeNumber, err
		}()
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}
	sort.Strings(numbers)
	want := []string{"MDL202612220001", "MDL202612220002", "MDL202612220003"}
	for i := range want {
		if numbers[i] != want[i] {
			t.Fatalf("numbers = %v, want %v (different and consecutive)", numbers, want)
		}
	}
	if n := queryInt(t, e.pool, `SELECT count(DISTINCT employee_number)::int FROM employees`); n != 3 {
		t.Fatalf("%d distinct numbers stored, want 3", n)
	}
}

// ---- E-AC44: the sequence passes the width -----------------------------------------------------------------------

func TestE_AC44_ASequencePastTheWidthAnswers422SavesNothingAndKeepsTheCounter(t *testing.T) {
	e := newEnv(t)
	e.setCounter(e.companyMDL, 9999)
	before := e.rows()

	_, err := e.create(e.body())

	wantCode(t, err, http.StatusUnprocessableEntity, "EMPLOYEE_NUMBER_EXHAUSTED")
	e.wantNothingSaved(before)
	if c := e.counter(e.companyMDL); c != 9999 {
		t.Fatalf("counter = %d, want 9999 (the rollback keeps it)", c)
	}

	// HR widens the width in Settings: the next create gets 10000.
	e.setSetting("employee.number.format", `{"width":5}`)
	out := e.created(e.body())
	if out.EmployeeNumber != "MDL2026122210000" {
		t.Fatalf("number = %s, want MDL2026122210000 (sequence 10000)", out.EmployeeNumber)
	}
}

func TestE_AC44_TheWidthComesFromSettingsSoANarrowWidthExhaustsEarlier(t *testing.T) {
	e := newEnv(t)
	e.setSetting("employee.number.format", `{"width":2}`)
	e.setCounter(e.companyMDL, 98)

	if out := e.created(e.body()); out.EmployeeNumber != "MDL2026122299" {
		t.Fatalf("number = %s, want MDL2026122299 (width 2)", out.EmployeeNumber)
	}
	_, err := e.create(e.body())
	wantCode(t, err, http.StatusUnprocessableEntity, "EMPLOYEE_NUMBER_EXHAUSTED")
}

// ---- E-AC45: a company code change keeps the old number ----------------------------------------------------------

func TestE_AC45_ACompanyCodeChangeLeavesTheOldNumberAndNewNumbersUseTheNewCode(t *testing.T) {
	e := newEnv(t)
	e.setCounter(e.companyMDL, 41)
	old := e.created(e.body())
	if old.EmployeeNumber != "MDL202612220042" {
		t.Fatalf("number = %s, want MDL202612220042", old.EmployeeNumber)
	}

	mustExec(t, e.pool, `UPDATE companies SET code = 'MDX' WHERE id = $1`, e.companyMDL)

	if got := queryString(t, e.pool, `SELECT employee_number FROM employees WHERE id = $1`, old.Id); got != "MDL202612220042" {
		t.Fatalf("stored number = %s, want MDL202612220042", got)
	}
	fresh := e.created(e.body())
	if fresh.EmployeeNumber != "MDX202612220043" {
		t.Fatalf("new number = %s, want MDX202612220043 (the counter of the company goes on)", fresh.EmployeeNumber)
	}
}

// ---- E-AC3: no key of the request sets the number or the id -------------------------------------------------------

func TestE_AC3_TheCreateRequestSchemaRefusesTheNumberAndTheId(t *testing.T) {
	doc, err := contract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	ref := doc.Components.Schemas["RequestEmployeeCreate"]
	if ref == nil || ref.Value == nil {
		t.Fatal("the spec has no RequestEmployeeCreate schema")
	}
	valid := map[string]any{
		"company_id": e0, "division_id": e0, "position_id": e0, "location_id": e0, "employee_type_id": e0,
		"work_arrangement_id": e0, "email": "a@test.local", "full_name": "A", "join_date": "2026-12-22",
		"idempotency_key": e0,
	}
	if err := ref.Value.VisitJSON(valid); err != nil {
		t.Fatalf("the base body is refused: %v", err)
	}
	for _, key := range []string{"employee_number", "id", "nik", "bank_account"} {
		body := map[string]any{}
		for k, v := range valid {
			body[k] = v
		}
		body[key] = "X"
		if err := ref.Value.VisitJSON(body); err == nil {
			t.Fatalf("a body with %q is accepted, want a refusal (E-AC3, AC32)", key)
		}
	}
}

// e0 is a GUID in the 8-4-4-4-12 form.
const e0 = "11111111-1111-4111-8111-111111111111"
