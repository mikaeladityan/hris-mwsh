# RBAC / Position (Posisi)

**Base path**: `/api/app/rbac/positions`
**Source**: `src/modules/application/rbac/position/`
**Shared schema**: `packages/shared/src/rbac/position/position.schema.ts`
**Tests**: `src/test/rbac/position.service.test.ts`, `src/test/rbac/position.route.test.ts`
**Prisma model**: `Position`

Modul ini mengelola master Posisi (level jabatan, misalnya Manager atau Staff). Posisi punya urutan `rank` 1..n. Posisi tidak terikat ke Divisi dan tidak memegang permission. Permission ada di Role (Division × Position), lihat [`../role/README.md`](../role/README.md).

---

## 1. Scope & Fitur

| Fitur           | Endpoint                             | Gate                                                         | Catatan                                                                                       |
| :-------------- | :----------------------------------- | :----------------------------------------------------------- | :-------------------------------------------------------------------------------------------- |
| List Position   | `GET /api/app/rbac/positions`        | `READ_ANY`                                                   | Bare array, urut `rank` lalu nama. Posisi system disembunyikan, kecuali `include_system=true`. |
| Create Position | `POST /api/app/rbac/positions`       | `requireAnyPerm(system:position:manage, system:role:manage)` | `rank = rank terbesar + 1`. Nama unik (case-insensitive).                                     |
| Update Position | `PATCH /api/app/rbac/positions/:id`  | `system:position:manage`                                     | Ubah `name` dan/atau `is_cross_division`. Slug tidak berubah.                                 |
| Reorder         | `PUT /api/app/rbac/positions/order`  | `system:position:manage`                                     | Tulis ulang `rank` 1..n menurut urutan `ids`.                                                 |
| Delete Position | `DELETE /api/app/rbac/positions/:id` | `system:position:manage`                                     | Ditolak jika dipakai Role. Sisa Posisi diberi rank ulang 1..n.                                |

`READ_ANY` = salah satu dari `system:division:manage`, `system:position:manage`, `system:role:manage`, `system:account:assign`. Pemegang `system:role:manage` boleh create karena form Role bisa membuat Posisi baru.

Posisi system (`is_system = true`, `rank = null`) tidak bisa diubah atau dihapus (403).

### Out of scope

- Permission dan pasangan Division × Position → [`../role/README.md`](../role/README.md).
- Detail satu Posisi. `GET /positions/:id` tidak ada; FE memakai baris dari `GET /positions`.

---

## 2. Arsitektur & Flow

### Layer map

```text
┌────────────── position.route.ts ──────────────────────┐
│ READ_ANY / requireAnyPerm / requirePerm               │
│ validate("param" | "query" | "json", Schema)          │
└──────────────────────┬────────────────────────────────┘
                       ▼
┌──────────── position.controller.ts ───────────────────┐
│ getValidated → PositionService → logActivity          │
└──────────────────────┬────────────────────────────────┘
                       ▼
┌─────────── position.service.ts ───────────────────────┐
│ $transaction + takeLock(POSITION_ORDER) per mutasi    │
│ writeRanks: satu UPDATE … FROM unnest(ids, ranks)     │
└──────────────────────┬────────────────────────────────┘
                       ▼
              Prisma → PostgreSQL
```

### Mermaid: Reorder (PUT /order)

```mermaid
sequenceDiagram
    autonumber
    actor FE as Frontend
    participant S as PositionService
    participant DB as Prisma/PG

    FE->>S: PUT /api/app/rbac/positions/order { ids }
    S->>DB: BEGIN; pg_advisory_xact_lock(POSITION_ORDER)
    S->>DB: findMany Position non-system (id)
    alt set ids ≠ set Posisi non-system
        S-->>FE: 409 code POSITION_ORDER_STALE
    else set sama
        S->>DB: UPDATE positions SET rank = 1..n
        S->>DB: COMMIT
        S-->>FE: 200 ResponsePositionDTO[] (urut rank)
    end
```

---

## 3. DTO / Schemas (end-to-end SSOT)

**Source**: `packages/shared/src/rbac/position/position.schema.ts`. File BE `position.schema.ts` hanya re-export.

### 3.1 `RequestPositionSchema` — POST / & PATCH /:id (partial)

```ts
export const RequestPositionSchema = z.object({
  name: RbacEntityNameSchema,
  is_cross_division: z.boolean({ message: "Lintas divisi harus berupa boolean" }).optional(),
});
export type RequestPositionDTO = z.input<typeof RequestPositionSchema>;
```

| Field               | Type      | Required | Default | Constraint                                    | Catatan                                     |
| :------------------ | :-------- | :------- | :------ | :-------------------------------------------- | :------------------------------------------ |
| `name`              | `string`  | ✅       | —       | trim, `1..100`, minimal satu huruf atau angka | `RbacEntityNameSchema`. Unik case-insensitive. |
| `is_cross_division` | `boolean` | ❌       | `false` | —                                             | Posisi lintas divisi (misalnya C-Level).    |

