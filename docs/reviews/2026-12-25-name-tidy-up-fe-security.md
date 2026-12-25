# Security review: name tidy-up, track fe (T20)

Date: 2026-12-25 · Branch: `feature/name-tidy-up-fe` (from `dab05c1b`; T17 `dc45ef72`, T18 `091ea644`, T19 `3409ff4c`) · Reviewer: FE self-review (solo mode, `claude:claude-sonnet-5-5`). The CODE review by another model family is a separate gate that the orchestrator runs.

Scope: apps/web (`apps/web/src/features/settings/name-tidy/`, `apps/web/src/app/(application)/system-settings/name-tidy/`, `apps/web/src/features/settings/settings-access.ts`, `apps/web/src/routeTree.gen.ts`)
Skill: frontend-security-review
Findings: none open. Observations O1 to O4 are recorded below; none is a finding of a rule.
Remediation: none needed.
Re-review: CI runs `bun run check:security` on the pushed SHA (user decision 2026-12-23, temporary deviation, re-confirmed 2026-12-24). The worker ran only the cheap local checks after the last source commit `3409ff4c`: `bun run --cwd apps/web test:logic src/test/settings` (26 files, 350 tests), `bun run --cwd apps/web test:ui src/test/settings` (20 files, 491 tests), `bun run --cwd apps/web typecheck:heap` exit 0, `bun run --cwd apps/web check:conventions` (0 error, 0 warn), `bun run --cwd apps/web check:arch` (22 tests), `bun scripts/check-parity.ts` (0 error, 0 warn), `bun .agents/skills/frontend-verify/scripts/verify-greps.ts --base f398ccbd` (no hit). `bun run check:audit` does not apply: the track adds no dependency. CODE review round 1 (`ntfe-r1`, 10 findings, all accepted) changed four product files after that review: `name-tidy.form.ts` (the stored value is checked with the bounds of the parameter schema; a 422 that names a property in its message maps to the field), `name-tidy-form.tsx` (the word list has no raw `maxLength`; a failed re-read keeps the form and its draft), `name-tidy-summary.tsx`, and `name-tidy-page.tsx`. No new input, route, server function, storage, or HTML rendering exists; the checks above still hold on the final code (`rg` of the storage, env, HTML, and redirect patterns prints nothing). Checks after the last source commit `1409f063`: `test:logic src/test/settings` (26 files, 362 tests), `test:ui src/test/settings` (21 files, 511 tests), `typecheck:heap` exit 0, `check:conventions` 0 error, `check:arch` 22 tests, `check-parity` 0 error, `verify-greps` no hit. The SHA that holds the final tests is `d0de876d`.
Status: PASS

## Checklist (plan T20)

| Check | Result | Evidence |
| --- | --- | --- |
| `<Can>` and the route guard are UX only (FS01) | Pass | The route has `beforeLoad: requirePermission(context.store, PERMISSIONS.settings.read)` (`system-settings/name-tidy/index.tsx`). The form shows only for `canSaveNameTidy` (`settings:manage` and `company:access:all`). The authority is the API: the save goes to the existing version route, which keeps its own `RequirePerm` and the Settings BR27 service check (verify after merge: the whole-branch CODE review reads `settings/routes.go`). The tests `name-tidy-page.test.tsx` (guard and the three permission states) and `settings-tabs.test.ts` cover the UX layers |
| The save is a POST server function behind the session middleware and CSRF (FS01, FS07, FS08) | Pass | The page adds no server function. It calls `parameterService.createVersion`, which calls `parameterVersionCreateFn`: `createServerFn({ method: "POST" })` with `requireSessionMiddleware` and `apiInput` (`parameter.functions.ts:22-25`). The reads use `parameterVersionListFn` and `parameterDetailFn` (`GET`, same middleware). CSRF runs in `src/start.ts` for every request; the track does not touch it |
| No token in the browser (FS02) | Pass | `rg -n -e "localStorage" -e "sessionStorage" -e "import\.meta\.env" -e "process\.env" -e "window\.location" -e "navigate\(" -e "createServerFn" apps/web/src/features/settings/name-tidy "apps/web/src/app/(application)/system-settings/name-tidy"` prints nothing (exit 1). The query key holds the account id and the literal `name-tidy` and `summary`, never a token |
| The word list renders as text, never as HTML (FS03) | Pass | No `dangerouslySetInnerHTML` in the track. The read-only view maps each word into a `<li>` text node; the summary prints a joined string in a `<p>`; the `Textarea` holds the words as its value. A word such as `<b>x</b>` passes the schema (it has no separator), so it can be stored. It shows as plain text in all three places because React escapes it |
| Redirects (FS04) | Pass | The track has no redirect from user data. The guard uses `requirePermission` (redirect to `/`). The link "Lihat Riwayat Versi" has a fixed path with the constant key |
| Errors (FS06) | Pass | A save error shows `error.message` of an `ApiClientError` or a fixed Indonesian text through `errorAtom`. A 403 and a 409 show fixed texts. No `error.stack`, no `console.*` call in the track |
| Client trust (FF05, FS09) | Pass | The body holds `scope_level: "global"`, `scope_id: null`, the value, the date, the reason, and the key. No owner, role, or status field. The browser check of the word list is advisory (AC176): the server decides, and a server 422 maps to the fields (test "maps a 422 on a word index to the typed line") |
| Idempotency (FS10, FS12) | Pass | The write uses `useFormParameterVersion` (the outcome layer). The key is created by the hook, not per click. The form is read-only while the outcome is uncertain and "Kirim Ulang" reuses the key and body. Tests: `use.name-tidy.test.tsx` ("resends the same idempotency key after a lost answer") and `name-tidy-page.test.tsx` ("shows the uncertain state ... resends with the same key") |
| No personal data in a URL (FS11) | Pass | The route has no search param. The version history link uses the parameter key and `section=versions` only |
| Env and bundle (FS05) | Pass | No `VITE_*`, no `process.env`, no `*.server.ts` import in the track |
| Rules key copy (N3) | Pass | The page imports `nameTidyKey`, `parseFixedWordLines`, and `nameTidyValueOf` from `@hris/shared/settings/name-tidy.schema`. No local copy of the key table or of the schema |

