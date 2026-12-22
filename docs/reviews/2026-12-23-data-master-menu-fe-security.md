# Security review: Data Master menu, fe track (T2 to T4), self-review T5

Branch: `feature/data-master-menu`. Reviewed diff: `e3ad584..076c85d`, `apps/web/src` and `scripts/parity/allowlist.ts`.
Reviewer: claude:claude-opus-5-6 (the session that built the track; self-review, flow §7).

Scope: apps/web (`apps/web/src/app/(application)/master-data`, `apps/web/src/app/(application)/system-settings`, `apps/web/src/features/settings`, `apps/web/src/features/organization/components/contract-type-list.tsx`, `apps/web/src/features/rbac`, `apps/web/src/components/layout/sidebar.config.ts`)

Skill: frontend-security-review

Findings: none

Remediation: none needed

Re-review: `security-quality: PASS (36 changed files, 1 security scope(s))`; `verify-greps: no hit (6a-6i, 445 added line(s))`

Status: PASS

## Entry points reviewed: 4

1. `/master-data/$list`: `beforeLoad` calls `requirePermission(PERMISSIONS.masterData.manage)`, then `requireMasterDataList`. Both lines moved without a change (`$list.tsx`). An unknown list is not found (AC57).
2. `/master-data/contract-types`: `beforeLoad` calls `requirePermission(PERMISSIONS.masterData.manage)`.
3. `/system-settings`: `SETTINGS_ENTRY_PERMS` holds `settings:read` only. The change makes the guard stricter: an account with only `master-data:manage` goes to `/` (BR40).
4. Sidebar and "Cari menu": the branch "Data Master" needs `master-data:manage`, and `filterSidebarItems` drops the whole branch without it. The search reads the filtered tree only.

No server function, service, or mutation changed. The Go API stays the authority: `apps/api/internal/modules/settings/routes.go:101-115` puts `RequirePerm(MasterDataManage)` on each of the 12 routes that the lists call. The three write routes of Jenis Kontrak have the same key (`contract_type_routes.go:16-23`); its lookup needs an active session only (ADR 0036 decision 8).

## Checklist coverage

- **Authorization (FS01):** all three UI layers use a key from `PERMISSIONS`. "+ Tambah Perusahaan" and "Hapus" of a company still need `company:access:all`. "Tambah Jenis Kontrak" stays inside `<Can>`. No inline bypass logic.
- **Session, cookie, tokens (FS02, FA07):** no change. The new module-level constant `MASTER_DATA_GROUPS` holds labels and paths, no user data.
- **BFF boundary (FS07, FS08, FD03):** no server function, `fetch`, or middleware change.
- **Env and bundle (FS05):** no `import.meta.env` or `process.env` in the added lines.
- **Untrusted content (FS03):** titles, labels, and paths are constants. The search text stays a React value. No `dangerouslySetInnerHTML`.
- **Redirects (FS04):** the tab links and submenu links are constants. The guard redirects only to `/`.
- **Errors and client trust (FS06):** no change to error rendering. The tab change drops the search, the status, and the company filter, so no filter value moves into another list (AC61).

## Screen check against `ui.md`

| Part | Result |
|---|---|
| Sidebar entry and three submenus (Elements rows 1 to 4) | `sidebar.config.ts` reads `MASTER_DATA_GROUPS`; place above Pengaturan |
| Tabs of the group | `master-data-header.tsx`; plain links without a search |
| + Tambah <Objek> | `master-data-list.tsx`; hidden on `companies` without `company:access:all` |
| Table rows, row menu, panel | unchanged code |
| Matrix: "Open Data Master; add, edit, deactivate, delete" | allowed only with `master-data:manage` (route tests, sidebar tests) |
| Matrix: "Add or delete a company" | needs both keys (unchanged tests in `master-data-list.test.tsx`) |
