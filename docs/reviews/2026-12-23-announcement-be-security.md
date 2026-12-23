# Security review: announcement (be)

Branch: `feature/announcement-be`. Plan: `docs/plans/2026-12-22-announcement.md` (track `be`, tasks T9 to T23, T46). Reviewed range: `44bd96d..HEAD` (the merge base with `staging` to the T23 commit).
Reviewer: claude:sonnet (the worker that built the track; self-review, task T24). The CODE gate is a separate review by another model family.

Scope: apps/api
Skill: backend-security-review

The track adds one module (`apps/api/internal/modules/announcement`), one platform package (`apps/api/internal/platform/announcementread`), three self-service routes in `apps/api/internal/modules/me`, four River workers and three periodic jobs, and one migration (`00027_announcement.sql`).

Routes reviewed: 16 HR routes of `announcement/routes.go`, 3 routes of `me/routes.go`. Workers reviewed: `announcement_publish_due`, `announcement_expire_due`, `announcement_notify`, `announcement_remind`.
The security scan (`bun run check:security`, BSEC001 to BSEC004), `govulncheck`, and `check:audit` run in CI. This review ran no scan locally (the orchestrator rule of this sprint). The result of CI is the evidence for the scan.

## Business rules without a test (checklist 0)

Every BR that the track implements has a test that names it (the AC to task map of the plan). Open gaps:

1. **Rate limit of the acknowledge route (S15)**: chained with `middleware.RateLimit` (30 a minute for each account) and a body limit of 4 KiB. The limiter is off under `Env=test` (L190), so no test shows the 429. The plan assigns this case to a later QA black box case.
2. **Act-as block of routes 8 to 12**: covered by the shared `noActAs` wrapper and the test of routes 1 to 7. No route test sends an act-as token to routes 8 to 12. Disposition: accepted, same wrapper (see finding 3).

## Findings

No must-fix finding. Two should-fix findings, both fixed or accepted below. Three nits.

1. **should-fix, accepted, `announcementread/acknowledge.go` (S10)**: `Acknowledge` takes the account id as an argument and the activity line uses the user of the context. A caller that passes an account id different from the context user would write the row of one account and the line of another. The only caller is `me/announcement.go`, which passes `user.ID` of the same request. Disposition: accepted; documented in the function comment. The CODE review should keep the two values tied if a second caller appears.
2. **should-fix, fixed in T20, `announcementread/acknowledge.go` (S13, BR15)**: the first draft of the 409 read the visible version before the lock, so a publish that finished while the request waited would have named the old version. Disposition: fixed. `currentConflict` reads the visible version again after `FOR SHARE`. Test: `TestAcknowledgeWaitsForAPublishThatSupersedesTheVersion`.
3. **nit, `announcement/routes.go` (S01)**: the check of the publish key is literal. The catalog says `announcement:publish` depends on `announcement:manage` and `announcement:manage` depends on `announcement:read`, and the catalog applies at role assignment. A role stored before the dependency rule could hold `announcement:manage` without `announcement:read` and would get 403 on the reads. Disposition: accepted. Test `TestEveryRouteAnswers401WithoutATokenAnd403WithoutTheKey` shows the literal behavior (a 403, never a wider access).
4. **nit, `announcement/jobs_due.go` (DD4)**: the notice "schedule cancelled" is an in-app row only; there is no Web Push for it, because the worker has no pusher in that path. Disposition: accepted, no security impact.
5. **nit, post-lock contract change**: `form-config` gained the response 422 (commit `2897c84`, plan note N17) and `RequestRolePermission.permissions` gained `maxItems 22` (`df9046e`). Both are additive or a bound that matches the catalog. Disposition: accepted, recorded by ARC.

## Checklist coverage

### 1. Authorization (S01, S05)
- Every HR route chains `Authenticate`, `RequireActive`, the permission check, an optional body limit, `Validate` (`announcement/routes.go:20-60`). Reads use `announcement:read`. Writes use `announcement:manage` behind `ForbidActAs`. The five transitions use `announcement:publish` behind `ForbidActAs`. The three form helpers use `announcement:manage`. No route is public.
- The three self-service routes in `me/routes.go` have no `RequirePerm` (the S01 exception: the rows are the own rows of the token account). Only the acknowledge route changes data, and it refuses act-as.
- Company scope (ADR 0035): `rbac.CompanyScope` is read on each request. An announcement out of scope and an unknown id answer the same 404 body (tests `TestOutOfScopeAnswersTheSame404OnEveryRoute`, `TestTransitionRoutesRespectTheCompanyScope`). A full-scope actor sees every announcement (fix `604c383`).
- Own scope: the employee is read from the token account (`employees.account_id`), never from a request value. The recipient row is read with `(announcement_id, employee_id)`. No route takes an employee id or an account id (tests `TestAcknowledgeRouteRefusesABodyWithAnEmployeeIDWith422`, `TestNoOwnAnnouncementRouteTakesAnEmployeeID`). An account with no employee, a stranger, a draft, an archived row, and an unknown id answer the same 404.
- The actor of a write comes from `auth.UserFrom(ctx)` (S10).

### 2. SQL (D04, D05, D09)
- All SQL is in `queries.sql` files (`announcement`, `announcementread`) and generated by sqlc. No SQL string is built in Go. The sort of the HR list is a whitelist enum. `sqlc diff` is clean.
- No query runs in a loop over rows (D09). The own list is one statement with a lateral join for the visible version and a lateral probe for the own acknowledgement. The jobs run one statement for each version inside the per-version transaction, bounded by a batch limit of 100 (due jobs) or 500 (reminders).
- Plans (S22): the own list uses `announcement_recipients_employee_id_announcement_id_idx` and a top-N sort (`announcementread/explain_test.go`). The recipient list and counts have their plans in `explain_test.go` of the module.

