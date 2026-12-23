# Security review: Announcement, fe track part A (T26 to T31), self-review T32

Branch: `feature/announcement-fe`. Reviewed diff: `e381e33..HEAD`, `apps/web/src` (the HR screens; part B, the employee screens, is not built).
Reviewer: claude:claude-sonnet-5-5 (the session that built the track; self-review, flow §7).

Scope: apps/web (`apps/web/src/features/announcement`, `apps/web/src/app/(application)/announcement`, `apps/web/src/lib/markdown-lite`, `apps/web/src/lib/api-paths.ts`, `apps/web/src/lib/contract-types.ts`, `apps/web/src/components/layout/sidebar.config.ts`, `apps/web/src/features/rbac/permission/permission-scopes.ts`)

Skill: frontend-security-review

Findings:

1. `apps/web/src/features/announcement/components/audience-fields.tsx` (helper read of the recipient count), rule FS07 (client input to a GET server function). `GET /audience-count` carries `employee_ids` in the server function URL. A list of up to 1,000 ids is about 37 KB and passes the common 8 KB URL limit, so the read fails with an opaque error.

Remediation:

1. Accepted and fixed in the T32 commit. The helper skips the read above `COUNT_EMPLOYEE_IDS_MAX` (150 ids, about 6 KB). The picker already shows how many employees HR chose. The create and update bodies are POST and PATCH, so they carry the full list. Test: `toCountQuery` in `announcement-form.test.tsx`.

Re-review: manual greps on the added lines of `apps/web/src`, run in this session: no `dangerouslySetInnerHTML`, `innerHTML`, `import.meta.env`, `process.env`, `localStorage`, `sessionStorage`, `fetch(`, `window.confirm`, `z.coerce`, `any`, `eval`, or `document.cookie`. The only `href=` is the anchor of `markdown-lite`, which `isValidLinkTarget` limits to `https`. `bun run check:security` and the gate: not run here (CI only, temporary user decision of 2026-12-23); CI is the evidence for them. tsc on the own files: clean except the known `brand.ts` artifact of the narrow include.

Status: PASS

## Entry points reviewed: 4

1. `/announcement`: `beforeLoad` calls `requirePermission(announcement:read)`. The list state (`status`, `company_id`, `page`, `take`, `sortBy`, `sortOrder`) comes from the shared URL schema through `parseListSearch`. The loader starts the query and never awaits it.
2. `/announcement/new` and `/announcement/$id/edit`: `beforeLoad` calls `requirePermission(announcement:manage)`. The edit route reads `version` only. A DRAFT check runs in the component, and a 409 `NOT_DRAFT` reloads the detail.
3. `/announcement/$id`: `beforeLoad` calls `requirePermission(announcement:read)`. The URL holds `version`, `ack_status`, `ack_page`, and `ack_take`.
4. Sidebar item "Pengumuman": `perm: announcement:read`; hiding is UX only.

All 16 server functions in `announcement.functions.ts` list `requireSessionMiddleware`, use a literal path, and use `GET` for a read and `POST` for a write (CSRF in `src/start.ts`). The Go API `RequirePerm` stays the authority (`api.md` #1 to #16). The `be` routes are not merged into this branch; the keys come from the contract and the plan, and the whole-branch review checks them against `routes.go`.

## Checklist coverage

- **Authorization (FS01):** every action uses a key from `PERMISSIONS`. `<Can>` gates Ubah, Hapus Draf, and Buat Koreksi with `announcement:manage`, and Terbitkan, Akhiri Sekarang, Arsipkan, and Batalkan Jadwal with `announcement:publish`. "Semua Perusahaan" needs `company:access:all`. The helper reads (`audience-count`, `employee-lookup`, `form-config`) wait for `announcement:manage`. No inline bypass logic.
- **No token in the browser (FS02):** no token, session id, or cookie access in the feature. The hooks read `currentUserAtom` only for the account scope of a query key.
- **requireSession (BR4):** 16 of 16 server functions list `requireSessionMiddleware`.
- **No personal data in a URL (FS11):** the URL holds ids, a status, a version, and paging. Employee names and numbers are never in a search param. The employee lookup text goes to a server function body of a GET input, not to a route URL, and is capped by `searchMaxLength` 100.
- **Idempotency keys (FS10, FS12):** publish, schedule, expire, and archive go through `useSessionCommand` with one attempt slot per command in the page that stays mounted. A lost answer shows "Kirim Ulang" with the same key. Hook rules are in `use.announcement-form.test.tsx`; the dialogs are in `publish-dialog.test.tsx` and `end-dialogs.test.tsx`.
- **Escaped output (FS03):** the body renders through `markdown-lite`, which builds React elements for paragraph, line break, bullet list, bold, and an `https` anchor (`rel="noopener noreferrer nofollow"`). Raw HTML shows as text (`announcement-detail.test.tsx`). Titles, names, and messages are React text.
- **Redirects (FS04):** navigation targets are constants or the id that the API returned. No `next` parameter.
- **Errors (FS06):** a 404 on an audience id shows one fixed note and never names another company (AC12). Other messages come from the API error.
- **Destructive action (FF08):** Hapus Draf uses `ConfirmDialog` with the destructive variant. Expire and archive use confirmation dialogs.
- **Env and bundle (FS05):** no `import.meta.env` or `process.env` in the added lines.
- **Client trust:** the form checks lengths and rules for fast feedback. The server checks again (BR28 parses the body at every save). The disabled audience of a correction is also left out of the update body (BR10), and the server rejects it.

## Screen check against `ui.md` (Elements rows of the HR screens, L230)

| Element row | Component | Test |
|---|---|---|
| List: filters, table, row link, "+ Buat Pengumuman" | `announcement-list*.tsx` | `announcement-list.test.tsx` |
| Create and edit: title, body tabs and toolbar, audience modes, count helper, flag, due date, "Tampil sampai" | `announcement-form.tsx`, `body-field.tsx`, `audience-fields.tsx`, `employee-picker.tsx` | `announcement-form.test.tsx` |
| Detail: header, Isi, Audiens, Konfirmasi counts, recipient table, Riwayat Versi | `announcement-detail.tsx`, `recipient-table.tsx`, `version-history.tsx` | `announcement-detail.test.tsx` |
| Detail actions: Ubah, Buat Koreksi, Hapus Draf, Terbitkan, Batalkan Jadwal, Akhiri Sekarang, Arsipkan | `detail-actions.tsx` | `announcement-detail.test.tsx` |
| Publish dialog: choice, count, warning text, Terbitkan | `publish-dialog.tsx` | `publish-dialog.test.tsx` |
| Expire and archive dialogs | `end-dialogs.tsx` | `end-dialogs.test.tsx` |
| Permission matrix rows 1 to 3 | `<Can>` in `detail-actions.tsx`; `requirePermission` in the routes; sidebar `perm` | `announcement-detail.test.tsx` (keys), `routes.test.ts` |

Not checked in a browser (no request; FQ06). `visual: /announcement/$id` of T30 is open.
