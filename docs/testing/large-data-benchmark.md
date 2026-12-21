# Large-data benchmark

**Pattern (no HRIS implementation yet).** HRIS has no benchmark harness and no benchmark report
folder. This playbook sets the rules for the first one.

History: the ERP-FLAMBOYAN snapshot had a benchmark harness for the TypeScript API. It was
removed before the Go API (ADR 0014, ADR 0020). Do not look for its commands.

## Rules for a benchmark

- It is manual. No CI job and no `go test` run starts it. Never claim latency or throughput from
  a CI run (`docs/conventions/testing-policy.md`).
- It loads deterministic fixtures of 1,000,000 or more rows into a local `_test` database on a
  separate PostgreSQL instance, never on the development database.
- Before a fixture fixes rows per key, measure the density on real data and cite it (L345).
- The guard refuses a database name without `_test`, a name without `bench`, a remote host, and
  the development target.
- Set a pass or fail threshold per flow class (list or detail, write, report, import) before the
  run. Record the PostgreSQL profile, the Go version, the row counts, the query plans, and the
  integrity checks in the report.
- On macOS, put the data directory in a folder whose name ends in `.noindex`, so Spotlight does
  not index it during a run (L299).
- Write a trial report to `/tmp/<topic>/`, or overwrite the generated report. Never delete its folder under `docs/` to clear a run (L300).
- Stop other heavy work on the machine before a run.

Candidate flows for HRIS: the activity log list (page 1, a deep page, `description` and `email`
search) and the user list. Add a flow only when its module exists.
