# Act-as — work as a lower-ranked account by grant

Status: implemented (`2026-11-17-act-as`, branch `feature/act-as`)

Commit `40f88c54` (2026-12-21) imported these module docs without the earlier plans, benchmarks, or QA reports. Dated sections keep the code paths and issue numbers of their date; the TypeScript paths ended with ADR 0031.

Owner modules: backend `apps/api/internal/modules/me/actas.go` (session, targets), `apps/api/internal/modules/user/grant.go` (grant), `apps/api/internal/platform/rbac/actas.go` (resolution, eligibility), `apps/api/internal/platform/httpx/middleware/guard.go`, `apps/api/internal/platform/activity/` (activity log writer); contract `packages/contract/openapi/paths/me.yaml` and `packages/contract/openapi/paths/user.yaml`; frontend `apps/web/src/features/me/act-as/`, `apps/web/src/features/user/`, `apps/web/src/features/auth/`, `apps/web/src/lib/session.server.ts` (BFF session)
Design: [ui.md](ui.md), [api.md](api.md), [data.md](data.md), [flow.md](flow.md), ADR [0007](../../architecture/0007-act-as-session-token.md)
Base path: `/api/app/me/act-as` (session, targets) and `/api/app/users/:id/act-as-grant` (grant)
Plans: `2026-11-17-act-as`

## Purpose

A superior sometimes must enter data for a subordinate who is not present. Today the only way
is to share a password. Act-as lets a granted account work as a lower-ranked account in the
Divisions that a system account chose. The permissions of the target Jabatan apply, and the
activity log names the real actor.

## Problem and impact

- Problem: a superior cannot continue the input work of a subordinate without the
  subordinate's password. The app had no act-as, impersonation, or delegation today (no match for
  `act-as` or `impersonat` in `apps/`, `packages/`, or `docs/modules/`, searched 2026-11-17).
- Who has it: superiors (non-system accounts with a ranked Position) whose subordinates are
  absent; the system accounts (Developer, Super Admin) that manage access.
- Outcome: a system account grants act-as to an account for one or more Divisions. That
  account starts act-as on an eligible lower-ranked account from Manage User, works with the
  permissions of that account, and returns to its own session.
- Success signal: a superior completes a subordinate's input without the subordinate's
  password, and the activity log shows the superior's email with the target named.
- Non-goals: support or read-only viewing as a separate mode; delegation of approval rights;
  a notification to the target; a separate permanent audit store; act-as through the
  integration API or SSO.
- Affected modules and data: `auth` (access token claims, `authenticate`), `rbac` (Division
  tree, Position `rank`), `user` (Manage User list and row actions), `me` (self-service writes),
  `activity-log` (`logActivity`), `settings` (approval decisions).

## Codebase findings

- Exists: an Account has one Role; a Role is one Division × one Position
  (`apps/api/prisma/schema.prisma:183-215`). A Position has `rank` (smaller = higher),
  `is_cross_division`, and `is_system` (`schema.prisma:167-181`). Divisions form a tree through
  `parent_id` (`schema.prisma:150-165`).
- Reuse: an approval hierarchy helper returns
  the non-system accounts with a larger `rank` in the approver's Division and its
  sub-Divisions (`apps/api/src/lib/rbac/approval-hierarchy.ts:118-142`). `descendantIds` walks
  the Division tree and is safe on cycles (`apps/api/src/lib/rbac/division-tree.ts:16-34`).
  Act-as uses the granted Divisions instead of the actor's own Division.
- Exists: the access token carries `sub`, `role`, `perms`, `is_system`, `email`, and `fid`
  (`apps/api/src/lib/paseto.ts:5-15`). `authenticate` copies them to `c.get("user")` with no
  database read (`apps/api/src/middleware/auth.ts:19-26`). `requirePerm` reads `perms` and lets
  `is_system` pass (`apps/api/src/middleware/permission.ts:6-20`).
- Exists: the rule "the actor's access comes from the DB in the same transaction, never from
  token claims" for role assignment (`apps/api/src/lib/rbac/role-assignment.ts:38-46`).
- Exists: the system-only rule for protected Roles: `isProtectedRole` (`role-assignment.ts:26-28`)
  and `requireSystem` (`apps/api/src/middleware/system.ts:5-15`).
