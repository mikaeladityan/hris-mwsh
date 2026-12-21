// Package modules is the parent of the feature modules (ADR 0031 §2).
//
// Each feature lives in its own subpackage, internal/modules/<module>, and exposes one Register
// function:
//
//	func Register(mux *http.ServeMux, d deps.Deps)
//
// d is internal/platform/deps.Deps: the pool, Redis, config, logger, jobs client, storage, tokens, the
// Guard (Authenticate, RequireActive), and the request validator. A module test mounts the module on a
// test mux; cmd/api mounts all modules (T14).
//
// A protected route chains its middleware in this order, so 401 comes before 403 and 403 before 422:
//
//	httpx.Chain(handler, d.Guard.Authenticate, d.Guard.RequireActive, middleware.RequirePerm(rbac.UserRead), d.Validate)
//
// A module never imports another module: shared code moves to internal/platform. Each module has its
// own sqlc entry in sqlc.yaml and its own queries.sql; the entries exist for auth, me, rbac, user,
// master, and activitylog. This package holds no code.
package modules
