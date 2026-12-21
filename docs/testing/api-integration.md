# API Integration Verification

Gunakan full-flow Hono `app.request()` untuk memastikan middleware, validation,
controller, service, database, dan response parser bekerja bersama. Backend
test memakai Bun dan dependency test nyata sesuai `backend-testing`.

## Environment and reset

Jalankan dari `apps/api`:

```bash
NODE_ENV=test bun test --serial
```

`src/test/preload.ts` mereset PostgreSQL test dan flush Redis; `ARCH_ONLY=1`
hanya untuk structural tests yang tidak membutuhkan database. Jangan mengganti
PostgreSQL/Redis nyata dengan mock untuk service/integration suite. Jika sandbox
menolak koneksi localhost, ulangi command yang sama dengan terminal escalated dan
catat hasil keduanya.

## Request matrix

| Case | Assertion minimum |
|---|---|
| Happy path | HTTP status eksplisit, response envelope, DTO `safeParse` |
| Missing/invalid input | 400/422 sesuai route contract, field path/details |
| Unauthenticated | 401, tidak ada side effect |
| Authenticated without permission | 403, data tidak bocor. Tidak berlaku untuk route self-service di `modules/application/me/` yang hanya menyentuh baris akun token (S01 exception): uji own-row scope (404). Tidak berlaku juga untuk daftar global lookup read (S01 exception, `GLOBAL_LOOKUP_READ_ROUTES`): uji 200 untuk token tanpa permission |
| Missing resource | 404 |
| State/version conflict | 409, versi/transaction tetap konsisten |
| Race/unique constraint | Dua request paralel: satu sukses, satu error yang diharapkan |
| Idempotency | Retry exact tidak menggandakan side effect; payload berbeda ditolak |

Protected route token dibuat dengan `encryptAccess` memakai account fixture dari
`src/test/setup.ts`; jangan memakai arbitrary `sub` atau helper token yang tidak
ada. Assert status HTTP, bukan hanya `body.status`.

## Shared contract and evidence

Parse response dengan schema dari `@hris/shared`; jangan membuat mirror schema di
test FE/BE. Untuk setiap test report, simpan command, file test, dependency
state, hasil fresh/cache, dan failure diagnosis. Test unit service harus memakai
fixture prefix unik dan cleanup scoped; hindari blanket `deleteMany()`.

## Focused commands

```bash
cd apps/api
NODE_ENV=test bun test --serial src/test/<module>/<scope>/<scope>.routes.test.ts
NODE_ENV=test bun test --serial src/test/<module>/<scope>/<scope>.service.test.ts
```

Setelah perubahan layer, jalankan juga `bun run check:conventions`,
`bun run check:arch`, dan `bun run build` bila build/configuration terdampak.
