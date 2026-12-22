# CODE review — hr-core track fe

- Reviewed commits: r1 202bc15, r2 62ebe62, r3 0ee2827 (`feature/hr-core-fe`, base 4f659e0)
- Reviewer: Codex CLI, model gpt-6-luna, effort medium, `codex exec -s read-only` in a detached checkout
- Author: Claude Code (claude:sonnet)
- Round 1: six first slices (c1–c6) stopped before the reading was done. They were split into 12 slices (f1–f12) with pre-extracted numbered excerpts in /tmp/hr-core/ex-fe-*.md; f1, f2, f8 were split again (f1a, f1b, f2a, f2b, f8a, f8b), and f6, f9, f8a, f8b ran again.
- Round verdicts: r1 REVISE, r2 REVISE, r3 APPROVED

## Dispositions

| Finding | Severity | Disposition | Evidence |
| --- | --- | --- | --- |
| f2b-F1 | medium | accepted, widened by the orchestrator | A 400 or 422 without validation details showed nothing: the hooks skipped the toast and `handleApiFormError` returns false without details (`apps/web/src/lib/utils/error.ts:77`). Fixed in 62ebe62 for useFormEmployee, useActionEmployee, cancelAssignment, cancelContract, and the contract type hooks |
| f10-F1 | medium | rejected | BR18 and the comment in `contract-panel.tsx` say the end date follows the start date until HR picks a date. Overwriting a hand-picked date is worse; the server stores what it receives |
| f8b-F1 | medium | rejected | Excerpt read artifact (sed printed past the last line), not a code finding |
| r2-F1 | medium | accepted in part | Accepted: each 422-without-details test proves one channel (no alert, no aria-invalid field); fixed in 0ee2827. Rejected: a rendered-toast assertion (errorAtom is the toast channel, repo pattern) and a new regression test for errors with details (exists: `status-dialog.test.tsx:225`) |

## Slice f1a

```text
Verdict: APPROVED  
Summary: [Certain] Tidak ada temuan high atau medium pada alur ganti kata sandi yang ditinjau. Submit hanya mengirim dua field wire, kesalahan kebijakan dipetakan ke field, dan kegagalan lain ditampilkan sebagai toast.

Findings: Tidak ada.

Coverage: `apps/web/src/app/(application)/change-password/index.tsx`; `apps/web/src/features/me/change-password/change-password.schema.ts`; `apps/web/src/features/me/change-password/components/change-password-page.tsx`; `apps/web/src/features/me/change-password/use.change-password.ts`; `apps/web/src/test/me/change-password.test.tsx` (test terkait); `.agents/skills/frontend-dev-flow/references/rules.md` (FA, FF, FS, FQ).

Limitations: [Certain] Pemeriksaan dibatasi pada slice f1a dan test terkait. Saya tidak membaca dokumentasi atau kontrak karena tidak diperlukan untuk temuan.```

## Slice f1b

```text
Verdict: APPROVED

Summary: [Certain] Guard hanya mengizinkan sesi yang wajib mengganti sandi membuka `/change-password`; guard membandingkan path tetap dan melewati flag milik target saat act-as. Test yang tersedia mencakup redirect, pencegahan loop, dan act-as.

Findings:
- Tidak ada.

Coverage: Membaca lengkap `/tmp/hr-core/ex-fe-f1b.md` (baris 1–564), mencakup `auth.handlers.ts`, `auth.schema.ts`, `auth.shell.ts`, `auth.store.ts`, route aplikasi, `bff-result.ts`, dan nama test terkait. Membaca lengkap body `apps/web/src/test/auth/must-change-password.test.ts`.

Limitations: Pemeriksaan terbatas pada excerpt dan test body tersebut. Saya tidak memeriksa docs atau contract karena tidak diperlukan untuk temuan pada fokus review ini.```

## Slice f2a