- Affected: `logActivity` takes the email from `c.get("user")` (`apps/api/src/lib/activity-logger.ts:52-59`).
  `LoggingActivity` has one `email` column and a 255-character `description`
  (`schema.prisma:312-323`). The activity log is wiped in full on 1 Jan and 1 Jul
  (`apps/api/src/queues/activity-log.processor.ts:63`).
- Affected: self-service writes under `/me` (profile, photo, password, address, signature,
  SSO authorize) have no `requirePerm` and act on the token's account
  (`apps/api/src/modules/application/me/me.route.ts:24-38`, `me/address/address.route.ts:20-39`,
  `me/signature/signature.route.ts:13-21`, `me/sso/sso.route.ts:21`).
- Affected: Manage User (`/user`) lists accounts behind `requirePerm("user:read")`
  (`apps/api/src/modules/application/user/user.route.ts:25`) and has a row action menu
  (`apps/web/src/features/user/components/table/columns.tsx:126-157`).
- Not found: a notification channel to tell the target; a grant or delegation table.
- Practice: keep the real actor in the audit record; replacing it with the target loses
  attribution (Kubernetes impersonation headers). Limit impersonation rights to a subset of
  admins, and keep sessions short. Source: <https://www.ory.com/docs/guides/user-impersonation>,
  <https://hoop.dev/blog/agent-impersonation-what-it-means-for-your-audit-trail-on-kubernetes/>.
- Practice: RFC 8693 separates impersonation (A is B within the rights of the token) from
  delegation (A keeps its own identity), and names the current actor in the `act` claim.
  Source: <https://datatracker.ietf.org/doc/rfc8693/>.
- Practice: prefer time-bound sessions over standing access. Source:
  <https://oneuptime.com/blog/post/2026-01-30-impersonation-implementation/markdown>.
- Recommendation: an act-as session token that carries the target's identity plus the real
  actor (an `act`-style claim), a database check of the grant on every act-as request, one
  block guard for the actions of BR7 and BR8, and an activity log email taken from the real
  actor. The design decides the table, endpoints, and token shape.

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| System account (Developer, Super Admin) | Grant and revoke act-as for an account | none (system only, like `requireSystem`) | all non-system accounts | implemented |
| System account | Start act-as on any active non-system account, without a grant | none | all non-system accounts | implemented |
| Grantee (non-system account with a grant) | List its eligible targets in Manage User and start act-as | none (the grant is the authority) | BR4 | implemented |
| Account in act-as | Use the permissions of the target's Jabatan, except BR7 and BR8 | the target's keys | as the target | implemented |

A system position passes every permission check. Do not use it to show a 403 or a hidden
control.

## Scope

In scope:
- Grant and revoke act-as per account in Manage User, by a system account.
- Start act-as from Manage User; a session of at most 60 minutes; return to the own session.
- The permissions of the target Jabatan during act-as, with the blocks of BR7 and BR8.
- The activity log entries with the real actor's email.

Out of scope:
- A separate grant list screen (user decision 2026-11-17: Manage User only).
- An end date on a grant (user decision: valid until revoked).
- A permanent audit store apart from the activity log (user decision: the normal activity log).
- A notification to the target.
- Act-as through the integration API or the SSO satellite apps.