> `slug` bukan input. Service membuat slug dari `name`. Jika slug sudah dipakai, service menambah `-2`, `-3`. `rank` dan `is_system` juga bukan input.

### 3.2 `RequestPositionOrderSchema` — PUT /order

```ts
export const RequestPositionOrderSchema = z.object({
  ids: z
    .array(z.string().guid("ID posisi tidak valid"), { message: "Urutan posisi wajib diisi" })
    .min(1, "Urutan posisi wajib diisi")
    .refine((ids) => new Set(ids).size === ids.length, { message: "ID posisi tidak boleh ganda" }),
});
export type RequestPositionOrderDTO = z.input<typeof RequestPositionOrderSchema>;
```

`ids` harus sama persis dengan set Posisi non-system saat ini. Urutan array menjadi `rank` 1..n.

### 3.3 `ResponsePositionSchema`

```ts
export const ResponsePositionSchema = z.object({
  id: z.string().guid(),
  name: z.string(),
  slug: z.string(),
  rank: z.number().int().nullable(),
  is_cross_division: z.boolean(),
  is_system: z.boolean(),
  role_count: z.number().int().nonnegative(),
  created_at: zDate,
  updated_at: zDate,
});
export type ResponsePositionDTO = z.infer<typeof ResponsePositionSchema>;
```

`role_count` = jumlah Role yang memakai Posisi ini.

### 3.4 `QueryPositionSchema` — GET /

```ts
export const QueryPositionSchema = z.object({
  include_system: zQueryBool.optional(),
  search: z.string({ message: "Pencarian harus berupa teks" }).max(100).optional(),
});
export type QueryPositionDTO = z.infer<typeof QueryPositionSchema>;
```

| Param            | Type      | Default | Catatan                                                       |
| :--------------- | :-------- | :------ | :------------------------------------------------------------ |
| `include_system` | `boolean` | `false` | Boolean ketat (`zQueryBool`). `true` menampilkan Posisi system. |
| `search`         | `string`  | —       | max 100. `contains` insensitive pada `name`.                  |

Tidak ada paginasi.

### 3.5 `ParamPositionSchema` — `:id`

```ts
export const ParamPositionSchema = z.object({
  id: z.string({ message: "ID wajib diisi" }).guid("ID posisi tidak valid"),
});
export type ParamPositionDTO = z.infer<typeof ParamPositionSchema>;
```

### 3.6 Enum referensi

Tidak ada enum untuk Position.

---

## 4. Routing untuk integrasi Frontend

Semua endpoint di bawah `authenticate` (PASETO Bearer).

| #   | Method | Path     | Gate                                                         | Body / Query                   | Response (status)                    | Error utama           |
| :-- | :----- | :------- | :----------------------------------------------------------- | :----------------------------- | :----------------------------------- | :-------------------- |
| 1   | GET    | `/`      | `READ_ANY`                                                   | `QueryPositionDTO`             | `ResponsePositionDTO[]` (**200**)    | 401 / 403 / 422       |
| 2   | POST   | `/`      | `requireAnyPerm(system:position:manage, system:role:manage)` | `RequestPositionDTO`           | `ResponsePositionDTO` (**201**)      | 403 / 409 / 422       |
| 3   | PUT    | `/order` | `system:position:manage`                                     | `RequestPositionOrderDTO`      | `ResponsePositionDTO[]` (**200**)    | 403 / 409 / 422       |
| 4   | PATCH  | `/:id`   | `system:position:manage`                                     | `Partial<RequestPositionDTO>`  | `ResponsePositionDTO` (**200**)      | 403 / 404 / 409 / 422 |
| 5   | DELETE | `/:id`   | `system:position:manage`                                     | —                              | `{ message }` (**200**)              | 403 / 404 / 409 / 422 |

Router mendaftarkan `PUT /order` sebelum `/:id`. `PUT /order` mengembalikan daftar Posisi non-system setelah reorder; FE tidak membaca body ini.

### 4.1 Konvensi response

```jsonc
// sukses
{ "status": "success", "data": <payload> }
// error
{ "success": false, "error": "<ErrorClass>", "message": "<pesan>", "code": "<CODE>", "requestId": "<id>" }
```

### 4.2 Locks

`POST /`, `PATCH /:id`, `PUT /order` dan `DELETE /:id` mengambil `POSITION_ORDER` (`7301002`) di awal transaksi. Service membaca rank terbesar dan set id setelah kunci didapat. Dua create serentak tidak bisa mendapat rank yang sama. Tabel tidak punya constraint nama, jadi kunci ini juga menjaga nama tetap unik.

---

## 5. Database / Indexes

