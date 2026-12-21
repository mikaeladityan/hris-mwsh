# RBAC / Account (Assign Jabatan)

**Base path**: `/api/app/rbac/accounts`
**Source**: `src/modules/application/rbac/account/`
**Shared schema**: `packages/shared/src/rbac/account/account.schema.ts`
**Tests**: `src/test/rbac/account.route.test.ts`, `src/test/lib/role-assignment.test.ts`
**Prisma model**: `Account` (relasi `role`, `user`, `refreshTokens`)

Sub-modul ini memberi daftar Account per Role dan menetapkan Role ke Account. Kedua endpoint memakai gate `system:account:assign` saja. `READ_ANY` tidak cukup, karena respons memuat email dan nama Account.

> **Endpoint lama dihapus**: `PATCH /api/app/rbac/accounts/:id/position` sudah tidak ada. Pakai `PATCH /api/app/rbac/accounts/:id/role`.

---

## 1. Scope & Fitur

| Fitur          | Endpoint                                | Gate                    | Catatan                                                                                |
| :------------- | :-------------------------------------- | :---------------------- | :------------------------------------------------------------------------------------- |
| List Account   | `GET /api/app/rbac/accounts`            | `system:account:assign` | Filter `search` (email, nama depan, nama belakang) dan `role_id`; paginasi. Semua status. |
| Assign Role    | `PATCH /api/app/rbac/accounts/:id/role` | `system:account:assign` | Body `{ role_id }`. Aturan proteksi 1–5 dan aturan delegasi. Refresh token target dicabut. |

Dipakai oleh sheet Role (daftar Account dengan `role_id`) dan picker "Assign Account".

### Out of scope

- Jalur assign di modul User (`PATCH /api/app/users/:id/role`, `POST /api/app/users`) → [`../../user/README.md`](../../user/README.md). Ketiga jalur memakai helper yang sama.
- Ubah status, profil, atau password Account → modul User.

---

## 2. Arsitektur & Flow

### Layer map

```text
┌────────────── account.route.ts ───────────────────────┐
│ requirePerm("system:account:assign")                  │
│ validate("param" | "query" | "json", Schema)          │
└──────────────────────┬────────────────────────────────┘
                       ▼
┌──────────── account.controller.ts ────────────────────┐
│ getValidated → AccountService (actor.id) → logActivity │
└──────────────────────┬────────────────────────────────┘
                       ▼
┌─────────── account.service.ts ────────────────────────┐
│ assignRole: $transaction + takeLock(RBAC_GRANT)       │
│   assertRoleAssignable(tx, { via: "rbac" })           │
│   account.update(role_id) + refreshToken revoke       │
└──────────────────────┬────────────────────────────────┘
                       ▼
              Prisma → PostgreSQL
```

### Mermaid: Assign Role

```mermaid
sequenceDiagram
    autonumber
    actor FE as Frontend
    participant S as AccountService
    participant H as role-assignment.ts
    participant DB as Prisma/PG

    FE->>S: PATCH /api/app/rbac/accounts/:id/role { role_id }
    S->>DB: BEGIN; pg_advisory_xact_lock(RBAC_GRANT)
    S->>H: assertRoleAssignable(tx, { actorId, targetAccountId, roleId, via: "rbac" })
    H->>H: rule 1 — target = aktor → 403
    H->>DB: baca Role tujuan (+ division.deleted_at)
    H->>H: Role tidak ada → 404; Divisi tersembunyi → 409 ROLE_DIVISION_HIDDEN
    H->>DB: SELECT id FROM accounts WHERE id = :id FOR UPDATE (rule 4)
    H->>DB: baca Role target + akses aktor dari DB
    H->>H: rule 3, rule 2, delegasi → 403
    S->>DB: account.update(role_id)
    S->>DB: refreshToken.updateMany(revoked_at = now)
    S->>DB: COMMIT
    S-->>FE: 200 ResponseRbacAccountDTO
```

---

## 3. DTO / Schemas (end-to-end SSOT)

**Source**: `packages/shared/src/rbac/account/account.schema.ts`. File BE `account.schema.ts` hanya re-export.

### 3.1 `QueryRbacAccountSchema` — GET /

```ts
export const QueryRbacAccountSchema = z.object({
  search: z.string({ message: "Pencarian harus berupa teks" }).max(100).optional(),
  role_id: z.string().guid("ID jabatan tidak valid").optional(),
  page: zQueryNumber.pipe(z.number().int().min(1)).default(1),
  take: zQueryNumber.pipe(z.number().int().min(1).max(100)).default(20),
});
export type QueryRbacAccountDTO = z.infer<typeof QueryRbacAccountSchema>;
```

