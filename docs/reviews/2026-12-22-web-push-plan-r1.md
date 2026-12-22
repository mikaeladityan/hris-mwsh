# PLAN review r1 — web-push

- Reviewed commit: efaf6dc
- Reviewer: Codex CLI 0.179.0, model gpt-6-luna, effort medium, `codex exec -s read-only` in a detached checkout
- Author: Claude Code (claude:sonnet)
- Slices: p1 (brief, per position, tasks), p2 (ownership, Execution Context, ledger)
- Round verdict: REVISE

## Slice p1

```text
Verdict: REVISE  
Summary: [Certain] Rencana membagi kepemilikan track dengan cukup jelas, tetapi tugas kontrak tidak mencakup seluruh perubahan spesifikasi yang diperlukan dan verifikasi FE belum membuktikan kontrak integrasinya. Modul `notification` memang menyebut kriteria Web Push, tetapi bagian referensi dan katalog aturan yang diwajibkan belum seluruhnya diperiksa.

Findings:
- id: p1-F1
  severity: high
  rule: H01, H07
  path: docs/plans/2026-12-22-web-push.md: T6
  evidence: T6 membatasi contract lock pada migrasi, `paths/me.yaml`, `components/me.yaml`, dan opsional `components/responses.yaml`. Tugas ini tidak mencantumkan kontrak untuk tiga parameter Settings, walau change brief menyebut parameter tersebut dan T9 menambahkan `FirstValue` pada katalog Settings.
  fix: Cantumkan perubahan OpenAPI untuk parameter Settings di T6 bila memang menjadi wire contract. Jika parameter hanya konfigurasi internal, jelaskan dasar desain bahwa tidak ada kontrak Settings yang berubah.

- id: p1-F2
  severity: medium
  rule: H07
  path: docs/plans/2026-12-22-web-push.md: T6, T12
  evidence: T6 menyatakan semua route nyata harus masuk contract lock sebelum consumer mulai. T12 memasukkan worker dan fan-out sebagai consumer, tetapi `Depends` T12 hanya T7; T7 membuktikan hand-off SHA, bukan penyelesaian pemeriksaan kontrak atau kontrak Settings yang diperlukan.
  fix: Nyatakan dependensi T12 pada kontrak lock yang lengkap dan sertakan verifikasi kontrak yang mencakup semua route dan parameter yang dipakai consumer.

- id: p1-F3
  severity: medium
  rule: -
  path: docs/plans/2026-12-22-web-push.md: T23
  evidence: Verifikasi FE meminta typecheck dan parity, tetapi tidak menyebut pemeriksaan bahwa request dan response BFF memakai tipe hasil kontrak untuk route `/api/app/me/push`. Sementara T6 menyebut hanya “Expected caller errors: none” tanpa daftar operasi atau tipe yang akan dipakai FE.
  fix: Sebutkan operasi kontrak dan hasil verifikasi bahwa fungsi BFF memakai tipe generated untuk setiap operasi Web Push.

Coverage: AGENTS.md Writing standard, Backend rules, Frontend rules; `docs/product-context.md`; `docs/plans/2026-12-22-web-push.md` Change brief, Per position, Tasks; `docs/modules/notification/README.md` bagian yang terbaca terkait Web Push dan aktor. Tidak selesai memeriksa file rencana secara penuh karena keluaran pembacaan dipotong.  
Limitations: Tidak membaca seluruh bagian 1–114 rencana dalam keluaran lengkap, `docs/ai-development-flow.md` §6.2, `.agents/skills/feature-plan/SKILL.md`, atau seluruh katalog aturan BE/FE; karena itu temuan lain, cakupan setiap AC46–AC77/BR33–BR48, urutan lock, dan Execution Context belum dapat dipastikan.```

## Slice p2