## Business rules

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | Only a system account creates or revokes an act-as grant. | User Q3 (Session 2026-11-17) | service | implemented |
| BR2 | A grant names one non-system account and one or more Divisions. It stays valid until a system account revokes it. | User Q3, Q14, Q15 | service, schema | implemented |
| BR3 | A grant covers each granted Division and every sub-Division of it. | User Q7; `division-tree.ts:16-34` | service | implemented |
| BR4 | A grantee may act as an account only when that account is active, is not a system account, is not the grantee, has a Position `rank` larger than the grantee's `rank`, and sits in a Division that BR3 covers. A grantee or target without a `rank` matches nothing. | User Q6; `approval-hierarchy.ts:59-60` | service | implemented |
| BR5 | A system account may act as any active non-system account without a grant. It may never act as a system account. | User Q11 | service | implemented |
| BR6 | During act-as, every permission check uses the permission keys of the target's Jabatan, and the session is not a system session. | User Q1, Q10 | token, middleware | implemented |
| BR7 | During act-as, an action that decides an approval, starts an approval flow, or writes an actor name into a print signature slot is refused with 403. The set is listed in the design (today: Settings change approve and reject; Settings workflow and template version create; `docs/modules/settings/api.md`). | User Q10; findings | middleware or route guard | implemented |
| BR8 | During act-as, every self-service write of the target (profile, photo, password, address, signature) and SSO authorize is refused with 403. | User Q10; findings | middleware or route guard | implemented |
| BR9 | An act-as session ends 60 minutes after its start at the latest. The app then returns to the actor's own session. | User Q8 | token, web | implemented |
| BR10 | Every request in an act-as session checks BR4 or BR5, and BR15, against the database. When the check fails (grant revoked, Division or Jabatan or `rank` changed, company list of the actor or target changed out of scope, actor or target not active), the request is refused and the session ends. | User Q12; `role-assignment.ts:38-46` | middleware | implemented |
| BR11 | The start of an act-as session writes one activity log entry with its planned end time. An end by the actor, by a new start (replaced), by a failed BR10 check, or by the open web app at the end time writes one end entry. | User Q4, Q13, Q21 | service + web | implemented |
| BR12 | During act-as, each activity log entry has the real actor's email in `email`, and its description starts with `[act-as <target email>]`. | User Q13; Ory | `logActivity` | implemented |
| BR13 | In Manage User, a grantee without `user:read` sees only its eligible targets (BR4) with one row action "Act-as". A grantee with `user:read` sees the full list, and "Act-as" shows only on eligible rows. | User Q17 | API scope + web | implemented |
| BR14 | In Manage User, a system account sees a row action to set the act-as grant of a non-system account (Divisions, or revoke). | User Q16 | web + service | implemented |
| BR15 | The company scope adds a condition to BR4 and BR5 (ADR 0035, `user` BR5): the company list of the target must be inside the company scope of the actor. An actor with the all-companies scope (a system Position or the key `company:access:all`) passes. A target with an empty list, or one whose Role holds `company:access:all`, is a target of an all-companies actor only. The actor scope is read from the database on each check, never from the token. | ADR 0035 point 4; `user` BR5, Q5 | query + service | implemented |

## Acceptance criteria

