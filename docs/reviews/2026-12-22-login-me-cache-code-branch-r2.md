# CODE review r2: login-me-cache

Reviewed commit: `37b7564` · Reviewer: Codex CLI 0.179.0, gpt-6.3-astra, effort high (read-only)

Verdict: REVISE

Summary: **[Certain]** F1 dan F4 sudah diperbaiki. F2 masih menyisakan konflik antarpanduan, sedangkan F3 sudah mencakup seluruh baris OWASP tetapi belum mencantumkan pengecualian S09.

Findings:
- id: F2
  severity: medium
  rule: FD05
  path: `.agents/skills/frontend-dev-flow/references/rules.md:88`
  evidence: Pengecualian login dan logout sudah sesuai dengan `frontend-auth/SKILL.md:166`. Namun, `.agents/skills/frontend-code-review/SKILL.md:51` masih menganggap setiap mutasi tanpa invalidasi sebagai pelanggaran kritis. `frontend-api-client/SKILL.md:209`, `frontend-testing/SKILL.md:18` dan `frontend-route/SKILL.md:129` juga masih mewajibkan invalidasi tanpa pengecualian. Reviewer berikutnya dapat meminta pengembalian perilaku yang menyebabkan regresi.
  fix: Selaraskan panduan tersebut dengan pengecualian FD05. Pertahankan `removeQueries` untuk login dan logout.

- id: F3
  severity: low
  rule: S09
  path: `docs/reviews/2026-12-22-login-me-cache-fe-security.md:32`
  evidence: Baris A01 sudah tersedia, tetapi tidak menyatakan bahwa isolasi tenant tidak berlaku. `.agents/skills/backend-dev-flow/references/rules/owasp.md:12-13` mewajibkan keterangan tersebut.
  fix: Tambahkan `Tenant isolation: n/a (S09)` pada baris A01.

- id: F5
  severity: low
  rule: `docs/ai-development-flow.md` §7
  path: `docs/plans/2026-12-22-login-me-cache.md:50`
  evidence: Baris baru menggunakan `review`, `CODE r1`, dan `0` untuk Stage, Task, dan Exit. `docs/ai-development-flow.md:537-540` menetapkan format khusus untuk putaran review.
  fix: Gunakan `review-CODE`, `r1`, dan `REVISE, ba1bee8, 3 open high/medium` sesuai hasil putaran pertama.

Coverage: **[Certain]** Saya memeriksa delapan berkas delta `37b7564`, seluruh disposisi r1, implementasi auth terkait, dan TanStack Query 5.104.0.

- F1 selesai. `server.query` mempertahankan penolakan 401, hidrasi, status `error`, dan pemeriksaan satu panggilan `/me`. Metode deprecated sudah hilang.
- F2 selesai sebagian. Katalog FD05, kedua panduan `frontend-auth`, dan L589 sudah selaras.
- F3 selesai sebagian. Seluruh 17 baris OWASP dan penanganan permintaan berjalan sudah tersedia.
- F4 selesai. Record membedakan hasil `ba1bee8` dan verifikasi akhir. Keluaran pemindaian cocok dengan bukti keamanan.
- `r2 PENDING` sesuai tahap review.

### Coverage (owasp.md)
- Idempotency: n/a — login tidak memiliki `idempotency_key`. FS10 dan FS12 tidak berlaku.
- Race conditions: not found — penghapusan cache dan pemeriksaan generasi sesi tetap sesuai.
- N+1: not found — tes mempertahankan pemeriksaan tepat satu panggilan `/me`.
- A01 Access control / API1 / API5 / API7: not found — guard dan redirect tidak berubah. Isolasi tenant n/a (S09).
- A02 Misconfiguration / API8: n/a — konfigurasi keamanan tidak berubah.
- A03 Supply chain: n/a — dependensi tidak berubah.
- A04 Cryptography: n/a — pengelolaan token tidak berubah.
- A05 Injection: n/a — tidak ada masukan atau rendering baru.
- A06 Insecure design / API6: not found — penghapusan cache tetap mengikuti pergantian identitas.
- A07 Authentication / API2: not found — simulasi 401 tetap mereproduksi kondisi tanpa sesi.
- A08 Data integrity: n/a — tidak ada perubahan penyimpanan data.
- A09 Logging and alerting: n/a — logging tidak berubah.
- A10 Exceptional conditions: not found — tes menunggu dan memeriksa penolakan 401 sebelum hidrasi.
- API3 Object properties: n/a — kontrak tidak berubah.
- API4 Resource consumption: not found — tidak ada permintaan tambahan dalam delta.
- API9 Inventory: n/a — tidak ada endpoint baru.
- API10 Third-party APIs: n/a — tidak ada integrasi baru.

Limitations: **[Certain]** Review statis berdasarkan delta yang diberikan. Saya tidak menjalankan Git, tes, browser, atau gate. Ledger belum menunjukkan hasil tes dan typecheck setelah perubahan tes pada `37b7564`. Permintaan `/me` yang masih berjalan belum diuji secara dinamis.

## Dispositions

- F2: accepted. The four skill files now name the FD05 exception.
- F3: accepted. The A01 line states the tenant result.
- F5: accepted. The ledger rows use the flow §7 format.
