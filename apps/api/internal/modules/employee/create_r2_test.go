package employee_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
)

// fileNumber is a create request body with no email (placeholder), made for the import caller.
func (e *env) importBody() contract.RequestEmployeeCreate {
	in := e.body()
	in.Email = nil
	return in
}

func (e *env) createAsImport(in contract.RequestEmployeeCreate, x employee.CreateExtras) (contract.ResponseEmployee, error) {
	return e.svc.CreateAsImport(e.ctx(), in, x)
}

func (e *env) createdAsImport(in contract.RequestEmployeeCreate, x employee.CreateExtras) contract.ResponseEmployee {
	e.t.Helper()
	out, err := e.createAsImport(in, x)
	if err != nil {
		e.t.Fatalf("create as import: %v", err)
	}
	return out
}

// ---- AC88: placeholder email, no EMAIL identifier row ------------------------------------------------------------

func TestAC88_AnEmptyEmailGetsThePlaceholderAndNoEmailIdentifier(t *testing.T) {
	e := newEnv(t)
	got := e.created(e.importBody())

	want := strings.ToLower(got.EmployeeNumber) + "@no-email.invalid"
	if stored := queryString(t, e.pool, `SELECT email FROM accounts WHERE id = $1`, got.Account.Id); stored != want {
		t.Fatalf("accounts.email = %q, want %q", stored, want)
	}
	if got.Account == nil || got.Account.Email != nil {
		t.Fatalf("account summary = %+v, want no email for a placeholder", got.Account)
	}
	detail, err := e.svc.Get(e.ctx(), got.Id)
	if err != nil || detail.Account == nil || detail.Account.Email != nil {
		t.Fatalf("detail account = %+v (err %v), want no email", detail.Account, err)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM login_identifiers WHERE account_id = $1 AND kind = 'EMAIL'`, got.Account.Id); n != 0 {
		t.Fatalf("EMAIL identifier rows = %d, want 0", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM login_identifiers WHERE account_id = $1 AND kind = 'EMPLOYEE_NUMBER' AND identifier = $2`,
		got.Account.Id, strings.ToLower(got.EmployeeNumber)); n != 1 {
		t.Fatalf("EMPLOYEE_NUMBER identifier rows = %d, want 1", n)
	}
}

func TestAC88_ARealEmailKeepsItsIdentifierAndShowsInTheDetail(t *testing.T) {
	e := newEnv(t)
	in := e.body()
	got := e.created(in)
	if got.Account == nil || got.Account.Email == nil || *got.Account.Email != strings.ToLower(string(*in.Email)) {
		t.Fatalf("account summary = %+v, want the real email", got.Account)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM login_identifiers WHERE account_id = $1 AND kind = 'EMAIL'`, got.Account.Id); n != 1 {
		t.Fatalf("EMAIL identifier rows = %d, want 1", n)
	}
}

// AB30: every email field that a person types refuses the reserved domain.
func TestAB30_TheReservedEmailDomainIsRefusedInEveryEmailField(t *testing.T) {
	e := newEnv(t)
	before := e.rows()

	in := e.body()
	in.Email = emailOf("x@no-email.invalid")
	app := wantAppError(t, errOf(e.create(in)), http.StatusUnprocessableEntity, "")
	if paths := issuePaths(app); len(paths) != 1 || paths[0] != "email" {
		t.Fatalf("issue paths = %v, want [email]", paths)
	}

	in = e.body()
	in.Email = emailOf("X@No-Email.Invalid")
	wantCode(t, errOf(e.create(in)), http.StatusUnprocessableEntity, "")

	in = e.body()
	in.PersonalEmail = emailOf("y@no-email.invalid")
	app = wantAppError(t, errOf(e.create(in)), http.StatusUnprocessableEntity, "")
	if paths := issuePaths(app); len(paths) != 1 || paths[0] != "personal_email" {
		t.Fatalf("issue paths = %v, want [personal_email]", paths)
	}
	e.wantNothingSaved(before)
}

func errOf(_ contract.ResponseEmployee, err error) error { return err }

// The form config no longer marks the email as required (BR43).
func TestFormConfigHoldsNoEmailMark(t *testing.T) {
	e := newEnv(t)
	cfg, err := e.svc.FormConfig(e.ctx())
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range cfg.RequiredFields {
		if field == "email" {
			t.Fatalf("required_fields = %v, want no email", cfg.RequiredFields)
		}
	}
}

// ---- AC85: the file number ---------------------------------------------------------------------------------------

func TestAC85_AFileNumberIsTrimmedUpperCasedAndTheCounterDoesNotMove(t *testing.T) {
	e := newEnv(t)
	e.setCounter(e.companyMDL, 7)

	got := e.createdAsImport(e.importBody(), employee.CreateExtras{Number: " abc-77 "})
	if got.EmployeeNumber != "ABC-77" {
		t.Fatalf("number = %q, want ABC-77", got.EmployeeNumber)
	}
	if c := e.counter(e.companyMDL); c != 7 {
		t.Fatalf("counter = %d, want 7 (a file number takes no value)", c)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM login_identifiers WHERE kind = 'EMPLOYEE_NUMBER' AND identifier = 'abc-77'`); n != 1 {
		t.Fatalf("number identifier rows = %d, want 1", n)
	}
	if stored := queryString(t, e.pool, `SELECT email FROM accounts WHERE id = $1`, got.Account.Id); stored != "abc-77@no-email.invalid" {
		t.Fatalf("placeholder = %q", stored)
	}
	// An empty number still comes from the counter.
	next := e.createdAsImport(e.importBody(), employee.CreateExtras{})
	if next.EmployeeNumber != "MDL202612220008" {
		t.Fatalf("generated number = %q, want MDL202612220008", next.EmployeeNumber)
	}
}

