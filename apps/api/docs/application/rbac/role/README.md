# RBAC / Role (Jabatan)

**Base path**: `/api/app/rbac/roles`
**Source**: `src/modules/application/rbac/role/`
**Shared schema**: `packages/shared/src/rbac/role/role.schema.ts`
**Tests**: `src/test/rbac/role.service.test.ts`, `src/test/rbac/role.route.test.ts`, `src/test/lib/role-assignment.test.ts`
**Prisma model**: `Role`

Role (Jabatan) adalah pasangan Division × Position. Role memegang `permissions` (permission key). Setiap Account memegang satu Role (`Account.role_id`). Nama Role tidak disimpan; nama tampilan = `"<Divisi> · <Posisi>"`.

---

## 1. Scope & Fitur

| Fitur              | Endpoint                                  | Gate                 | Catatan                                                                                 |
| :----------------- | :---------------------------------------- | :------------------- | :-------------------------------------------------------------------------------------- |
| List Role          | `GET /api/app/rbac/roles`                 | `READ_ANY`           | Filter `division_id`, `position_id`, `search`; paginasi.                                |
| Detail Role        | `GET /api/app/rbac/roles/:id`             | `READ_ANY`           | Dengan `permissions` dan `account_count`. Dipakai juga untuk "Salin dari Jabatan…".     |
| Create Role        | `POST /api/app/rbac/roles`                | `system:role:manage` | Body `{ division_id, position_id }`. Role baru punya `permissions: []`.                 |
| Update Permissions | `PUT /api/app/rbac/roles/:id/permissions` | `system:role:manage` | Ganti seluruh daftar key. Aturan delegasi berlaku.                                      |
| Delete Role        | `DELETE /api/app/rbac/roles/:id`          | `system:role:manage` | Ditolak jika masih ada Account (409) atau Role system (403).                            |

`READ_ANY` = salah satu dari `system:division:manage`, `system:position:manage`, `system:role:manage`, `system:account:assign`.

Respons Role tidak memuat data Account (email atau nama). Respons hanya memuat `account_count`. Daftar Account ada di [`../account/README.md`](../account/README.md) dengan gate `system:account:assign`.

### Slug

- Slug Role baru = `<slug Divisi>-<slug Posisi>`.
- Jika slug sudah dipakai, service menambah akhiran `-2`, `-3` (`src/lib/rbac/slug.ts`).
- Slug tidak pernah berubah, juga jika nama Divisi atau Posisi berubah.
- Slug masuk ke klaim token `role`.

### Salin dari Jabatan…

FE memanggil `GET /roles/:id` untuk Role sumber, lalu memakai `permissions` dari respons itu sebagai draft. Tidak ada endpoint khusus untuk salin. Simpan tetap lewat `PUT /roles/:id/permissions`, jadi aturan delegasi tetap berlaku.

### Out of scope

- Assign Role ke Account → [`../account/README.md`](../account/README.md) dan [`../../user/README.md`](../../user/README.md).
- Katalog permission key → [`../permission/README.md`](../permission/README.md).
- Ubah Division atau Position dari Role. Pasangan Role tidak berubah setelah dibuat.

---

## 2. Arsitektur & Flow

### Layer map

```text
┌────────────── role.route.ts ──────────────────────────┐
│ READ_ANY / requirePerm("system:role:manage")          │
│ validate("param" | "query" | "json", Schema)          │
└──────────────────────┬────────────────────────────────┘
                       ▼
┌──────────── role.controller.ts ───────────────────────┐
│ getValidated → RoleService (actor.id) → logActivity   │
└──────────────────────┬────────────────────────────────┘
                       ▼
┌─────────── role.service.ts ───────────────────────────┐
│ POST: takeLock(DIVISION_TREE) → takeLock(POSITION_ORDER) │
│ PUT permissions / DELETE: takeLock(RBAC_GRANT)        │
│ assertPermissionsDelegable / isProtectedRole          │
│ (src/lib/rbac/role-assignment.ts)                     │
└──────────────────────┬────────────────────────────────┘
                       ▼
              Prisma → PostgreSQL
```

### Mermaid: Update permissions (delegasi)