## ui.md comparison (L230)

Each row of `docs/modules/employee/ui.md` → Name tidy-up page → Elements, and the Permission matrix, against the component. The SHA that holds the T19 tests (`name-tidy-elements.test.tsx`, `name-tidy-page.test.tsx`) is `3409ff4c`; no later commit changes a source file of the track.

| Elements row | Component | Test |
| --- | --- | --- |
| Summary "Aturan Saat Ini" | `name-tidy-summary.tsx`; the read is `loadSummary` (`status=effective`, `scope_level=global`, `take=1`). First 10 words and "dan n lainnya" in `formatNameTidySummary` | `name-tidy-elements.test.tsx` row 1 and 2, `name-tidy.form.test.ts`, `use.name-tidy.test.tsx` |
| Summary "Versi berikutnya" | `name-tidy.next-version.ts` (last page of 100, recheck once, "Tidak ada versi terjadwal", "Tanggal tidak dapat ditentukan") | `name-tidy.next-version.test.ts` (7 cases), `name-tidy-page.test.tsx` |
| Info `Alert` | `NAME_TIDY_INFO` in `name-tidy.labels.ts`, copied from the row | `name-tidy-elements.test.tsx` (exact text) |
| Kata pengecualian | `TextareaForm` in `name-tidy-form.tsx`, help text, second line, counter "n dari 200 kata" | `name-tidy-elements.test.tsx`, `name-tidy-page.test.tsx` |
| Batas huruf kapital pendek | `InputForm` with `inputMode="numeric"`, help text | `name-tidy-elements.test.tsx` |
| Berlaku Mulai | `DatePickerForm`; the default and the lower bound are `earliest_effective_from` | `name-tidy-elements.test.tsx` (day 29 disabled, day 30 enabled) |
| Alasan | `TextareaForm`, required | `name-tidy-elements.test.tsx` |
| Simpan | One submit button; `POST` through `useFormParameterVersion` | `name-tidy-page.test.tsx` ("sends a global version ...") |
| Setel Ulang | Ghost button; `ConfirmDialog` "Buang perubahan?" only when the form is dirty (DS-O05) | `name-tidy-page.test.tsx`, `name-tidy-elements.test.tsx` |
| Link "Lihat Riwayat Versi" | `Link` to `/system-settings/parameters/$key` with `name_tidy.rules` | `name-tidy-page.test.tsx`, `name-tidy-elements.test.tsx` |
| States (Summary, Form) | Skeleton, `Alert` with "Coba Lagi", empty text, read-only text | `name-tidy-page.test.tsx` |
| Permission matrix | `canSaveNameTidy` (both keys), route guard (`settings:read`) | `settings-tabs.test.ts`, `name-tidy-elements.test.tsx` (it.each of the three accounts), `name-tidy-page.test.tsx` (guard) |

## Observations (no rule violated)

- **O1.** `ui.md` names `status=active` in the summary query. The contract enum `SettingsVersionStatus` is `scheduled | effective | ended | cancelled`, so the code uses `effective` (the quiet hours page does the same). Records task (ARC): correct the word in `ui.md` and `api.md`.
- **O2.** The Elements row says "Belum diatur" and the States row says "Aturan belum diatur. Menyimpan nama gagal sampai aturan diisi." for the same empty case. The page shows the States text, which contains the phrase. Records task (ARC): drop one of the two.
- **O3.** `ui.md` has no text for a stored value that breaks the shape of the parameter. The page shows "Nilai tersimpan tidak valid. Menyimpan nama gagal sampai aturan diperbaiki." (BR79 says the API answers 500 in this case). Records task (ARC): add the text to `ui.md` → States.
- **O4.** The plan row T17 lists `name-tidy.functions.ts`. The track adds none: the page needs no new endpoint, and a second server function for the same route would copy `parameter.functions.ts` (AGENTS.md → Coding guidelines 3). The quiet hours page does the same. The server-function checks above therefore read the existing parameter functions.