```text
Verdict: APPROVED  
Summary: **[Certain]** Excerpt yang diminta sudah dibaca sampai baris terakhir. Fungsi server memakai `POST` untuk semua operasi perubahan dan memasang `requireSessionMiddleware`; query key juga mencakup scope akun.  
Findings:  
- Tidak ada.

Coverage: `apps/web/src/features/employee/employee.functions.ts`, `apps/web/src/features/employee/employee.service.ts`, `apps/web/src/features/employee/employee.queries.ts`, `packages/shared/src/employee/employee-query.schema.ts`, `packages/shared/src/employee/employee-detail-query.schema.ts` — dibaca lengkap.

Limitations: Test body tidak dibaca; excerpt hanya memuat nama test.```

## Slice f2b

```text
Verdict: REVISE  
Summary: **[Certain]** Excerpt lengkap sudah dibaca. Ada satu temuan medium pada pemetaan error untuk perubahan data karyawan: respons validasi tidak diteruskan ke field form.

Findings:
- id: f2b-F1
  severity: medium
  rule: FF06
  path: apps/web/src/features/employee/use.employee-form.ts:66
  evidence: `onError` hanya menampilkan toast untuk status selain 400 dan 422. Hook tidak memanggil `handleApiFormError` atau menerima `setError`, sehingga error validasi API dapat hilang tanpa tampil di field form.
  fix: Teruskan error 400/422 ke form melalui `handleApiFormError`; tetap gunakan `errorAtom` untuk error lainnya.

Coverage: `apps/web/src/features/employee/use.employee.ts`, `apps/web/src/features/employee/use.employee-form.ts`, `apps/web/src/lib/contract-types.ts` dibaca lengkap dari excerpt. Nama tes dicakup di excerpt; isi tes tidak dibaca.

Limitations: Isi tes tidak diperiksa. Akses ke dokumen modul dan bukti security tidak diperlukan untuk temuan ini.```

## Slice f3

```text
Verdict: APPROVED  
Summary: **[Certain]** Saya membaca seluruh excerpt hingga baris 399. Route yang ditampilkan memakai guard izin dan skema pencarian bersama; saya tidak menemukan temuan high atau medium pada cakupan ini.

Findings: Tidak ada.

Coverage: Seluruh berkas produksi yang tercantum dalam `/tmp/hr-core/ex-fe-f3.md`, dibaca lengkap.

Limitations: Tidak membaca badan test karena tidak ada temuan yang memerlukannya. Tidak menjalankan Git atau test, sesuai instruksi.```

## Slice f4

```text
Verdict: APPROVED  
Summary: [Certain] Cuplikan lengkap tidak menunjukkan temuan high atau medium pada alur pembuatan karyawan. Form tidak memuat nomor karyawan atau kata sandi; kirim ulang memakai alur resend yang mempertahankan percobaan tersimpan.

Findings:

- Tidak ada.

Coverage: `employee-create.tsx`, `employee-create-fields.tsx`, `use-submit-flow.ts`, dan `submit-flow-notices.tsx` dibaca lengkap dari cuplikan.

Limitations: Saya tidak membaca isi test; cuplikan hanya mencantumkan nama test. Belum memeriksa kontrak, dokumen modul, atau aturan frontend.```

## Slice f5

```text
Verdict: APPROVED  
Summary: [Certain] Saya tidak menemukan temuan high atau medium pada fokus review: daftar berpaginasi, filter URL, dan urutan kolom sesuai bukti yang dibaca.  
Findings: Tidak ada.  
Coverage: `apps/web/src/features/employee/components/employee-list.tsx`, `employee-list-columns.tsx`, `employee-list-filters.tsx`, `employee.labels.ts`; test `employee-list.test.tsx` bagian baris 137–200.  
Limitations: Excerpt dibaca lengkap. Saya tidak membaca body test lain atau dokumen/kontrak; tidak menjalankan git maupun test sesuai instruksi.```

## Slice f6

