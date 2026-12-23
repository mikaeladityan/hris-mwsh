# Privacy notice — API

Base path: `/api/app/privacy-notice`. Self-service routes live under `/api/app/me/privacy-notice` (design round 1 decision, ADR 0038). The browser never calls them; the BFF does (ADR 0033).
Every item is `planned`. The wire contract is the OpenAPI spec in `packages/contract/openapi/`. Rules: [README](README.md). Fields: [data.md](data.md). Screens: [ui.md](ui.md).

## Conventions

- Every route chains Authenticate → RequireActive → RequirePerm → Validate (S01). The two routes in `modules/me` are self-service: no `RequirePerm`, own employee only (S01, S05). Every mutating route writes the activity log (S02).
- A version whose audience has a company outside the account scope answers 404, and a list leaves it out (BR18, ADR 0035).
- A list takes `page` (default 1) and `take` (default 25, max 500, ADR 0026). A list answers `data` with `items`, `total`, `page`, `take`, and `query`, the same as the other modules (D10). The contract lock follows this shape.
- The logic of the acknowledgement lives in `platform/privacynotice`. The `me` handler only calls it (A02, A08).

## Endpoints

| # | Method and path | Permission | Success | Errors | AC |
|---|---|---|---|---|---|
| 1 | `GET /versions?scope&search&status&company_id&page&take` | `privacy-notice:read` | 200 list with `counts` | 401, 403, 422 | AC1, AC11 |
| 2 | `POST /versions` | `privacy-notice:manage` | 201 | 401, 403, 404, 422 | AC1, AC11, AC31 |
| 3 | `GET /versions/{id}` | `privacy-notice:read` | 200 | 401, 403, 404 | AC1, AC6, AC10 |
| 4 | `PATCH /versions/{id}` | `privacy-notice:manage` | 200 | 401, 403, 404, 409 `NOT_DRAFT`, 422 | AC1, AC31 |
| 5 | `DELETE /versions/{id}` | `privacy-notice:manage` | 204 | 401, 403, 404, 409 `NOT_DRAFT`, 409 `ALREADY_SUBMITTED` | AC1 |
| 6 | `POST /versions/{id}/submit` | `privacy-notice:manage` | 200 | 401, 403, 404, 409 `NOT_DRAFT`, 409 `IDEMPOTENCY_KEY_REUSED`, 422 `WORKFLOW_STEP_NO_APPROVER`, 422 | AC2, AC6, AC9, AC34 |
| 7 | `POST /versions/{id}/steps/approve` | any of `review:security`, `review:legal`, `approve` (the step key is checked in the service) | 200 | 401, 403 `SELF_APPROVAL`, 403, 404, 409 `STEP_NOT_CURRENT` | AC2, AC4, AC5, AC10 |
| 8 | `POST /versions/{id}/steps/reject` | same as 7 | 200 | 401, 403, 404, 409 `STEP_NOT_CURRENT`, 422 | AC3 |
| 9 | `GET /api/app/me/privacy-notice` | none (self-service) | 200 | 401 | AC12, AC13, AC21 |
| 10 | `POST /api/app/me/privacy-notice/acknowledgements` | none (self-service) | 201 first, 200 repeat | 401, 403 `ACT_AS_BLOCKED`, 404, 409 `VERSION_NOT_CURRENT`, 422 | AC18 to AC23 |

Reference data: existing lookups `companies`, `reference-lists/employee_type`, `reference-lists/privacy_change_category`.

## Request and response shapes

### 1. `GET /versions`

Query: `scope` (`all`, `waiting_me`), `search` (title), `status`, `company_id`, `page`, `take`. Row: `id`, `version_no` (null for a draft that was never submitted), `title`, `status`, `material`, `companies[]`, `current_step`, `published_at`, `ack_count`, `audience_count` (published only). Meta adds `counts.waiting_me`.

### 2. `POST /versions`

Body: `title` (1 to 200), `body` (1 to 20,000, plain text), `company_ids[]` (at least 1), `employee_type_ids[]`, `category_ids[]`. The version has status `DRAFT` and `version_no` null. The body must not contain a NUL byte. Answer: the version.

### 3. `GET /versions/{id}`

Answer: the fields above, `body`, `author`, `submitted_at`, `content_hash` (after the first submit), `steps[]`, `history[]` (all rounds), `approval_flow` (the preview for a draft: `steps[]` and `warnings[]` with `NO_ACTIVE_HOLDER`), `ack` (`ack_count`, `audience_count`, `not_acknowledged_count`; published only), `can_decide`.

### 4. `PATCH /versions/{id}`

Any of the fields of endpoint 2. A status other than `DRAFT` answers 409 `NOT_DRAFT`. The update is a conditional `UPDATE ... WHERE status = 'DRAFT'` (D12).

### 5. `DELETE /versions/{id}`

Only a draft that was never submitted (`version_no` is null and no step history). Otherwise 409. This is the only delete in the module, and it removes no evidence (D11).

### 6. `POST /versions/{id}/submit`

Body: `idempotency_key` (uuid). In one transaction the service:

