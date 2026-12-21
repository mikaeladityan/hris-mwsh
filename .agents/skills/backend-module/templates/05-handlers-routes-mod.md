# Template 05 — `handler.go`, `routes.go`, and the mount

The handler is thin (A04): it reads the validated request, calls the service once, writes the activity log, and writes the response.
It holds no SQL and no business rule. Copy `apps/api/internal/modules/user/handler.go` and `apps/api/internal/modules/rbac/routes.go`.

## `handler.go`

```go
package employee

type handler struct{ svc *Service }

func decodeBody[T any](r *http.Request) (T, error) {
	var v T
	if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
		return v, httpx.BadRequest("Request body could not be read", "")
	}
	return v, nil
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) error {
	user, _ := auth.UserFrom(r.Context())            // the actor never comes from the body (S10)
	body, err := decodeBody[contract.RequestEmployeeCreate](r)
	if err != nil {
		return err
	}
	created, err := h.svc.CreateEmployee(r.Context(), toCreateInput(body), user.Email)
	if err != nil {
		return err
	}
	h.svc.activity.Log(r.Context(), activity.Create, "Karyawan dibuat: "+created.Name) // every mutation (S02)
	httpx.WriteSuccess(w, http.StatusCreated, created)
	return nil
}
```

- The handler returns an `error`; `httpx.Handler` turns it into the error envelope.
- Status codes: 200 read and update, 201 create, 202 job inserted (H05).
- A path value is `r.PathValue("slug")`. The request validator already checked its type and bounds against the spec (H03).
- A list handler calls `httpx.CheckListWindow(page, take)` before the service (D10).
- A response with a field that only some readers may see strips it with `rbac.HasPerm(user, key)`.
- A file response or a CSV has its own helper; see `export-csv` and `file-upload`.

## `routes.go`

```go
package employee

const basePath = "/api/app/employee"

// Register mounts the module routes. Each pattern has a method. The chain order is fixed, so 401 comes
// before 403 and 403 before 422.
func Register(mux *http.ServeMux, d deps.Deps) {
	h := &handler{svc: NewService(d.Pool, d.Logger)}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware, extra ...httpx.Middleware) {
		chain := append([]httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, perm}, extra...)
		chain = append(chain, d.Validate)
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}

	route("GET "+basePath, h.list, middleware.RequirePerm(rbac.EmployeeRead))
	route("GET "+basePath+"/{slug}", h.get, middleware.RequirePerm(rbac.EmployeeRead))
	route("POST "+basePath, h.create, middleware.RequirePerm(rbac.EmployeeCreate))
	route("PATCH "+basePath+"/{slug}", h.update, middleware.RequirePerm(rbac.EmployeeUpdate))
	route("DELETE "+basePath+"/{slug}", h.softDelete, middleware.RequirePerm(rbac.EmployeeDelete))
}
```

- `RequirePerm` uses the generated constant of `apps/api/internal/platform/rbac/permissions_gen.go` (S01). `RequireAnyPerm` only with a written reason.
- A static path such as `/trash/clean` is a more specific pattern than `/{slug}`. It needs no registration order.
- A route with a large body adds `middleware.BodyLimit(n, message)` between the permission and `d.Validate` (S06).
- Every sub-route is gated by itself. No route relies on a parent (BSEC001).
- The self-service routes under `apps/api/internal/modules/me/` are the only routes without `RequirePerm` (S01).

## Mount

```go
// apps/api/internal/app/app.go — in NewHandler, with the other modules
employee.Register(router, d)
```

Add the import. `apps/api/internal/app/app_test.go` boots the real handler. The route table test in `apps/api/internal/parity/`
checks that every spec operation has a registered route.
