package leave

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// These tests need the real test Postgres (CI probe C4).

const typesPath = "/api/app/leave/types"

const (
	typeKey1 = "a1a1a1a1-a1a1-41a1-81a1-a1a1a1a1a1a1"
	typeKey2 = "b2b2b2b2-b2b2-42b2-82b2-b2b2b2b2b2b2"
	typeKey3 = "c3c3c3c3-c3c3-43c3-83c3-c3c3c3c3c3c3"
	typeKey4 = "d4d4d4d4-d4d4-44d4-84d4-d4d4d4d4d4d4"
	typeKey5 = "e5e5e5e5-e5e5-45e5-85e5-e5e5e5e5e5e5"
	typeKey6 = "f6f6f6f6-f6f6-46f6-86f6-f6f6f6f6f6f6"
	typeKey7 = "a7a7a7a7-a7a7-47a7-87a7-a7a7a7a7a7a7"
	typeKey8 = "b8b8b8b8-b8b8-48b8-88b8-b8b8b8b8b8b8"
)

// typeManager holds the type key and the access to all companies.
func (e *routeEnv) typeManager() string {
	return e.token(e.actor, rbac.MasterDataManage, rbac.CompanyAccessAll)
}

// typeManagerOneCompany holds the type key and no company access: it reads a type and never writes one (data rule 9).
func (e *routeEnv) typeManagerOneCompany() string {
	return e.token(e.actor, rbac.MasterDataManage)
}

func typeBody(key, code string) map[string]any {
	return map[string]any{
		"idempotency_key": key, "code": code, "name": "Cuti " + code, "deducts": "ANNUAL", "paid": true,
		"document_rule": "NEVER", "count_basis": "WORK_DAYS", "allows_half_day": true, "excuses_attendance": false,
	}
}

func (e *routeEnv) createType(code, key string) contract.ResponseLeaveType {
	e.t.Helper()
	rec := e.do(http.MethodPost, typesPath, e.typeManager(), typeBody(key, code))
	wantStatus(e.t, rec, http.StatusCreated)
	var out contract.ResponseLeaveType
	strictData(e.t, rec, &out)
	return out
}

