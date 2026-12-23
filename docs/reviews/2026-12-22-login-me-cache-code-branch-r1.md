# CODE review r1: login-me-cache

Reviewed commit: `ba1bee8` · Reviewer: Codex CLI 0.179.0, gpt-6.3-astra, effort high (read-only)

Verdict: REVISE

Summary: **[Certain]** Perbaikan mengatasi akar masalah hidrasi `/me`. Namun, tes baru melanggar FD05 dan akan gagal pada pemeriksaan 6d. Bukti keamanan juga belum memenuhi format wajib.

Findings:
- id: F1
  severity: high
  rule: FD05
  path: apps/web/src/test/auth/use.auth.login-cache.test.tsx:34
  evidence: `server.prefetchQuery(...)` menggunakan metode deprecated. `.agents/skills/frontend-verify/scripts/verify-greps.ts:100-105` memeriksa seluruh `src/` tanpa pengecualian untuk tes. Baris 255–257 menetapkan exit 1 jika ditemukan pelanggaran.
  fix: Gunakan `server.query(...)` dengan `await expect(...).rejects.toMatchObject({ status: 401 })`. Pertahankan hidrasi dan pemeriksaan status cache.

- id: F2
  severity: medium
  rule: FD05
  path: apps/web/src/features/auth/use.auth.ts:42
  evidence: `removeQueries` sesuai dengan tujuan pergantian sesi. Namun, `.agents/skills/frontend-dev-flow/references/rules.md:88` mewajibkan invalidasi setelah mutasi. `.agents/skills/frontend-auth/SKILL.md:164-167` juga menetapkan invalidasi saat login. L589 belum mengubah aturan tersebut.
  fix: Pertahankan perbaikan ini. Dokumentasikan pengecualian FD05 untuk pergantian identitas dan sesuaikan panduan login dengan perilaku yang teruji.

- id: F3
  severity: medium
  rule: "-"
  path: docs/reviews/2026-12-22-login-me-cache-fe-security.md:14
  evidence: Checklist tidak memuat seluruh baris laporan OWASP. `.agents/skills/frontend-security-review/SKILL.md:197-202` dan `.agents/skills/backend-dev-flow/references/rules/owasp.md:3-7` mewajibkan setiap baris. Hasil `check:security` tidak membuktikan kelengkapan pemeriksaan manual.
  fix: Lengkapi blok OWASP dengan hasil pemeriksaan atau alasan `n/a`. Jelaskan juga penanganan permintaan `/me` yang masih berjalan.

- id: F4
  severity: low
  rule: "-"
  path: docs/plans/2026-12-22-login-me-cache.md:55
  evidence: Record menyatakan full gate sudah tercatat. Ledger baris 45–47 hanya mencatat tes auth, typecheck, dan browser. Baris 56 juga belum mencantumkan keluaran pemindaian seperti ketentuan `.agents/skills/bug-fix/SKILL.md:160`.
  fix: Nyatakan full gate masih menunggu `branch-finish`. Salin hasil aktual `check:security` ke bagian Security.

Coverage: **[Certain]** Saya membaca seluruh enam berkas perubahan, diff, rencana, Record, bukti keamanan, dan berkas auth yang diminta. Saya memeriksa aturan frontend, kebijakan pengujian, rute, BFF, penyimpanan sesi, serta implementasi lokal TanStack Query 5.104.0.

- **Reproduksi.** Tes pertama membentuk entri hasil hidrasi yang gagal dengan 401. Tes menggunakan konfigurasi retry aplikasi dan memeriksa hasil `ready` serta satu panggilan `/me`.
- **Akar masalah.** `removeQueries` menghapus entri tanpa `queryFn`. `resolveShell` kemudian membuat permintaan dengan query factory yang benar.
- **Observer.** `useAuthQuery` terpasang pada `AppLayout` di `apps/web/src/app/(application)/route.tsx:35`. Rute login berada langsung di bawah root. Alur login normal tidak memasang observer tersebut.
- **Act-as.** Prefix key mencakup akun sendiri dan semua target. `auth.store.ts:115-123` mengganti generasi sesi dan membersihkan status act-as.
- **Lintas tab.** `auth.cross-tab.ts:57-69` mempertahankan pengecualian akun yang sama dan membersihkan cache akun berbeda. Pesan tetap hanya membawa ID akun.
- **Permintaan berjalan.** Penghapusan query membatalkan retryer lama. Pemeriksaan generasi pada `auth.store.ts:81-82` menolak jawaban sesi sebelumnya. Tes baru belum mensimulasikan permintaan tertunda secara langsung.
- **Pengujian.** FQ01, FQ03, FQ05, dan FQ07 diperiksa. Ledger mencatat dua kegagalan sebelum perbaikan dan 149 tes lulus sesudahnya.

### Coverage (owasp.md)
- Idempotency: n/a — login tidak memiliki `idempotency_key`. Penghapusan cache berulang aman. FS10 dan FS12 tidak berlaku.
- Race conditions: not found — pemeriksaan generasi sesi, pembatalan query lama, dan pergantian akun tidak menunjukkan regresi cache baru.
- N+1: not found — tidak ada panggilan per baris atau perulangan API. Tes pertama memeriksa tepat satu panggilan `me`.
- A01 Access control / API1 / API5 / API7: not found — guard, autentikasi `/me`, pemeriksaan `next`, dan endpoint tetap. Isolasi tenant n/a menurut S09.
- A02 Misconfiguration / API8: not found — konfigurasi CSRF, CSP, dan cookie tidak berubah.
- A03 Supply chain: n/a — tidak ada perubahan dependensi.
- A04 Cryptography: not found — token tetap di BFF. Perubahan tidak menambahkan kredensial ke cache.
- A05 Injection: n/a — tidak ada SQL, HTML, header, atau rendering baru.
- A06 Insecure design / API6: not found — pergantian akun membersihkan cache pribadi. Alur login dan pembatasan akses tetap.
- A07 Authentication / API2: not found — rotasi sesi, validasi server, dan kebijakan retry autentikasi tetap.
- A08 Data integrity: not found — perubahan terbatas pada cache browser. Tidak ada perubahan transaksi atau audit.
- A09 Logging and alerting: n/a — tidak ada perubahan logging atau alerting.
- A10 Exceptional conditions: not found — guard tetap meneruskan kesalahan selain 401. Perubahan menghilangkan refetch tanpa `queryFn`.
- API3 Object properties: not found — payload login dan tipe respons tetap. Tidak ada field otoritas baru.
- API4 Resource consumption: not found — refetch yang gagal beserta retry-nya dihilangkan. Tidak ada permintaan tambahan per target act-as.
- API9 Inventory: n/a — tidak ada endpoint baru atau perubahan rute API.
- API10 Third-party APIs: n/a — tidak ada integrasi eksternal baru.

Limitations: **[Certain]** Review statis berdasarkan diff `ba1bee8` dan berkas yang tersedia. Saya tidak menjalankan Git, tes, browser, atau gate sesuai instruksi. Hasil RED/GREEN dan browser berasal dari ledger pembuat. Perilaku observer aktif dan permintaan tertunda belum diverifikasi secara dinamis.

## Dispositions

- F1: accepted. `verify-greps.ts` confirmed it (exit 1). The test now uses `server.query`.
- F2: accepted. FD05 has an exception for sign-in and logout; `frontend-auth` (SKILL.md, files.md) says remove.
- F3: accepted. The evidence file has the full OWASP block and the in-flight case.
- F4: accepted. The Record names what ran and what waits; the scan output is in `Security:`.