| Param     | Type     | Default | Constraint | Catatan                                                            |
| :-------- | :------- | :------ | :--------- | :----------------------------------------------------------------- |
| `search`  | `string` | —       | max 100    | `contains` insensitive pada email, `first_name`, `last_name`.      |
| `role_id` | `string` | —       | GUID       | Account dengan Role ini saja.                                      |
| `page`    | `number` | `1`     | `≥ 1`      | —                                                                  |
| `take`    | `number` | `20`    | `1..100`   | —                                                                  |

Urutan: email naik. Daftar memuat Account dengan semua status.

### 3.2 `ParamRbacAccountSchema` — `:id`

```ts
export const ParamRbacAccountSchema = z.object({
  id: z.string({ message: "ID wajib diisi" }).guid("ID akun tidak valid"),
});
export type ParamRbacAccountDTO = z.infer<typeof ParamRbacAccountSchema>;
```

### 3.3 `RequestRbacAccountRoleSchema` — PATCH /:id/role

```ts
export const RequestRbacAccountRoleSchema = z.object({
  role_id: z.string({ message: "Jabatan wajib dipilih" }).guid("ID jabatan tidak valid"),
});
export type RequestRbacAccountRoleDTO = z.input<typeof RequestRbacAccountRoleSchema>;
```

### 3.4 `ResponseRbacAccountSchema`

```ts
export const ResponseRbacAccountSchema = z.object({
  id: z.string().guid(),
  email: z.string(),
  first_name: z.string(),
  last_name: z.string().nullable(),
  role: z.object({ id: z.string().guid(), slug: z.string(), name: z.string(), is_system: z.boolean() }),
});
export type ResponseRbacAccountDTO = z.infer<typeof ResponseRbacAccountSchema>;
```

| Field            | Source                                  | Catatan                                          |
| :--------------- | :-------------------------------------- | :----------------------------------------------- |
| `id`             | `Account.id`                            | —                                                |
| `email`          | `Account.email`                         | —                                                |
| `first_name`     | `User.first_name`                       | `""` jika Account tidak punya baris `User`.      |
| `last_name`      | `User.last_name`                        | `null` boleh.                                    |
| `role.name`      | `"<Divisi> · <Posisi>"`                 | —                                                |
| `role.is_system` | `Role.position.is_system`               | —                                                |

Respons tidak memuat password, token, atau status.

### 3.5 `ResponseRbacAccountListSchema` — GET /

```ts
export const ResponseRbacAccountListSchema = z.object({
  items: z.array(ResponseRbacAccountSchema),
  total: z.number().int().nonnegative(),
  page: z.number().int().positive(),
  take: z.number().int().positive(),
  query: QueryRbacAccountSchema.partial(),
});
export type ResponseRbacAccountListDTO = z.infer<typeof ResponseRbacAccountListSchema>;
```

---

## 4. Routing untuk integrasi Frontend

Semua endpoint di bawah `authenticate` (PASETO Bearer).

| #   | Method | Path        | Gate                    | Body / Query                | Response (status)                      | Error utama                 |
| :-- | :----- | :---------- | :---------------------- | :-------------------------- | :------------------------------------- | :-------------------------- |
| 1   | GET    | `/`         | `system:account:assign` | `QueryRbacAccountDTO`       | `ResponseRbacAccountListDTO` (**200**) | 401 / 403 / 422             |
| 2   | PATCH  | `/:id/role` | `system:account:assign` | `RequestRbacAccountRoleDTO` | `ResponseRbacAccountDTO` (**200**)     | 401 / 403 / 404 / 409 / 422 |

FE tidak membaca body respons #2.

### 4.1 Aturan proteksi assign

Helper `assertRoleAssignable` (`src/lib/rbac/role-assignment.ts`) dengan `via: "rbac"`:

1. Aktor tidak boleh mengubah Account miliknya sendiri → 403.
2. Aktor non-system tidak boleh menetapkan Role system atau Role slug `developer` → 403. Aturan ini berjalan sebelum delegasi.
3. Aktor non-system tidak boleh mengubah Account yang memegang Role system atau `developer` → 403.
4. Service mengunci baris Account target (`SELECT … FOR UPDATE`). Role target dibaca, aturan dicek, Account diubah dan refresh token dicabut di bawah kunci yang sama.
5. Hanya aktor `is_system` (menurut DB) boleh menetapkan atau mengubah Role system lewat endpoint ini.

### 4.2 Aturan delegasi

- Untuk aktor non-system, semua permission Role tujuan harus ada di permission aktor saat ini di DB. Jika tidak, 403 dengan daftar key yang kurang.
- Permission dan `is_system` aktor dibaca dari DB, bukan dari token.

### 4.3 Divisi tersembunyi

Jika Divisi dari Role tujuan tersembunyi, API mengembalikan 409 `ROLE_DIVISION_HIDDEN`. Hide Divisi mengambil `RBAC_GRANT`, jadi assign yang menunggu di belakang hide juga mendapat 409.