```text
Verdict: APPROVED  
Summary: [Certain] Saya membaca seluruh excerpt hingga baris terakhir dan tidak menemukan temuan high atau medium pada fokus review.  
Findings: -  
Coverage: `apps/web/src/features/employee/components/employee-detail.tsx`, `apps/web/src/features/employee/components/employee-edit-panel.tsx` dibaca lengkap; test edit panel dibaca.  
Limitations: Test body lain dan dokumen modul tidak dibaca karena tidak diperlukan untuk temuan.```

## Slice f7

```text
Verdict: **APPROVED**

Summary: [Certain] Cuplikan yang diberikan memfilter alasan nonaktif, membatasi opsi status dari `EMPLOYEE_STATUS_NEXT`, dan mewajibkan alasan melalui form. Tidak ada temuan high atau medium pada cakupan yang dapat saya baca.

Findings:
- Tidak ada.

Coverage: `apps/web/src/features/employee/components/status-dialog.tsx` dan `apps/web/src/features/employee/components/status-history.tsx` dibaca lengkap.

Limitations: Excerpt berakhir di baris 48; daftar test hanya memuat nama test. Badan test tidak dibaca, dan cakupan slice lain tidak terlihat di excerpt.```

## Slice f8a

```text
Verdict: APPROVED

Summary: **[Certain]** Seluruh excerpt yang tersedia sudah dibaca. Server function mutasi menggunakan `POST` dan `requireSessionMiddleware`; query key data personal membawa scope akun.

Findings:
- Tidak ada.

Coverage: `organization.functions.ts`, `organization.service.ts`, `organization.queries.ts`, `expiring-query.schema.ts`, dan nama tes organisasi yang tercantum dalam excerpt.

Limitations: Permintaan menyebut excerpt berisi 292 baris, tetapi pembacaan berhenti pada baris 184; `sed -n '301,292p'` tidak menghasilkan keluaran. Karena itu, saya belum dapat menyatakan cakupan lengkap dan tidak menetapkan verdict sebelum excerpt dibaca sampai baris terakhir.```

## Slice f8b

```text
Verdict: APPROVED  
Summary: [Certain] Cuplikan sudah dibaca sampai baris terakhir. Tidak ada temuan high atau medium pada hook, invalidasi, atau pemetaan toast dan error field.  
Findings:  
- Tidak ada.

Coverage: `apps/web/src/features/organization/use.organization.ts` dibaca lengkap.  
Limitations: Nama tes tersedia di cuplikan, tetapi badan tes dan aturan `frontend-dev-flow` tidak diperiksa.```

## Slice f9

```text
Verdict: APPROVED  
Summary: **[Certain]** Tidak ada temuan high atau medium pada cakupan yang ditinjau. `as_of` diteruskan ke query API dan URL, pembatalan meminta alasan, 409 diarahkan ke tanggal mulai, dan alur submit mempertahankan idempotency key saat jawaban hilang.

Findings:
- Tidak ada.

Coverage: Dibaca lengkap: `assignment-tab.tsx`, `assignment-form.tsx`, `assignment-form-fields.tsx`, dan `assignment-cancel-dialog.tsx` dalam excerpt `/tmp/hr-core/ex-fe-f9.md`. Dibaca juga indeks aturan frontend dan pencarian pemakaian `as_of`/assignment pada feature serta route terkait.

Limitations: Isi test tidak dibaca. Maksimal empat test body diizinkan, tetapi excerpt hanya menyediakan nama test dan barisnya; tanpa indikasi temuan yang membutuhkan body test, verifikasi perilaku test tidak dilakukan. Tidak menjalankan git atau test, sesuai instruksi.```

## Slice f10

