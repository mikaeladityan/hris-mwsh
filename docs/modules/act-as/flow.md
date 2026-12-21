# Act-as — Flows

## Session lifecycle

```mermaid
stateDiagram-v2
    [*] --> active: start (grant or system account, BR4/BR5)
    active --> active: resume after reload (new token, same sid)
    active --> ended: Kembali ke akun saya
    active --> ended: new start by the same actor (replaced)
    active --> ended: expires_at reached (60 min)
    active --> ended: BR10 check fails on a request
    ended --> [*]
```

| Transition | Who | Guard | Side effects | Status |
|---|---|---|---|---|
| none → active | grantee or system account, with its own token | BR4 or BR5 in the database; target active | Redis key set (replaces an old one); activity log `LOGIN` "Mulai act-as sebagai <target email> sampai <HH:mm>" (BR11); an old session gets its end entry "(diganti)" | implemented |
| active → active (resume) | the same actor, own token | the Redis key exists; BR10 check passes | new token with the same `sid` and `expires_at`; activity log `LOGIN` "Lanjut act-as sebagai <target email>", because a new token was issued (be security F2, option a; convention R002) | implemented |
| active → ended (manual) | the actor, own token or act-as token | the Redis key exists | key deleted; activity log `LOGOUT` "Selesai act-as sebagai <target email>" | implemented |
| active → ended (expiry) | the web app at `expires_at` (own token), or the first request with the expired act-as token (`authenticate`) | the key holds an `expires_at` in the past | the first of the two paths deletes the key (compare-and-delete) and writes `LOGOUT` "… (waktu habis)"; the other finds no key. After an act-as 401 the web app also sends `DELETE` with the own token (best effort). A closed app writes nothing, and the key expires one day later; the start entry holds the end time (Q21). A `DELETE` after that TTL finds no key: 200 with `ended: false`, no entry | implemented |
| active → ended (BR10) | any request of the session | grant revoked; actor or target not active; Division, Jabatan, or `rank` no longer eligible | compare-and-delete of the key; 401 `ACT_AS_ENDED`; activity log `LOGOUT` "… (tidak berhak lagi)" only from the request whose delete succeeds | implemented |

Start and end entries use the existing `LOGIN` and `LOGOUT` values of `LogActivities`, so the
enum needs no migration. Their `email` is the actor's email (BR12).

## Main flow — start and a request

```mermaid
sequenceDiagram
    actor U as Grantee (Budi)
    participant W as apps/web
    participant A as apps/api
    participant R as Redis
    participant D as Postgres
    U->>W: Manage User, row "Act-as" on Sari, Mulai
    W->>A: POST /me/act-as/session (own token)
    A->>D: read grant, Division tree, ranks, statuses (BR4)
    A->>R: SET act-as:session:<budi> {sid, sari, expires_at} EX ≤ 3600
    A->>D: activity log LOGIN (email budi, "Mulai act-as sebagai sari… sampai 10:00")
    A-->>W: 201 act-as token (sub sari, act {budi, sid}), expires_at
    W->>A: GET /me (act-as token) → Sari's user and permissions
    U->>W: edits a record
    W->>A: PATCH … (act-as token)
    A->>R: GET act-as:session:<budi>, compare sid
    A->>D: re-check BR4, read Sari's permission keys (BR10, BR6)
    A->>A: requirePerm with Sari's keys, then forbidActAs on a listed route (BR7, BR8)
    A->>D: write, then activity log with email budi and prefix act-as sari (BR12)
    A-->>W: 200
```

## Activity log identity

`logActivity` reads `c.get("user")`. In act-as, it writes the actor's email and prefixes the
description with `[act-as <target email>] ` (BR12). The 255-character limit still applies; the
prefix comes first, so a long description loses its end, not the prefix.

One audit identity serves every logging path. It is built from the request user: `email` is
`act.email` when `act` is set, else `user.email`; `actAsTargetEmail` is the target's email in
act-as, else absent. The activity logger applies BR12 from this identity.

- `logActivity(c, …)` builds it from `c.get("user")`.
- `logActivityFor` and `logActivityForTransaction` take the identity instead of a bare email
  where a request user exists. Callers today: `forecast/internal/forecast.reset.shared.ts`,
  `forecast/rm/internal/rm-forecast.reset.shared.ts`, `purchase/po/receipt/receipt.service.ts`,
  and `me/sso/sso.service.ts` (`grep -rn "logActivityFor" apps/api/src/modules`, 2026-11-17).
  Login, logout, OIDC, and the integration API have no act-as session and keep a bare email.
- Queued work: three job payloads feed the logger today. The forecast FG and RM run jobs
  (`forecast/run/queue/run.worker.ts:40-43`, `forecast/rm/run/queue/run.worker.ts`) and the
  activity log clean job (`src/queues/activity-log.queue.ts:22-24`, `activity-log.processor.ts:49`).
  `actorEmail` stays the request user's email (the target in act-as), because the RM run worker
  also passes it to the service as the business identity (`forecast/rm/run/queue/run.worker.ts:32`).
  Each of the three payloads adds an optional `actAsActorEmail` (the real actor). The worker builds
  the audit identity from both. Other payloads with `actorEmail` set business fields only
  (`created_by`), so they need no change (plan, 2026-11-17 caller sweep).

Business records keep the target's identity (for example `created_by`): that is the purpose of
act-as (Q18).

## Jobs and cross-module calls

| Name | Queue (`src/config/queue.ts`) | Trigger | Lock / idempotency key | Retry | Status |
|---|---|---|---|---|---|
| none | – | – | – | – | – |

| Caller | Callee | Why | Status |
|---|---|---|---|
| `authenticate` (`src/middleware/auth.ts`) | act-as resolution in `src/lib/rbac/` (Redis + Prisma) | BR6, BR10 on every act-as request | implemented |
| `user` list service | the same eligibility helper | `can_act_as` per row (BR13) | implemented |
| `me/act-as` service | the same eligibility helper | start, targets, resume | implemented |
| PO approval, candidates, QC handover, `me`, `me/sso` routes | `forbidActAs` middleware | BR7, BR8 | implemented |
| `forecast` run jobs | job payload carries the audit identity | BR12 for queued work | implemented |

The eligibility helper reuses `descendantIds` (`src/lib/rbac/division-tree.ts`) and the `rank`
comparison of `canDecide` (`src/lib/rbac/approval-hierarchy.ts:59-60`), with the granted
Divisions in place of the actor's own Division.