1. Takes the lock of the request (the idempotency key) and checks `request_hash`.
2. Checks the draft: at least 1 category, at least 1 company, and the length limits.
3. Resolves the workflow version of `privacy_notice.publication` and checks every step for an active holder in the audience scope (BR5). A missing holder answers 422 `WORKFLOW_STEP_NO_APPROVER` with `step_order`.
4. At the first submit, takes the lock of the version counter and assigns `version_no` (BR1).
5. Computes `material` (BR6) and `content_hash` (the lower-case hex SHA-256 of the title, one NUL byte, and the body).
6. Sets `IN_REVIEW`, increments `submit_round`, copies the steps for the round, and writes the activity log.
7. Inserts the notification job with `InsertTx` (J02).

### 7. `POST /versions/{id}/steps/approve`

Body: none. One conditional `UPDATE` decides the current step. It needs the step `WAITING` and the status `IN_REVIEW`. The service checks that the account holds the key of the current step (or the escalation key after `due_at`). The author gets 403 `SELF_APPROVAL`. At the last step, in the same transaction, the service sets `PUBLISHED` and `published_at` and inserts the River job `privacy_notice_publish_notify` with `InsertTx` (BR7, BR16). The decision row is written in the same transaction (BR22).

### 8. `POST /versions/{id}/steps/reject`

Body: `reason` (1 to 500). The version returns to `DRAFT`. The decision row stores the step, the actor, the reason, and the time. The next submit starts a new round at step 1 (AC3).

### 9. `GET /api/app/me/privacy-notice`

Answer: `applicable` (false for an account with no employee), `required`, `compliant`, `grace_ends_on` (a date, or null: the published business date of the required version plus `privacy_notice.ack_grace_days`, the first date with `compliant` false; set only while the grace makes the employee compliant, so null with D = 0, for a new hire, after an acknowledgement, and after the grace), `required_version_id` (the latest published material version, or null), `version` (the current version to read and acknowledge: the latest published version of the audience, material or minor; fields `id`, `version_no`, `title`, `body`, `published_at`, `content_hash`) or null, `acknowledged_at` (of `version`, or null). The button is allowed only when `required` is true and `compliant` is false. The data comes from `platform/privacynotice` `Status` on the business date. The route answers 200 with `applicable: false` and 401 only for no session, so the shell banner can always call it.

### 10. `POST /api/app/me/privacy-notice/acknowledgements`

Body: `version_id`, `content_hash`. The body has no employee id; an unknown field answers 422 (BR12). The service finds the employee of the token account, refuses act-as with 403 `ACT_AS_BLOCKED`, and answers 404 without an employee. Order of the checks (BR13, BR14): (1) a row exists for this employee, this `version_id`, and this `content_hash`: answer 200 with that row, even when a newer version exists; (2) the `version_id` and the hash are the current version (the latest published version of the audience, material or minor): otherwise 409 `VERSION_NOT_CURRENT`, and the body names the current version; (3) an insert with `ON CONFLICT DO NOTHING` (D14): 201 for a new row, 200 with the existing row if a parallel request won. The acknowledgement of the latest version meets the required material version (BR10).

## Error codes

| HTTP | Code | When |
|---|---|---|
| 403 | `SELF_APPROVAL` | The author decides its own step. |
| 403 | `ACT_AS_BLOCKED` | An act-as session acknowledges. |
| 409 | `NOT_DRAFT` | The version is not a draft. |
| 409 | `ALREADY_SUBMITTED` | A submitted version cannot be deleted. |
| 409 | `STEP_NOT_CURRENT` | The step is not the current step, or the version is not in review. A holder of the key of a step that already closed also gets it (the loser of a parallel decision). |
| 409 | `VERSION_NOT_CURRENT` | The version or hash differs from the current required version. |
| 409 | `IDEMPOTENCY_KEY_REUSED` | The key was used with another body. |
| 422 | `WORKFLOW_STEP_NO_APPROVER` | A step has no active holder (BR5). |
| 422 | `NO_APPROVAL_FLOW` | No workflow version of `privacy_notice.publication` applies today, or it has no step. The code holds no default flow (D01). |

## Build decisions

These rules came up while the services were built. The README and the plan did not fix them.

- The author never counts as a holder of a step. The submit check, the notification, and the `waiting_me` count leave the author out.
- Every submit round sets `workflow_version_id` again, so a round follows the workflow version of its own submit.
- A rejected draft keeps its number and its hash. The next submit sets the hash again and starts a new round at step 1.
- `GET /versions` rows: `current_step` is the first waiting step of the current round (in review only). `ack_count` counts the acknowledgements of the version. `audience_count` is set for a published version only.
- The audience of a published version is the ACTIVE employees of its companies. When it lists employee types, an employee counts only when the effective assignment of today has one of them (the rule of BR9). `not_acknowledged_count` is the audience members with no acknowledgement of this version.
- `counts.waiting_me` counts the versions of the access scope whose current step the account may decide, whatever the other filters. A step key, or the escalation key after `due_at`, qualifies. The author never qualifies.
- `can_decide` is true only for a version in review, for a non-author account that holds the key of the current step (or its escalation key after `due_at`).
- The job args and the job kinds (`privacy_notice_publish_notify`, `privacy_notice_step_escalation`) sit in `modules/privacynotice`. T28 adds the workers.

## Reader for other modules

`platform/privacynotice` exposes `Reader.Status(ctx, db, employeeID, businessDate)` returning `required`, `required_version_id`, and `compliant` (BR15). The process builds one `Reader` with `privacynotice.New(settingsReader, zone)`: the Settings reader gives the grace days and the business time zone gives the published date. When nothing is required, `compliant` is true. The attendance module calls it. It is not an HTTP route. An account with no employee is never required.