```prisma
model Position {
  id                String   @id @default(uuid())
  name              String   @db.VarChar(100)
  slug              String   @unique @db.VarChar(100)
  rank              Int?
  is_cross_division Boolean  @default(false)
  is_system         Boolean  @default(false)
  roles             Role[]
  created_at        DateTime @default(now())
  updated_at        DateTime @updatedAt

  @@index([rank])
  @@map("positions")
}
```

- `rank` tidak unik di DB. Reorder dan delete menulis ulang 1..n dalam satu transaksi.
- Posisi tidak punya `deleted_at`.
- Migrasi `prisma/migrations/20261016120000_rbac_org_structure/` membuat tabel `positions` baru dari baris lama. Rank non-system diisi 1..n menurut nama.

---

## 6. Error catalog

| HTTP | Code                   | Pesan                                                | Trigger                                                     |
| :--- | :--------------------- | :--------------------------------------------------- | :---------------------------------------------------------- |
| 422  | `VALIDATION_ERROR`     | `Validasi gagal`                                     | Body, query, atau param gagal Zod (termasuk `ids` ganda).   |
| 409  | `CONFLICT`             | `Nama posisi sudah digunakan`                        | POST/PATCH — nama sudah dipakai (case-insensitive).         |
| 409  | `CONFLICT`             | `Slug posisi sudah digunakan`                        | POST — Prisma `P2002` (race backstop).                      |
| 409  | `POSITION_ORDER_STALE` | `Daftar posisi sudah berubah. Muat ulang lalu coba lagi.` | PUT `/order` — `ids` tidak sama dengan set Posisi non-system. |
| 409  | `CONFLICT`             | `Posisi dipakai oleh {n} jabatan`                    | DELETE — Posisi dipakai Role.                               |
| 409  | `CONFLICT`             | `Posisi dipakai oleh jabatan`                        | DELETE — Prisma FK error (race backstop).                   |
| 404  | `NOT_FOUND`            | `Posisi tidak ditemukan`                             | PATCH/DELETE — ID tidak ada.                                |
| 403  | `FORBIDDEN`            | `Posisi system tidak dapat diubah`                   | PATCH Posisi `is_system`.                                   |
| 403  | `FORBIDDEN`            | `Posisi system tidak dapat dihapus`                  | DELETE Posisi `is_system`.                                  |
| 403  | `FORBIDDEN`            | `Permission required: system:position:manage`       | PATCH, PUT `/order`, DELETE tanpa key.                      |
| 403  | `FORBIDDEN`            | `One permission required: system:position:manage, system:role:manage` | POST tanpa kedua key.                     |
| 401  | `UNAUTHORIZED`         | —                                                    | Token tidak ada atau tidak valid.                           |

---

## 7. Testing

| File                                     | Suite                                                                                     |
| :--------------------------------------- | :---------------------------------------------------------------------------------------- |
| `src/test/rbac/position.service.test.ts` | `createPosition` (termasuk dua create paralel mendapat rank 1 dan 2), `listPositions`, `updatePosition`, `reorderPositions`, `deletePosition` |
| `src/test/rbac/position.route.test.ts`   | `Position routes — auth`, `Position routes — behaviour`                                   |

```bash
cd apps/api && bun test --serial src/test/rbac/position.service.test.ts src/test/rbac/position.route.test.ts
```

---

## 8. Postman testing

Postman collection: belum ada untuk HRIS. Buat saat dibutuhkan.

---

## 9. Activity log

| Operasi | Activity | Deskripsi                                                     |
| :------ | :------- | :------------------------------------------------------------ |
| Create  | `CREATE` | `Posisi "<name>" dibuat (rank <rank>)`                        |
| Update  | `UPDATE` | `Posisi "<name>" diperbarui (lintas divisi: ya \| tidak)`     |
| Reorder | `UPDATE` | `Urutan rank posisi diubah: <nama 1> > <nama 2> > …`          |
| Delete  | `DELETE` | `Posisi "<name>" dihapus`                                     |

---

## 10. Checklist saat menambah fitur ke Position

- [ ] Ubah schema di `packages/shared/src/rbac/position/position.schema.ts`.
- [ ] Tulis test sebelum implementasi (TDD).
- [ ] Ambil kunci `POSITION_ORDER` di setiap mutasi yang membaca atau menulis `rank` atau `name`.
- [ ] Jangan tambah `division_id` atau `permissions` ke Position. Data itu ada di Role.
- [ ] Update dokumen ini dan folder Postman.
- [ ] Jalankan `cd apps/api && bun run typecheck` dan test di §7.

---

## 11. Referensi silang

- Module index: [../README.md](../README.md)
- Role: [../role/README.md](../role/README.md)
- Konvensi: [CONVENTIONS.md](../../../CONVENTIONS.md)
- Error format: [ERROR_HANDLING.md](../../../ERROR_HANDLING.md)
- FE contract: [./frontend-integration.md](./frontend-integration.md)
