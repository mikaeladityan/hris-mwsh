# 0036 Settings platform placement

Status: Accepted (2026-12-22, user, start bundle; decision 4 revised by the user, D10; plan `docs/plans/2026-12-22-settings.md`). Module docs: `docs/modules/settings/`.

## Context

Feature modules must read business parameters from Settings (`docs/modules/settings/README.md`, BR5–BR7).
A module never imports another module, and `platform/` never imports `modules/` (A02–A04, A08;
`apps/api/internal/archtest/archtest.go:37`). So a reader that every feature module calls cannot live
in `modules/settings`.

The Settings job also adds the first producer of notifications (`apps/api/internal/modules/me/notification_test.go:12`),
a generic approval workflow (Q13), a parameter catalog that only seeds change (BR2, Q20), and lookup
routes that any active account may call (Q11, Q29).

`platform/` already holds shared readers with their own sqlc store: `platform/rbac` reads the act-as
actor through `apps/api/internal/platform/db/queries.sql` (`ReadActAsActor`, line 28). `platform/activity`
writes the activity log for every module (`apps/api/internal/platform/activity/activity.go:96-146`).

## Decision

1. **Reader in `platform/settings`.** Package `apps/api/internal/platform/settings` holds the catalog
   types, the typed key, and the reader. The reader resolves one key for a subject (company,
   location, division, position, employee type, employee) on a business date. It returns the value
   and the version id, or `ErrNoValue` (BR5–BR7). Its SQL lives in `apps/api/internal/platform/db/queries.sql`.
   It takes a `store.DBTX`, so a caller can read inside its own transaction.
2. **Catalog in Go, synced by a seed step.** Each feature module declares its catalog entries as
   Go values with typed `settings.Key` constants. `internal/app` collects them. `cmd/migrate` runs a
   sync step after goose: it inserts new entries and updates changed ones. It fails when a changed
   schema refuses a stored version, or when an entry with versions is removed. No API route writes
   the catalog (BR2). The same registry seeds workflow processes and template keys with their first
   versions.
3. **Keys are typed.** The reader accepts only `settings.Key`, never a plain string. An archtest
   fails when a module calls the reader with a key that no registered catalog declares (BR35).
4. **Reader cache with a revision check.** Each process caches the versions of each key it read and
   the division parent map. Before each read, the reader reads the one-row counter `settings_revision`.
   Every version write raises it in its own transaction; a trigger on `divisions` raises it when the tree
   changes. A changed revision drops the cache. BR34 holds without `NOTIFY` or Redis Pub/Sub, which can
   lose a message (research in the module README). The user chose a cache on 2026-12-22 (D10).
5. **Notification producer in `platform/notify`.** Package `apps/api/internal/platform/notify` inserts
   notification rows inside the caller's transaction. Any module can call it, like `activity.Writer`.
   Module `me` keeps the read and mark-read routes.
6. **Workflow engine stays in `modules/settings` for now.** Its tables are generic (process key,
   subject type, subject id). Its first and only consumer is Settings. The second consumer moves the
   engine to `platform/workflow` in its own plan (`AGENTS.md` Coding guidelines 3: one use stays local).
7. **Company scope helper in `platform/rbac`** (ADR 0035 decision 4).
8. **Lookup routes without a permission key.** `GET /api/app/settings/lookups/*` needs an active
   session only. It returns `id`, `code`, `name`, and `active` of active items, filtered by the
   company scope (BR32). Rule S01 and the BSEC001 check get one named exception for this path prefix,
   in the same commit as the routes. The spec writes `x-permission: "-"` for them.

```mermaid
flowchart LR
  subgraph modules
    settingsmod["modules/settings (routes, services, workflow engine)"]
    feature["modules/&lt;feature&gt; (future readers)"]
    rbacmod["modules/rbac (account company access routes)"]
  end
  subgraph platform
    reader["platform/settings (catalog types, Key, Reader)"]
    notify["platform/notify"]
    scope["platform/rbac (CompanyScope)"]
    store["platform/db store"]
  end
  settingsmod --> reader
  settingsmod --> notify
  settingsmod --> scope
  feature --> reader
  rbacmod --> scope
  reader --> store
  notify --> store
  scope --> store
  app["internal/app (collects catalogs)"] --> reader
  migrate["cmd/migrate (goose, then catalog sync)"] --> app
```

## Consequences

- A feature module reads a parameter with no import of `modules/settings`. The archtest of A08 stays green.
- A business value has one source: the version rows. A missing version is an error, never a default in
  code (BR7).
- The catalog changes only with a deploy. That is the intent of BR2: an administrator sets values, a
  developer adds keys.
- Every read still costs one primary-key read of `settings_revision`. A miss after a change costs one
  resolve query per key. Every version write updates one row, so version writes run one at a time; their
  volume is administrator writes only.
- The lookup exception widens S01. It is limited to one path prefix and to non-sensitive fields.

## Revisit triggers

- A second module needs approval workflows: move the engine to `platform/workflow`.
- A measured p95 read cost of the reader above 5 ms with the cache: read the revision once per request or
  batch instead of once per call.
- A lookup needs a sensitive field: it gets a permission key and leaves the lookup prefix.
