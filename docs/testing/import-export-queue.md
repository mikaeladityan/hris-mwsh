# Import, Export, and Queue Verification

Gunakan playbook ini hanya bila scope menyentuh file import/export, BullMQ,
Redis cache/lock, worker, atau progress/status endpoint.

## Import lifecycle

Verifikasi urutan berikut dengan fixture kecil dan satu fixture batas:

1. `POST /import/preview`: parse header, valid rows, invalid rows, dan cache
   metadata/TTL.
2. `GET /import/preview/:id`: mengembalikan preview atau 404 saat cache hilang.
3. `POST /import/execute`: lock Redis, enqueue `jobId = import_id`, status 202;
   lock conflict = 409 dan cache hilang/invalid = 400.
4. `GET /import/status/:id`: state queued/active/completed/failed dan progress
   0–100; job tidak dikenal = 404.
5. Worker: chunked bulk upsert, retry/backoff, progress update, dan lock release
   saat error.

Wajib diuji: preview happy/invalid, execute tanpa cache, lock conflict, status
not found, dan upload melebihi `MAX_ROWS` (413 bila contract scope menetapkan
status itu). Queue menggunakan worker terpisah dari proses HTTP.

## Export CSV

- Default adalah CSV, bukan XLSX.
- Header export harus sama persis dengan key schema import.
- Verifikasi UTF-8 BOM, CRLF, escaping RFC 4180, enum token, dan cap
  `REPORT_MAX_ROWS` lewat `assertReportSize` sebelum rendering (`export-csv`). Konstanta
  `*_EXPORT_MAX_ROWS` per modul hanya ada di endpoint legacy.
- Round-trip wajib untuk scope yang punya pasangan import: export → parse CSV →
  `safeParse` setiap row dengan schema canonical.
- Response sync memakai 200 dan `text/csv; charset=utf-8`; async memakai 202
  dengan endpoint download terpisah.

## Dependency and recovery checks

Untuk import pipeline, ikuti pengecualian canonical di
`import-pipeline`: service/pipeline tests memakai Redis test yang terisolasi (`REDIS_DB`
dari `.env.test`; `src/test/setup.ts` me-flush-nya) dan Postgres test yang nyata. Pakai
`spyOn` hanya untuk satu panggilan yang perlu disimulasikan gagal (queue `add`, lock);
jangan mock Prisma dan jangan ganti Redis. Test route atau end-to-end yang
secara eksplisit memverifikasi dependency nyata boleh memakai Redis/worker nyata
sesuai `backend-testing`, tetapi harus diberi label sebagai integration test dan
tidak menggantikan coverage lock/queue unit. Jalankan dua request execute
paralel untuk memastikan hanya satu job dibuat; ulangi worker failure dan
pastikan lock dilepas sehingga retry valid dapat berjalan.

Catat queue name, `jobId`, lock key (tanpa token/credential), attempt count,
progress, dan hasil cleanup. Jangan menyimpan file upload, access token, atau
refresh token di repository.
