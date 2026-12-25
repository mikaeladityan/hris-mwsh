package leave

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// These tests need the real test Postgres (CI probe C4).

const importsPath = "/api/app/leave/adjustment-imports"

// importer returns a token of the HR adjuster: the adjust key and the access to all companies.
func (e *routeEnv) importer(account string) string {
	return e.token(account, rbac.LeaveBalanceAdjust, rbac.CompanyAccessAll)
}

func (e *routeEnv) numberOf(employee string) string {
	e.t.Helper()
	var n string
	if err := e.pool.QueryRow(context.Background(), `SELECT employee_number FROM employees WHERE id = $1`, employee).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// upload sends the multipart body of the preview. An empty file name sends no file part.
func (e *routeEnv) upload(token, csv, reason string) *httptest.ResponseRecorder {
	e.t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if csv != "" {
		part, err := w.CreateFormFile("file", "penyesuaian.csv")
		if err != nil {
			e.t.Fatal(err)
		}
		_, _ = part.Write([]byte(csv))
	}
	if reason != "" {
		if err := w.WriteField("reason", reason); err != nil {
			e.t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		e.t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, importsPath+"/preview", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func csvOf(number string) string {
	return "EMPLOYEE_NUMBER,DAYS\r\n" + number + ",1\r\n"
}

// previewRun previews one valid row as the account and returns the import id.
func (e *routeEnv) previewRun(token, number string) string {
	e.t.Helper()
	rec := e.upload(token, csvOf(number), goodReason)
	wantStatus(e.t, rec, http.StatusCreated)
	var p contract.LeaveAdjustmentImportPreview
	strictData(e.t, rec, &p)
	if p.ValidRows != 1 || p.TotalRows != 1 {
		e.t.Fatalf("preview = %+v", p)
	}
	return p.ImportId
}

func (e *routeEnv) executeRun(token, importID string) {
	e.t.Helper()
	rec := e.do(http.MethodPost, importsPath+"/execute", token, map[string]any{"import_id": importID})
	wantStatus(e.t, rec, http.StatusAccepted)
	var out contract.ImportEnqueued
	strictData(e.t, rec, &out)
	if out.ImportId != importID || out.State != contract.ImportRunState("queued") {
		e.t.Fatalf("enqueued = %+v", out)
	}
}

func (e *routeEnv) history(token string) contract.ResponseLeaveAdjustmentRunList {
	e.t.Helper()
	rec := e.do(http.MethodGet, importsPath, token, nil)
	wantStatus(e.t, rec, http.StatusOK)
	var out contract.ResponseLeaveAdjustmentRunList
	strictData(e.t, rec, &out)
	return out
}

func TestAdjustImportRoutes(t *testing.T) {
	e := newRouteEnv(t)
	emp := e.employee()
	number := e.numberOf(emp)
	missing := "11111111-1111-4111-8111-111111111111"

	t.Run("401 and 403 on every route", func(t *testing.T) {
		readOnly := e.token(e.actor, rbac.LeaveBalanceRead, rbac.CompanyAccessAll)
		type route struct {
			method, path string
			body         any
		}
		routes := []route{
			{http.MethodGet, importsPath, nil},
			{http.MethodGet, importsPath + "/template", nil},
			{http.MethodGet, importsPath + "/" + missing + "/status", nil},
			{http.MethodPost, importsPath + "/execute", map[string]any{"import_id": missing}},
		}
		for _, r := range routes {
			wantStatus(t, e.do(r.method, r.path, "", r.body), http.StatusUnauthorized)
			wantStatus(t, e.do(r.method, r.path, readOnly, r.body), http.StatusForbidden)
		}
		wantStatus(t, e.upload("", csvOf(number), goodReason), http.StatusUnauthorized)
		wantStatus(t, e.upload(readOnly, csvOf(number), goodReason), http.StatusForbidden)
	})

	t.Run("the template", func(t *testing.T) {
		rec := e.do(http.MethodGet, importsPath+"/template", e.importer(e.actor), nil)
		wantStatus(t, rec, http.StatusOK)
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
			t.Fatalf("content type = %q", ct)
		}
		if !strings.Contains(rec.Body.String(), "EMPLOYEE_NUMBER,DAYS") {
			t.Fatalf("template = %q", rec.Body.String())
		}
	})

	// A missing part `file` breaks the request schema (required: [file, reason]), so the request validator answers 422
	// VALIDATION_ERROR before the handler. 400 is for a file that arrived and is bad (IMPORT_FILE_INVALID, IMPORT_HEADER_INVALID).
	t.Run("422 for a short reason, a bad import id, and no file part, 415 for a JSON preview, 400 for a bad header", func(t *testing.T) {
		wantStatus(t, e.upload(e.importer(e.actor), csvOf(number), "pendek"), http.StatusUnprocessableEntity)
		wantStatus(t, e.do(http.MethodPost, importsPath+"/execute", e.importer(e.actor), map[string]any{"import_id": "nope"}), http.StatusUnprocessableEntity)
		wantStatus(t, e.do(http.MethodGet, importsPath+"/nope/status", e.importer(e.actor), nil), http.StatusUnprocessableEntity)
		wantStatus(t, e.do(http.MethodPost, importsPath+"/preview", e.importer(e.actor), map[string]any{"reason": goodReason}), http.StatusUnsupportedMediaType)
		noFile := e.upload(e.importer(e.actor), "", goodReason)
		wantStatus(t, noFile, http.StatusUnprocessableEntity)
		if !strings.Contains(noFile.Body.String(), "VALIDATION_ERROR") {
			t.Fatalf("no-file body = %s, want VALIDATION_ERROR", noFile.Body.String())
		}
		bad := e.upload(e.importer(e.actor), "A,B\r\n1,2\r\n", goodReason)
		wantStatus(t, bad, http.StatusBadRequest)
		if !strings.Contains(bad.Body.String(), "IMPORT_HEADER_INVALID") {
			t.Fatalf("bad-header body = %s, want IMPORT_HEADER_INVALID", bad.Body.String())
		}
	})

	t.Run("a run goes from preview to queued, status, and history", func(t *testing.T) {
		token := e.importer(e.actor)
		linesBefore := e.activityLines()
		importID := e.previewRun(token, number)
		wantStatus(t, e.do(http.MethodGet, importsPath+"/"+importID+"/status", token, nil), http.StatusNotFound) // still previewed
		// The preview stores a run, so it writes one activity line in the storing transaction (S02, review s02-F1).
		if e.activityLines() != linesBefore+1 {
			t.Fatalf("activity lines after the preview = %d, want one more than %d", e.activityLines(), linesBefore)
		}

		e.executeRun(token, importID)
		if e.activityLines() != linesBefore+2 {
			t.Fatalf("activity lines after the execute = %d, want two more than %d", e.activityLines(), linesBefore)
		}
		wantStatus(t, e.do(http.MethodPost, importsPath+"/execute", token, map[string]any{"import_id": importID}), http.StatusConflict)
		wantStatus(t, e.do(http.MethodPost, importsPath+"/execute", token, map[string]any{"import_id": missing}), http.StatusNotFound)

		rec := e.do(http.MethodGet, importsPath+"/"+importID+"/status", token, nil)
		wantStatus(t, rec, http.StatusOK)
		var status contract.ImportRunStatus
		strictData(t, rec, &status)
		if status.ImportId != importID || status.State != contract.ImportRunState("queued") || status.TotalRows != 1 {
			t.Fatalf("status = %+v", status)
		}

		list := e.history(token)
		if list.Total != 1 || len(list.Items) != 1 || list.Items[0].ImportId != importID ||
			list.Items[0].State != contract.LeaveAdjustmentRunStateQUEUED || list.Items[0].Reason != goodReason {
			t.Fatalf("history = %+v", list)
		}
		wantStatus(t, e.do(http.MethodGet, importsPath+"?take=101", token, nil), http.StatusUnprocessableEntity)
	})

	t.Run("an act-as session gets 403 ACT_AS_BLOCKED before the preview and the execute", func(t *testing.T) {
		user := auth.User{ID: e.actor, Perms: []string{rbac.LeaveBalanceAdjust, rbac.CompanyAccessAll}, Act: &auth.Actor{ID: "real-actor"}}
		// s03-F1: the error code decides, not only the status. Both routes use adjustImportGuard (routes.go); a probe that
		// reaches the registered routes needs a Redis act-as session, which this package cannot own yet.
		if status, code, called := adjustImportProbe(user); status != http.StatusForbidden || code != "ACT_AS_BLOCKED" || called {
			t.Fatalf("act-as: status %d, code %q, handler called %v", status, code, called)
		}
		user.Act = nil
		if status, code, called := adjustImportProbe(user); status != http.StatusNoContent || !called {
			t.Fatalf("no act-as: status %d, code %q, handler called %v", status, code, called)
		}
	})
}

// adjustImportProbe runs the guard of the preview and the execute around a handler that records a call.
func adjustImportProbe(user auth.User) (status int, code string, called bool) {
	return runGuardProbe(adjustImportGuard, user)
}

func TestAdjustImportIsolation_AC23(t *testing.T) {
	e := newRouteEnv(t)
	emp := e.employee()
	number := e.numberOf(emp)
	const accountB = "acc-leave-b"
	dbtest.SeedAccount(t, e.pool, accountB, "ACTIVE", "role")
	tokenA, tokenB := e.importer(e.actor), e.importer(accountB)

	importID := e.previewRun(tokenA, number)
	// Admin B cannot see or run the preview of A.
	wantStatus(t, e.do(http.MethodPost, importsPath+"/execute", tokenB, map[string]any{"import_id": importID}), http.StatusNotFound)
	e.executeRun(tokenA, importID)

	wantStatus(t, e.do(http.MethodGet, importsPath+"/"+importID+"/status", tokenB, nil), http.StatusNotFound)
	if got := e.history(tokenB); got.Total != 0 || len(got.Items) != 0 {
		t.Fatalf("history of B = %+v, want no run", got)
	}
	if got := e.history(tokenA); got.Total != 1 || got.Items[0].ImportId != importID {
		t.Fatalf("history of A = %+v", got)
	}
	// The same holds for an all-company token with every leave key: the history is the own account only, for every role.
	admin := e.token(accountB, rbac.LeaveBalanceRead, rbac.LeaveBalanceAdjust, rbac.CompanyAccessAll, rbac.MasterDataManage)
	wantStatus(t, e.do(http.MethodGet, importsPath+"/"+importID+"/status", admin, nil), http.StatusNotFound)
	// s03-F3: the list of the same admin token shows no run of A either.
	if got := e.history(admin); got.Total != 0 || len(got.Items) != 0 {
		t.Fatalf("history of the admin = %+v, want no run", got)
	}
}

func TestAdjustImportHistoryAfterSevenDays_AC23(t *testing.T) {
	e := newRouteEnv(t)
	emp := e.employee()
	number := e.numberOf(emp)
	const accountB = "acc-leave-b"
	dbtest.SeedAccount(t, e.pool, accountB, "ACTIVE", "role")
	tokenA, tokenB := e.importer(e.actor), e.importer(accountB)

	importID := e.previewRun(tokenA, number)
	e.executeRun(tokenA, importID)

	// s03-F2: the run of A fails for good through the worker path of production. The payload cannot be read, so the worker
	// fails the run record with a fixed code and copies the failure to the summary row (BR18).
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE import_runs SET payload = '{}'::jsonb WHERE id = $1`, importID); err != nil {
		t.Fatal(err)
	}
	worker := NewAdjustImportWorker(e.runner)
	failing := &river.Job[AdjustImportArgs]{
		JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: adjustImportMaxAttempts},
		Args:   AdjustImportArgs{ImportID: importID, OwnerAccountID: e.actor},
	}
	if err := worker.Work(ctx, failing); err == nil {
		t.Fatal("the worker returned no error for a run with an unreadable payload")
	}
	wantStatus(t, e.do(http.MethodGet, importsPath+"/"+importID+"/status", tokenA, nil), http.StatusOK)

	// Seven days pass and the cleanup job body runs.
	later := time.Now().Add(importrun.FinishedRetention + 24*time.Hour)
	if _, finished, err := importrun.NewStore(e.pool).WithClock(func() time.Time { return later }).Cleanup(ctx, 100); err != nil || finished != 1 {
		t.Fatalf("cleanup removed %d runs, err = %v; want 1", finished, err)
	}

	wantStatus(t, e.do(http.MethodGet, importsPath+"/"+importID+"/status", tokenA, nil), http.StatusNotFound) // the record is gone
	wantStatus(t, e.do(http.MethodGet, importsPath+"/"+importID+"/status", tokenB, nil), http.StatusNotFound)
	list := e.history(tokenA)
	if list.Total != 1 || list.Items[0].ImportId != importID || list.Items[0].State != contract.LeaveAdjustmentRunStateFAILED ||
		list.Items[0].ErrorCode == nil || *list.Items[0].ErrorCode != importrun.FailedInvalidPayload {
		t.Fatalf("history of A after the cleanup = %+v", list)
	}
	if got := e.history(tokenB); got.Total != 0 {
		t.Fatalf("history of B = %+v, want no run", got)
	}
	// s29-F1: a page after the last one has no item and keeps the total of the account.
	rec := e.do(http.MethodGet, importsPath+"?page=2&take=1", tokenA, nil)
	wantStatus(t, rec, http.StatusOK)
	var past contract.ResponseLeaveAdjustmentRunList
	strictData(t, rec, &past)
	if len(past.Items) != 0 || past.Total != 1 {
		t.Fatalf("history page 2 = %+v, want no item and total 1", past)
	}
}

func TestLeaveParityRoutes(t *testing.T) {
	// The route table test of internal/parity covers the 11 operations of this task once timeOffPendingOperations no
	// longer lists them. This test checks the module side: each operation of the task answers 401 without a token.
	e := newRouteEnv(t)
	id := "11111111-1111-4111-8111-111111111111"
	for _, op := range []struct{ method, path string }{
		{http.MethodGet, importsPath}, {http.MethodGet, importsPath + "/template"}, {http.MethodGet, importsPath + "/" + id + "/status"},
		{http.MethodPost, importsPath + "/preview"}, {http.MethodPost, importsPath + "/execute"},
		{http.MethodGet, typesPath}, {http.MethodGet, typesPath + "/" + id}, {http.MethodPost, typesPath},
		{http.MethodPatch, typesPath + "/" + id}, {http.MethodPost, typesPath + "/" + id + "/activate"},
		{http.MethodPost, typesPath + "/" + id + "/deactivate"},
	} {
		wantStatus(t, e.do(op.method, op.path, "", nil), http.StatusUnauthorized)
	}
}
