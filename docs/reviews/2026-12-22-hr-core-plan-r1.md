# PLAN review r1 — hr-core

- Reviewed commit: 66b26e0
- Reviewer: Codex CLI, model gpt-6-luna, effort medium, `codex exec -s read-only` in a detached checkout
- Author: Claude Code (claude:sonnet)
- Slices: p1 (BLOCKED: tool output cut the long table rows; rerun as p1a and p1b with one row per command), p1a, p1b, p2, p3
- Round verdict: REVISE

## Slice p1

```text
Verdict: BLOCKED  
Summary: [Certain] Tugas ini meminta pembacaan plan lines 1–71 secara lengkap. Output alat memotong isi plan meski rentang baris yang diminta sudah dibatasi; saya tidak dapat memastikan seluruh bukti slice sebelum memberi verdict.

Findings:
- id: p1-F1
  severity: high
  rule: -
  path: docs/plans/2026-12-22-hr-core.md:1-71
  evidence: Output pembacaan mencatat “Warning: truncated output” dan menyembunyikan sebagian baris task T8–T32.
  fix: Baca ulang slice dalam beberapa perintah `sed -n` dengan rentang maksimal 150 baris dan output yang tidak terpotong.

Coverage: AGENTS.md bagian Backend rules, Frontend rules, dan Writing standard; plan slice diminta; backend-dev-flow rules; frontend-dev-flow rules; feature-plan skill; employee/api.md dan organization/api.md. Saya belum mencocokkan seluruh endpoint dan tabel terhadap task karena slice plan terpotong.
Limitations: Pemeriksaan PLAN tidak lengkap karena output plan terpotong. Tidak menjalankan git, tes, atau gate.```

## Slice p1a

```text
Verdict: REVISE  
Summary: [Certain] Potongan rencana menetapkan detail contract lock dan perubahan employee/organization, tetapi cakupan task BE yang terlihat belum memastikan setiap endpoint dan tabel pada dokumen API/data memiliki task.

Findings:
- id: p1a-F1
  severity: medium
  rule: L215
  path: docs/plans/2026-12-22-hr-core.md:16
  evidence: T16 menggabungkan `service, endpoint` dalam satu task, mencakup service parameter, impact, master data, dan beberapa endpoint Settings. T18 juga menggabungkan endpoint create dan form-config. Ini melampaui satu service area per task sebagaimana catatan plan di baris 16.
  fix: Pisahkan task berdasarkan service area, lalu tetapkan dependency dan verification untuk setiap task.

- id: p1a-F2
  severity: medium
  rule: S01
  path: docs/plans/2026-12-22-hr-core.md:17
  evidence: T17 memverifikasi pembuatan employee dan alur state, tetapi task itu mencakup `employee`, profile, account, company access, assignment, status history, dan idempotency dalam satu service task. T18 menguji 401/403 pada kedua route, tetapi verifikasi T17 tidak menyebut pengujian transaksi gagal yang memastikan seluruh write rollback bersama.
  fix: Cantumkan kasus rollback transaksi create pada verification T17, termasuk kegagalan setelah beberapa write dilakukan.

Coverage: [Certain] Membaca AGENTS.md, plan lines 1–58, dan memeriksa struktur task T1–T19 terhadap panduan yang dirujuk dalam potongan.  
Limitations: [Certain] Belum memeriksa dokumen API/data, katalog rules lengkap, flow §6.2, atau skill feature-plan/backend/frontend; tidak menjalankan test atau gate sesuai instruksi.```

## Slice p1b

