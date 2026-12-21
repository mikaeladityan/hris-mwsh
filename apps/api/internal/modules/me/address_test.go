package me

import (
	"net/http"
	"sync"
	"testing"
)

// Ported from src/test/me/address/address.route.test.ts and address.service.test.ts.
// S01, S05: no requirePerm; an address of another account answers 404 and never changes.

const addressesPath = "/api/app/me/addresses"

func newAddress(label string) map[string]any {
	return map[string]any{"label": label, "street": "Jl. Test No. 1", "city": "Jakarta", "province": "DKI Jakarta"}
}

func createAddress(e *env, tok string, body map[string]any) map[string]any {
	e.t.Helper()
	rec := e.as(tok, http.MethodPost, addressesPath, body)
	wantStatus(e.t, rec, 201)
	return objectOf(e.t, rec)
}

func addressList(e *env, tok string) []any {
	e.t.Helper()
	rec := e.as(tok, http.MethodGet, addressesPath, nil)
	wantStatus(e.t, rec, 200)
	list, ok := dataOf(e.t, rec).([]any)
	if !ok {
		e.t.Fatalf("data is not an array: %s", rec.Body.String())
	}
	return list
}

func defaultsOf(list []any) []string {
	var ids []string
	for _, item := range list {
		if row := item.(map[string]any); row["is_default"] == true {
			ids = append(ids, row["id"].(string))
		}
	}
	return ids
}

func TestCreateAddressAnswers201WithTheRowAndLogsIt(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	rec := e.as(e.token("a1"), http.MethodPost, addressesPath, newAddress("Rumah"))

	wantStatus(t, rec, 201)
	row := objectOf(t, rec)
	if row["label"] != "Rumah" || row["street"] != "Jl. Test No. 1" || row["city"] != "Jakarta" || row["province"] != "DKI Jakarta" ||
		row["is_default"] != false || row["postal_code"] != nil {
		t.Fatalf("row = %v", row)
	}
	for _, f := range []string{"id", "created_at", "updated_at"} {
		if s, _ := row[f].(string); s == "" {
			t.Fatalf("%s is empty in %v", f, row)
		}
	}
	e.wantActivity("a1@example.test", "CREATE", "Added new address")
}

func TestCreateAddressRefusesABadBodyWith422(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	wantError(t, e.as(e.token("a1"), http.MethodPost, addressesPath, map[string]any{"label": ""}), 422, "ValidationError", "VALIDATION_ERROR")
	if len(e.activities()) != 0 {
		t.Fatal("a refused call wrote an activity entry")
	}
}

func TestListAddressesReturnsOnlyTheAddressesOfTheTokenAccountOldestFirst(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.account("b1")
	a, b := e.token("a1"), e.token("b1")
	first := createAddress(e, a, newAddress("A-first"))
	second := createAddress(e, a, newAddress("A-second"))
	createAddress(e, b, newAddress("B-only"))

	list := addressList(e, a)

	if len(list) != 2 || list[0].(map[string]any)["id"] != first["id"] || list[1].(map[string]any)["id"] != second["id"] {
		t.Fatalf("list = %v, want the two own addresses, oldest first", list)
	}
	if only := addressList(e, b); len(only) != 1 || only[0].(map[string]any)["label"] != "B-only" {
		t.Fatalf("list of b1 = %v", only)
	}
}

func TestCreateWithIsDefaultUnsetsTheOtherDefault(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	body := newAddress("A")
	body["is_default"] = true
	createAddress(e, tok, body)
	body = newAddress("B")
	body["is_default"] = true
	second := createAddress(e, tok, body)

	defaults := defaultsOf(addressList(e, tok))

	if len(defaults) != 1 || defaults[0] != second["id"] {
		t.Fatalf("defaults = %v, want only %v", defaults, second["id"])
	}
}

func TestUpdateAddressChangesOnlyTheNamedFields(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	body := newAddress("C")
	body["province"] = "Jawa Barat"
	body["postal_code"] = "40111"
	created := createAddress(e, tok, body)

	rec := e.as(tok, http.MethodPatch, addressesPath+"/"+created["id"].(string), map[string]any{"city": "Bandung"})

	wantStatus(t, rec, 200)
	row := objectOf(t, rec)
	if row["city"] != "Bandung" || row["province"] != "Jawa Barat" || row["postal_code"] != "40111" || row["label"] != "C" {
		t.Fatalf("row = %v, want only the city changed", row)
	}
	e.activitiesEnd(t, "UPDATE", "Updated address")
}

func TestUpdateAddressClearsThePostalCodeWithNull(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	body := newAddress("C")
	body["postal_code"] = "40111"
	created := createAddress(e, tok, body)

	rec := e.as(tok, http.MethodPatch, addressesPath+"/"+created["id"].(string), map[string]any{"postal_code": nil})

	wantStatus(t, rec, 200)
	if objectOf(t, rec)["postal_code"] != nil {
		t.Fatalf("postal_code = %v, want null", objectOf(t, rec)["postal_code"])
	}
}

func TestUpdateAddressWithIsDefaultLeavesExactlyOneDefault(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	body := newAddress("E")
	body["is_default"] = true
	createAddress(e, tok, body)
	second := createAddress(e, tok, newAddress("F"))

	wantStatus(t, e.as(tok, http.MethodPatch, addressesPath+"/"+second["id"].(string), map[string]any{"is_default": true}), 200)

	if defaults := defaultsOf(addressList(e, tok)); len(defaults) != 1 || defaults[0] != second["id"] {
		t.Fatalf("defaults = %v", defaults)
	}
}

