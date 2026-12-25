package employee_test

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
)

// Tests of the name tidy-up on the employee write paths (employee README BR70 to BR79). They run on the real test
// database. The catalog sync gives the global version of `name_tidy.rules` its first value: the fixed words
// bin, binti, van, de, al and the short-capitals limit 3.

const nameTidyKey = "name_tidy.rules"

// removeNameTidyRules deletes every version of the parameter, so the loader has no value (BR79). The next newEnv
// writes the seed versions again.
func (e *env) removeNameTidyRules() {
	e.t.Helper()
	mustExec(e.t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, nameTidyKey)
}

func strPtr(s string) *string { return &s }

func TestAC153_TheCreateTidiesEachNameFieldBeforeItStores(t *testing.T) {
	e := newEnv(t)
	in := e.body()
	in.FullName = "  BUDI   santoso  "
	in.PreferredName = strPtr(" bUD  ")
	in.BirthPlace = strPtr("jAKARTA   sELATAN")

	out := e.created(in)

	if out.FullName != "Budi Santoso" || out.PreferredName == nil || *out.PreferredName != "Bud" {
		t.Fatalf("reply names = %q and %v, want Budi Santoso and Bud", out.FullName, out.PreferredName)
	}
	if got := queryString(t, e.pool, `SELECT full_name || '|' || preferred_name || '|' || birth_place FROM employees WHERE id = $1`, out.Id); got != "Budi Santoso|Bud|Jakarta Selatan" {
		t.Fatalf("stored employee names = %q, want Budi Santoso|Bud|Jakarta Selatan", got)
	}
	// BR76: the profile names come from the split of the tidy full name.
	if got := queryString(t, e.pool, `SELECT first_name || '|' || last_name FROM users WHERE account_id = $1`, out.Account.Id); got != "Budi|Santoso" {
		t.Fatalf("stored profile names = %q, want Budi|Santoso", got)
	}
}

func TestAC161_ACreateWithAnEmptyNameAfterTheTidyAnswers422(t *testing.T) {
	e := newEnv(t)
	in := e.body()
	in.FullName = " \u00a0 \u2003 "
	before := e.rows()

	_, err := e.create(in)

	wantCode(t, err, http.StatusUnprocessableEntity, "")
	e.wantNothingSaved(before)
}