```mermaid
sequenceDiagram
    autonumber
    actor FE as Frontend
    participant S as RoleService
    participant H as role-assignment.ts
    participant DB as Prisma/PG

    FE->>S: PUT /api/app/rbac/roles/:id/permissions { permissions }
    S->>S: key tidak ada di registry → 422
    S->>DB: BEGIN; pg_advisory_xact_lock(RBAC_GRANT)
    S->>DB: SELECT id FROM roles WHERE id = :id FOR UPDATE
    S->>DB: baca permissions lama + position.is_system
    alt Role system
        S-->>FE: 422 "Jabatan system memiliki akses penuh otomatis…"
    else Role biasa
        S->>H: assertPermissionsDelegable(tx, actorId, key yang ditambahkan)
        H->>DB: baca Account aktor → Role → Position (dari DB)
        alt aktor non-system dan key tambahan tidak dimiliki
            H-->>FE: 403 "Tidak dapat menambahkan hak akses yang tidak Anda miliki: <keys>"
        else boleh
            S->>DB: update permissions; COMMIT
            S-->>FE: 200 ResponseRoleDTO
        end
    end
```

---

## 3. DTO / Schemas (end-to-end SSOT)

**Source**: `packages/shared/src/rbac/role/role.schema.ts`. File BE `role.schema.ts` hanya re-export.

### 3.1 `RequestRoleSchema` — POST /

```ts
const Guid = (message: string) => z.string({ message }).guid(message);

export const RequestRoleSchema = z.object({
  division_id: Guid("ID divisi tidak valid"),
  position_id: Guid("ID posisi tidak valid"),
});
export type RequestRoleDTO = z.input<typeof RequestRoleSchema>;
```

| Field         | Type     | Required | Constraint | Catatan                                     |
| :------------ | :------- | :------- | :--------- | :------------------------------------------ |
| `division_id` | `string` | ✅       | GUID       | Division harus aktif.                       |
| `position_id` | `string` | ✅       | GUID       | Position tidak boleh `is_system`.           |

### 3.2 `RequestRolePermissionSchema` — PUT /:id/permissions

```ts
export const RequestRolePermissionSchema = z.object({
  permissions: z.array(z.string({ message: "Permission harus berupa teks" }).max(100), {
    message: "Permissions wajib diisi",
  }),
});
export type RequestRolePermissionDTO = z.input<typeof RequestRolePermissionSchema>;
```

- Daftar ini mengganti seluruh daftar lama.
- Array kosong boleh (hapus semua key).
- Service membuang key ganda.
- Setiap key harus ada di registry `packages/shared/src/rbac/permissions.ts`, jika tidak 422.

### 3.3 `ResponseRoleSchema`

```ts
export const ResponseRoleSchema = z.object({
  id: z.string().guid(),
  slug: z.string(),
  name: z.string(),
  division: z.object({ id: z.string().guid(), name: z.string(), slug: z.string() }),
  position: z.object({
    id: z.string().guid(),
    name: z.string(),
    slug: z.string(),
    rank: z.number().int().nullable(),
    is_system: z.boolean(),
    is_cross_division: z.boolean(),
  }),
  permissions: z.array(z.string()),
  account_count: z.number().int().nonnegative(),
  created_at: zDate,
  updated_at: zDate,
});
export type ResponseRoleDTO = z.infer<typeof ResponseRoleSchema>;
```

| Field           | Catatan                                                                  |
| :-------------- | :----------------------------------------------------------------------- |
| `name`          | `"<division.name> · <position.name>"` (`src/lib/rbac/role-name.ts`).     |
| `permissions`   | Role system selalu `[]`. Akses penuh datang dari klaim `is_system`.      |
| `account_count` | Jumlah Account (semua status). Tidak ada data Account lain.              |

### 3.4 `QueryRoleSchema` — GET /

```ts
export const QueryRoleSchema = z.object({
  division_id: Guid("ID divisi tidak valid").optional(),
  position_id: Guid("ID posisi tidak valid").optional(),
  search: z.string({ message: "Pencarian harus berupa teks" }).max(100).optional(),
  page: zQueryNumber.pipe(z.number().int().min(1)).default(1).optional(),
  take: zQueryNumber.pipe(z.number().int().min(1).max(500)).default(20).optional(),
});
export type QueryRoleDTO = z.infer<typeof QueryRoleSchema>;
```

| Param         | Type     | Default | Catatan                                                               |
| :------------ | :------- | :------ | :-------------------------------------------------------------------- |
| `division_id` | `string` | —       | Role di Division ini saja.                                            |
| `position_id` | `string` | —       | Role dengan Position ini saja.                                        |
| `search`      | `string` | —       | `contains` insensitive pada slug Role, nama Division, nama Position.  |
| `page`        | `number` | `1`     | —                                                                     |
| `take`        | `number` | `20`    | `1..500`                                                              |

Urutan: nama Division, lalu nama Position. `GET /roles` boleh memuat Role dari Division tersembunyi.

### 3.5 `ResponseRoleListSchema` — GET /

