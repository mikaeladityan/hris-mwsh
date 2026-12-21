# DESIGN review r2 — skills hygiene

Reviewed SHA: 54731a3 · Reviewer: Codex CLI 0.179.0, gpt-6-luna, effort medium, `-s read-only` · Five slices of git diff e166720..54731a3, each read in full

## Slice s1

Verdict: REVISE  
Summary: **[Certain]** Saya membaca seluruh 490 dari 490 baris diff s1. Checker masih memiliki celah yang membuat path rusak lolos tanpa pemeriksaan.

Findings:
- id: s1-F1
  severity: medium
  rule: -
  path: scripts/check-skill-descriptions.ts:57-58
  evidence: `citations()` hanya menemukan path di inline code dan tautan Markdown. Path repo yang ditulis sebagai teks biasa tidak dipindai, misalnya `Read docs/missing.md before editing.`; ini bertentangan dengan cakupan yang dijanjikan di baris 113: “every repo path that a skill file cites”.
  fix: Perluas deteksi agar memeriksa path repo dalam teks biasa, atau batasi dan nyatakan cakupan authoring rule dengan jelas serta uji format teks biasa.

Coverage: AGENTS.md, CLAUDE.md, writing-standard.md, plan mini, dan seluruh diff s1; pemeriksaan mencakup konsistensi, rujukan, pengurangan aturan, ERP leftovers, deskripsi, input langkah, dan checker.
Limitations: Tidak menjalankan tes atau gate sesuai instruksi; tidak meninjau slice lain.

## Slice s2a

Verdict: REVISE
Summary: **[Certain]** Saya membaca seluruh diff, 2.023 dari 2.023 baris. Beberapa perubahan menghapus atau mengubah aturan keamanan dan integritas, bukan sekadar mengganti ERP-only content.

Findings:
- id: s2a-F1
  severity: high
  rule: S01
  path: .agents/skills/backend-dev-flow/references/rules/security.md:41
  evidence: Aturan global lookup dulu menyebut file dan daftar `GLOBAL_LOOKUP_READ_ROUTES` yang dikecualikan. Perubahan menghapus daftar file, tetapi tetap menyatakan rute dalam daftar itu bebas `requirePerm`. Pembaca tidak dapat menentukan rute yang dikecualikan dari skill ini.
  fix: Cantumkan daftar rute HRIS yang ada, atau jelaskan bahwa daftar checker adalah sumber kebenaran dan beri jalur tepat menuju deklarasinya.

- id: s2a-F2
  severity: medium
  rule: S20
  path: .agents/skills/backend-dev-flow/references/rules/security.md:315
  evidence: Contoh tes sebelumnya memeriksa isolasi kredensial antara route group integration dan `/api/app/*`. Perubahan menggantinya dengan tes untuk route group baru, padahal HRIS belum memiliki group tersebut. Ini menghilangkan instruksi tes untuk kasus refresh token yang disebut sebagai gap, tetapi tidak menunjukkan tes yang membuktikan penolakan refresh token di level rute.
  fix: Pertahankan langkah tes konkret untuk route group yang ada, termasuk refresh token sebagai Bearer token pada satu rute `/api/app/*`.

Coverage: AGENTS.md, CLAUDE.md, writing-standard.md, plan mini, laporan review r1, dan seluruh diff slice; meninjau perubahan rujukan keamanan serta contoh aturan backend terkait.
Limitations: Tidak menjalankan git, tes, atau gate sesuai instruksi.

## Slice s2b

Verdict: REVISE  
Summary: Saya membaca seluruh 2.721 baris diff s2b. Ada temuan pada contoh keamanan dan penamaan pengujian.

Findings:
- id: s2b-F1
  severity: medium
  rule: S20
  path: `.agents/skills/backend-security-review/SKILL.md:151`
  evidence: Checklist menyatakan `/api/auth/refresh` hanya menerima refresh token dan kredensial lain harus 401. Namun aturan S20 yang dirujuk sebelumnya mencakup pemisahan kredensial per route group; refresh memakai cookie, bukan refresh token di request credential yang sama. Rumusan baru menghilangkan keharusan menguji kredensial yang salah pada route group autentikasi.
  fix: Pertahankan aturan pengujian kredensial yang salah per route group, dan jelaskan cookie refresh secara akurat sesuai implementasi.

- id: s2b-F2
  severity: low
  rule: T01/T02
  path: `.agents/skills/backend-module/SKILL.md:50`
  evidence: Langkah 7 kini menyebut `<feature>.route.test.ts`, sedangkan banyak contoh real route test memakai `.routes.test.ts` seperti `src/test/activity-log/activity-log.routes.test.ts`. Perubahan ini memberi pola nama yang bertentangan dengan contoh repo.
  fix: Selaraskan nama pola dengan file tes nyata atau tandai kedua bentuk sebagai pola yang valid.

