# RBAC Module

Module RBAC mengatur struktur organisasi dan hak akses. Divisi (`Division`) membentuk pohon. Posisi (`Position`) adalah master level dengan urutan `rank`. Jabatan (`Role`) adalah pasangan Division × Position dan memegang `permissions`. Setiap `Account` memegang satu Role (`Account.role_id`).

Permission key dikontrol developer di `packages/shared/src/rbac/permissions.ts`. Token PASETO membawa `perms: string[]` dari `role.permissions` saat login dan refresh.

**Base path**: `/api/app/rbac`
**Source**: `src/modules/application/rbac/`
**Routes aggregator**: `rbac.route.ts` (semua sub-modul di bawah `authenticate`)
**Design spec**: [`docs/superpowers/specs/2026-10-16-rbac-org-structure-design.md`](../../../../../docs/superpowers/specs/2026-10-16-rbac-org-structure-design.md)
**Frontend integration**: [frontend-integration.md](./frontend-integration.md)

---

## Sub-modul

| Sub        | Mount path                  | Source                                     | Dok                                            |
| :--------- | :-------------------------- | :----------------------------------------- | :--------------------------------------------- |
| Division   | `/api/app/rbac/divisions`   | `src/modules/application/rbac/division`    | [division/README.md](./division/README.md)     |
| Position   | `/api/app/rbac/positions`   | `src/modules/application/rbac/position`    | [position/README.md](./position/README.md)     |
| Role       | `/api/app/rbac/roles`       | `src/modules/application/rbac/role`        | [role/README.md](./role/README.md)             |
| Account    | `/api/app/rbac/accounts`    | `src/modules/application/rbac/account`     | [account/README.md](./account/README.md)       |
| Permission | `/api/app/rbac/permissions` | `src/modules/application/rbac/permission`  | [permission/README.md](./permission/README.md) |

---

## Model

| Model      | Field utama                                                                 | Aturan                                                                                                                  |
| :--------- | :-------------------------------------------------------------------------- | :---------------------------------------------------------------------------------------------------------------------- |
| `Division` | `parent_id` (nullable), `deleted_at`                                        | Pohon Divisi. `parent_id = null` adalah Divisi puncak. Hide/show memakai `deleted_at`.                                  |
| `Position` | `rank` (1..n, `null` untuk system), `is_cross_division`, `is_system`        | Master Posisi. Nama unik (case-insensitive). Posisi non-system selalu punya `rank`.                                     |
| `Role`     | `division_id`, `position_id` (pasangan unik), `permissions`, `slug`         | Role = Division × Position. Nama tampilan `"<Divisi> · <Posisi>"`, tidak disimpan. Slug tidak pernah berubah.            |
| `Account`  | `role_id`                                                                   | Satu Account memegang satu Role.                                                                                        |

- Role system adalah Role dengan Position `is_system = true`. Role system punya `permissions: []`. Middleware memberi akses penuh lewat klaim `is_system`.
- Slug Role baru = `<slug Divisi>-<slug Posisi>`. Jika slug sudah dipakai, service menambah akhiran `-2`, `-3` (`src/lib/rbac/slug.ts`).
- `Role` dan `Position` tidak punya soft delete. Hanya `Division` punya hide/show.

---

## Gates

`READ_ANY` (`rbac.shared.ts`) = `requireAnyPerm("system:division:manage", "system:position:manage", "system:role:manage", "system:account:assign")`. Semua endpoint baca memakai `READ_ANY`, kecuali `GET /accounts`. Respons dengan gate `READ_ANY` tidak memuat data Account.