Example data for every row: Division "Operasional" with sub-Division "Keuangan", and Division
"Pemasaran". Positions: C-Level rank 1, Manager rank 2, Kepala Unit rank 3, Staff rank 4.
Accounts: Budi (Manager, Operasional), Andi (Kepala Unit, Operasional), Sari (Staff, Keuangan),
Rina (Manager, Keuangan), Tono (Staff, Pemasaran), Dev (Developer, system). Grant G1: Budi →
Operasional.

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1 | Given Dev, when Dev grants Budi the Division Operasional, then grant G1 exists. | `/user` | route test |
| AC2 | BR1 | Given Andi (non-system) with `user:update`, when Andi sends a grant request for Sari, then the reply is 403 and no grant exists. | - | route test |
| AC3 | BR2 | Given Dev grants Budi the Divisions Operasional and Purchasing in one request, then one grant covers both Divisions. | `/user` | service test |
| AC4 | BR2 | Given Dev tries to grant act-as to Dev's own system account or another system account, then the reply is 4xx and no grant exists. | - | route test |
| AC5 | BR3, BR4 | Given G1, when Budi starts act-as on Sari (Staff rank 4, Keuangan under Operasional), then the session starts. | `/user` → Mulai act-as confirm | route test |
| AC6 | BR4 | Given G1, when Budi starts act-as on Andi (rank 3, Operasional), then the session starts. | `/user` | service test |
| AC7 | BR4 | Given G1, when Budi starts act-as on Rina (Manager rank 2, Keuangan), then the reply is 403: the same rank is not below. | - | route test |
| AC8 | BR3, BR4 | Given G1, when Budi starts act-as on Tono (Staff, Purchasing), then the reply is 403: Purchasing is not granted. | - | route test |
| AC9 | BR4 | Given G1 and Sari is suspended, when Budi starts act-as on Sari, then the reply is 403. | - | route test |
| AC10 | BR4 | Given no grant for Andi, when Andi starts act-as on Sari, then the reply is 403. | - | route test |
| AC11 | BR5 | Given Dev and no grant, when Dev starts act-as on Tono, then the session starts. | `/user` | route test |
| AC12 | BR5 | Given Dev, when Dev starts act-as on another system account, then the reply is 403. | - | route test |
| AC13 | BR6 | Given Budi acts as Sari, when the session token is read, then it names Sari as the subject and Budi as the actor, so every permission check uses Sari's Jabatan keys. | - | route test |
| AC14 | BR6 | Given Dev acts as Tono, when the session calls a route that Tono's Jabatan lacks, then the reply is 403 (no system bypass). | - | route test |
| AC15 | BR7 | Given Budi acts as an account that holds `settings:approve`, when the session approves a Settings change, then the reply is 403 and the change status is unchanged. | - | route test |
| AC16 | BR7 | Given Budi acts as Sari and Sari holds `settings:manage`, when the session creates a workflow version, then the reply is 403 and no version exists. | - | route test |
| AC17 | BR7 | Given Budi acts as Sari, when the session edits a field that writes no signature slot and Sari holds its key, then the reply is 200. | - | route test |
| AC18 | BR8 | Given Budi acts as Sari, when the session changes Sari's password, then the reply is 403 and the password is unchanged. | - | route test |
| AC19 | BR8 | Given Budi acts as Sari, when the session calls SSO authorize, then the reply is 403. | - | route test |
| AC20 | BR9 | Given Budi started act-as on Sari at 09:00, when a request of that session arrives at 10:00:01, then it is refused and the web app returns Budi to his own session. | banner | service test + web logic test |
| AC21 | BR10 | Given Budi acts as Sari, when Dev revokes G1 and the session sends its next request, then the request is refused and the session ends. | - | route test |
| AC22 | BR10 | Given Budi acts as Sari, when an admin moves Sari to the Division Purchasing, then the next request of the session is refused. | - | route test |
| AC23 | BR11 | Given Budi starts act-as on Sari at 09:00 and ends it with "Kembali ke akun saya", then the activity log has two entries with Budi's email: a start entry naming Sari and the end time 10:00, and an end entry naming Sari. | banner | route test |
| AC29 | BR11 | Given Budi acts as Sari and starts act-as on Andi, then the activity log has an end entry for Sari marked as replaced, and a start entry for Andi. | `/user` | route test |
| AC24 | BR12 | Given Budi acts as Sari, when the session updates a record that writes an activity log entry, then the entry has Budi's email and its description starts with `[act-as sari@…]`. | - | route test |
| AC25 | BR13 | Given G1 and Budi has no `user:read`, when Budi opens Manage User, then the list shows Andi and Sari only, each with one action "Act-as". | `/user` | route test + UI test |
| AC26 | BR13 | Given G1 and Budi has `user:read`, when Budi opens Manage User, then every account shows, and "Act-as" shows only on Andi and Sari. | `/user` | UI test |
| AC27 | BR13 | Given no grant and no `user:read` for Tono, when Tono requests the Manage User list, then the reply is 403. | - | route test |
| AC28 | BR14 | Given Dev opens Manage User, when Dev opens the row action of Budi, then Dev can choose Divisions or revoke the grant, and Budi's row shows the "Act-as" badge. Given Andi (non-system), the action and the badge do not show. | `/user` → Atur act-as dialog | UI test |
| AC30 | BR15 | Given `hr-a` holds a grant for the Division of `u-a` and `u-b`, `hr-a` has company A only, `u-a` has {A}, `u-b` has {B}, when `hr-a` starts act-as on `u-a`, then the session starts; on `u-b`, then the reply is 404 `NOT_FOUND` and no session. | `/user` | route test (`user` AC11) |
| AC31 | BR15 | Given the same data, when `hr-a` opens the list of targets, then only `u-a` shows, and the total counts only `u-a`. | `/user` | route test (`user` AC13) |
| AC32 | BR10, BR15 | Given `hr-a` acts as `u-a`, when an administrator moves `u-a` to company B only, then the next request of the session answers 401 `ACT_AS_ENDED` and the session ends. | - | route test |

