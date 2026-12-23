# Review: employee-import-platform PLAN r2

- Reviewed commit: `735d2c6b` (delta `5a74a7c6..735d2c6b` plus the r1 dispositions)
- Stage: PLAN, round 2 of cap 5 (Full)
- Reviewer: `codex:gpt-6.2-sol medium (cli, CODEX_HOME=~/.codex)`, `codex exec -s read-only` in the detached review checkout at `735d2c6b`
- Slices: 1 (203 lines)
- Result: REVISE (2 medium). Both accepted. The reviewer upheld the rejection of r1 s1 F4 and accepted the other 20 r1 fixes.

## Reply

```text
Verdict: REVISE
Summary: Dua temuan baru muncul pada delta. Penolakan s1 F4 dapat diterima karena mempertahankan schema lama tidak menyelesaikan ketidakcocokan tipe Go.

Findings:
- id: F1
  severity: medium
  rule: H06
  path: docs/plans/2026-12-24-employee-import-platform.md:65
  evidence: Perubahan `ImportIssueCode` menjadi enum membuat lookup `IMPORT_ISSUE_MESSAGES[issue.code]` di `import.labels.ts:146` tidak valid karena `issue.code` bertipe `string`. Pemeriksaan null pada `column` juga belum cukup untuk memastikan key valid.
  fix: Tambahkan pemeriksaan keanggotaan key untuk kedua lookup pada T4, beserta pengujian fallback.
- id: F2
  severity: medium
  rule: "-"
  path: docs/plans/2026-12-24-employee-import-platform.md:82
  evidence: T4 menambahkan `apps/web/src/lib/contract-types.ts`. Ownership menetapkan perpindahan kepemilikan kepada FE setelah contract SHA, tetapi `May write` FE tidak mencakup file tersebut.
  fix: Tambahkan `apps/web/src/lib/contract-types.ts` ke `May write` FE setelah contract SHA.

Coverage: Seluruh 22 disposition Round 1, perubahan Verification, referensi path dan nomor baris yang tersedia, ownership, urutan dependency, serta sintaks tabel Markdown. 20 perbaikan diterima tanpa temuan lanjutan.

Limitations: Draft lock typecheck dan hasil `rg` hanya diperiksa berdasarkan bukti dalam excerpt. Pemeriksaan tambahan dilakukan secara read-only pada `import.labels.ts`. Tidak ada file yang diubah atau pengujian yang dijalankan.
```

## Dispositions

| Finding | Severity | Decision | Fix |
|---|---|---|---|
| F1 | medium | accepted | N1 and T4: a key check before each lookup of `IMPORT_ISSUE_MESSAGES` and `IMPORT_COLUMN_LABELS`, with the fallback text; T4 Verification adds the UI test of an unknown `code` and a `null` or unknown `column`. |
| F2 | medium | accepted | `apps/web/src/lib/contract-types.ts` is in the `fe` `May write` cell after the contract SHA. |

## Lesson candidates

- No new lesson: F1 continues r1 s3 F1 (L608), and F2 is a one-step slip of the r1 fix.