Coverage: Membaca instruksi wajib, plan mini, seluruh diff s2b dalam enam chunk, serta konteks beberapa aturan dan referensi yang berubah.  
Limitations: Tidak menjalankan tes atau gate sesuai instruksi; checker s1 tidak ditinjau karena berada di luar slice ini.

## Slice s3

Verdict: REVISE  
Summary: Saya memeriksa 3.081 dari 3.081 baris diff s3. Ada satu masalah medium: contoh “HRIS” pada skill frontend memakai simbol domain dan path target yang belum terbukti ada.

Findings:
- id: s3-F1
  severity: medium
  rule: -
  path: .agents/skills/frontend-api-client/references/client.md:40
  evidence: Contoh diganti dari `master/charge-category` menjadi target `master/leave-type`, tetapi baris 40 mengimpor `LeavePayDTO` dan baris 51 memakai `@hris/shared/master/leave-type/leave-type.schema`. Plan meminta contoh memakai istilah HRIS atau menandai domain target sebagai pola. Label target sudah ada, tetapi contoh ini tetap tidak menunjukkan kontrak HRIS yang bisa disalin dengan aman; path target juga tidak ada saat ini.
  fix: Ganti simbol dan kontrak contoh dengan DTO dari fitur HRIS yang ada, atau tandai seluruh contoh sebagai pola target dan jelaskan bahwa DTO, enum, serta route harus diganti sebelum dipakai.

Coverage: Membaca AGENTS.md, CLAUDE.md, writing standard, plan mini, serta seluruh diff s3; meninjau penggantian contoh, deskripsi skill, ERP leftovers, path, dan referensi. Tidak memeriksa checker karena plan menetapkan checker bugs untuk slice s1 saja.

Limitations: Tidak menjalankan tests atau gates sesuai instruksi. Tidak menjalankan git.

## Slice s4

Verdict: REVISE  
Summary: [Certain] Saya membaca seluruh diff s4: 2.229 baris. Ada satu temuan medium: pemangkasan menghapus perlindungan operasional yang masih relevan.

Findings:
- id: s4-F1
  severity: medium
  rule: -
  path: `.agents/skills/orchestrator/references/transports.md`
  evidence: Bagian worker Codex pada diff menghapus instruksi untuk membersihkan `DATABASE_URL`, `REDIS_HOST`, `REDIS_PORT`, dan `REDIS_DB` saat menjalankan mode tanpa sandbox. Teks sebelumnya secara eksplisit mewajibkan `env -u ...` karena mode tersebut menghapus sandbox dan akses ke basis data/Redis yang tersedia dapat menyebabkan dampak di luar worktree. Penggantinya hanya menyebut persetujuan pengguna, worktree, dan ketiadaan `apps/api/.env`; itu tidak menangani variabel lingkungan yang sudah diekspor.
  fix: Pertahankan instruksi `env -u DATABASE_URL -u REDIS_HOST -u REDIS_PORT -u REDIS_DB` untuk peluncuran tanpa sandbox.

Coverage: Membaca seluruh diff s4, instruksi wajib, plan mini, dan review ronde pertama. Memeriksa perubahan pada skills serta contoh dan rujukan yang tampak terpengaruh.
Limitations: Tidak menjalankan tes atau gate sesuai permintaan. Tidak memvalidasi setiap rujukan file terhadap filesystem satu per satu.

## Dispositions

- s1-F1 (medium): accepted, narrowed. Scanning plain prose for paths gives false hits. Fix: the AGENTS.md rule and
  the script header say the check covers paths in inline code and Markdown links; add a test that shows plain text
  is out of scope.
- s2a-F1 (high): accepted. The skill must name the source of truth: `scripts/check-security-quality.ts` →
  `GLOBAL_LOOKUP_READ_ROUTES`. That list still names ERP routes (lines 30-36) that no longer exist; HRIS has no
  global lookup route yet, so the list becomes empty and the skill says so.
- s2a-F2 (medium) and s2b-F1 (medium): accepted. Keep a concrete wrong-credential test for the existing route groups:
  a refresh token sent as Bearer on one `/api/app/*` route answers 401, and `/api/auth/refresh` reads the token from
  the body or the refresh cookie (`apps/api/src/modules/auth/auth.controller.ts:36-38`).
- s2b-F2 (low): accepted, cheap. Use `<feature>.routes.test.ts`, the name the repo tests use
  (`apps/api/src/test/activity-log/activity-log.routes.test.ts`).
- s3-F1 (medium): accepted. Replace the invented `leave-type` example with an existing HRIS feature contract
  (for example `rbac/division`), or mark every symbol of the example as a placeholder.
- s4-F1 (medium): rejected. The `env -u DATABASE_URL -u REDIS_HOST -u REDIS_PORT -u REDIS_DB` instruction is still in
  `.agents/skills/orchestrator/references/transports.md:123` at 54731a3 and in `worktree-env.md`; the diff changes
  only "ERP main checkout" to "main checkout" in that row (s4.diff lines 1626-1628).