func TestAC85_ABadFileNumberAnswers422AndSavesNothing(t *testing.T) {
	e := newEnv(t)
	before := e.rows()
	for _, bad := range []string{"-5", "A B", "A@B", strings.Repeat("A", 41), ".X"} {
		_, err := e.createAsImport(e.importBody(), employee.CreateExtras{Number: bad})
		app := wantAppError(t, err, http.StatusUnprocessableEntity, "")
		if paths := issuePaths(app); len(paths) != 1 || paths[0] != "employee_number" {
			t.Fatalf("%q: issue paths = %v, want [employee_number]", bad, paths)
		}
	}
	e.wantNothingSaved(before)
	if c := e.counter(e.companyMDL); c != -1 {
		t.Fatalf("counter = %d, want no row", c)
	}
}

// ---- AC86 and AB25: the generated shape is refused, the generator skips -------------------------------------------

func TestAC86_ANumberWithTheShapeOfAGeneratedNumberIsRefused(t *testing.T) {
	e := newEnv(t)
	for _, number := range []string{"MDL202612220042", "mdl202612220042", "FLB20261222000000001"} {
		_, err := e.createAsImport(e.importBody(), employee.CreateExtras{Number: number})
		app := wantAppError(t, err, http.StatusUnprocessableEntity, "")
		if !strings.Contains(app.Message, "Format nomor dipakai untuk nomor otomatis") && !strings.Contains(fmt.Sprint(app.Details), "Format nomor dipakai untuk nomor otomatis") {
			t.Fatalf("%q: error = %+v, want the generated-shape message", number, app)
		}
	}
	// An inactive company counts too.
	old := e.company("OLD")
	mustExec(t, e.pool, `UPDATE companies SET active = false WHERE id = $1`, old)
	_, err := e.createAsImport(e.importBody(), employee.CreateExtras{Number: "OLD202612220001"})
	wantCode(t, err, http.StatusUnprocessableEntity, "")
}

func TestAC86_ARealDateIsRequiredAndAnUnknownCodeIsAccepted(t *testing.T) {
	e := newEnv(t)
	for _, number := range []string{"MDL202613450042", "ZZZ202612220042", "MDL20261222"} {
		if got := e.createdAsImport(e.importBody(), employee.CreateExtras{Number: number}); got.EmployeeNumber != number {
			t.Fatalf("number = %q, want %q", got.EmployeeNumber, number)
		}
	}
}

func TestAC86_TheGeneratorSkipsANumberThatExists(t *testing.T) {
	e := newEnv(t)
	typ := e.item("location_type", "TEST_LT", true)
	e.createdAsImport(e.importBody(), employee.CreateExtras{Number: "ZZZ202612220001"})
	zzz := e.company("ZZZ")
	loc := e.location(zzz, "LZZZ", typ)

	in := e.importBody()
	in.CompanyId, in.LocationId = zzz, loc
	got := e.createdAsImport(in, employee.CreateExtras{})
	if got.EmployeeNumber != "ZZZ202612220002" {
		t.Fatalf("number = %q, want ZZZ202612220002 (sequence 1 is taken)", got.EmployeeNumber)
	}
	if c := e.counter(zzz); c != 2 {
		t.Fatalf("counter = %d, want 2", c)
	}
}