```text
Verdict: REVISE  
Summary: [Certain] Baris T20–T32 sudah memisahkan tugas per service area, dan T20–T30 tidak memasukkan module code ke contract lock. Namun, beberapa dependensi membuat tugas menguji kode atau schema sebelum pemiliknya selesai; verifikasi endpoint dan skenario error juga belum lengkap pada beberapa task.

Findings:
- id: p1b-F1
  severity: medium
  rule: L215
  path: docs/plans/2026-12-22-hr-core.md:60
  evidence: T21 bergantung pada T20, tetapi T20 hanya mencakup status/history/transition, sedangkan `employee-start` bergantung pada tabel employee dan query store yang dibuat oleh task lain. Verifikasi job dapat berjalan sebelum task pemilik schema/store selesai.
  fix: Tambahkan dependensi T21 ke task yang membuat schema dan query employee yang dipakai job.
- id: p1b-F2
  severity: medium
  rule: D03
  path: docs/plans/2026-12-22-hr-core.md:63
  evidence: T24 menyebut “lock order of N2” dan menguji hasil job, tetapi tidak meminta held-lock test atau verifikasi race untuk lock yang dipakai sync. Task ini bergantung pada T21 dan T22, tetapi tidak menunjukkan dependensi pada task yang membuat permission atau worker wiring bila berada di task lain.
  fix: Nyatakan lock dan race verification secara eksplisit, lalu tambahkan dependensi pada task pemilik wiring atau kontrak yang digunakan.
- id: p1b-F3
  severity: medium
  rule: -
  path: docs/plans/2026-12-22-hr-core.md:64
  evidence: T25 menggabungkan `contract_type` service dan endpoint dalam satu area, tetapi verifikasi hanya mencantumkan kategori/delete conflict dan field-set; tidak mencakup error-path untuk create/update, duplicate name, invalid default months, atau not-found yang dinyatakan oleh contract type API.
  fix: Tambahkan skenario error API yang diwajibkan oleh `api.md` dan `data.md`, termasuk validasi input serta 404/409.
- id: p1b-F4
  severity: medium
  rule: S01
  path: docs/plans/2026-12-22-hr-core.md:67
  evidence: T28 menyebut 401 dan 403 pada route, tetapi tidak mencantumkan 404 atau error path untuk akses scope perusahaan maupun pagination/filter invalid pada `GET /contracts/expiring`.
  fix: Tambahkan verifikasi scope 404 dan error-path query sesuai kontrak endpoint.
- id: p1b-F5
  severity: medium
  rule: A04
  path: docs/plans/2026-12-22-hr-core.md:69
  evidence: T30 mengubah `apps/api/internal/modules/rbac/` untuk constraint penghapusan divisi/posisi, tetapi hanya bergantung pada T13. T13 adalah task contract lock; tidak menjamin pemilik service atau endpoint RBAC selesai sebelum perubahan guard dan tes dijalankan.
  fix: Tambahkan dependensi pada task pemilik service dan endpoint RBAC yang memanggil delete division/position.
- id: p1b-F6
  severity: low
  rule: -
  path: docs/plans/2026-12-22-hr-core.md:70
  evidence: T31 meminta “Affected tests” hijau tanpa menyebutkan perintah untuk menjalankan tes yang terpengaruh.
  fix: Cantumkan perintah tes terkait dalam Verification agar langkah self-review dapat dijalankan secara konsisten.

Coverage: Memeriksa T20–T32, header dan konteks T1–T4, serta aturan backend/frontend, alur §6.2, dan skill feature-plan yang tersedia pada batas baca.  
Limitations: Pembacaan terikat pada file dan baris yang ditentukan. Tidak menjalankan test atau gate, sesuai instruksi.```

## Slice p2

```text
Verdict: REVISE  
Summary: [Certain] Ada temuan medium pada ketergantungan task FE terhadap contract lock. Cakupan UI, peta AC, catatan, dan batas berkas diperiksa pada rentang yang diminta.

Findings:
- id: p2-F1
  severity: medium
  rule: FD01
  path: docs/plans/2026-12-22-hr-core.md:72-73
  evidence: Catatan setelah T57 menyatakan “Every `fe` task depends on T7 through T33 (route shells) or through a task that depends on T33.” Namun rantai T33 sendiri hanya bergantung pada T7; tidak ada dependensi FE yang menyebut T6, kontrak lock. T33 juga memuat file `permission-scopes.ts` dan route shells yang bergantung pada kontrak serta izin baru yang ditetapkan T6.
  fix: Tambahkan T6 ke dependensi T33, lalu pastikan setiap rantai FE berujung pada T6 sebelum penggunaan kontrak baru.

Coverage: Membaca bagian Backend rules, Frontend rules, Writing standard AGENTS.md; plan lines 72–147; dan katalog frontend rules. Memeriksa T33–T50, T51–T57, N1–N12, serta peta AC terhadap nama task dan Verification yang tercantum.
Limitations: Tidak membaca `backend-dev-flow/references/rules.md` maupun dokumen UI/README yang dirujuk, sehingga verifikasi detail cakupan elemen UI dan perilaku tiap AC belum dapat dipastikan. Tidak menjalankan git, tes, atau gate.```

