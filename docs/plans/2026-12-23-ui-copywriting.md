# Plan: ui-copywriting

Date: 2026-12-23 · Branch: `docs/ui-copywriting` (flow §2.0) · Tier: Fast · Job: docs
Modules: `-`

## Brief

- Goal: UI text in `apps/web` is unclear. It mixes English and Indonesian, shows technical words, and names one thing in several ways. The user asked for frontend rules so copy is clear, in context, and fits a business standard.
- Expected result: new rules DS-W06 to DS-W11 with a glossary of preferred terms, in the places where DS-W01 to DS-W05 already live. The list of old debt is recorded.
- Non-goals: no change to any UI string. No new check script (see Open choices). No new parallel rule file.

## Design

Extend, do not fork. DS-W01 to DS-W05 and `references/ux-writing.md` already cover action labels, casing, error shape, confirmation, and empty state. They do not cover language choice, terms, technical words, generic fallbacks, spelling, or tone words. The new rules fill exactly those gaps.

- `docs/DESIGN.md` → Writing: add DS-W06 to DS-W11 and a glossary table. Mirror each rule in `docs/design.rules.json` with `"enforcement": "review"`.
- `.agents/skills/frontend-design/`: add the rules and the glossary to `references/ux-writing.md`; update step 7 and the checklist in `SKILL.md`; update FU08 and FU10 in `frontend-dev-flow/references/rules.md`.
- Existing screens: no fix now. List the debt in `docs/DESIGN.md` → Known Deviations. A separate `refactor/` job fixes the strings.
- Coverage: DS-W01 to DS-W05 stay as they are. Do not repeat their content.

## Discovery findings

Sample of `apps/web/src` on 2026-12-23. Confidence labels: **[Certain]** = read in code.

### Bad UI text found (file:line)

| # | Problem | Evidence |
|---|---|---|
| 1 | English field label on the login form: "Email Address", "Password". The link right below says "Lupa Kata Sandi?" | `features/auth/components/login-form.tsx:69`, `:79`, `:97` |
| 2 | One word, two names: "Password Lama" / "Password Baru" vs "Kata sandi saat ini salah" | `features/me/components/index.tsx:278`, `:285`; `features/me/change-password/components/change-password-page.tsx:24` |
| 3 | "Upload" vs "Unggah" in the same toast family | `features/me/use.me.ts:44`, `features/me/signature/use.signature.ts:22` |
| 4 | English verb as a toast title: "Update Profil", "Update Alamat" | `features/user/use.user.ts:64`, `features/me/address/use.address.ts:35` |
| 5 | "User" for a person or an account; "Akun" and "Karyawan" cover the same idea elsewhere ("Total User", "User Aktif", "Tambah User") | `features/dashboard/components/dashboard-page.tsx:49`, `:57`, `:65`; `features/user/use.user.ts:51` |
| 6 | Status word differs: "User Ditangguhkan" on the dashboard, "Nonaktif" in lists, `SUSPENDED` = "Ditangguhkan" for an employee | `dashboard-page.tsx:65`; `features/employee/employee.labels.ts:8` |
| 7 | Generic fallback with "Silakan": "Terjadi kesalahan. Silakan coba lagi." It names no object, no cause, no fix. Five places | `lib/utils/error.ts:45`, `:55`; `features/me/components/index.tsx:312`; `features/me/address/components/index.tsx:305`; `components/route-error.tsx:11` |
| 8 | The toast shows the raw API message. One backend message is English: `as_of must be a date YYYY-MM-DD` | `components/providers/error.tsx:31`; `apps/api/internal/modules/organization/assignment_handler.go:16` |
| 9 | Developer words to the user: "field", "endpoint backend" | `features/user/components/dialogs/edit-profile.tsx:26` ("Minimal satu field harus diisi"); `components/dashboard/kpi-card.tsx:57` ("Data contoh — endpoint backend belum tersedia"); `packages/shared/src/settings/change.schema.ts:8` ("Password harus berupa teks") |
| 10 | Generic empty text "Tidak ada data ditemukan." (DS-G06 debt, same family) | `components/ui/table/data-table-grid.tsx:287` |
| 11 | "berhasil" in success toasts (DS-W03 debt) | `features/rbac/division/use.division.ts:43`; `features/user/use.user.ts:51`; `features/me/use.me.ts:28` ("Berhasil memperbarui profil") |
| 12 | "Silakan" in messages (ux-writing.md says avoid it) | `features/auth/components/login-page.tsx:29`, `:53`; `features/rbac/position/use.position.ts:68` |
| 13 | A toast title repeats the action in the message and mixes verbs: "Hapus Permanen" + "User dihapus secara permanen" | `features/user/use.user.ts:112` |