func TestAC86_TenSkipsAnswer422NumberExhaustedAndTheCounterGoesBack(t *testing.T) {
	e := newEnv(t)
	typ := e.item("location_type", "TEST_LT", true)
	for i := 1; i <= 10; i++ {
		e.createdAsImport(e.importBody(), employee.CreateExtras{Number: fmt.Sprintf("ZZZ2026122200%02d", i)})
	}
	zzz := e.company("ZZZ")
	loc := e.location(zzz, "LZZZ", typ)
	before := e.rows()

	in := e.importBody()
	in.CompanyId, in.LocationId = zzz, loc
	_, err := e.createAsImport(in, employee.CreateExtras{})
	wantCode(t, err, http.StatusUnprocessableEntity, "EMPLOYEE_NUMBER_EXHAUSTED")
	e.wantNothingSaved(before)
	if c := e.counter(zzz); c != -1 {
		t.Fatalf("counter = %d, want no row after the rollback", c)
	}
}

func TestHasGeneratedShape(t *testing.T) {
	codes := []string{"MDL", "FLB"}
	for number, want := range map[string]bool{
		"MDL202612220001":       true,
		"MDL20261222123456789":  true, // 8 date digits and 9 sequence digits
		"MDL2026122212345678":   true,
		"MDL202612221234567890": false, // 10 sequence digits
		"MDL20261222":           false, // no sequence digit
		"MDL202613450042":       false, // month 13
		"MDL202612220001X":      false,
		"ZZZ202612220001":       false,
		"ABC-77":                false,
	} {
		if got := employee.HasGeneratedShape(number, codes); got != want {
			t.Fatalf("HasGeneratedShape(%q) = %v, want %v", number, got, want)
		}
	}
}

// ---- L381: a second create races the same file number -------------------------------------------------------------