func TestAC161_APreferredNameThatTidiesToNothingIsStoredAsNullOnCreate(t *testing.T) {
	e := newEnv(t)
	in := e.body()
	in.PreferredName = strPtr(" \u00a0 \u2003 ")

	out := e.created(in)

	if out.PreferredName != nil {
		t.Fatalf("reply preferred name = %q, want null", *out.PreferredName)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees WHERE id = $1 AND preferred_name IS NULL`, out.Id); n != 1 {
		t.Fatalf("%d rows with a null preferred name, want 1 (an empty string must not be stored)", n)
	}
}

func TestAC161_APreferredNameThatTidiesToNothingIsStoredAsNullOnEdit(t *testing.T) {
	h := newHTTPEnv(t)
	created := h.created(h.body())
	mustExec(t, h.pool, `UPDATE employees SET preferred_name = 'Bud' WHERE id = $1`, created.Id)

	wantStatus(t, h.patch(h.managerToken(), created.Id, `{"preferred_name":" \u00a0 \u2003 "}`), http.StatusOK)

	if n := queryInt(t, h.pool, `SELECT count(*)::int FROM employees WHERE id = $1 AND preferred_name IS NULL`, created.Id); n != 1 {
		t.Fatalf("%d rows with a null preferred name, want 1 (an empty string must not be stored)", n)
	}
}

func TestAC160_AOneWordFullNameGivesAFirstNameAndNoLastName(t *testing.T) {
	e := newEnv(t)
	in := e.body()
	in.FullName = "KUJANG"

	out := e.created(in)

	if out.FullName != "Kujang" {
		t.Fatalf("reply full name = %q, want Kujang", out.FullName)
	}
	if got := queryString(t, e.pool, `SELECT full_name FROM employees WHERE id = $1`, out.Id); got != "Kujang" {
		t.Fatalf("stored full name = %q, want Kujang", got)
	}
	if got := queryString(t, e.pool, `SELECT first_name || '|' || COALESCE(last_name, '') FROM users WHERE account_id = $1`, out.Account.Id); got != "Kujang|" {
		t.Fatalf("stored profile names = %q, want Kujang| (no last name)", got)
	}
}

func TestAC177_TheCreateKeepsTheTidyNameOfASecondSave(t *testing.T) {
	e := newEnv(t)
	// The first save types the name in capitals with a double space. A create that stores the raw text fails here.
	typed := e.body()
	typed.FullName = "BUDI  SANTOSO"
	first := e.created(typed)
	stored := queryString(t, e.pool, `SELECT full_name FROM employees WHERE id = $1`, first.Id)
	if stored != "Budi Santoso" {
		t.Fatalf("stored name after the first save = %q, want Budi Santoso", stored)
	}

	// The second save sends the stored value as typed: the tidy keeps it.
	second := e.body()
	second.FullName = stored
	again := e.created(second)
	if got := queryString(t, e.pool, `SELECT full_name FROM employees WHERE id = $1`, again.Id); got != stored {
		t.Fatalf("stored name after the second save = %q, want %q (the tidy is idempotent)", got, stored)
	}
}

func TestAC157_AC158_TheEditTidiesOnlyTheNameFieldsThatTheRequestSends(t *testing.T) {
	h := newHTTPEnv(t)
	created := h.created(h.body())
	// Store a name that the tidy would change, directly: the edit of another field must not read or rewrite it.
	mustExec(t, h.pool, `UPDATE employees SET full_name = 'SITI  AMINAH', birth_place = 'BANDUNG' WHERE id = $1`, created.Id)

	rec := h.patch(h.managerToken(), created.Id, `{"phone":"08111111111"}`)
	wantStatus(t, rec, http.StatusOK)
	if got := queryString(t, h.pool, `SELECT full_name || '|' || birth_place FROM employees WHERE id = $1`, created.Id); got != "SITI  AMINAH|BANDUNG" {
		t.Fatalf("stored names = %q after a PATCH of phone, want them unchanged", got)
	}

	// A PATCH of full_name alone tidies full_name and leaves birth_place as stored: the edit tidies only what it sends.
	rec = h.patch(h.managerToken(), created.Id, `{"full_name":"  SITI   aminah "}`)
	wantStatus(t, rec, http.StatusOK)
	if got := queryString(t, h.pool, `SELECT full_name || '|' || birth_place FROM employees WHERE id = $1`, created.Id); got != "Siti Aminah|BANDUNG" {
		t.Fatalf("stored names = %q after a PATCH of full_name, want Siti Aminah|BANDUNG", got)
	}

	rec = h.patch(h.managerToken(), created.Id, `{"full_name":"  SITI   aminah ","preferred_name":"sITI","birth_place":"bANDUNG  kota"}`)
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseEmployee
	strictData(t, rec, &out)
	if out.FullName != "Siti Aminah" || out.PreferredName == nil || *out.PreferredName != "Siti" {
		t.Fatalf("reply names = %q and %v, want Siti Aminah and Siti", out.FullName, out.PreferredName)
	}
	if got := queryString(t, h.pool, `SELECT full_name || '|' || preferred_name || '|' || birth_place FROM employees WHERE id = $1`, created.Id); got != "Siti Aminah|Siti|Bandung Kota" {
		t.Fatalf("stored names = %q, want Siti Aminah|Siti|Bandung Kota", got)
	}
	// BR76: the profile follows the tidy full name.
	if got := queryString(t, h.pool, `SELECT first_name || '|' || last_name FROM users WHERE account_id = $1`, created.Account.Id); got != "Siti|Aminah" {
		t.Fatalf("stored profile names = %q, want Siti|Aminah", got)
	}
}

func TestAC177_TheEditOfAStoredTidyNameChangesNoColumn(t *testing.T) {
	h := newHTTPEnv(t)
	created := h.created(h.body())
	query := `SELECT full_name || '|' || preferred_name FROM employees WHERE id = $1`

	// The first save: AL stays (a short capital word in a cell with proper case), Bin gets its listed spelling.
	wantStatus(t, h.patch(h.managerToken(), created.Id, `{"full_name":"Ahmad AL Faruq","preferred_name":"Bin ANI"}`), http.StatusOK)
	if got := queryString(t, h.pool, query, created.Id); got != "Ahmad AL Faruq|bin Ani" {
		t.Fatalf("columns after the first save = %q, want Ahmad AL Faruq|bin Ani", got)
	}

	// The second save sends the stored values as they are: no column changes.
	wantStatus(t, h.patch(h.managerToken(), created.Id, `{"full_name":"Ahmad AL Faruq","preferred_name":"bin Ani"}`), http.StatusOK)
	if got := queryString(t, h.pool, query, created.Id); got != "Ahmad AL Faruq|bin Ani" {
		t.Fatalf("columns after the second save = %q, want Ahmad AL Faruq|bin Ani", got)
	}
}

func TestAC168_AMissingRulesValueAnswers500AndSavesNothing(t *testing.T) {
	h := newHTTPEnv(t)
	in := h.body()
	in.FullName = "RAHASIA   Nama"
	h.removeNameTidyRules()
	before := h.rows()

	rec := h.do(http.MethodPost, createPath, h.managerToken(), payload(t, in))

	wantError(t, rec, http.StatusInternalServerError, "")
	h.wantNothingSaved(before)
	for _, leak := range []string{"RAHASIA", "Rahasia"} {
		if strings.Contains(rec.Body.String(), leak) || strings.Contains(h.logs.String(), leak) {
			t.Fatalf("the reply or the log holds the name %q", leak)
		}
	}
}

func TestAC178_AnEditThatSendsNoNameFieldReadsNoRulesAndANameFieldNeedsThem(t *testing.T) {
	h := newHTTPEnv(t)
	created := h.created(h.body())
	h.removeNameTidyRules()

	wantStatus(t, h.patch(h.managerToken(), created.Id, `{"phone":"08122222222"}`), http.StatusOK)
	if got := queryString(t, h.pool, `SELECT phone FROM employees WHERE id = $1`, created.Id); got != "08122222222" {
		t.Fatalf("phone = %q after the PATCH of phone, want 08122222222", got)
	}

	// One PATCH with a name field and another field: the rules read fails first, so no field is saved (BR79).
	wantError(t, h.patch(h.managerToken(), created.Id, `{"phone":"08133333333","full_name":"Nama Baru"}`), http.StatusInternalServerError, "")
	if got := queryString(t, h.pool, `SELECT full_name || '|' || phone FROM employees WHERE id = $1`, created.Id); got != created.FullName+"|08122222222" {
		t.Fatalf("stored name and phone = %q after the 500, want %q (nothing of the PATCH is saved)", got, created.FullName+"|08122222222")
	}
}

func TestAB42_TheLengthCheckRunsOnTheRawText(t *testing.T) {
	h := newHTTPEnv(t)
	// 201 characters, one over the limit; the tidy result "Ab Cd" is short, but the raw request still breaks the limit of 200.
	tooLong := "ab" + strings.Repeat(" ", 197) + "cd"
	in := h.body()
	in.FullName = tooLong
	before := h.rows()
	wantError(t, h.do(http.MethodPost, createPath, h.managerToken(), payload(t, in)), http.StatusUnprocessableEntity, "")
	h.wantNothingSaved(before)

	// The same name with the spaces cut to exactly 200 characters is the positive control.
	in.FullName = "ab" + strings.Repeat(" ", 196) + "cd"
	in.IdempotencyKey = h.newKey()
	wantStatus(t, h.do(http.MethodPost, createPath, h.managerToken(), payload(t, in)), http.StatusCreated)
	if got := queryString(t, h.pool, `SELECT full_name FROM employees ORDER BY created_at DESC LIMIT 1`); got != "Ab Cd" {
		t.Fatalf("stored name = %q, want Ab Cd", got)
	}
}

// AB42 (ntqa-r1-s0-F6): preferred_name has the limit 100. The raw text of 101 characters answers 422 on the route although
// the tidy result "Ab Cd" is short; 100 characters answer 201 and store the tidy result.
func TestAB42_TheRouteRefusesARawPreferredNameOf101CharactersAndAcceptsOneOf100(t *testing.T) {
	h := newHTTPEnv(t)
	in := h.body()
	in.PreferredName = strPtr("ab" + strings.Repeat(" ", 97) + "cd")
	before := h.rows()

	wantError(t, h.do(http.MethodPost, createPath, h.managerToken(), payload(t, in)), http.StatusUnprocessableEntity, "")

	h.wantNothingSaved(before)
	in.PreferredName = strPtr("ab" + strings.Repeat(" ", 96) + "cd")
	in.IdempotencyKey = h.newKey()
	wantStatus(t, h.do(http.MethodPost, createPath, h.managerToken(), payload(t, in)), http.StatusCreated)
	if got := queryString(t, h.pool, `SELECT preferred_name FROM employees ORDER BY created_at DESC LIMIT 1`); got != "Ab Cd" {
		t.Fatalf("stored preferred name = %q, want Ab Cd", got)
	}
}

// AC158 (ntqa-r1-s0-F7): a PATCH with the two name fields and no other field tidies both and stores the profile split.
func TestAC158_APatchOfOnlyFullNameAndPreferredNameTidiesBothAndSplitsTheProfile(t *testing.T) {
	h := newHTTPEnv(t)
	created := h.created(h.body())

	rec := h.patch(h.managerToken(), created.Id, `{"full_name":"BUDI SANTOSO","preferred_name":"BUDI"}`)

	wantStatus(t, rec, http.StatusOK)
	if got := queryString(t, h.pool, `SELECT full_name || '|' || preferred_name FROM employees WHERE id = $1`, created.Id); got != "Budi Santoso|Budi" {
		t.Fatalf("stored names = %q, want Budi Santoso|Budi", got)
	}
	if got := queryString(t, h.pool, `SELECT first_name || '|' || last_name FROM users WHERE account_id = $1`, created.Account.Id); got != "Budi|Santoso" {
		t.Fatalf("stored profile names = %q, want Budi|Santoso", got)
	}
}

// AC153, S11 (ntqa-r1-s0-F9): over HTTP the first create with a key answers 201, and a second create with the same key
// and another raw spelling of the same tidy name answers 409 IDEMPOTENCY_KEY_REUSED.
func TestS11_TheRouteAnswers201ThenConflict409ForTwoSpellingsWithOneKey(t *testing.T) {
	h := newHTTPEnv(t)
	first := h.body()
	first.FullName = "BUDI  SANTOSO"

	wantStatus(t, h.do(http.MethodPost, createPath, h.managerToken(), payload(t, first)), http.StatusCreated)
	before := h.rows()
	second := first
	second.FullName = "budi santoso"

	wantError(t, h.do(http.MethodPost, createPath, h.managerToken(), payload(t, second)), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
	h.wantNothingSaved(before)
}

func TestS11_TwoSpellingsOfOneTidyNameWithOneKeyAnswer201Then409(t *testing.T) {
	e := newEnv(t)
	first := e.body()
	first.FullName = "BUDI  SANTOSO"
	created := e.created(first)
	before := e.rows()

	second := first
	second.FullName = "budi santoso" // the same tidy name, another raw spelling
	_, err := e.create(second)
	wantCode(t, err, http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
	e.wantNothingSaved(before)

	// The identical raw request replays the first answer.
	replay, err := e.create(first)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if !reflect.DeepEqual(created, replay) {
		t.Fatalf("replay = %+v, want the first answer %+v", replay, created)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees WHERE full_name = 'Budi Santoso'`); n != 1 {
		t.Fatalf("%d employees named Budi Santoso, want 1", n)
	}
}