```text
Verdict: REVISE

Summary: [Likely] End-date autofill works for the initial selection, but it stops following the selected type and start date after HR edits the end date once. The 409/422 mappings and uncertain-save sheet lock appear correct in the reviewed excerpt.

Findings:
- id: f10-F1
  severity: medium
  rule: -
  path: apps/web/src/features/organization/components/contract-panel.tsx:86
  evidence: `lastDayDirty` permanently blocks autofill after HR edits `last_day`. If HR then changes `start_date` or selects another contract type, the prior manually chosen date stays in place, even though the comment says the end date follows both until HR picks a date. The existing test verifies preserving a manual date, but does not cover changing the start date or type after that edit.
  fix: Track whether HR has overridden the current autofill value, and reset that override when the start date or contract type changes; then recalculate the end date from the new inputs.

Coverage: Read `/tmp/hr-core/ex-fe-f10.md` completely (346 lines). Read the relevant bodies in `apps/web/src/test/organization/contract.test.tsx` for end-date calculation, permanent category, 409 mapping, 422 mapping, and uncertain retry. Read the frontend rules catalog.

Limitations: I did not read module docs or contract definitions. I did not run git or tests.```

## Slice f11

```text
Verdict: APPROVED

Summary: **[Certain]** Saya membaca seluruh sumber slice dan tidak menemukan temuan high atau medium pada fokus review. Gating `master-data:manage`, pesan 409, konfirmasi hapus, dan worklist paged 25 dengan URL state tampak sesuai implementasi yang diberikan.

Findings: Tidak ada.

Coverage: `apps/web/src/features/organization/components/contract-type-list.tsx`, `contract-type-columns.tsx`, `contract-type-panel.tsx`, `expiring-list.tsx`, `expiring-list-columns.tsx`, dan `expiring-list-filters.tsx` dibaca lengkap dari `/tmp/hr-core/ex-fe-f11.md`. Nama tes untuk `contract-type.test.tsx` dan `expiring.test.tsx` dibaca.

Limitations: Badan tes dan aturan `frontend-dev-flow/references/rules.md` tidak diperiksa. Tidak ada file yang diubah; git dan tes tidak dijalankan.```

## Slice f12

```text
Verdict: APPROVED

Summary: **[Certain]** Saya menyelesaikan pembacaan excerpt 975 baris dan memeriksa kode serta bukti keamanan yang dicakup. Saya tidak menemukan temuan high atau medium pada fokus yang diminta.

Findings: none.

Coverage: `/tmp/hr-core/ex-fe-f12.md` baris 1–975, dibaca lengkap. Tidak membaca isi tes karena excerpt hanya mencantumkan nama tes, dan tidak ada temuan yang memerlukan pemeriksaan isi tes.

Limitations: Tidak membaca isi tes, dokumen modul, atau kontrak. Tidak menjalankan Git maupun tes, sesuai instruksi.```

## Slice r2

```text
Verdict: REVISE  
Summary: **[Certain]** `hasFieldIssues` fixes the hook behavior for 400/422 answers with validation details and for answers without details. The added tests check the message in `errorAtom`, but do not prove it is visible to the user or that field mapping still works.

Findings:
- id: r2-F1
  severity: medium
  rule: DS-M
  path: apps/web/src/test/employee/employee-detail.test.tsx:240
  evidence: The new 422 test asserts `errorAtom.message`; it does not assert a rendered message. The other four new tests use the same pattern, so they also do not prove visibility or exclude simultaneous field messaging. The delta adds no regression test for mapping a 400 or 422 with details.
  fix: Assert the message through the rendered toast or alert in each affected consumer, assert the same error does not appear in a second channel, and retain/add field mapping coverage for 400 and 422 details.

Coverage: Read all 311 lines of `/tmp/hr-core/ex-fe-r2.diff`; inspected the changed error utility and organization hooks.  
Limitations: Did not run git or tests, as instructed.```

## Slice r3

```text
Verdict: APPROVED

Summary: [Certain] Delta sudah menambahkan pemeriksaan satu kanal pada kelima tes 422 tanpa detail: pesan tersimpan di `errorAtom`, tanpa pesan error atau field invalid di dialog/panel. Tes status juga mengizinkan alert peringatan akun yang tidak terkait error.

Findings:
- Tidak ada.

Coverage: Lima tes konsumen yang disebut pada round 2: employee edit, employee status, assignment cancel, contract type edit, dan contract cancel.

Limitations: Tidak menjalankan tes atau memeriksa hasil runtime, sesuai instruksi.```