```ts
export const ResponseRoleListSchema = z.object({
  items: z.array(ResponseRoleSchema),
  total: z.number().int().nonnegative(),
  page: z.number().int().positive(),
  take: z.number().int().positive(),
  query: QueryRoleSchema.partial(),
});
export type ResponseRoleListDTO = z.infer<typeof ResponseRoleListSchema>;
```

### 3.6 `ParamRoleSchema` — `:id`

```ts
export const ParamRoleSchema = z.object({
  id: z.string({ message: "ID wajib diisi" }).guid("ID jabatan tidak valid"),
});
export type ParamRoleDTO = z.infer<typeof ParamRoleSchema>;
```

### 3.7 Enum referensi

Tidak ada enum untuk Role.

---

## 4. Routing untuk integrasi Frontend

Semua endpoint di bawah `authenticate` (PASETO Bearer).

| #   | Method | Path               | Gate                 | Body / Query               | Response (status)               | Error utama                 |
| :-- | :----- | :----------------- | :------------------- | :------------------------- | :------------------------------ | :-------------------------- |
| 1   | GET    | `/`                | `READ_ANY`           | `QueryRoleDTO`             | `ResponseRoleListDTO` (**200**) | 401 / 403 / 422             |
| 2   | GET    | `/:id`             | `READ_ANY`           | `ParamRoleDTO`             | `ResponseRoleDTO` (**200**)     | 401 / 403 / 404 / 422       |
| 3   | POST   | `/`                | `system:role:manage` | `RequestRoleDTO`           | `ResponseRoleDTO` (**201**)     | 403 / 404 / 409 / 422       |
| 4   | PUT    | `/:id/permissions` | `system:role:manage` | `RequestRolePermissionDTO` | `ResponseRoleDTO` (**200**)     | 403 / 404 / 422             |
| 5   | DELETE | `/:id`             | `system:role:manage` | —                          | `{ message }` (**200**)         | 403 / 404 / 409 / 422       |

### 4.1 Konvensi response

```jsonc
// sukses
{ "status": "success", "data": <payload> }
// error
{ "success": false, "error": "<ErrorClass>", "message": "<pesan>", "code": "<CODE>", "requestId": "<id>" }
```

### 4.2 Locks

| Endpoint                 | Kunci (urutan)                                    | Alasan                                                        |
| :----------------------- | :------------------------------------------------ | :------------------------------------------------------------ |
| `POST /`                 | `DIVISION_TREE` (`7301001`) → `POSITION_ORDER` (`7301002`) | Berurutan dengan delete/hide Division dan delete Position. |
| `PUT /:id/permissions`   | `RBAC_GRANT` (`7301003`) + `FOR UPDATE` baris Role | Berurutan dengan setiap assign Role.                          |
| `DELETE /:id`            | `RBAC_GRANT` (`7301003`)                          | Berurutan dengan setiap assign Role.                          |

### 4.3 Aturan delegasi

- Aturan berlaku untuk aktor non-system menurut DB.
- Setiap key yang **ditambahkan** (ada di daftar baru, tidak ada di daftar lama) harus ada di permission aktor saat ini di DB.
- Menghapus key tidak dibatasi.
- Permission aktor dibaca dari DB, bukan dari token. Key yang sudah dicabut tidak bisa didelegasikan, walaupun token lama masih membawanya.
- Pesan 403 menyebut daftar key yang tidak dimiliki aktor.

### 4.4 Role system

- Role system = Role dengan Position `is_system = true`.
- `PUT /:id/permissions` untuk Role system → 422. Di UI, tampilkan "Akses penuh (otomatis)" sebagai ganti editor permission.
- `DELETE /:id` untuk Role system atau Role slug `developer` → 403.
- `POST /` dengan Position system → 403.

---

## 5. Database / Indexes

```prisma
model Role {
  id          String    @id @default(uuid())
  slug        String    @unique @db.VarChar(200)
  division_id String
  division    Division  @relation(fields: [division_id], references: [id])
  position_id String
  position    Position  @relation(fields: [position_id], references: [id])
  permissions String[]
  accounts    Account[]
  created_at  DateTime  @default(now())
  updated_at  DateTime  @updatedAt

  @@unique([division_id, position_id])
  @@index([division_id])
  @@index([position_id])
  @@map("roles")
}
```

- Role tidak punya soft delete.
- Migrasi `prisma/migrations/20261016120000_rbac_org_structure/` mengganti nama tabel `positions` lama menjadi `roles`. Id dan slug tetap.

---

## 6. Error catalog

