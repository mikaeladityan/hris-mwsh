# Anti-Patterns (and What to Do Instead)

Habits from other stacks look tidy but add noise and bugs here. Use this list when writing or
reviewing code. The rule ID points to the full reason.

| Anti-pattern | Why it hurts | Do this | Rule |
|---|---|---|---|
| A `repository` or `dao` package, or one type with a method per query | A second data layer beside `store/` | Functions in `service*.go` that call the sqlc `store` | A05 |
| An interface with one implementation, or an interface per service | Indirection with no second implementation | A concrete type; an interface only for external IO (`deps.Storage`) | A07 |
| Ports and adapters per module (`domain/`, `ports/`, `infra/`), use-case types, or a DI container | A second architecture beside the module layout | Pass `deps.Deps` to `Register`; IO behind a small interface (`docs/architecture/0005-dependency-direction.md`) | A05, A06, A07 |
| An HTTP framework, `database/sql` driver, or ORM (`gin`, `chi`, `gorm`, `sqlx`) | `arch` and `depguard` fail; a second way to do the same job | `net/http` `ServeMux`, pgx, sqlc | A06, D04 |
| Faking the database in a test | Tests pass while SQL, constraints, and locks are wrong | The real test Postgres through `dbtest` | T04 |
| A second `pgxpool.Pool`, or a Redis client built in a module | A second pool; connections leak; config drifts | Take the pool and client from `deps.Deps` | A06 |
| A hand-written copy of a wire type in Go, in `apps/web`, or in `packages/shared` | Two copies drift; the frontend and backend disagree silently | Define it in `packages/contract/openapi/`; use the generated types | H01 |
| Editing `store/` or `internal/contract/api.gen.go` by hand | The next `sqlc generate` or `generate` erases it; the gate fails | Change `queries.sql` or the spec, then generate | D06, H01 |
| A required `version` made optional by a copy of the create schema | The lock check stops | A separate request schema that requires `expected_version` | H01, D12 |
| A route that skips `d.Validate` | Any shape reaches the handler; BSEC002 fails | Chain `d.Validate` after `RequirePerm` on every route | H02 |
| `json.NewDecoder(r.Body).Decode` before `d.Validate` ran | No validation; any shape reaches the service | Decode only after the validator; decode into the generated type | H02 |
| `w.Write` or `json.NewEncoder(w)` in a handler | Breaks the envelope the frontend parses | `httpx.WriteSuccess`; return an `*httpx.AppError` | H05 |
| `map[string]any` or `any` for domain data | Type checking stops at that value | The generated or row type | G01 |
| Returning the store row from the service | Internal columns leak; contract tied to the table | Map the row to the contract type | H04 |
| Business logic in the handler | Cannot test without HTTP; duplicated across endpoints | Handler: read input → service → activity log → `WriteSuccess` | A04 |
| SQL in a handler, or a service that decides with `http.ResponseWriter` | Layers blur | SQL in `queries.sql`, rules in the service | A04 |
| A module importing another module | `arch` fails; the boundary disappears | A shared primitive in `platform`, or a job | A02 |
| `SELECT` to check, then `INSERT` | Race between the two statements (TOCTOU) | Insert, catch SQLSTATE `23505`, map to a business error | E03 |
| Read balance → compute in Go → write balance | Lost updates under concurrency | `UPDATE … SET x = x - $n WHERE x >= $n` and check the affected rows | D08 |
| A store call inside a `for` loop over rows | N+1 queries | `= ANY(@ids::text[])`, a join, `unnest`, or `pgx.Batch` | D09 |
| A single-row write per CSV row | One round trip per row; long transactions | One `INSERT … SELECT FROM unnest(…) ON CONFLICT` per chunk | D09 |
| `fmt.Sprintf` to build SQL | SQL injection; BSEC003 fails | A named query in `queries.sql` with `sqlc.arg` | D04 |
| `ORDER BY` built from the query string | Arbitrary columns; errors and data probing | A spec `enum` and a fixed `CASE` branch in SQL | D05 |
| `float64` arithmetic on money or quantities | Rounding errors | `numeric` in SQL and an exact decimal in Go | D07 |
| `status string` | Typos compile | A Postgres enum + spec enum + generated constants | G12 |
| Calling the pool inside `db.InTx` | The write runs outside the transaction; a rollback leaves it behind | Use `store.New(tx)` for every call | D03 |
| Outside I/O (storage, HTTP) inside `db.InTx` | Locks stay held while the network waits | I/O before the transaction or after the commit | D03 |
| `RequirePerm` only on a parent mux | Sub-routes slip through | `RequirePerm` in the chain of every route | S01 |
| Forgetting the activity log in a mutating handler | No trace of who changed what; no tool catches it | `activity.Writer.Log` after the service call, and a route test | S02 |
| Storing `status`, `created_by`, or a price sent by the client | The client sets its own price or approves its own document | Leave the field out of the request schema; the service sets it | S10 |
| Idempotency only in the frontend (a disabled button) | A retry or a second tab still posts twice | `idempotency_key` + request hash + a unique scope/key in the effect's transaction | S11 |
| Updating or deleting a posted record | History changes after the fact | A reversal or correction row that references the original | S13 |
| An invariant checked only in the service ("number is free") | Parallel requests both pass | `UNIQUE`, partial unique index, or `CHECK`, mapped to an error | D13 |
| Inserting a job after the transaction when it must not be lost | The process can die between commit and insert | `InsertTx` in the same transaction | J02 |
| A worker that trusts its `Args` | A stale or crafted payload runs unchecked | Validate the `Args` first; `river.JobCancel` on a bad payload | J06 |
| `go func() { … }()` for work that must happen | The error and the work are lost on restart | A River job | C03 |
| `http.Get(url)` or a client without a timeout | A hung provider holds a goroutine and a connection | `http.NewRequestWithContext` and a client `Timeout` | C04 |
| `fmt.Println` or the `log` package | No level, no structure, noise in production | `slog.InfoContext(ctx, msg, "key", value)` | G03 |
| An ignored error (`_ = f()`) with no reason | A failure is invisible | Handle it, or log it with a reason comment | G06 |
| A CORS or security-header middleware on the API | The browser must not call the API; it hides a BFF bug | Fix the BFF; keep the API on `127.0.0.1` | S07 |