// S11, AC13: a replay of a finished create returns the first answer even when the rules value is gone by then. A new
// key with the same body still answers 500 (BR79), so the rules read keeps its failure for a new create.
func TestS11_AReplayOfAFinishedCreateAnswersFirstEvenWhenTheRulesAreGone(t *testing.T) {
	e := newHTTPEnv(t)
	first := e.body()
	first.FullName = "BUDI  SANTOSO"
	created := e.created(first)
	e.removeNameTidyRules()
	before := e.rows()

	replay, err := e.create(first)
	if err != nil {
		t.Fatalf("replay with no rules: %v", err)
	}
	if !reflect.DeepEqual(created, replay) {
		t.Fatalf("replay = %+v, want the first answer %+v", replay, created)
	}
	e.wantNothingSaved(before)

	fresh := first
	fresh.IdempotencyKey = e.newKey()
	// The same payload with a new key goes through the handler: a 409 conflict on the first email would also be an
	// error with no new row, so the status must be exactly 500 (AC168, ntbe-r2-s3-F1).
	wantStatus(t, e.do(http.MethodPost, createPath, e.managerToken(), fresh), http.StatusInternalServerError)
	e.wantNothingSaved(before)
}

// AC166 (second clause), BR70: nik, phone, and address_residential are not tidied. The create, the import create, and
// the edit store them as sent, after the trim that already exists. A NIK holds 16 digits only (BR44), so it has no
// capitals or double spaces to keep; the check still proves that no tidy touches it. QA ids: BB22, WB1, Q2.
const (
	untidyPhone   = "0812  3456  7890"
	untidyAddress = "JL. MAWAR   raya  NO 5 RT 01"
	untidyNIK     = "3201010101010001"
)