| HTTP | Code               | Pesan                                                                              | Trigger                                                         |
| :--- | :----------------- | :--------------------------------------------------------------------------------- | :-------------------------------------------------------------- |
| 422  | `VALIDATION_ERROR` | `Validasi gagal`                                                                   | Body, query, atau param gagal Zod.                              |
| 422  | `VALIDATION_ERROR` | `Permission key tidak valid: <keys>`                                               | PUT permissions — key tidak ada di registry.                    |
| 422  | `VALIDATION_ERROR` | `Jabatan system memiliki akses penuh otomatis. Daftar hak akses tidak dipakai.`   | PUT permissions untuk Role system.                              |
| 404  | `NOT_FOUND`        | `Jabatan tidak ditemukan`                                                          | GET `/:id`, PUT, DELETE — ID tidak ada.                         |
| 404  | `NOT_FOUND`        | `Divisi tidak ditemukan`                                                           | POST — Division tidak ada atau tersembunyi.                     |
| 404  | `NOT_FOUND`        | `Posisi tidak ditemukan`                                                           | POST — Position tidak ada.                                      |
| 404  | `NOT_FOUND`        | `Divisi atau posisi tidak ditemukan`                                               | POST — Prisma FK error (race backstop).                         |
| 409  | `CONFLICT`         | `Jabatan dengan divisi dan posisi ini sudah ada`                                   | POST — pasangan sudah ada (cek awal atau Prisma `P2002`).       |
| 409  | `CONFLICT`         | `Jabatan masih dipakai oleh {n} akun`                                              | DELETE — Role masih dipakai Account (semua status).             |
| 409  | `CONFLICT`         | `Jabatan masih dipakai oleh akun`                                                  | DELETE — Prisma FK error (race backstop).                       |
| 403  | `FORBIDDEN`        | `Posisi system tidak dapat dipakai untuk jabatan baru`                             | POST dengan Position `is_system`.                               |
| 403  | `FORBIDDEN`        | `Tidak dapat menambahkan hak akses yang tidak Anda miliki: <keys>`                 | PUT permissions — aturan delegasi.                              |
| 403  | `FORBIDDEN`        | `Akun Anda tidak aktif`                                                            | PUT permissions — Account aktor tidak `ACTIVE` di DB.           |
| 403  | `FORBIDDEN`        | `Jabatan system tidak dapat dihapus`                                               | DELETE Role system atau Role slug `developer`.                  |
| 403  | `FORBIDDEN`        | `Permission required: system:role:manage`                                         | Mutasi tanpa key.                                               |
| 401  | `UNAUTHORIZED`     | —                                                                                  | Token tidak ada atau tidak valid.                               |

---

## 7. Testing

| File                                   | Suite                                                                                              |
| :------------------------------------- | :------------------------------------------------------------------------------------------------- |
| `src/test/rbac/role.service.test.ts`   | `createRole`, `listRoles and getRole`, `updateRolePermissions`, `deleteRole`                       |
| `src/test/rbac/role.route.test.ts`     | `Role routes — auth`, `Role routes — behaviour` (termasuk key yang dicabut di DB tidak bisa didelegasikan) |
| `src/test/lib/role-assignment.test.ts` | `assertRoleAssignable`, `assertPermissionsDelegable`                                               |

```bash
cd apps/api && bun test --serial src/test/rbac/role.service.test.ts src/test/rbac/role.route.test.ts src/test/lib/role-assignment.test.ts
```

---

## 8. Postman testing

Postman collection: belum ada untuk HRIS. Buat saat dibutuhkan.

---

## 9. Activity log

| Operasi            | Activity | Deskripsi                                              |
| :----------------- | :------- | :----------------------------------------------------- |
| Create             | `CREATE` | `Jabatan "<name>" dibuat (<slug>)`                     |
| Update permissions | `UPDATE` | `Hak akses jabatan "<name>" diperbarui (<n> key)`      |
| Delete             | `DELETE` | `Jabatan "<name>" dihapus`                             |

---

## 10. Checklist saat menambah fitur ke Role

- [ ] Ubah schema di `packages/shared/src/rbac/role/role.schema.ts`.
- [ ] Tulis test sebelum implementasi (TDD).
- [ ] Ambil kunci `RBAC_GRANT` di setiap transaksi yang bisa memberi akses.
- [ ] Jangan tambah data Account (email, nama) ke respons Role.
- [ ] Jangan ubah slug Role setelah dibuat.
- [ ] Update dokumen ini dan folder Postman.
- [ ] Jalankan `cd apps/api && bun run typecheck` dan test di §7.

---

## 11. Referensi silang

- Module index (gate, lock, delegasi): [../README.md](../README.md)
- Division: [../division/README.md](../division/README.md)
- Position: [../position/README.md](../position/README.md)
- Account: [../account/README.md](../account/README.md)
- Permission: [../permission/README.md](../permission/README.md)
- FE contract: [./frontend-integration.md](./frontend-integration.md)