### 3. Input (H02, H03, S06)
- The request validator of the OpenAPI spec runs on every route. The acknowledge body accepts `version_id` and `content_hash` only. A key such as `employee_id` answers 422.
- Body limits: 256 KiB on the draft writes, 4 KiB on the acknowledge route. Limits of the text (200 and 20,000 characters) are table checks too.
- The cursor of the own list is base64url JSON with the keys `p`, `t`, `i` only; unknown keys, a bad `p`, an empty or long id, and trailing data answer 422. It holds no personal data (test).
- The text format is a closed Markdown grammar checked at the publish (`markdown.go`); a link with another scheme than the allowed list answers 422.

### 4. Data exposure (H04, E04, S03)
- Responses are built from the generated contract types. The HR detail and the own detail carry no password, token, or internal field.
- The 404 of every self-service and scope check uses one message and one body shape.
- The 409 `VERSION_NOT_CURRENT` detail names the visible version id and number to a recipient of that announcement only.
- The activity log holds no title or body (BR25, AC44). An acknowledgement line holds the employee number and the version number only.

### 5. Configuration (S04, S07, S08)
- No secret, token, or credential in code, tests, or docs. No new environment variable. The limits are Settings parameters read at run time (BR25).
- No new Go or Bun dependency.

### 6. Jobs and integrations (J04, J06, C04)
- Job args hold ids only (J04): `NotifyArgs` has an announcement id, a version id, and the last recipient id.
- The notify chunk is unique by args, writes its notifications, inserts the next chunk, and completes itself in one transaction (`river.JobCompleteTx`). A failure leaves the publish as it is, and River retries (3 attempts).
- The due jobs and the reminder job are periodic with fixed ids, unique by active state, and bounded by a batch limit. One failed version does not stop the others.
- The notification text comes from Settings templates. A template with no version fails the notify run closed (a retry), and skips only the schedule-cancelled notice.
- No outbound HTTP call is made by this track. Web Push goes through the existing `notify.Pusher` and its fan-out job.

### 7. Organization scope (S09)
- The company access list is the scope of the HR side (ADR 0035). An announcement with no company filter is visible only to `company:access:all`. The recipient snapshot never leaves the audience.

### 8. Fraud and integrity (S10 to S19, D12 to D14)
- Idempotency (S11): publish, schedule, expire, and archive take `idempotency_key`. The key is for each actor, and the request hash binds it to one payload. Tests: replay, another payload, parallel keys, a held request lock.
- Races (T07): the first publish claims the recipient snapshot with one conditional UPDATE under the announcement row lock (AC49). The acknowledge inserts with `ON CONFLICT DO NOTHING` and the loser re-reads and compares hash and account (L393). Parallel tests: 8 acknowledgements give one row; the expire action and the job give one effect; the cancel and the publish job give one effect; two reminder runs send each reminder once.
- Lock order (D14): the request advisory lock, the `announcements` row `FOR UPDATE`, then the version row. The acknowledge takes the version row `FOR SHARE` only. The jobs take the announcement row first. A held-lock test shows that a share lock delays the supersede and that the acknowledge waits for a publish.
- Append-only data (S17): the recipients and the acknowledgements refuse update and delete by trigger. The acknowledgement row proves the exact version, hash, and account by composite foreign keys (AC51 tests).
- Separation of duties (S13): publish needs its own key, which is not implied by `manage` in the check.

### 9. Identity, outbound calls, cost, surface (S20 to S26)
- Rate limit (S15): the acknowledge route has a per-account limiter. The list and detail routes have the global limits only. Disposition: accepted; they read the own rows through an index and a `take` of at most 20.
- Resource bounds (S22): `take` at most 20 (own list) and the paging window of the HR lists; the audience cap `announcement.max_recipients` (schema ceiling 20,000); the notify chunk is 100; the job batches are 100 and 500.
- No file upload and no outbound request from the product in this track.

## Coverage (owasp.md)

- Idempotency: checked (item 8).
- Race conditions: checked (item 8), with parallel and held-lock tests.
- N+1: checked (item 2).
- OWASP Top 10:2025: A01 (access control) checked in items 1 and 7. A03 (supply chain) n/a, no new dependency. A04 (insecure design) checked in item 8. A05 (misconfiguration) checked in item 5. A06 (vulnerable components) runs in CI (`vulncheck`, `check:audit`). A09 (logging) checked in item 4. The rest n/a for this track.
- OWASP API Top 10:2023: API1 (object level authorization) checked in item 1. API2 (authentication) unchanged. API3 (property level) checked in items 3 and 4. API4 (resource consumption) checked in item 9. API5 (function level) checked in item 1. API6 (sensitive business flows) checked in item 8. API10 (unsafe consumption) n/a.

## Checked, no issue
- Authorization: every route has its chain and key; own scope and company scope answer the same 404.
- SQL and N+1: sqlc only; plans use indexes; the jobs are bounded.
- Integrity: idempotency, races, lock order, and append-only data have tests.
- Jobs: ids only, unique args, transactional completion, fixed periodic ids.

## Remediation

1. Finding 2 fixed in T20 with a test.
2. Findings 1, 3, 4, and 5 accepted as written above; no code change.
3. The CODE reviewer decides on the missing 429 test (gap 1) and the act-as test of routes 8 to 12 (gap 2).

Findings: 0 must-fix, 2 should-fix (1 fixed, 1 accepted), 3 nits (accepted).
Remediation: finding 2 fixed and tested; the others accepted with no change.
Re-review: not required; the fixed finding has a test and no later commit touched `acknowledge.go`.
Status: PASS