func TestUpdateAddressOfAnotherAccountIs404AndChangesNothing(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.account("b1")
	mine := createAddress(e, e.token("a1"), newAddress("Mine"))
	body := newAddress("Theirs")
	body["is_default"] = true
	createAddress(e, e.token("b1"), body)

	rec := e.as(e.token("b1"), http.MethodPatch, addressesPath+"/"+mine["id"].(string), map[string]any{"city": "X", "is_default": true})

	wantError(t, rec, 404, "NotFoundError", "")
	if row := addressList(e, e.token("a1"))[0].(map[string]any); row["city"] != "Jakarta" {
		t.Fatalf("the address of a1 changed: %v", row)
	}
	if got := defaultsOf(addressList(e, e.token("b1"))); len(got) != 1 {
		t.Fatalf("the failed update cleared the default of b1: %v", got)
	}
}

func TestSetDefaultMovesTheDefaultAndLogsIt(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	a := createAddress(e, tok, newAddress("G"))
	b := createAddress(e, tok, newAddress("H"))
	wantStatus(t, e.as(tok, http.MethodPatch, addressesPath+"/"+a["id"].(string)+"/default", nil), 200)

	rec := e.as(tok, http.MethodPatch, addressesPath+"/"+b["id"].(string)+"/default", nil)

	wantStatus(t, rec, 200)
	if objectOf(t, rec)["is_default"] != true {
		t.Fatalf("row = %v", objectOf(t, rec))
	}
	if defaults := defaultsOf(addressList(e, tok)); len(defaults) != 1 || defaults[0] != b["id"] {
		t.Fatalf("defaults = %v, want only %v", defaults, b["id"])
	}
	e.activitiesEnd(t, "UPDATE", "Set default address")
}

func TestSetDefaultOfAnUnknownOrForeignAddressIs404AndKeepsTheDefault(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.account("b1")
	body := newAddress("Mine")
	body["is_default"] = true
	mine := createAddress(e, e.token("a1"), body)
	theirs := createAddress(e, e.token("b1"), newAddress("Theirs"))

	wantError(t, e.as(e.token("a1"), http.MethodPatch, addressesPath+"/00000000-0000-0000-0000-000000000000/default", nil), 404, "NotFoundError", "")
	wantError(t, e.as(e.token("a1"), http.MethodPatch, addressesPath+"/"+theirs["id"].(string)+"/default", nil), 404, "NotFoundError", "")

	if defaults := defaultsOf(addressList(e, e.token("a1"))); len(defaults) != 1 || defaults[0] != mine["id"] {
		t.Fatalf("the default of a1 changed: %v", defaults)
	}
}

// Two parallel "make default" calls leave one default (the user row lock serializes them).
func TestParallelSetDefaultLeavesOneDefault(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	a := createAddress(e, tok, newAddress("A"))
	b := createAddress(e, tok, newAddress("B"))

	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, id := range []string{a["id"].(string), b["id"].(string)} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = e.as(tok, http.MethodPatch, addressesPath+"/"+id+"/default", nil).Code
		}()
	}
	wg.Wait()

	if codes[0] != 200 || codes[1] != 200 {
		t.Fatalf("codes = %v", codes)
	}
	if defaults := defaultsOf(addressList(e, tok)); len(defaults) != 1 {
		t.Fatalf("defaults = %v, want exactly one", defaults)
	}
}

func TestDeleteAddressRemovesTheRow(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	created := createAddress(e, tok, newAddress("Del"))

	rec := e.as(tok, http.MethodDelete, addressesPath+"/"+created["id"].(string), nil)

	wantStatus(t, rec, 200)
	if objectOf(t, rec)["ok"] != true {
		t.Fatalf("data = %v", objectOf(t, rec))
	}
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM addresses WHERE id = $1`, created["id"]); n != 0 {
		t.Fatal("the row is still there")
	}
	e.activitiesEnd(t, "DELETE", "Deleted address")
}

func TestDeleteAddressOfAnUnknownOrForeignAddressIs404(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.account("b1")
	theirs := createAddress(e, e.token("b1"), newAddress("Theirs"))

	wantError(t, e.as(e.token("a1"), http.MethodDelete, addressesPath+"/00000000-0000-0000-0000-000000000000", nil), 404, "NotFoundError", "")
	wantError(t, e.as(e.token("a1"), http.MethodDelete, addressesPath+"/"+theirs["id"].(string), nil), 404, "NotFoundError", "")

	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM addresses WHERE id = $1`, theirs["id"]); n != 1 {
		t.Fatal("the address of b1 was deleted by a1")
	}
}

func TestAddressRoutesNeedAToken(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	for _, c := range []struct{ method, path string }{
		{http.MethodGet, addressesPath},
		{http.MethodPost, addressesPath},
		{http.MethodPatch, addressesPath + "/x"},
		{http.MethodDelete, addressesPath + "/x"},
		{http.MethodPatch, addressesPath + "/x/default"},
	} {
		wantError(t, e.do(c.method, c.path, nil), 401, "UnauthorizedError", "")
	}
}