```text
Verdict: REVISE  
Summary: [Certain] Ada masalah urutan dependensi: T19–T22 dapat mulai sebelum T18 menggabungkan backend, padahal frontend bergantung pada kontrak backend yang tersedia. Daftar ownership menetapkan satu jalur penulisan per file, tetapi `Execution Context` juga menetapkan data pelaksanaan penting tetap `PENDING`.

Findings:
- id: p2-F1
  severity: high
  rule: docs/ai-development-flow.md §6.2
  path: docs/plans/2026-12-22-web-push.md:84
  evidence: T19 bergantung hanya pada T7, yaitu hand-off kontrak; T20–T22 juga hanya bergantung pada T7 atau tugas FE lain. T18, yang menggabungkan track BE dan menyerahkan implementasi ke ARC, tidak menjadi dependensi. Skenario: FE mulai sebelum endpoint backend dan kontrak yang telah dikunci siap di cabang integrasi, sehingga pemeriksaan tipe atau integrasi tidak dapat diverifikasi terhadap hasil BE.
  fix: Tambahkan dependensi yang memastikan track FE memakai SHA kontrak terkunci dan menunggu integrasi backend yang diperlukan sebelum verifikasi integrasi. Jika pekerjaan FE memang boleh paralel dengan BE, bedakan pemeriksaan lokal dari pemeriksaan yang memerlukan hasil BE, lalu jadwalkan pemeriksaan integrasi setelah T18.

- id: p2-F2
  severity: medium
  rule: `.agents/skills/feature-plan/templates/plan.md` → Execution Context
  path: docs/plans/2026-12-22-web-push.md:145
  evidence: `Contract SHA`, `Fork SHA`, `Base commit`, dan `Environment per track` bernilai `PENDING`. Template meminta SHA dan konfigurasi lingkungan per track; flow §6.2 menjadikan SHA kontrak sebagai titik dependensi build, sedangkan worker-spec memerlukan Base, Contract, Fork SHA, serta slot dan port. Catatan `Execution mode: PENDING` menyebut pilihan akan diminta dalam start bundle, tetapi Execution Context belum mencatat hasilnya.
  fix: Isi bidang SHA dan lingkungan saat start bundle atau sebelum dispatch worker. Catat mode yang dipilih, lalu perbarui Execution Context ketika SHA dan nilai lingkungan diketahui.

Coverage: [AGENTS.md] bagian Backend rules, Frontend rules, Writing standard; `docs/product-context.md`; seluruh Tasks (42–114), Ownership, Execution Context, dan Ledger (115–159) pada plan; template plan; worker-spec bagian Ownership dan aturan dispatch; `docs/ai-development-flow.md` fase, §5/§6.2 yang relevan. Memetakan AC46–AC77 ke Verification tugas dan memeriksa kepemilikan file serta aturan SOP backend/frontend.  
Limitations: Module docs tidak ditinjau ulang sesuai instruksi. Tidak menjalankan Git, tes, atau gate.```

## Dispositions (orchestrator, 2026-12-22)

| ID | Severity | Disposition | Evidence or fix |
|---|---|---|---|
| p1-F1 | high → low | rejected as high; cheap note accepted | Settings parameter keys are not part of the wire contract: `packages/contract/openapi/components/settings.yaml` enumerates scopes, value types, kinds, actions, and states, never parameter keys. The catalog is Go code (T9, T16). Add one line to T6: "No Settings contract change: parameter keys live in the Go catalog." |
| p1-F2 | medium | rejected | T7 records the Contract SHA of the complete lock (T6 holds every route, the migration, and the generated files), which is the flow §6.2 dependency point for every consumer; the settings plan used the same shape (`docs/plans/2026-12-22-settings.md` T7, Contract SHA `d6d69ec`). |
| p1-F3 | medium | accepted | T23: name the four `/api/app/me/push` operations that the BFF functions call, and add `bun .agents/skills/frontend-verify/scripts/verify-greps.ts --include-ui` to its Verification (it catches a local wire-type mirror). |
| p2-F1 | high | rejected | Flow §6.2: the be and fe tracks start in parallel from the Contract SHA; integration checks run in O7 after both tracks merge (orchestrator O7 baseline, `bun scripts/check-parity.ts --strict`). The fe track runs `check:parity` without `--strict` by design (orchestrator O4 note). |
| p2-F2 | medium | rejected | `start-feature` step 4.7: "`Base commit` and `Environment per track` stay `PENDING`; `feature-execute` §2 fills them"; Contract and Fork SHA are filled at O4 and O5. The start bundle records the execution mode. |
