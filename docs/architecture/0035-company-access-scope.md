# 0035 Company access scope

Status: Accepted (2026-12-22, user; proposed 2026-12-22, branch `feature/settings`). It closes the open decision "Organization or
tenant isolation" of `AGENTS.md` for the model below. Module docs: `docs/modules/settings/`.

## Context

One HRIS deployment serves several companies (legal entities) of one group, and the group can add
more (user, 2026-12-22, `docs/modules/settings/README.md` → Clarifications Q2, Q5). The HR staff of
one company must not see the data of another company, but some group staff need every company (Q5).
A division can serve several companies, so the division tree cannot carry the company (Q9).

`docs/product-context.md` forbids a built-in organization and forbids a claim of isolation between
organizations before an approved design (S09). Today an account has one Jabatan (division and
position, `apps/api/migrations/00001_hris_init.sql:41-64`). Its permission keys travel in the access
token claims (`apps/api/internal/platform/httpx/middleware/guard.go`, `claims.Perms`), and Postgres is
the authority for session state (ADR 0010).

## Decision

1. **A company is a level of the organization structure, not a tenant.** All companies share one
   database, one schema, and one deployment. There is no row-level security and no database per
   company. A company row is master data (`docs/modules/settings/`).
2. **Company access list per account.** A table links an account to each company whose data it may
   read and change. A holder of `system:account:assign` sets the list in the account assignment
   dialog of Struktur Organisasi, together with the Jabatan (Q9, D2). An account with an empty list
   sees no company-bound data.
3. **All-companies key.** The permission key `company:access:all` (level `full`) grants every
   company, also a company created after the grant (Q10, D1). A system position passes the check, as
   it passes every permission check.
4. **One check, on the server, read fresh.** One helper in `apps/api/internal/platform/rbac/` returns
   the company scope of the request user: "all", or a list of company ids. It reads the list from
   Postgres on each request that needs it. The list never travels in the token, so a change applies
   on the next request (OWASP ASVS 5.0 8.3.2). An act-as session uses the list of its target, as it
   uses the target's permission keys (ADR 0007).
5. **Out of scope means not found.** A read or a write of a row outside the scope answers 404
   `NOT_FOUND`, and a list leaves the row out (S09, AB4 pattern).
6. **Global data stays global.** A row that no company owns (a global Settings value, an employee
   type) follows its permission key only. A change to a global Settings value needs
   `company:access:all` (Q21).
7. **Rollout.** This job uses the scope in Settings, master data, and `/lookups` (Q24, Q29). The PRD
   row "Company access scope in `user`, `rbac`, and `activity-log`" adds it to those modules before
   employee or salary data arrives. Until then, those three modules show data of every company.

## Consequences

- HRIS can claim company isolation only for the modules that use the helper. The PRD row of point 7
  and each new module's design must name their use of it.
- One extra indexed query per request that needs the scope. No token change and no new revocation path.
- A cross-company report or payroll of the group needs `company:access:all`.
- Moving one company to its own deployment later needs an export by company id; the shared schema
  keeps that possible.

## Revisit triggers

- A company needs its own database, its own encryption key, or a separate administrator who must
  not be visible to the group (true multi-tenancy).
- The per-request query shows in latency measurements.
- A regulation requires physical separation of the data of one legal entity.
