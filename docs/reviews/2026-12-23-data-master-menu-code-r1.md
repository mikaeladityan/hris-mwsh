# Data Master menu CODE review, round 1

- Stage: CODE (Standard tier, whole branch), `e3ad584..ef21ef6`; the generated `routeTree.gen.ts` was left out
- Reviewed commit: `ef21ef6` (`feature/data-master-menu`)
- Reviewer: AGY CLI 1.6.2, `gemini-4-neon-high`, effort `high` (user choice 2026-12-23), `--mode plan --sandbox`
- Builder: Claude Code (`claude-opus-5-6`)
- Codex CLI (`gpt-6.3-astra`) was the first choice. It stopped at the usage limit of the account before it read a file, so it gave no verdict.
- The run used the worktree of the branch, not a detached checkout (L519). `git status` was the same before and after.

## Dispositions

| # | Severity | Disposition |
|---|---|---|
| C1 | low | Accepted and fixed: `docs/modules/settings/ui.md` names both route folders |

The reviewer could not search the whole tree. The builder searched `system-settings/master-data` in `apps/web/src`,
`docs/modules`, `docs/prd`, and `.agents`: the only hits describe the code before this change
(`docs/modules/settings/README.md`, delta findings).

## Reply

Verdict: APPROVED
Summary: [Certain] Implementasi pemindahan menu Data Master sesuai rencana (N1–N4), aturan BR38–BR40, pola layar (DS-F02, DS-L05, DS-L06, DS-W01), dan lapisan keamanan FS01; seluruh AC52–AC61 dibuktikan oleh tes tanpa pelemahan. Tidak ada temuan high atau medium, hanya satu ketidaklengkapan minor pada daftar folder rute di dokumentasi UI Settings.

Findings:
- id: C1
  severity: low
  rule: -
  path: docs/modules/settings/ui.md:3-4
  evidence: Baris pembuka masih menulis `Routes: \`apps/web/src/app/(application)/system-settings/\`.` dan belum mencantumkan `apps/web/src/app/(application)/master-data/`, padahal rute `$list.tsx` sudah dipindah ke folder tersebut pada branch ini.
  fix: Tambahkan `apps/web/src/app/(application)/master-data/` pada baris `Routes:` di `docs/modules/settings/ui.md:3-4`.

Coverage: Diff lengkap `/tmp/data-master-menu/review/review-ef21ef6301e24ba424a30407a61ade1d0698abf5.diff` (baris 1–1851); rencana `docs/plans/2026-12-23-data-master-menu.md` (T1–T12, N1–N4, Ownership, Execution Context, Ledger); catatan review `docs/reviews/2026-12-23-data-master-menu-plan-r1.md`, `r2.md`, dan `fe-security.md`; dokumen modul `docs/modules/settings/{README,ui,api,flow}.md`, `docs/modules/organization/{README,ui,api}.md`, `docs/modules/rbac/ui.md`, `docs/modules/employee/{README,ui}.md`, dan `docs/prd/README.md`; aturan `docs/DESIGN.md`, `.agents/skills/frontend-code-review/SKILL.md`, `frontend-security-review/SKILL.md`, dan `frontend-dev-flow/references/rules.md`; rute `apps/web/src/app/(application)/master-data/{$list,contract-types}.tsx` (serta konfirmasi berkas lama di `system-settings/master-data/` sudah terhapus), `system-settings/{route,index}.tsx`, `(application)/route.tsx`, dan `apps/web/src/routeTree.gen.ts` (L1–150); komponen & helper terkait (`sidebar.config.ts`, `sidebar-nav.tsx`, `navigation-search.ts`, `navigation-target.ts`, `use.navigation.ts`, `menu-search.tsx`, `topbar.tsx`, `page-title.tsx`, `tabs.tsx`, `shared/hooks.ts`, `list-search.ts`, `packages/shared/src/settings/search.schema.ts`, `settings-access.ts`, `settings-shell.tsx`, `master-data.groups.ts`, `master-data.labels.ts`, `master-data-header.tsx`, `master-data-list.tsx`, `master-data-panel.tsx`, `master-data-views.tsx`, `master-data-table.tsx`, `company-form.tsx`, `location-form.tsx`, `reference-item-form.tsx`, `contract-type-list.tsx`, `permission-scopes.ts`, `company-access-dialog.tsx`, `permission-scope-panel.tsx`, `scripts/parity/allowlist.ts`); otorisasi rute Go (`apps/api/internal/modules/settings/routes.go:85-127`, `apps/api/internal/modules/organization/contract_type_routes.go:1-27`); serta tes terkait (`master-data-header.test.tsx`, `master-data-list.test.tsx` L1–300, `settings-shell.test.tsx`, `employee-scope.test.tsx`, `system-settings/routes.test.ts`, `employee/routes.test.ts`, `organization/contract-type.test.tsx` L1–150, `organization/elements.test.tsx`, `layout/{sidebar-nav,sidebar.permissions,sidebar.redirect-active,navigation-search,menu-search (L151-289)}`, `arch/{layers,naming}.arch.test.ts`, serta diff `use.navigation` dan tes `rbac`).
Limitations: Tinjauan statis tanpa shell, sehingga `git`, Vitest, `typecheck`, `check:conventions`, `check:arch`, `check-parity`, `check:security`, dan pemeriksaan browser tidak dijalankan ulang (bergantung pada catatan hasil pada Ledger). Karena tidak ada alat pencarian teks global tanpa shell, keberadaan sisa referensi jalur lama di berkas lain di luar berkas yang dibaca langsung tidak dapat dipastikan secara menyeluruh; `apps/web/src/routeTree.gen.ts` juga hanya diperiksa pada baris 1–150.