## Slice p3

```text
Verdict: REVISE  
Summary: [Certain] Ada temuan medium pada rentang yang diminta. Lingkungan backend untuk track `be` memakai rentang Redis yang sama dengan track `contract`, sehingga isolasi yang diwajibkan belum terpenuhi.

Findings:
- id: p3-F1
  severity: medium
  rule: worktree-env.md §4
  path: docs/plans/2026-12-22-hr-core.md:181
  evidence: Track `contract` dan `be` sama-sama memakai Redis `127.0.0.1:6384`, dengan test `REDIS_DB 1` dan indeks dev `15`. Rentang tes tiap track adalah 1–14; `worktree-env.md` meminta rentang Redis tersendiri per worktree dan indeks dev di luar rentang tes. Keterangan “after the contract track settles” tidak membuat rentangnya berbeda.
  fix: Tetapkan rentang test Redis yang berbeda untuk tiap track, indeks dev di luar rentang masing-masing, dan pastikan rentang kosong sebelum dipakai.

Coverage: Membaca bagian Backend rules, Frontend rules, dan Writing standard di `AGENTS.md`; memeriksa N1, N8, Ownership, Execution Context, Open questions, dan Ledger pada rentang yang diminta; membandingkan dengan template plan dan `worktree-env.md`.  
Limitations: Tidak memeriksa seluruh task rows atau menjalankan tes dan gate, sesuai batasan review ini.```

## Dispositions (orchestrator, 2026-12-22)

| ID | Severity | Disposition | Evidence or fix |
|---|---|---|---|
| p1-F1 | high | n/a (tool) | Not a plan defect: the reviewer output was cut. Replaced by slices p1a and p1b |
| p1a-F1 | medium | rejected | L215 limits one large backend task per worker launch; it does not forbid a task with a service and its endpoint. T16 touches one module (`settings`) and T18 one module (`employee`) at one layer pair. The orchestrator launches them one task per launch |
| p1a-F2 | medium | accepted | T17 Verification adds a rollback case: a failure after the account, employee, and assignment writes leaves no row of any of them and no activity row |
| p1b-F1 | medium | rejected | Depends is transitive: T21 → T20 → T17 → T13 (store) → T12 (migration), plan lines 52, 56, 59, 60 |
| p1b-F2 | medium | accepted (lock part) | T24 Verification adds a held-lock test: a Jabatan change that holds the lock of N2 blocks the sync for the same employee, and the sync result stays consistent. Worker wiring is already in T21 (N9) |
| p1b-F3 | medium | accepted | T25 Verification adds the error paths of `api.md`: duplicate name 409, invalid default months 422, unknown id 404 |
| p1b-F4 | medium | accepted | T28 Verification adds: an employee outside the company access list is not listed (company scope, ADR 0035), and an invalid filter or page value answers 422 |
| p1b-F5 | medium | rejected | The `rbac` division and position delete already exist on `staging` (`apps/api/internal/modules/rbac/service_division.go`, `service_position.go`). T30 needs only the new tables, through T13 → T12 |
| p1b-F6 | low | accepted | T31 Verification names the commands: `go test -race -count=1` for each changed package and `bun run --cwd apps/api typecheck` |
| p2-F1 | medium | rejected | T7 depends on T6 (plan line 46: `T4, T6`). Every `fe` task reaches T6 through T7 |
| p3-F1 | medium | rejected | One Redis server has one free test range (1–14) next to dev index 15 and session index 0 (`worktree-env.md` step 4). The `contract` and `be` runners use it one after the other, never at the same time (flow §6.4: never one slot to two runners at the same time; `orchestrator` O3 item 2). The web-push plan uses the same pattern and passed PLAN r2 |