QA scope: report needed: black box AC1–AC32, white box BR1–BR15 (new endpoints, a screen
change, and an auth change). The company scope delta (BR15, AC30–AC32, AB12) is covered by the
plan [2026-12-22-company-access-scope](../../plans/2026-12-22-company-access-scope.md).

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Target outside scope | Budi sends the id of Rina or Tono to the start endpoint | 403; no session | BR4 | route test | implemented |
| AB2 | Self-grant by a non-system account | A non-system account with `user:update` or `system:role:manage` sends a grant request | 403; no grant | BR1 | route test | implemented |
| AB3 | Approval under act-as | The act-as session calls Settings change approve or reject | 403; document unchanged | BR7 | route test | implemented |
| AB4 | Configure as subordinate | The act-as session creates a Settings workflow or template version | 403; nothing changes | BR7 | route test | implemented |
| AB5 | Takeover of the target account | The act-as session changes Sari's password or signature | 403; nothing changes | BR8 | route test | implemented |
| AB6 | Use after revoke | The session keeps its token after Dev revokes G1 | The next request is refused | BR10 | route test | implemented |
| AB7 | Session past its limit | A client keeps or refreshes the act-as token after 60 minutes | Refused; no new act-as token | BR9 | route test | implemented |
| AB8 | Nested act-as | The act-as session starts act-as on another account | Refused | ASSUMPTION A1 | route test | implemented |
| AB9 | Escalation to a system account | A grantee or Dev targets a system account | 403 | BR4, BR5 | route test | implemented |
| AB10 | Cross-scope list read | Budi without `user:read` asks the Manage User list with a filter for Purchasing | Only BR4 targets return; Tono is absent | BR13 | route test | implemented |
| AB11 | Token claim forgery | A client edits the act-as claims of its token | PASETO v3.local decrypt fails; 401 | BR6 | existing auth tests + route test | implemented |
| AB12 | Scope climb by act-as | `hr-a` (company A) starts act-as on `u-b` (company B) or on an all-companies account, to read company B | 404 on start and on resume; no session; the 404 equals the answer for an unknown id | BR15 | route test | implemented |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| S02 | The audit of act-as uses the normal activity log with the real actor's email | User decisions Q4, Q13; accepted risk R1 below |
| S05 | The act-as scope comes from the grant and the Division tree in the database on every request | BR10; `role-assignment.ts:38-46` |
| S01 | The session and target routes live under `me/act-as/`. `GET /targets` and `POST /session` have an explicit `requireActAsCapability` guard; `GET /me/act-as`, `POST /session/resume`, and `DELETE /session` act only on the caller's own session, and resume re-checks BR10 in its service so it can end a session that lost its grant (CODE branch r1, group B); the grant routes keep `requirePerm(user:read / user:update)` and add `requireSystem` | The target list returns other accounts, so a folder exception alone is not enough (DESIGN r1 F5); BR1 needs a system account, which no permission key can express |
| S14 | Approvals, approval-flow starts, print signature actions, and target self-service writes are refused during act-as (`forbidActAs`) | BR7, BR8; an actor cannot decide a document under another identity |
| S14 | Grant and revoke: `requireSystem` replaces a dedicated permission key; no reason field (approved exception, Q23); the activity log entry records the Division set before and after | The user chose fewer controls; only system accounts can grant, and the before/after set stays in the log |
| D13 | The grant PUT replaces the Division set in one transaction after a row lock on the grantee account | Two parallel saves end with one complete set |
| D11 | Grant rows are hard deleted; sessions live in Redis with a TTL | ASSUMPTION A3; `data.md` → Delete strategy |
| H06 | `ResponseUserSchema` does not change; the list returns the new `ResponseUserListItemSchema` (`can_act_as`, `has_act_as_grant`) | Existing clients and fixtures keep working (plan N1) |
| H04 | Exception: the session start and resume responses carry the act-as access token in `tokens` (`accessToken`, `accessTokenExpiresIn`), the same shape as login (`apps/api/src/modules/auth/auth.service.ts:154-156`). No other act-as response holds a token or a credential | Issuing that token is the purpose of these two endpoints; the web app reuses its token setter (found at the contract lock, 2026-11-17) |