func TestTwoCreatesOfTheSameFileNumberMakeOneEmployeeAndOne409(t *testing.T) {
	e := newEnv(t)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	bodies := []contract.RequestEmployeeCreate{e.importBody(), e.importBody()}
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.createAsImport(bodies[i], employee.CreateExtras{Number: "RACE-1"})
		}()
	}
	wg.Wait()

	ok, taken := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		default:
			wantCode(t, err, http.StatusConflict, "NUMBER_TAKEN")
			taken++
		}
	}
	if ok != 1 || taken != 1 {
		t.Fatalf("results = %v, want one success and one 409 NUMBER_TAKEN", errs)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees WHERE employee_number = 'RACE-1'`); n != 1 {
		t.Fatalf("employees = %d, want 1", n)
	}
}

// ---- AC95: a resign row ------------------------------------------------------------------------------------------

func TestAC95_AResignRowIsInactiveWithHistoryAnAssignmentEndAndASuspendedAccount(t *testing.T) {
	e := newEnv(t)
	in := e.importBody()
	in.JoinDate = date("2020-01-01")
	in.BirthDate, in.Phone, in.PersonalEmail = nil, nil, nil // the Settings list is not needed for a resign row (BR46)
	resign := time.Date(2024, 6, 30, 0, 0, 0, 0, time.UTC)

	got := e.createdAsImport(in, employee.CreateExtras{ResignDate: employee.ResignOn(resign)})

	if got.Status != contract.EmployeeStatus("INACTIVE") || got.ResignDate == nil || got.ResignDate.Format(time.DateOnly) != "2024-06-30" {
		t.Fatalf("employee = status %s, resign %v; want INACTIVE and 2024-06-30", got.Status, got.ResignDate)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_status_history h JOIN reference_list_items r ON r.id = h.reason_id
		WHERE h.employee_id = $1 AND h.from_status = 'DRAFT' AND h.to_status = 'INACTIVE' AND r.code = 'EMPLOYEE_CREATED'`, got.Id); n != 1 {
		t.Fatalf("DRAFT to INACTIVE history rows = %d, want 1", n)
	}
	if got.PrimaryAssignment == nil || got.PrimaryAssignment.EndDate == nil || got.PrimaryAssignment.EndDate.Format(time.DateOnly) != "2024-06-30" {
		t.Fatalf("primary assignment = %+v, want an end date of 2024-06-30", got.PrimaryAssignment)
	}
	if got.Account == nil || got.Account.Status != contract.Status("SUSPENDED") {
		t.Fatalf("account = %+v, want SUSPENDED", got.Account)
	}
	if flag := queryString(t, e.pool, `SELECT must_change_password::text FROM accounts WHERE id = $1`, got.Account.Id); flag != "true" {
		t.Fatalf("must_change_password = %s, want true", flag)
	}
	if since := queryString(t, e.pool, `SELECT COALESCE(default_password_since::text, 'none') FROM accounts WHERE id = $1`, got.Account.Id); since != "none" {
		t.Fatalf("default_password_since = %s, want none (no period for a resign row)", since)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE account_id = $1`, got.Account.Id); n != 0 {
		t.Fatalf("sessions = %d, want 0", n)
	}
}

func TestAC95_AResignDateBeforeTheJoinDateAnswers422(t *testing.T) {
	e := newEnv(t)
	before := e.rows()
	in := e.importBody()
	in.JoinDate = date("2020-01-01")
	_, err := e.createAsImport(in, employee.CreateExtras{ResignDate: employee.ResignOn(time.Date(2019, 12, 31, 0, 0, 0, 0, time.UTC))})
	app := wantAppError(t, err, http.StatusUnprocessableEntity, "")
	if paths := issuePaths(app); len(paths) != 1 || paths[0] != "resign_date" {
		t.Fatalf("issue paths = %v, want [resign_date]", paths)
	}
	e.wantNothingSaved(before)
}

// ---- AC101 and AC90: the personal columns and the masked NIK -------------------------------------------------------

func TestAC101_ThePersonalColumnsAreStoredAndTheDetailMasksTheNIK(t *testing.T) {
	e := newEnv(t)
	in := e.importBody()
	place, religion, marital, blood := "Jakarta Barat", contract.Religion("HINDU"), contract.MaritalStatus("MARRIED"), contract.BloodType("AB")
	in.BirthPlace, in.Religion, in.MaritalStatus, in.BloodType = &place, &religion, &marital, &blood
	got := e.createdAsImport(in, employee.CreateExtras{
		NIK: "3201010101010001", AddressIDCard: "Jl. KTP 1", AddressResidential: "Jl. Rumah 2",
		Grade: "G3", EmployeeClass: "A", JobLevel: "Staff",
	})

	if got.BirthPlace == nil || *got.BirthPlace != place || got.Religion == nil || *got.Religion != religion ||
		got.MaritalStatus == nil || *got.MaritalStatus != marital || got.BloodType == nil || *got.BloodType != blood ||
		got.Grade == nil || *got.Grade != "G3" || got.EmployeeClass == nil || *got.EmployeeClass != "A" || got.JobLevel == nil || *got.JobLevel != "Staff" {
		t.Fatalf("personal fields = %+v", got)
	}
	if got.NikMasked == nil || *got.NikMasked != "************0001" {
		t.Fatalf("nik_masked = %v, want ************0001", got.NikMasked)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"3201010101010001", "Jl. KTP 1", "Jl. Rumah 2", "address"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("the response holds %q: %s", leak, raw)
		}
	}
	if stored := queryString(t, e.pool, `SELECT nik FROM employees WHERE id = $1`, got.Id); stored != "3201010101010001" {
		t.Fatalf("stored nik = %q", stored)
	}
}

// AC90 read part, AB28: the list never holds the NIK or an address.
func TestAC90_TheListHoldsNoNIKAndNoAddress(t *testing.T) {
	h := newHTTPEnv(t)
	got := h.createdAsImport(h.importBody(), employee.CreateExtras{NIK: "3201010101010001", AddressIDCard: "Jl. KTP 1", AddressResidential: "Jl. Rumah 2"})

	token := h.readerToken()
	rec := h.do(http.MethodGet, createPath, token, nil)
	wantStatus(t, rec, http.StatusOK)
	body := rec.Body.String()
	if !strings.Contains(body, got.Id) {
		t.Fatalf("the list lacks the new employee: %s", body)
	}
	for _, leak := range []string{"nik", "3201010101010001", "Jl. KTP 1", "Jl. Rumah 2", "address"} {
		if strings.Contains(strings.ToLower(body), strings.ToLower(leak)) {
			t.Fatalf("the list holds %q: %s", leak, body)
		}
	}
	detail := h.do(http.MethodGet, createPath+"/"+got.Id, token, nil)
	wantStatus(t, detail, http.StatusOK)
	if strings.Contains(detail.Body.String(), "3201010101010001") || strings.Contains(detail.Body.String(), "Jl. KTP 1") {
		t.Fatalf("the detail holds a full sensitive value: %s", detail.Body.String())
	}
	if !strings.Contains(detail.Body.String(), "************0001") {
		t.Fatalf("the detail lacks nik_masked: %s", detail.Body.String())
	}
}