func (e *routeEnv) typeRows() int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*)::int FROM reference_list_items WHERE kind = 'leave_type'`).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *routeEnv) typeName(id string) string {
	e.t.Helper()
	var name string
	if err := e.pool.QueryRow(context.Background(), `SELECT name FROM reference_list_items WHERE id = $1`, id).Scan(&name); err != nil {
		e.t.Fatal(err)
	}
	return name
}

func TestLeaveTypeRoutes(t *testing.T) {
	e := newRouteEnv(t)

	created := e.createType("CT1", typeKey1)
	if created.Code != "CT1" || !created.Active || created.Deducts != contract.LeaveDeductsANNUAL || created.EligibleGender != nil {
		t.Fatalf("created = %+v", created)
	}

	t.Run("the replay of a key answers 200 with the first result", func(t *testing.T) {
		rec := e.do(http.MethodPost, typesPath, e.typeManager(), typeBody(typeKey1, "CT1"))
		wantStatus(t, rec, http.StatusOK)
		var again contract.ResponseLeaveType
		strictData(t, rec, &again)
		if again.Id != created.Id {
			t.Fatalf("replay id = %s, want %s", again.Id, created.Id)
		}
	})
	t.Run("the same key with another body is 409", func(t *testing.T) {
		wantStatus(t, e.do(http.MethodPost, typesPath, e.typeManager(), typeBody(typeKey1, "CT9")), http.StatusConflict)
	})
	t.Run("a duplicate code is 409 TYPE_CODE_TAKEN", func(t *testing.T) {
		rec := e.do(http.MethodPost, typesPath, e.typeManager(), typeBody(typeKey2, "CT1"))
		wantStatus(t, rec, http.StatusConflict)
		if !strings.Contains(rec.Body.String(), "TYPE_CODE_TAKEN") {
			t.Fatalf("body = %s", rec.Body.String())
		}
	})
	t.Run("a bad attribute is 422", func(t *testing.T) {
		body := typeBody(typeKey3, "CT3")
		body["deducts"] = "EVERYTHING"
		wantStatus(t, e.do(http.MethodPost, typesPath, e.typeManager(), body), http.StatusUnprocessableEntity)
	})

	t.Run("the list and the detail", func(t *testing.T) {
		rec := e.do(http.MethodGet, typesPath+"?take=10&active=true", e.typeManagerOneCompany(), nil)
		wantStatus(t, rec, http.StatusOK)
		var list contract.ResponseLeaveTypeList
		strictData(t, rec, &list)
		if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != created.Id || list.Take != 10 {
			t.Fatalf("list = %+v", list)
		}
		rec = e.do(http.MethodGet, typesPath+"/"+created.Id, e.typeManagerOneCompany(), nil)
		wantStatus(t, rec, http.StatusOK)
		var one contract.ResponseLeaveType
		strictData(t, rec, &one)
		if one.Id != created.Id || one.Name != created.Name {
			t.Fatalf("detail = %+v", one)
		}
		wantStatus(t, e.do(http.MethodGet, typesPath+"/11111111-1111-4111-8111-111111111111", e.typeManager(), nil), http.StatusNotFound)
	})

	t.Run("update changes the name, and a body with code is 422", func(t *testing.T) {
		rec := e.do(http.MethodPatch, typesPath+"/"+created.Id, e.typeManager(),
			map[string]any{"idempotency_key": typeKey4, "name": "Cuti Baru", "paid": false})
		wantStatus(t, rec, http.StatusOK)
		var out contract.ResponseLeaveType
		strictData(t, rec, &out)
		if out.Name != "Cuti Baru" || out.Paid {
			t.Fatalf("updated = %+v", out)
		}
		wantStatus(t, e.do(http.MethodPatch, typesPath+"/"+created.Id, e.typeManager(),
			map[string]any{"idempotency_key": typeKey5, "code": "NEW"}), http.StatusUnprocessableEntity)
		wantStatus(t, e.do(http.MethodPatch, typesPath+"/11111111-1111-4111-8111-111111111111", e.typeManager(),
			map[string]any{"idempotency_key": typeKey7, "name": "X"}), http.StatusNotFound)
	})

	t.Run("deactivate, a second deactivate, and activate", func(t *testing.T) {
		rec := e.do(http.MethodPost, typesPath+"/"+created.Id+"/deactivate", e.typeManager(), map[string]any{"idempotency_key": typeKey5})
		wantStatus(t, rec, http.StatusOK)
		var out contract.ResponseLeaveType
		strictData(t, rec, &out)
		if out.Active {
			t.Fatalf("type is still active: %+v", out)
		}
		wantStatus(t, e.do(http.MethodPost, typesPath+"/"+created.Id+"/deactivate", e.typeManager(), map[string]any{"idempotency_key": typeKey6}), http.StatusConflict)
		rec = e.do(http.MethodPost, typesPath+"/"+created.Id+"/activate", e.typeManager(), map[string]any{"idempotency_key": typeKey8})
		wantStatus(t, rec, http.StatusOK)
		strictData(t, rec, &out)
		if !out.Active {
			t.Fatalf("type is not active: %+v", out)
		}
	})
}

// typeOperations are the seven operations of the /types routes (top1-s0-F15). The body of a write is built per call.
func (e *routeEnv) typeOperations(id string) []struct {
	method, path string
	body         any
	ok           int
} {
	return []struct {
		method, path string
		body         any
		ok           int
	}{
		{http.MethodGet, typesPath, nil, http.StatusOK},
		{http.MethodGet, typesPath + "/" + id, nil, http.StatusOK},
		{http.MethodPost, typesPath, typeBody(typeKey2, "OPS2"), http.StatusCreated},
		{http.MethodPatch, typesPath + "/" + id, map[string]any{"idempotency_key": typeKey3, "name": "Nama Baru"}, http.StatusOK},
		{http.MethodPost, typesPath + "/" + id + "/deactivate", map[string]any{"idempotency_key": typeKey4}, http.StatusOK},
		{http.MethodPost, typesPath + "/" + id + "/activate", map[string]any{"idempotency_key": typeKey5}, http.StatusOK},
	}
}

func TestLeaveTypeRoutesUseMasterDataManage(t *testing.T) {
	e := newRouteEnv(t)
	id := e.createType("OPS1", typeKey1).Id
	// A token with every leave key and the all-company access, and no master-data:manage, is refused on each route.
	other := e.token(e.actor, rbac.LeaveBalanceRead, rbac.LeaveBalanceAdjust, rbac.CompanyAccessAll)
	for _, op := range e.typeOperations(id) {
		t.Run(op.method+" "+op.path, func(t *testing.T) {
			wantStatus(t, e.do(op.method, op.path, "", op.body), http.StatusUnauthorized)
			wantStatus(t, e.do(op.method, op.path, other, op.body), http.StatusForbidden)
		})
	}
	// With the key every operation answers its success status. The deactivate comes before the activate in the list.
	for _, op := range e.typeOperations(id) {
		t.Run("ok "+op.method+" "+op.path, func(t *testing.T) {
			wantStatus(t, e.do(op.method, op.path, e.typeManager(), op.body), op.ok)
		})
	}
}

func writeGuardProbe(user auth.User) (status int, code string, called bool) {
	return runGuardProbe(typeWriteGuard, user)
}

// runGuardProbe runs a guard of the routes around a handler that records a call. code is the error code of the body.
func runGuardProbe(guard httpx.Middleware, user auth.User) (status int, code string, called bool) {
	inner := httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		called = true
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
	req := httptest.NewRequest(http.MethodPost, typesPath, nil)
	req = req.WithContext(auth.WithUser(req.Context(), user))
	rec := httptest.NewRecorder()
	httpx.Base(guard(inner)).ServeHTTP(rec, req)
	var body struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body.Code, called
}

func TestLeaveTypeWriteRoutesScopeAndActAs(t *testing.T) {
	e := newRouteEnv(t)
	id := e.createType("SC1", typeKey1).Id
	before, nameBefore := e.typeRows(), e.typeName(id)
	var commandsBefore int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*)::int FROM leave_commands`).Scan(&commandsBefore); err != nil {
		t.Fatal(err)
	}

	writes := []struct {
		method, path string
		body         any
		ok           int
	}{
		{http.MethodPost, typesPath, typeBody(typeKey2, "SC2"), http.StatusCreated},
		{http.MethodPatch, typesPath + "/" + id, map[string]any{"idempotency_key": typeKey3, "name": "Nama Lain"}, http.StatusOK},
		{http.MethodPost, typesPath + "/" + id + "/deactivate", map[string]any{"idempotency_key": typeKey4}, http.StatusOK},
		{http.MethodPost, typesPath + "/" + id + "/activate", map[string]any{"idempotency_key": typeKey5}, http.StatusOK},
	}
	t.Run("a holder of one company gets 403 and nothing changes", func(t *testing.T) {
		for _, w := range writes {
			wantStatus(t, e.do(w.method, w.path, e.typeManagerOneCompany(), w.body), http.StatusForbidden)
		}
		if got := e.typeRows(); got != before || e.typeName(id) != nameBefore {
			t.Fatalf("a refused write changed the data: rows %d to %d, name %q to %q", before, got, nameBefore, e.typeName(id))
		}
		var active bool
		if err := e.pool.QueryRow(context.Background(), `SELECT active FROM reference_list_items WHERE id = $1`, id).Scan(&active); err != nil || !active {
			t.Fatalf("active = %v, err = %v", active, err)
		}
		var commands int
		if err := e.pool.QueryRow(context.Background(), `SELECT count(*)::int FROM leave_commands`).Scan(&commands); err != nil {
			t.Fatal(err)
		}
		if commands != commandsBefore {
			t.Fatalf("a refused write stored commands: %d, want %d", commands, commandsBefore)
		}
	})

	// An act-as session needs Redis, and this package owns no Redis slot (the slot list belongs to the wiring track).
	// The probe runs the exact guard of the four routes with an act-as user: the handler must not run.
	t.Run("an act-as session gets 403 ACT_AS_BLOCKED before the handler", func(t *testing.T) {
		user := auth.User{ID: e.actor, Perms: []string{rbac.MasterDataManage, rbac.CompanyAccessAll}, Act: &auth.Actor{ID: "real-actor"}}
		// s05-F1: the error code decides, not only the status. The probe does not reach the four registered routes: that
		// needs a Redis act-as session, and this package owns no Redis slot (see above).
		status, code, called := writeGuardProbe(user)
		if status != http.StatusForbidden || code != "ACT_AS_BLOCKED" || called {
			t.Fatalf("act-as: status %d, code %q, handler called %v", status, code, called)
		}
		user.Act = nil
		if status, code, called = writeGuardProbe(user); status != http.StatusNoContent || !called {
			t.Fatalf("no act-as: status %d, code %q, handler called %v", status, code, called)
		}
		// An act-as session is refused first, so one without the key gets ACT_AS_BLOCKED too (the order of internal/parity).
		user.Act, user.Perms = &auth.Actor{ID: "real-actor"}, nil
		if status, code, called = writeGuardProbe(user); status != http.StatusForbidden || code != "ACT_AS_BLOCKED" || called {
			t.Fatalf("act-as without the key: status %d, code %q, handler called %v", status, code, called)
		}
		// A plain session without the key gets FORBIDDEN.
		user.Act = nil
		if status, code, called = writeGuardProbe(user); status != http.StatusForbidden || code != "FORBIDDEN" || called {
			t.Fatalf("no act-as without the key: status %d, code %q, handler called %v", status, code, called)
		}
	})

	t.Run("a holder of all companies succeeds", func(t *testing.T) {
		for _, w := range writes {
			wantStatus(t, e.do(w.method, w.path, e.typeManager(), w.body), w.ok)
		}
	})
}