No hit for: "Pegawai" (0), "Apakah Anda" (0), "Ya, <aksi>" with literal grep on `confirmLabel=` (0 on this grep; the Known Deviations row says 29, so the grep needs the real pattern in T3). [Certain] for each row above; the counts below are string-literal counts from one grep, so [Likely] for the totals.

Term counts: Karyawan 30, Akun 22, User 15, Jabatan 20, Role 1, "Password" 6 vs "Kata sandi" 11, Upload 5 vs Unggah 2, Update 3 vs Ubah 24, Nonaktif 9 vs Ditangguhkan 3.

## Sources

1. Badan Bahasa, EYD Edisi V (Kepka 0424/I/BS.00.01/2022, 16 Aug 2022). It replaced PUEBI as the spelling standard. [Certain] — [Wikisource text](https://id.wikisource.org/wiki/Ejaan_Bahasa_Indonesia_yang_Disempurnakan_(2022)), [CNN Indonesia report](https://www.cnnindonesia.com/nasional/20220819101759-20-836412/kemendikbud-kembali-gunakan-istilah-eyd-setelah-pakai-puebi). The official text is at `ejaan.kemdikbud.go.id`. T3 reads it before the rules cite a spelling item.
2. KBBI Daring (`kbbi.kemdikbud.go.id`) is the check for standard words (kata baku), for example "nonaktif", "unggah", "kata sandi". [Likely] for those three words; T3 looks up each glossary word and records the result.
3. GOV.UK Design System, [Error message](https://design-system.service.gov.uk/components/error-message) and [Validation pattern](https://design-system.service.gov.uk/patterns/validation): say what is wrong and how to fix it; avoid "valid/invalid"; avoid "please". [Certain] for the first two points (primary page); [Likely] for the "please" point (reported by secondary sources).
4. Google Material Design, [Communication principles](https://codelabs.developers.google.com/codelabs/material-communication-guidance): voice stays the same, tone changes with context; for errors, tell how to fix, no blame, no humor. [Likely].
5. Nielsen Norman Group, [Error message guidelines](https://www.nngroup.com/articles/error-message-guidelines/): visible, constructive, polite, no blame. [Likely] (only the search summary was read).

Limit: no source gives a rule for "Silakan" in Indonesian business UI. The rule DS-W10 (no "Silakan" or "Mohon") is a project choice already in `ux-writing.md`. [Guessing] that it matches common Indonesian practice; the choice is ours.

## Proposed rules (DS-W06 and up)

Each rule gets a do and a don't from HRIS strings. Severity and `review` enforcement unless noted in T1.

| ID | Rule | Do | Don't |
|---|---|---|---|
| DS-W06 | **Indonesian words.** Every word users read is Indonesian, except a loanword in the glossary (Email, Status, Parameter, Notifikasi, NIK, BPJS). | "Kata sandi", "Unggah Foto" | "Password", "Upload Foto", "Email Address" |
| DS-W07 | **One term, one meaning.** Use the glossary term in labels, titles, toasts, and errors. A new term goes into the glossary first. | "Akun" for the login credential; "Karyawan" for the person employed | "User" and "Pegawai" beside "Akun" and "Karyawan" |
| DS-W08 | **No developer words.** No ID, UUID, null, payload, field, endpoint, token, request, server, HTTP code, or API key name in user text. Use the business word. | "Isi nama depan atau nama belakang." | "Minimal satu field harus diisi"; "endpoint backend belum tersedia" |
| DS-W09 | **No generic message.** Each case names the object and the action. A fallback for an unknown error names the action that failed and one next step. The UI never shows an API message that is not Indonesian or not reviewed. | "Alamat tidak dapat disimpan. Coba lagi. Jika gagal lagi, hubungi administrator." | "Terjadi kesalahan. Silakan coba lagi."; `as_of must be a date YYYY-MM-DD` |
| DS-W10 | **Plain, standard words.** Write standard Indonesian (EYD V, KBBI). One idea per sentence; at most 20 words for an instruction and 25 for a description. Use the direct form. No "Silakan", "Mohon", slang, or English verbs. Name a status by its business meaning. | "Ubah Alamat"; "Nonaktif" | "Update Alamat"; "Silakan coba lagi" |
| DS-W11 | **Context before wording.** Name the real object and the user's task in the title and the button. The same event has the same wording on every screen: title = action, toast = object + result. | Title "Tambah Divisi", toast "Divisi ditambahkan" | Title "Hapus Permanen", toast "User dihapus secara permanen" |

Rationale for 6 rules, not more: DS-W01 to DS-W05 stay the owners of labels, casing, errors, confirmations, and empty states. One rule per gap, no overlap. [Certain] for the gap analysis (read against `ux-writing.md`).

## Glossary (preferred UI term, one per meaning)

Source of each meaning: `docs/product-context.md` → Domain Vocabulary. The table lives in `docs/DESIGN.md` → Writing → Glossary. Proposal; terms marked * need the user's answer.

| Meaning (code / product-context) | UI term | Do not write |
|---|---|---|
| Account (login credential) | Akun | User, Account |
| User (person profile) * | Pengguna | User |
| Employee | Karyawan | Pegawai, Staf |
| Division / Position / Role | Divisi / Posisi / Jabatan | Departemen, Role |
| Company / Location | Perusahaan / Lokasi | Company, Cabang |
| Employee type | Tipe Karyawan | Jenis Karyawan |
| Permission | Hak Akses | Permission, Izin |
| Password | Kata Sandi | Password, Sandi |
| Active flag off | Nonaktif | Disabled, Mati |
| Employee status SUSPENDED | Ditangguhkan (employee only) | Nonaktif for an employee |
| Upload | Unggah | Upload |
| Edit saved data | Ubah (button); "diubah" (toast) | Update, Edit, Perbarui |
| Activity log | Log Aktivitas | Activity Log, Riwayat Aktivitas |
| Settings | Pengaturan | Settings |
| Approval | Persetujuan | Approval |
| Contract / Leave / Attendance | Kontrak / Cuti / Absensi | Contract, Leave |

Mixed items to decide: "Ubah" vs "Perbarui" (the toasts use "diperbarui" 3 times; buttons use "Ubah" 24 times), and "Dashboard" vs "Beranda".

## Machine check, or review only

The `apps/web/scripts/conventions/` rules scan the AST with ts-morph and have a baseline mechanism for debt (`_baseline.ts`).

| Rule | Check | Level |
|---|---|---|
| DS-W06 | Banned English words in string literals and JSX text: Password, Upload, Update, Email Address, Delete, Save, Cancel | Advisory (`warn`) with baseline, later gated |
| DS-W08 | Banned words: field, payload, endpoint, null, undefined, UUID in user text | Advisory with baseline |
| DS-W09 | Exact phrases: "Terjadi kesalahan", "Input tidak valid", "Tidak ada data" | Advisory with baseline |
| DS-W10 | "Silakan", "Mohon", "Apakah Anda", "Ya,", "berhasil" (DS-W03, DS-W04 debt too) | Advisory with baseline |
| DS-W07, DS-W11 | Needs meaning, not a word list | Review only |

[Likely] a word-list check works, because the AST already separates user text from identifiers; a false positive risk exists for words inside API paths or test files. [Guessing] on the exact false-positive rate. The check is a separate job (`chore/` or `feature/`): it touches `apps/web/scripts/` and needs its own plan, tests, and a reviewer of another model family. This job does not write it.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | fe | FE | docs | `docs/DESIGN.md` (Writing: DS-W06–W11, Glossary; Known Deviations rows), `docs/design.rules.json` | `frontend-design` | Docs only, no tests. Read-through: each rule has an id, a do, a don't. Grep `DS-W11` and `DS-W10` repo-wide for stale "DS-W01–W05" ranges (L005). CI only (user decision 2026-12-23, temporary deviation) | – |
| T2 | fe | FE | skill | `.agents/skills/frontend-design/references/ux-writing.md`, `.agents/skills/frontend-design/SKILL.md`, `.agents/skills/frontend-dev-flow/references/rules.md` (FU08, FU10), `.agents/skills/frontend-code-review/SKILL.md` if it lists DS-W ids | `frontend-design` | `bun run check:skills` runs in CI. CI only (user decision 2026-12-23, temporary deviation) | T1 |
| T3 | fe | FE | docs | Same files as T1 and T2 (fixes only) | `frontend-design` | Look up each glossary word in KBBI and read EYD V for each spelling claim; replace "Ya, <aksi>" count by a real grep; record counts in Known Deviations. CI only (user decision 2026-12-23, temporary deviation) | T1, T2 |

Order of work: T3's lookups run before T1 writes the rule text. Do T3 steps 1–2 first, then T1, then T2, then T3 step 3 (debt counts).

## Debt list (no fix in this job)

Add to `docs/DESIGN.md` → Known Deviations, with counts from T3:

- DS-W06: "Password", "Upload", "Update", "Email Address" in labels and toast titles.
- DS-W07: "User" for account or person (dashboard, `use.user.ts`); mixed status words.
- DS-W08: "field", "endpoint backend" in user text; schema messages in `packages/shared`.
- DS-W09: five generic fallbacks; raw API message in the toast; one English API message in the Go API.
- DS-W10: "Silakan" (about 6) and old "berhasil" and "Ya, <aksi>" debt stay under DS-W03 and DS-W04 rows.

## Plan stop answers (user, 2026-12-23)

1. The word-list check is a separate `chore/` job later. Not in this job.
2. "User" becomes "Pengguna" (the person) and "Akun" (the login record).
3. The edit verb is "Ubah"; the toast is "<Objek> diubah".
4. "Silakan" and "Mohon" are not used in messages. Direct form: "Isi email."
5. Existing screens: fix them in a separate `refactor/ui-copywriting` branch after this docs branch. This job lists the debt with `file:line` in `docs/DESIGN.md` → Known Deviations.
6. Backend messages: debt only (one English message listed under DS-W09).

## Open choices (closed at the Plan stop; kept for history)

1. **Where the check goes.** Recommend: review-only now, then a separate `chore/` job for the advisory word-list check. Alternative: write the check in this job (adds a reviewer pass and a script change).
2. **"User" term.** Recommend "Pengguna" for the person profile and "Akun" for the credential. Alternative: keep "User" as an accepted loanword.
3. **"Ubah" vs "Perbarui".** Recommend "Ubah" for buttons and "diubah" in toasts (matches DS-W01 and 24 existing uses).
4. **Backend messages.** DS-W09 says the UI never shows an unreviewed API message. Fixing the Go messages is a `bugfix/` job. Recommend: record in Known Deviations only.

## Execution Context

- Plan approved: user, 2026-12-23 (Plan stop, flow §5)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline. A plan mini never goes to the `orchestrator`
- Main executor: PENDING (chosen by the user at the Plan stop)
- Code reviewer: codex gpt-6-luna (other model family; the job touches `.agents/skills`)
- Review cap: 2
- Finish: stop before push (default)
- Team mode: solo (`bun run team:whoami`, 2026-12-23)
- Positions: all (solo)
- Verification: CI only (user decision 2026-12-23, temporary deviation)

## Ledger

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| build | T1, T2, T3 | claude:sonnet-5-5 | 60fbdbb → (this commit) | `bun run check:skills` | 0 | `skill-check: 39 skills, descriptions 10652/11000 characters, 0 error`; `python3 -c "import json;json.load(open('docs/design.rules.json'))"` ok. T3 limit: the KBBI and EYD V lookups were not run (no network read of those pages); glossary words stay [Likely] until the CODE review or the user checks them. Debt recounted with grep: "berhasil" 7 lines (the 70 estimate was wrong), "Ya, <aksi>" 0, "Tidak ada data" 1 |

Review round 1 (codex gpt-6-luna, REVISE, 4 findings c1-F1 to c1-F4) fixed in the commit after 4a21a24: `bun run check:skills` exit 0 (`0 error`); every `file:line` of the DS-W06 to DS-W11 Known Deviations rows re-read against the source.

Review round 2 (codex, REVISE, 2 medium, 1 low) fixed in the commit after b682f85: `bun run check:skills` exit 0 (`0 error`).

Review round 3 (codex, REVISE, 1 medium d3-F1) fixed in the commit after ca67ccb: `bun run check:skills` exit 0 (`0 error`).

Review round 4 (codex, REVISE, 1 medium d4-F1) fixed in the commit after 5bbe122: the error example names the supported step "Tambah Penempatan" (BR12, `docs/modules/organization/flow.md`). `bun run check:skills` exit 0.

Review round 5 (codex, REVISE, 1 medium d5-F1) fixed in the commit after 7aa7643: the error example is now the contract type case, with the step "Pilih Nonaktifkan" (`docs/modules/organization/README.md` AC23; `contract-type-columns.tsx:55`). `bun run check:skills` exit 0.

## Record

QA report: n/a — docs only, no behavior change.

Lessons: none — reason: no mistake in this phase.
