# Security review: name tidy-up, track be (T14)

Date: 2026-12-25 · Branch: `feature/name-tidy-up-be` (fork SHA `8d44f5b0`, head `b032a08c`) · Reviewer: BE self-review (solo mode, `claude:claude-sonnet-5-5`). The CODE review by another model family is a separate gate that the orchestrator runs.

Scope: apps/api/internal/platform/nametidy, apps/api/internal/platform/hrsettings, apps/api/internal/platform/rbacadmin, apps/api/internal/modules/employee, apps/api/internal/modules/me, apps/api/internal/modules/user, apps/api/internal/modules/rbac, apps/api/cmd/nametidy
Skill: backend-security-review
Findings: none open. Observations O1 to O3 are recorded below; none is a finding of a rule.
Remediation: none needed for the first review. CODE review round 1 changed three security-relevant files after it (commits 8b5132cf, d20ee0af): `cmd/nametidy` now stages the report in a private 0700 directory under /tmp and publishes it with `Root.Link`, which refuses an existing name, so the command never replaces or removes an entry it did not create (BR81); the six scan queries moved to sqlc (D04); `employee.Create` returns the first answer of a replay before it applies a rules read error (S11).
Re-review: After those commits the checks ran again on the final code: `go build ./...` exit 0; `go vet` on the touched packages exit 0; `gofmt -l` prints nothing; `go tool golangci-lint run` on the four touched module and command trees: 0 issues; `go tool sqlc diff` exit 0; `go test ./internal/archtest/` ok. The new path is a hard link inside /tmp that Root resolves, so a symlink swap cannot leave /tmp (the test TestBR81_SymlinkSwapBeforeTheOpenWritesNothingOutside stays). Cheap local checks of the first review ran after its last source commit: `bun run --cwd apps/api typecheck` (go build ./...) exit 0; `go vet` on the eight touched packages exit 0; `gofmt -l apps/api/internal apps/api/cmd` prints nothing; `go test ./internal/archtest/` ok. `bun run check:security`, `bun run --cwd apps/api vulncheck`, golangci-lint, and all database tests are CI only (user decision 2026-12-23, temporary deviation, re-confirmed 2026-12-24). The orchestrator or CI records their output. This track adds no dependency, so `check:audit` does not apply. CODE review round 1, part B (ntbe-r1 s7 to s12) changed two product paths. The RBAC service takes the rules date from `Config.BusinessTimeZone`, not the process zone (s8-F1). The `name_tidy.rules` loader checks the stored value against the catalog schema before it builds the rules, and it reads a whole number written as `3.0` (s10-F1, s10-F2); a stored value that breaks the schema still ends a name write with a 500 and no write (BR79). No new input, route, query, or permission exists. Checks after the last commit: `go build ./...` exit 0; `go vet` on the touched packages and `./cmd/...` exit 0; `gofmt -l apps/api/internal apps/api/cmd` prints nothing; `go tool golangci-lint run` on the seven touched trees: 0 issues; `go test ./internal/archtest/` ok; `go test ./internal/platform/nametidy/` ok. The database tests stay CI only. CODE review round 2 changed two more product files. `cmd/nametidy/report.go` now makes the private staging directory in the parent directory of the final name, not directly under /tmp, so the hard link stays on one mount (s2-F1). The parent opens through `os.OpenRoot("/tmp").OpenRoot(parent)`, so a symlink that leaves /tmp is still refused, the link still refuses an existing name, and the command removes only entries that it made; the test TestBR81_SymlinkSwapBeforeTheOpenWritesNothingOutside stays. `user/service.go` gains a nil test hook that reports the full name given to `accountadmin.Create`; it holds no secret and is nil in production. Checks after the last commit: `go build ./...`, `go vet` on the touched packages, `gofmt -l`, `golangci-lint` on the five touched trees (0 issues), and `go test ./internal/archtest/` all pass. The database tests stay CI only.
Status: PASS

## Checklist (plan T14)