### 4.4 Locks dan efek samping

- `PATCH /:id/role` mengambil `RBAC_GRANT` (`7301003`) di awal transaksi.
- Service mencabut semua refresh token aktif Account target di transaksi yang sama. Target harus login ulang setelah access token kedaluwarsa.

---

## 5. Database / Indexes

```prisma
model Account {
  id            String         @id @default(uuid())
  email         String         @unique @db.VarChar(100)
  password      String         @db.Text
  status        STATUS         @default(PENDING)
  role_id       String
  role          Role           @relation(fields: [role_id], references: [id])
  created_at    DateTime       @default(now())
  updated_at    DateTime       @updatedAt
  user          User?
  refreshTokens RefreshToken[]

  @@index([role_id])
  @@index([email, status])
  @@map("accounts")
}
```

Migrasi `prisma/migrations/20261016120000_rbac_org_structure/` mengganti nama `accounts.position_id` menjadi `role_id`, beserta index dan FK.

---

## 6. Error catalog

| HTTP | Code                   | Pesan                                                                              | Trigger                                                        |
| :--- | :--------------------- | :--------------------------------------------------------------------------------- | :------------------------------------------------------------- |
| 422  | `VALIDATION_ERROR`     | `Validasi gagal`                                                                   | Query, param, atau body gagal Zod.                             |
| 404  | `NOT_FOUND`            | `Jabatan tidak ditemukan`                                                          | `role_id` tidak ada.                                           |
| 404  | `NOT_FOUND`            | `Account tidak ditemukan`                                                          | `:id` tidak ada.                                               |
| 409  | `ROLE_DIVISION_HIDDEN` | `Divisi jabatan ini disembunyikan`                                                 | Divisi Role tujuan tersembunyi.                                |
| 403  | `FORBIDDEN`            | `Tidak dapat mengubah jabatan akun sendiri`                                        | Rule 1.                                                        |
| 403  | `FORBIDDEN`            | `Akun dengan jabatan Developer atau System hanya dapat dikelola oleh akun System`  | Rule 3.                                                        |
| 403  | `FORBIDDEN`            | `Jabatan Developer atau System hanya dapat ditetapkan oleh akun System`            | Rule 2.                                                        |
| 403  | `FORBIDDEN`            | `Jabatan tujuan memuat hak akses di luar akses Anda: <keys>`                       | Aturan delegasi.                                               |
| 403  | `FORBIDDEN`            | `Akun Anda tidak aktif`                                                            | Account aktor tidak `ACTIVE` di DB.                            |
| 403  | `FORBIDDEN`            | `Permission required: system:account:assign`                                      | Token tanpa key (termasuk pemegang `READ_ANY` lain).           |
| 401  | `UNAUTHORIZED`         | —                                                                                  | Token tidak ada atau tidak valid.                              |

Path lama `PATCH /accounts/:id/position` mengembalikan 404 (route tidak ada).

---

## 7. Testing

| File                                   | Suite                                                                                                              |
| :------------------------------------- | :----------------------------------------------------------------------------------------------------------------- |
| `src/test/rbac/account.route.test.ts`  | `GET /api/app/rbac/accounts`, `PATCH /api/app/rbac/accounts/:id/role` (proteksi, delegasi, token lama, row lock, `RBAC_GRANT`, hide ‖ assign, path lama hilang) |
| `src/test/lib/role-assignment.test.ts` | `assertRoleAssignable`, `assertPermissionsDelegable`                                                               |

```bash
cd apps/api && bun test --serial src/test/rbac/account.route.test.ts src/test/lib/role-assignment.test.ts
```

---

## 8. Postman testing

Postman collection: belum ada untuk HRIS. Buat saat dibutuhkan.

---

## 9. Activity log

| Operasi     | Activity | Deskripsi                                                  |
| :---------- | :------- | :--------------------------------------------------------- |
| Assign Role | `UPDATE` | `Akun <email> ditetapkan ke jabatan "<role.name>"`         |

---

## 10. Checklist saat menambah fitur ke Account

- [ ] Ubah schema di `packages/shared/src/rbac/account/account.schema.ts`.
- [ ] Tulis test sebelum implementasi (TDD).
- [ ] Panggil `assertRoleAssignable` di setiap jalur baru yang menetapkan Role, setelah `takeLock(tx, RBAC_GRANT)`.
- [ ] Jangan tambah password, token, atau status ke `ResponseRbacAccountSchema`.
- [ ] Update dokumen ini dan folder Postman.
- [ ] Jalankan `cd apps/api && bun run typecheck` dan test di §7.

---

## 11. Referensi silang

- Module index (gate, lock, delegasi): [../README.md](../README.md)
- Role: [../role/README.md](../role/README.md)
- User Management: [../../user/README.md](../../user/README.md)
- FE contract: [./frontend-integration.md](./frontend-integration.md)