| Method & path                     | Gate                                                       |
| :-------------------------------- | :--------------------------------------------------------- |
| `GET /divisions`                  | `READ_ANY`                                                 |
| `GET /divisions/tree`             | `READ_ANY`                                                 |
| `GET /divisions/:id`              | `READ_ANY`                                                 |
| `POST /divisions`                 | `system:division:manage`                                   |
| `PATCH /divisions/:id`            | `system:division:manage`                                   |
| `PATCH /divisions/:id/visibility` | `system:division:manage`                                   |
| `DELETE /divisions/:id/hard`      | `system:division:manage`                                   |
| `GET /positions`                  | `READ_ANY`                                                 |
| `POST /positions`                 | `requireAnyPerm(system:position:manage, system:role:manage)` |
| `PATCH /positions/:id`            | `system:position:manage`                                   |
| `PUT /positions/order`            | `system:position:manage`                                   |
| `DELETE /positions/:id`           | `system:position:manage`                                   |
| `GET /roles`                      | `READ_ANY`                                                 |
| `GET /roles/:id`                  | `READ_ANY`                                                 |
| `POST /roles`                     | `system:role:manage`                                       |
| `PUT /roles/:id/permissions`      | `system:role:manage`                                       |
| `DELETE /roles/:id`               | `system:role:manage`                                       |
| `GET /accounts`                   | `system:account:assign`                                    |
| `PATCH /accounts/:id/role`        | `system:account:assign`                                    |
| `GET /permissions`                | `READ_ANY`                                                 |

Token dengan `is_system = true` melewati semua gate (`src/middleware/permission.ts`).

---

## Locks

Semua kunci adalah `pg_advisory_xact_lock` global di `src/lib/rbac/locks.ts`. Service mengambil kunci di awal `$transaction`. Postgres melepas kunci saat commit atau rollback.

| Konstanta        | Nilai     | Endpoint yang mengambil kunci                                                                                                                                                                       |
| :--------------- | :-------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `DIVISION_TREE`  | `7301001` | `POST /divisions`, `PATCH /divisions/:id`, `PATCH /divisions/:id/visibility`, `DELETE /divisions/:id/hard`, `POST /roles`                                                                            |
| `POSITION_ORDER` | `7301002` | `POST /positions`, `PATCH /positions/:id`, `PUT /positions/order`, `DELETE /positions/:id`, `POST /roles`                                                                                            |
| `RBAC_GRANT`     | `7301003` | `PUT /roles/:id/permissions`, `DELETE /roles/:id`, hide Divisi (`PATCH /divisions/:id/visibility`), `PATCH /rbac/accounts/:id/role`, `PATCH /api/app/users/:id/role`, `POST /api/app/users`          |

Urutan kunci selalu `DIVISION_TREE` → `POSITION_ORDER` → `RBAC_GRANT`. Tidak ada jalur yang mengambil kunci dalam urutan terbalik, jadi tidak ada deadlock.

---

## Assignment dan delegasi

Helper `src/lib/rbac/role-assignment.ts` menjalankan aturan untuk setiap jalur yang menetapkan Role ke Account:

| Endpoint                         | Gate route              | `via`  |
| :------------------------------- | :---------------------- | :----- |
| `PATCH /api/app/rbac/accounts/:id/role` | `system:account:assign` | `rbac` |
| `PATCH /api/app/users/:id/role`  | `user:update`           | `user` |
| `POST /api/app/users` (`role_id`) | `user:create`          | `user` |

Ketiga service memanggil `assertRoleAssignable(tx, …)` di dalam `$transaction`, setelah kunci `RBAC_GRANT`. Permission dan `is_system` aktor dibaca dari DB (Account → Role → Position), bukan dari klaim token. Key yang sudah dicabut di DB tidak bisa didelegasikan, walaupun token lama masih membawa key itu.

Aturan proteksi:

1. Aktor tidak boleh mengubah Account miliknya sendiri → 403.
2. Aktor non-system tidak boleh menetapkan Role system atau Role `developer` → 403. Aturan ini berjalan sebelum aturan delegasi.
3. Aktor non-system tidak boleh mengubah Account yang memegang Role system atau `developer` → 403.
4. Service mengunci baris Account target (`SELECT … FOR UPDATE`). `POST /users` tidak punya baris target.
5. Hanya aktor `is_system` (menurut DB) boleh menetapkan Role system lewat RBAC. Modul User menolak Role system untuk semua aktor.

Aturan delegasi (aktor non-system menurut DB):

