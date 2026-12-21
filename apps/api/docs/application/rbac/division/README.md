# RBAC / Division (Divisi)

**Base path**: `/api/app/rbac/divisions`
**Source**: `src/modules/application/rbac/division/`
**Shared schema**: `packages/shared/src/rbac/division/division.schema.ts`
**Tests**: `src/test/rbac/division.service.test.ts`, `src/test/rbac/division.route.test.ts`
**Prisma model**: `Division`

Modul ini mengelola pohon Divisi. Setiap Division boleh punya satu induk (`parent_id`) dan banyak sub-divisi. Role (Division × Position) bernaung di Division.

---

## 1. Scope & Fitur

| Fitur                | Endpoint                                       | Gate                     | Catatan                                                                                                   |
| :------------------- | :--------------------------------------------- | :----------------------- | :-------------------------------------------------------------------------------------------------------- |
| List Division        | `GET /api/app/rbac/divisions`                  | `READ_ANY`; `visibility=hidden\|all` needs `system:division:manage` | Flat Division list. Filters `parent_id`, `search`, `visibility` (default `active`); paged. `hidden` lists hidden Divisions for the restore list (#114). |
| Tree Division        | `GET /api/app/rbac/divisions/tree`             | `READ_ANY`               | Pohon Division aktif dengan Role dan `account_count`.                                                     |
| Detail Division      | `GET /api/app/rbac/divisions/:id`              | `READ_ANY`               | Division aktif saja. Division tersembunyi → 404.                                                          |
| Create Division      | `POST /api/app/rbac/divisions`                 | `system:division:manage` | Slug dibuat server dari `name`. Induk harus aktif. Nama unik di antara saudara.                           |
| Update Division      | `PATCH /api/app/rbac/divisions/:id`            | `system:division:manage` | Ubah `name` dan/atau `parent_id` (pindah induk). Slug tidak berubah.                                      |
| Change Visibility    | `PATCH /api/app/rbac/divisions/:id/visibility` | `system:division:manage` | `?action=hide` set `deleted_at`; `?action=show` hapus `deleted_at`.                                       |
| Hard Delete Division | `DELETE /api/app/rbac/divisions/:id/hard`      | `system:division:manage` | Hapus fisik. Ditolak jika ada sub-divisi atau Role.                                                       |

`READ_ANY` = salah satu dari `system:division:manage`, `system:position:manage`, `system:role:manage`, `system:account:assign`.

### Out of scope

- Role dan permission → [`../role/README.md`](../role/README.md).

---

## 2. Arsitektur & Flow

### Layer map

```text
┌────────────── division.route.ts ──────────────────────┐
│ READ_ANY / requirePerm("system:division:manage")      │
│ validate("param" | "query" | "json", Schema)          │
└──────────────────────┬────────────────────────────────┘
                       ▼
┌──────────── division.controller.ts ───────────────────┐
│ getValidated → DivisionService → logActivity          │
└──────────────────────┬────────────────────────────────┘
                       ▼
┌─────────── division.service.ts ───────────────────────┐
│ $transaction + takeLock(DIVISION_TREE)                │
│ hide: takeLock(DIVISION_TREE) → takeLock(RBAC_GRANT)  │
│ wouldCreateCycle / buildTree (src/lib/rbac/…)         │
└──────────────────────┬────────────────────────────────┘
                       ▼
              Prisma → PostgreSQL
```

### Mermaid: Pindah induk (PATCH /:id)

```mermaid
sequenceDiagram
    autonumber
    actor FE as Frontend
    participant R as division.route
    participant S as DivisionService
    participant DB as Prisma/PG

    FE->>R: PATCH /api/app/rbac/divisions/:id { parent_id }
    R->>R: requirePerm(system:division:manage) + validate
    R->>S: updateDivision(id, body)
    S->>DB: BEGIN; pg_advisory_xact_lock(DIVISION_TREE)
    S->>DB: findFirst Division aktif
    alt Division slug "system"
        S-->>FE: 409 "Divisi System tidak dapat dipindah"
    else induk baru tidak ada / tersembunyi
        S-->>FE: 404 "Divisi induk tidak ditemukan"
    else induk baru = diri sendiri atau keturunan
        S-->>FE: 409 code DIVISION_CYCLE
    else nama bentrok di induk baru
        S-->>FE: 409 "Nama divisi sudah digunakan di induk yang sama"
    else valid
        S->>DB: update { name, parent_id }; COMMIT
        S-->>FE: 200 ResponseDivisionDTO
    end
```

---

## 3. DTO / Schemas (end-to-end SSOT)

**Source**: `packages/shared/src/rbac/division/division.schema.ts`. File BE `division.schema.ts` hanya `export * from "@hris/shared/rbac/division/division.schema"`.

### 3.1 `RequestDivisionSchema` — POST / & PATCH /:id (partial)

```ts
const DivisionIdSchema = z.string({ message: "ID divisi harus berupa teks" }).guid("ID divisi tidak valid");

export const RequestDivisionSchema = z.object({
  name: RbacEntityNameSchema,
  parent_id: DivisionIdSchema.nullable().optional(),
});
export type RequestDivisionDTO = z.input<typeof RequestDivisionSchema>;
```

`RbacEntityNameSchema` (`packages/shared/src/rbac/name.schema.ts`):

```ts
export const RbacEntityNameSchema = z
  .string({ message: "Nama wajib diisi" })
  .trim()
  .min(1, "Nama wajib diisi")
  .max(100, "Nama maksimal 100 karakter")
  .refine((name) => /[a-z0-9]/i.test(name), {
    message: "Nama harus mengandung minimal satu huruf atau angka",
  });
```

| Field       | Type             | Required | Constraint                                    | Catatan                                                                                 |
| :---------- | :--------------- | :------- | :-------------------------------------------- | :-------------------------------------------------------------------------------------- |
| `name`      | `string`         | ✅       | trim, `1..100`, minimal satu huruf atau angka | Unik di antara saudara dengan induk yang sama (case-insensitive).                       |
| `parent_id` | `string \| null` | ❌       | GUID                                          | `null` atau tidak dikirim = Divisi puncak. Pada PATCH, tidak dikirim = induk tidak berubah. |

> `slug` bukan input. Service membuat slug dari `name` saat create. Jika slug sudah dipakai, service menambah `-2`, `-3`. Slug tidak berubah saat update.

### 3.2 `ResponseDivisionSchema`

```ts
export const ResponseDivisionSchema = z.object({
  id: z.string().guid(),
  name: z.string(),
  slug: z.string(),
  parent_id: z.string().guid().nullable(),
  created_at: zDate,
  updated_at: zDate,
  deleted_at: zDate.nullable(),
});
export type ResponseDivisionDTO = z.infer<typeof ResponseDivisionSchema>;
```

### 3.3 `ParamDivisionSchema` — `:id`

```ts
export const ParamDivisionSchema = z.object({
  id: z.string({ message: "ID wajib diisi" }).guid("ID divisi tidak valid"),
});
export type ParamDivisionDTO = z.infer<typeof ParamDivisionSchema>;
```

### 3.4 `QueryDivisionSchema` — GET /

```ts
export const QueryDivisionSchema = z.object({
  page: zQueryNumber.pipe(z.number().int().min(1)).default(1).optional(),
  take: zQueryNumber.pipe(z.number().int().min(1).max(500)).default(20).optional(),
  search: z.string({ message: "Pencarian harus berupa teks" }).max(100).optional(),
  parent_id: DivisionIdSchema.optional(),
  visibility: DivisionVisibilitySchema.default("active").optional(),
});
export type QueryDivisionDTO = z.infer<typeof QueryDivisionSchema>;
```

| Param       | Type     | Default | Constraint | Catatan                      |
| :---------- | :------- | :------ | :--------- | :--------------------------- |
| `page`      | `number` | `1`     | `≥ 1`      | —                            |
| `take`      | `number` | `20`    | `1..500`   | —                            |
| `search`    | `string` | —       | max 100    | `contains` insensitive pada `name`. |
| `parent_id` | `string` | —       | GUID       | Sub-divisi langsung dari induk ini. |
| `visibility` | `"active" \| "hidden" \| "all"` | `active` | enum | `active` = visible Divisions. `hidden` = hidden only (`deleted_at` set). `all` = both. `hidden` and `all` need `system:division:manage` or a system account; otherwise 403 `DIVISION_HIDDEN_FORBIDDEN` (#114). |

### 3.5 `ChangeVisibilityQuerySchema` — PATCH /:id/visibility

```ts
export const ChangeVisibilityQuerySchema = z.object({
  action: z.enum(["hide", "show"], { message: "Aksi tidak valid" }),
});
export type ChangeVisibilityQueryDTO = z.infer<typeof ChangeVisibilityQuerySchema>;
```

### 3.6 `ResponseDivisionListSchema` — GET /

```ts
export const ResponseDivisionListSchema = z.object({
  items: z.array(ResponseDivisionSchema),
  total: z.number().int().nonnegative(),
  page: z.number().int().positive(),
  take: z.number().int().positive(),
  query: QueryDivisionSchema.partial(),
});
export type ResponseDivisionListDTO = z.infer<typeof ResponseDivisionListSchema>;
```

### 3.7 `ResponseDivisionTreeNodeSchema` — GET /tree

```ts
export const ResponseDivisionTreeRoleSchema = z.object({
  id: z.string(),
  slug: z.string(),
  name: z.string(),
  position: z.object({
    id: z.string(),
    name: z.string(),
    slug: z.string(),
    rank: z.number().int().nullable(),
    is_system: z.boolean(),
    is_cross_division: z.boolean(),
  }),
  account_count: z.number().int().nonnegative(),
});
export type ResponseDivisionTreeRoleDTO = z.infer<typeof ResponseDivisionTreeRoleSchema>;

export type ResponseDivisionTreeNodeDTO = {
  id: string;
  name: string;
  slug: string;
  parent_id: string | null;
  roles: ResponseDivisionTreeRoleDTO[];
  children: ResponseDivisionTreeNodeDTO[];
};

export const ResponseDivisionTreeNodeSchema: z.ZodType<ResponseDivisionTreeNodeDTO> = z.lazy(() =>
  z.object({
    id: z.string(),
    name: z.string(),
    slug: z.string(),
    parent_id: z.string().nullable(),
    roles: z.array(ResponseDivisionTreeRoleSchema),
    children: z.array(ResponseDivisionTreeNodeSchema),
  }),
);
```

Aturan respons `GET /tree`:

- Respons adalah array root node (bare array), bukan objek paginasi.
- Hanya Division aktif (`deleted_at = null`). Sub-divisi dari Division tersembunyi juga tidak tampil.
- `roles` diurutkan: Role system (rank `null`) dulu, lalu menurut `rank`, lalu nama Position.
- `roles[].name` = `"<Divisi> · <Posisi>"`.
- `account_count` menghitung Account dengan semua status.
- Service membaca satu query per tabel, lalu menyusun pohon di memori (`buildTree`, `src/lib/rbac/division-tree.ts`).

### 3.8 Enum referensi

Tidak ada enum untuk Division.

---

## 4. Routing untuk integrasi Frontend

Semua endpoint di bawah `authenticate` (PASETO Bearer).

| #   | Method | Path              | Gate                     | Body / Query                          | Response (status)                            | Error utama               |
| :-- | :----- | :---------------- | :----------------------- | :------------------------------------ | :------------------------------------------- | :------------------------ |
| 1   | GET    | `/`               | `READ_ANY`               | `QueryDivisionDTO`                    | `ResponseDivisionListDTO` (**200**)          | 401 / 403 / 422           |
| 2   | GET    | `/tree`           | `READ_ANY`               | —                                     | `ResponseDivisionTreeNodeDTO[]` (**200**)    | 401 / 403                 |
| 3   | GET    | `/:id`            | `READ_ANY`               | `ParamDivisionDTO`                    | `ResponseDivisionDTO` (**200**)              | 401 / 403 / 404 / 422     |
| 4   | POST   | `/`               | `system:division:manage` | `RequestDivisionDTO`                  | `ResponseDivisionDTO` (**201**)              | 403 / 404 / 409 / 422     |
| 5   | PATCH  | `/:id`            | `system:division:manage` | `Partial<RequestDivisionDTO>`         | `ResponseDivisionDTO` (**200**)              | 403 / 404 / 409 / 422     |
| 6   | PATCH  | `/:id/visibility` | `system:division:manage` | `ChangeVisibilityQueryDTO` (query)    | `{ message }` (**200**)                      | 403 / 404 / 409 / 422     |
| 7   | DELETE | `/:id/hard`       | `system:division:manage` | —                                     | `{ message }` (**200**)                      | 403 / 404 / 409 / 422     |

Router mendaftarkan `/tree` sebelum `/:id`.

### 4.1 Konvensi response

```jsonc
// sukses
{ "status": "success", "data": <payload> }
// error
{ "success": false, "error": "<ErrorClass>", "message": "<pesan>", "code": "<CODE>", "requestId": "<id>" }
```

### 4.2 Header & auth

- `Authorization: Bearer <accessToken>`
- `Content-Type: application/json` untuk POST dan PATCH `/:id`.

### 4.3 Locks

Semua mutasi mengambil `DIVISION_TREE` (`7301001`) di awal transaksi. Hide juga mengambil `RBAC_GRANT` (`7301003`) setelah `DIVISION_TREE`, jadi hide berurutan dengan setiap assign Role. Service membaca pohon dan mengecek siklus setelah kunci didapat.

---

## 5. Database / Indexes

```prisma
model Division {
  id         String     @id @default(uuid())
  name       String     @db.VarChar(100)
  slug       String     @unique @db.VarChar(100)
  parent_id  String?
  parent     Division?  @relation("DivisionTree", fields: [parent_id], references: [id], onDelete: Restrict)
  children   Division[] @relation("DivisionTree")
  roles      Role[]
  created_at DateTime   @default(now())
  updated_at DateTime   @updatedAt
  deleted_at DateTime?

  @@index([parent_id])
  @@index([deleted_at])
  @@map("divisions")
}
```

Migrasi `prisma/migrations/20261016120000_rbac_org_structure/` menambah `parent_id` (null untuk semua Division lama).

---

## 6. Error catalog

| HTTP | Code               | Pesan                                                                 | Trigger                                                                                     |
| :--- | :----------------- | :-------------------------------------------------------------------- | :------------------------------------------------------------------------------------------ |
| 422  | `VALIDATION_ERROR` | `Validasi gagal`                                                      | Body, query, atau param gagal Zod.                                                          |
| 404  | `NOT_FOUND`        | `Divisi tidak ditemukan`                                              | ID tidak ada. GET `/:id` dan PATCH `/:id` juga untuk Division tersembunyi.                  |
| 404  | `NOT_FOUND`        | `Divisi induk tidak ditemukan`                                        | POST/PATCH — `parent_id` tidak ada atau tersembunyi.                                        |
| 409  | `DIVISION_CYCLE`   | `Divisi tidak dapat dipindah ke dirinya sendiri atau ke sub-divisinya` | PATCH — induk baru = Division itu sendiri atau keturunannya.                               |
| 409  | `CONFLICT`         | `Nama divisi sudah digunakan di induk yang sama`                      | POST/PATCH — nama bentrok dengan saudara (case-insensitive, saudara tersembunyi ikut dihitung). |
| 409  | `CONFLICT`         | `Slug divisi sudah digunakan`                                         | POST — Prisma `P2002` (race backstop).                                                      |
| 409  | `CONFLICT`         | `Divisi System tidak dapat dipindah`                                  | PATCH — `parent_id` berubah untuk Division slug `system`.                                   |
| 409  | `CONFLICT`         | `Divisi System tidak dapat disembunyikan`                             | Hide Division slug `system`.                                                                |
| 409  | `CONFLICT`         | `Divisi sudah disembunyikan`                                          | Hide saat `deleted_at` sudah ada.                                                           |
| 409  | `CONFLICT`         | `Divisi memiliki {n} sub-divisi aktif`                                | Hide — ada sub-divisi aktif.                                                                |
| 409  | `CONFLICT`         | `Divisi memiliki {n} akun`                                            | Hide — ada Account (semua status) di Role Division ini.                                     |
| 409  | `CONFLICT`         | `Divisi sudah terlihat`                                               | Show saat `deleted_at` sudah null.                                                          |
| 409  | `CONFLICT`         | `Tampilkan divisi induk terlebih dahulu`                              | Show — induk masih tersembunyi.                                                             |
| 409  | `CONFLICT`         | `Divisi System tidak dapat dihapus`                                   | Hard delete Division slug `system`.                                                         |
| 409  | `CONFLICT`         | `Hapus {n} sub-divisi dulu sebelum hapus divisi`                      | Hard delete — ada sub-divisi (termasuk yang tersembunyi).                                   |
| 409  | `CONFLICT`         | `Hapus {n} jabatan dulu sebelum hapus divisi`                         | Hard delete — ada Role di Division ini.                                                     |
| 403  | `FORBIDDEN`        | `Permission required: system:division:manage`                        | Mutasi tanpa key.                                                                           |
| 403  | `FORBIDDEN`        | `One permission required: system:division:manage, system:position:manage, system:role:manage, system:account:assign` | Baca tanpa key `READ_ANY`.          |
| 401  | `UNAUTHORIZED`     | —                                                                     | Token tidak ada atau tidak valid.                                                           |

---

## 7. Testing

| File                                     | Suite                                                                                                  |
| :--------------------------------------- | :----------------------------------------------------------------------------------------------------- |
| `src/test/rbac/division.service.test.ts` | `createDivision`, `listDivisions and getDivision`, `updateDivision`, `changeVisibilitiesDivision`, `hardDeleteDivision`, `getDivisionTree` |
| `src/test/rbac/division.route.test.ts`   | `Division routes — auth`, `Division routes — behaviour` (termasuk dua pemindahan paralel yang membentuk siklus: satu 200, satu 409) |
| `src/test/rbac/rbac-access.route.test.ts` | Pemegang `system:account:assign` saja: baca 200, setiap mutasi 403                                    |

```bash
cd apps/api && bun test --serial src/test/rbac/division.service.test.ts src/test/rbac/division.route.test.ts
```

Test memakai Postgres dan Redis test (`apps/api/.env.test`).

---

## 8. Postman testing

Postman collection: belum ada untuk HRIS. Buat saat dibutuhkan.

---

## 9. Activity log

| Operasi | Activity | Deskripsi                                                    |
| :------ | :------- | :----------------------------------------------------------- |
| Create  | `CREATE` | `Divisi "<name>" dibuat` (+ ` di bawah <parent_id>` jika ada induk) |
| Update  | `UPDATE` | `Divisi "<name>" diperbarui (induk: <parent_id \| puncak>)`  |
| Hide    | `DELETE` | `Divisi "<name>" disembunyikan`                              |
| Show    | `UPDATE` | `Divisi "<name>" ditampilkan kembali`                        |
| Delete  | `DELETE` | `Divisi "<name>" dihapus permanen`                           |

---

## 10. Checklist saat menambah fitur ke Division

- [ ] Ubah schema di `packages/shared/src/rbac/division/division.schema.ts`.
- [ ] Tulis test sebelum implementasi (TDD).
- [ ] Ambil kunci `DIVISION_TREE` di setiap mutasi struktur baru.
- [ ] Jangan tambah `slug` ke `RequestDivisionSchema`. Slug dibuat sekali oleh service.
- [ ] Update dokumen ini dan folder Postman.
- [ ] Jalankan `cd apps/api && bun run typecheck` dan test di §7.

---

## 11. Referensi silang

- Module index: [../README.md](../README.md)
- Role: [../role/README.md](../role/README.md)
- Konvensi: [CONVENTIONS.md](../../../CONVENTIONS.md)
- Error format: [ERROR_HANDLING.md](../../../ERROR_HANDLING.md)
- FE contract: [./frontend-integration.md](./frontend-integration.md)