Accepted risks (user decisions, Session 2026-11-17):
- R1: the activity log is the only trail of act-as, and it is wiped on 1 Jan and 1 Jul.
- R2: a grant has no end date; a grant that nobody revokes stays valid.
- R3: the target is not told about an act-as session.

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | User Q18 (a superior does a subordinate's input) |
| C2 | Actors, permissions, scope | Clear | User Q3, Q6, Q7, Q11, Q17; no organization boundary (S09) |
| C3 | Scope and non-goals | Clear | User Q14, Q16 |
| C4 | Rules and examples | Clear | BR1–BR14, AC1–AC29 |
| C5 | Data, lifecycle, delete strategy | Clear | Grant valid until revoked (Q14); the revoke delete strategy is ASSUMPTION A3 |
| C6 | States and transitions | Clear | Session: active → ended (manual, 60 minutes, BR10 failure) |
| C7 | UX flow and list mode | Clear | Manage User only (Q16, Q17); the existing `/user` list mode stays; banner is ASSUMPTION A2 |
| C8 | Edge, failure, and abuse cases | Clear | AB1–AB11, AC7–AC10, AC20–AC22 |
| C9 | Integrations and background work | Clear | SSO authorize blocked (BR8); integration API unaffected (API keys, no account token); no job |
| C10 | Non-functional, privacy, compliance | Clear | Audit per BR11–BR12 with accepted risks R1–R3; one DB check per act-as request (BR10) |
| C11 | Impact on modules and the contract | Clear | Findings: auth, rbac, user, me, activity-log, settings; new `@hris/shared` contract |
| C12 | Terminology | Clear | "Act-as" is the user's term (Session 2026-11-17); Jabatan, Divisi, Posisi from the RBAC module |
| C13 | Completion signal | Clear | AC1–AC29 |

## Clarifications

### Session 2026-11-17

- Q1: What may an account do during act-as? → A: follow the target's RBAC ("Sesuai RBAC nya aja"). Refined by Q10. (user)
- Q2: Which accounts may be targets? → A: the Divisions that DEV chooses per grant. (user)
- Q3: How does DEV give act-as? → A: per account, by system accounts only. (user)
- Q4: How is act-as audited? → A: the normal activity log with a note. (user)
- Q5: Access model, round 2 → A: the target's RBAC, with approval and signature actions blocked. Refined by Q10. (user)
- Q6: Which accounts in the chosen Divisions? → A: only a `rank` below the grantee. (user)
- Q7: Do sub-Divisions count? → A: yes. (user)
- Q8: Session length? → A: at most 1 hour, then the own session returns. (user)
- Q9: The user asked why there are so many limits. The agent showed three risks: create as subordinate and approve as self, the target's name on prints, and the activity log wipe. No answer; Q10 asked the final model.
- Q10: Access model, final → A: the target's RBAC; approvals, approval-flow starts, print signature actions, target self-service writes, and SSO are blocked. (user)
- Q11: May system accounts act as anyone without a grant? → A: yes, any non-system account. (user)
- Q12: When does a revoke take effect? → A: on the next request. (user)
- Q13: Whose email goes in the activity log? → A: the real actor's email plus `[act-as <target>]`. (user)
- Q14: How long is a grant valid? → A: until revoked, no end date. (user)
- Q15: How many Divisions per grant? → A: one or more. (user)
- Q16: The grant list screen and its list mode? → A: no separate screen; grants and act-as live in Manage User. (user)
- Q17: What does a grantee without `user:read` see in Manage User? → A: only its eligible targets, with the action "Act-as". (user)
- Q18: The main problem? → A: a superior enters data on behalf of a subordinate. (user)
### Session 2026-11-17 (design)

- Q19: What happens to act-as on a browser reload? → A: the session continues (resume with a new token). (user)
- Q20: A new start while a session is active? → A: the old session is replaced and ended. (user)
- Q21: How is the end of an expired session logged? → A: the start entry holds the end time; the open app logs the end. BR11 changed accordingly. (user)
- Q22: Should DEV see which accounts hold a grant? → A: yes, an "Act-as" badge on the row, for system accounts only. (user)
- Q23: Must DEV give a reason to grant or revoke (S14)? → A: no; record the S14 exception and log the Division set before and after. (user)

### Assumptions

- ASSUMPTION A1: an act-as session cannot start another act-as (no nesting) → refused; RFC 8693 nested actors are not needed for this goal.
- ASSUMPTION A2: during act-as, the web app shows a banner with the target's name and a "Kembali ke akun saya" action → the design places it.
- ASSUMPTION A3: a revoke deletes the grant row, and the activity log records the grant and the revoke → no history table.
- ASSUMPTION A4: a hidden Division (`deleted_at` set) cannot be chosen in a new grant; an existing grant keeps it.
- ASSUMPTION A5: starting act-as needs no reason text.
- ASSUMPTION A6: the actor's own session stays valid during act-as; ending act-as needs no new login.

## Ready

Ready: 2026-11-17, user — the Definition of Ready holds (`feature-discovery` step 7).

Next: SA — the module has screens (Manage User), so `SA` writes the `ui.md` requirements before the SA hand-off (`feature-design` step 6 part A).

## Open questions

- None open. A1–A6 are assumptions for the start bundle.