| Check | Result | Evidence |
| --- | --- | --- |
| No name in a log line (AC168, AC173, S03, S26) | Pass | The added `slog` calls are in `cmd/nametidy/main.go`. They carry only `batch_size`, `counts_only`, `collision_groups`, column name, and counts. No call carries a value, an id, or a name. The report lines go to the report writer, not to the logger |
| 500 on a missing value leaks no text (E04, AC168) | Pass | Every path wraps the loader error with a fixed prefix (`employee:`, `me:`, `user:`, `rbac:`) and returns a plain `error`. `httpx` maps a plain error to the fixed 500 body. The loader messages hold the key name and a number, never a stored name. The command prints one fixed line: "cannot read the rules name_tidy.rules (is there a value?)" |
| The command has no HTTP route (S24, BR81) | Pass | `cmd/nametidy` has no `net/http` import, no mux, no listener. `internal/app/app.go` has no diff against the fork SHA |
| Lock order of the position check (D14, `lockorder` archtest) | Pass | `CreatePosition`, `UpdatePosition`, and the import chunk take `POSITION_ORDER` first. The key check runs under that lock and takes no further lock. The rules are read before the transaction (no read of Settings inside the lock). `go test ./internal/archtest/` passes |
| Scope and IDOR of the five paths unchanged (S01, S05) | Pass | No route, middleware chain, or `x-permission` changed (`routes.go` diffs: `user` adds only the policy to the handler, `rbac` only the service wiring). `me` writes the row of `accountID` from the token only. T10 and T11 tests name the cases: out-of-scope administrative PATCH answers 404 and keeps the name; out-of-scope user profile PATCH changes no name (DB tests: CI) |
| S02: the activity line of each path is unchanged | Pass | The diff adds and removes no `activity.Writer` call and no description text in production files (checked by a scan of the added lines in the diff) |
| The tidy is one linear pass (AB42) | Pass | `nametidy.Tidy` reads `strings.Fields` once, one loop for the fixed-word and lower-case check, one loop to write. `Key` and `hasLowerEvidence` and `isShortCapitals` scan each word once. No regular expression, no nested scan over the input. T8 has the 10,000-space and 100,000-letter cases |
| BR78 cumulative diff | Pass | `git diff --name-only 8d44f5b0..HEAD -- apps/api/migrations apps/api/internal/seed ':(exclude)apps/api/internal/seed/name_tidy_test.go' packages/contract apps/api/internal/contract apps/api/internal/platform/rbac apps/api/internal/app/app.go` printed nothing (exit 0). The base is the fork SHA, the first commit of this track. Positive control: the same command with `-- apps/api/internal/platform/nametidy` printed four files (`key.go`, `key_property_test.go`, `nametidy.go`, `nametidy_test.go`) |
| BR81 open check | Pass | `rg -n -e "os\.Create\(" -e "os\.OpenFile\(" apps/api/cmd/nametidy` printed nothing. `rg -n -e "OpenRoot" apps/api/cmd/nametidy` found `report.go:78` and a comment (exit 0). The file opens only through `os.OpenRoot("/tmp")` and `Root.OpenFile` with `O_CREATE\|O_EXCL`, mode 0600 |

## Other checks

- **SQL (D04, D09):** The command holds six fixed query strings. No input reaches the SQL text. They use keyset reads (`id > $1 ORDER BY id LIMIT $2`), so there is no N+1 and no table in memory. The new `ListPositionNames` query (rbac, rbacadmin) is a fixed query with no input.
- **Read-only (BR80):** The whole run is one `REPEATABLE READ` and `READ ONLY` transaction. A write fails at the database.
- **Report privacy (BR81, AB44):** `%q` quotes control characters, so a name cannot forge a report line. `--counts-only` and the terminal counts print no name, no id, and no member. A failed run calls `discard`, which closes and removes the partial file. A path outside `/tmp`, `.` and `..` is refused before the open.
- **Input (H02, H03):** The request schemas are unchanged (frozen contract). The route limits of 200 and 100 characters stay in the spec.
- **Settings parameter (BR71, BR79):** The value schema has `maxItems` 200, `maxLength` 30, a range of 0 to 10, and a pattern that refuses white space, separators, and control characters. The loader checks the range again and has no default.
- **Fraud and integrity (S10 to S14, D12 to D14):** The paths add no money, balance, or document state. The employee create hashes the raw payload for the idempotency key, so a replay of the same raw request matches (S11 unchanged). The position key check runs under `POSITION_ORDER`, and the SQL `PositionNameTaken` check stays as a second guard.
- **Jobs (J04, J06):** The two import jobs read the rules once at the start. The args carry no new field. The rbac position job checks the match key again inside the lock.
- **Secrets (S04, S07):** No new variable, no secret, no dependency.

## Observations (no rule violated)

- **O1.** `user` `updateProfile` reads the tidy rules before `refuseRealActor` and the scope check. A missing rules value on an out-of-scope id answers 500 and not 404. The route is permission-gated, the 500 holds a fixed text, and no data leaks. Accepted.
- **O2.** `PositionNameKeyTaken` reads every position name under the lock. The table is small and the read is one query, not one per row (D09). Accepted; the import already read all names.
- **O3.** The plan wording for T10 about an account name check cannot be tested: `accounts` has no `full_name` column (the `me` path writes `users.first_name` and `users.last_name`). Records task (ARC): reword the plan or the employee docs. No code change.

## Coverage (owasp.md summary)

- Idempotency, race, N+1: no new money path; position race covered by `POSITION_ORDER`; no N+1 (keyset reads, one list read).
- API1 BOLA, API5 function level: unchanged routes and chains (found: none).
- API3 property level, API4 resource use: schemas frozen; the command is bounded by batch size and a bucket cap.
- A03 injection: fixed SQL only (found: none).
- A09 logging: no value in any log line (found: none).
- API7 SSRF, API10 third-party calls, API8: n/a, no outbound call.
- A04, A06 (components): n/a, no dependency change.

## Abuse-case walk

| Path | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 size | 6 posted | 7 file/CSV |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Employee create and edit | ok (name only, server tidies) | ok (raw-payload idempotency) | ok (chain unchanged) | ok (404, T10) | ok (linear, schema limits) | n/a | n/a |
| `me` profile | ok (actor from token) | ok | n/a (self-service, S01 exception) | ok (own row only) | ok | n/a | n/a |
| User create and profile | ok | ok | ok (chain unchanged) | ok (404, T10) | ok | n/a | n/a |
| Position create, rename, import | ok | ok (lock and key check) | ok | n/a | ok | n/a | ok (import cells pass through the tidy; the AB45 cases are in the T8 tests) |
| `cmd/nametidy` | n/a (no input but flags) | ok (read-only) | n/a (no route) | n/a | ok (batch, bucket cap) | n/a | ok (`%q` output, `/tmp` root) |
