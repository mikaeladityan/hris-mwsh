# 0032 OpenAPI contract and permission catalog

Status: Accepted (2026-12-21; proposed 2026-12-21, branch `refactor/be-golang-bff`). It supersedes the contract part of ADR 0001 and ADR 0022.
Plan: `docs/plans/2026-12-21-be-golang-bff.md`.

## Context

Today the wire contract is `@hris/shared` Zod schemas that both apps import (ADR 0001). A Go API
cannot import Zod. The user chose a spec-first `openapi.yaml` as the one contract source (Q3), a
language-neutral permission catalog (Q9), and a new package `packages/contract` (design Q2).
`openapi-fetch` is in maintenance mode since 2025-12-29
(<https://github.com/openapi-ts/openapi-typescript/discussions/2559>).

## Decision

1. **Package.** `packages/contract` (`@hris/contract`) holds:
   - `openapi/openapi.yaml`, the root, with one file per module under `openapi/paths/` and shared
     schemas under `openapi/components/`;
   - `openapi.bundled.yaml`, one file bundled from the root, generated and committed;
   - `permissions.yaml`, the permission catalog;
   - `src/api.gen.ts` (openapi-typescript output) and `src/permissions.gen.ts`, generated and committed.
2. **Go side.** `oapi-codegen` reads the bundled spec and writes `apps/api/internal/contract/` with
   the `std-http` strict server interface and the types. A request validator middleware checks each
   request against the spec, so lengths, enums, and required fields come from one place.
   Amended 2026-12-21 (QA BB20, user decision): the production handlers use the generated types on a
   plain `net/http` mux, not the strict interface, so a wrong response type still compiles. A response
   validator in the route test environment checks every response against the spec; a handler that does
   not match it fails its route test (BR10, AC13). The strict interface is checked only in
   `apps/api/internal/contract/testdata/`.
3. **Web side.** `openapi-typescript` writes `src/api.gen.ts`. The web keeps a small typed fetch
   wrapper of its own (server-only, ADR 0033) instead of `openapi-fetch`.
4. **Permission catalog.** `permissions.yaml` lists each key with its group, label, level, and
   prerequisites (today's `permissions.ts`, `permission-levels.ts`, and `permission-dependencies.ts`).
   One generator writes `src/permissions.gen.ts` and `apps/api/internal/platform/rbac/permissions_gen.go`.
5. **Forms.** `packages/shared` keeps only form schemas (Zod 4) and form helpers. Each form schema
   declares the generated request type it builds with `satisfies`, so a contract change breaks the form
   at type check. Wire schemas leave `packages/shared`.
6. **Envelope and list shape.** The spec defines the current envelope, error body, and paged list
   shape once in `components/` (today's `zPaginated`, ADR 0022), and every list path refers to it.
7. **Drift gate.** One CI step runs the bundle, both generators, and the catalog generator, then
   `git diff --exit-code` (AC11, AC17). `openapi-typescript --check` runs in the web gate.
8. **Ownership.** The contract lock commit holds the spec, the bundled spec, the catalog, and the
   generated TypeScript files. The Go generated files come with the first Go commit, which creates
   `go.mod`; the drift gate covers them from then on. In
   team mode `ARC` owns it (`docs/team.md` → Positions); `BE` and `FE` start from that commit.

## Consequences

- A contract change starts in `packages/contract/openapi/`, never in Go types or TypeScript types.
- The Hono RPC client (`apps/web/src/lib/api-client.ts`) leaves; it has no importer today.
- `check-parity.ts` changes: module parity reads the spec tags, and the enum check compares the spec
  enums with the database enums.
- The bundle step needs one pinned bundler (`@redocly/cli`) in `packages/contract`.

## Revisit when

- A third client (mobile, partner) needs the contract; then publish the spec with a version.