- `PUT /roles/:id/permissions`: setiap key yang ditambahkan harus ada di permission aktor saat ini. Menghapus key tidak dibatasi.
- Ketiga jalur assign: semua permission Role tujuan harus ada di permission aktor saat ini.
- Jika aturan gagal, API mengembalikan 403. Pesan error menyebut key yang tidak dimiliki aktor.

Role di Divisi tersembunyi tidak bisa ditetapkan (409 `ROLE_DIVISION_HIDDEN`).

---

## Error codes

Selain kode umum (`NOT_FOUND`, `FORBIDDEN`, `CONFLICT`, `VALIDATION_ERROR`), modul ini memakai tiga kode khusus di field `code`:

| Code                   | HTTP | Endpoint                                                                  | Arti                                                                  |
| :--------------------- | :--- | :------------------------------------------------------------------------ | :-------------------------------------------------------------------- |
| `DIVISION_CYCLE`       | 409  | `PATCH /divisions/:id`                                                    | Induk baru adalah Divisi itu sendiri atau sub-divisinya.              |
| `POSITION_ORDER_STALE` | 409  | `PUT /positions/order`                                                    | `ids` tidak sama dengan set Posisi non-system saat ini.               |
| `ROLE_DIVISION_HIDDEN` | 409  | `PATCH /accounts/:id/role`, `PATCH /api/app/users/:id/role`, `POST /api/app/users` | Divisi dari Role tujuan disembunyikan.                       |

Bentuk error: `{ success: false, error, message, code, requestId }` (`src/middleware/error.handler.ts`).

---

## Seeder

Seeder RBAC membuat basis generik saja:

- Divisi `System` (slug `system`).
- Posisi system `Super Admin` dan `Developer` (rank `null`).
- Role `superadmin` dan `developer` (`permissions: []`).
- Posisi level `C-Level` (lintas divisi), `Manager`, `Kepala Unit`, `Staff`. Rank menyambung setelah rank terbesar yang ada.

```bash
cd apps/api && SEED_TARGET_DB=<db> bun run db:seed:rbac
```

- Seeder hanya membuat data (create-only) dan idempotent. Seeder tidak mengubah baris yang ada dan tidak menyentuh Account.
- Seeder tidak berisi data deployment (struktur organisasi atau nama perusahaan).
- Source: `prisma/seed-rbac.ts`, data: `prisma/seed-data/rbac.ts`.

---

## Catatan deploy

- Access token yang dibuat sebelum deploy tetap membawa `perms` lama sampai kedaluwarsa (`ACCESS_TOKEN_TTL_SEC`, default 900 detik).
- Selama jeda itu, pemegang `system:position:manage` mendapat 403 pada endpoint Role. Token lama belum membawa `system:role:manage`.
- Refresh pertama setelah deploy membaca permission dari DB dan memberi `perms` baru. Tidak ada logout paksa (spec §4.1).

---

## Konvensi modul rbac

- **Layer SOP**: schema (Zod di `@hris/shared`) → service (Prisma + transaksi) → controller (Hono Context) → routes (Hono). Lihat [CONVENTIONS.md](../../CONVENTIONS.md).
- **Schema**: semua schema ada di `packages/shared/src/rbac/<sub>/`. File `*.schema.ts` di BE hanya re-export.
- **Duplikat**: service mengembalikan 409 `ConflictError` untuk nama atau pasangan duplikat, termasuk Prisma `P2002`.
- **Activity log**: setiap mutasi sukses memanggil `logActivity`.
- **Export**: N/A.

---

## Cross-link

- Frontend integration: [./frontend-integration.md](./frontend-integration.md)
- Postman collection: belum ada untuk HRIS. Buat saat dibutuhkan.
- User Management (jalur assign lain): [../user/README.md](../user/README.md)
- Error format: [ERROR_HANDLING.md](../../ERROR_HANDLING.md)
- Auth (token `perms`, `is_system`): [AUTH.md](../../AUTH.md)
- Database schema: [DATABASE.md](../../DATABASE.md)