func TestAC166_TheCreateStoresPhoneAsSent(t *testing.T) {
	e := newEnv(t)
	in := e.body()
	in.Phone = strPtr(untidyPhone)

	out := e.created(in)

	if got := queryString(t, e.pool, `SELECT phone FROM employees WHERE id = $1`, out.Id); got != untidyPhone {
		t.Fatalf("stored phone = %q, want %q (not tidied)", got, untidyPhone)
	}
}

func TestAC166_TheImportCreateStoresNikAndAddressAsSent(t *testing.T) {
	h := newHTTPEnv(t)
	in := h.importBody()
	in.Phone = strPtr(untidyPhone)

	out := h.createdAsImport(in, employee.CreateExtras{NIK: untidyNIK, AddressResidential: untidyAddress})

	if got := queryString(t, h.pool, `SELECT phone || '|' || nik || '|' || address_residential FROM employees WHERE id = $1`, out.Id); got != untidyPhone+"|"+untidyNIK+"|"+untidyAddress {
		t.Fatalf("stored phone, nik, address = %q, want %q (not tidied)", got, untidyPhone+"|"+untidyNIK+"|"+untidyAddress)
	}
}

func TestAC166_TheEditStoresNikPhoneAndAddressAsSent(t *testing.T) {
	h := newHTTPEnv(t)
	created := h.created(h.body())

	rec := h.patch(h.editorToken(), created.Id, `{"phone":"`+untidyPhone+`","nik":"`+untidyNIK+`","address_residential":"`+untidyAddress+`"}`)

	wantStatus(t, rec, http.StatusOK)
	if got := queryString(t, h.pool, `SELECT phone || '|' || nik || '|' || address_residential FROM employees WHERE id = $1`, created.Id); got != untidyPhone+"|"+untidyNIK+"|"+untidyAddress {
		t.Fatalf("stored phone, nik, address = %q, want %q (not tidied)", got, untidyPhone+"|"+untidyNIK+"|"+untidyAddress)
	}
}

func TestS05_AnEditOutsideTheCompanyScopeAnswers404AndKeepsTheName(t *testing.T) {
	h := newHTTPEnv(t)
	other := h.created(h.bodyOf("Citra Dewi", h.companyFLB, h.locFLB, "2026-12-22"))
	token := h.scopedActor("scoped-tidy", h.companyMDL)

	wantError(t, h.patch(token, other.Id, `{"full_name":"CITRA  BARU"}`), http.StatusNotFound, "")

	if got := queryString(t, h.pool, `SELECT full_name FROM employees WHERE id = $1`, other.Id); got != "Citra Dewi" {
		t.Fatalf("full name = %q, want it unchanged", got)
	}
}
