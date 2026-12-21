# Me — Self-Service Profil

**Base Path:** `/api/app/me`
**Source:** `src/modules/application/me/`
**Tests:** `src/test/me/`
**Prisma Models:** `User`, `Address`, `UserSignature`, `Account`, `RefreshToken`

Modul self-service: user yang terautentikasi mengelola **datanya sendiri** — profil dasar (nama, telepon, foto), ganti password, address (CRUD + set default), dan tanda tangan digital (satu aktif + riwayat non-destruktif). Identitas selalu dari PASETO token (`account.id`) — tidak ada parameter user lain, sehingga user hanya bisa menyentuh data miliknya sendiri.

Lihat [`frontend-integration.md`](frontend-integration.md) untuk FE contract lengkap.

---

## 0. Meta

| Key           | Value                                                                |
| ------------- | -------------------------------------------------------------------- |
| Base path     | `/api/app/me`                                                        |
| Source        | `src/modules/application/me/` (+ `address/`, `signature/` sub-folder) |
| Tests         | `src/test/me/`                                                       |
| Prisma models | `User`, `Address`, `UserSignature`, `Account`, `RefreshToken`        |
| Middleware    | `authenticate` + `requireActive` (keduanya di `app.routes.ts` level) |

---

## 1. Scope & Fitur

| Fitur               | Method | Endpoint                            |
| ------------------- | ------ | ----------------------------------- |
| Baca profil         | GET    | `/api/app/me`                       |
| Update profil       | PATCH  | `/api/app/me`                       |
| Upload foto profil  | POST   | `/api/app/me/photo`                 |
| Hapus foto profil   | DELETE | `/api/app/me/photo`                 |
| Ganti password      | PATCH  | `/api/app/me/password`              |
| List address        | GET    | `/api/app/me/addresses`             |
| Tambah address      | POST   | `/api/app/me/addresses`             |
| Update address      | PATCH  | `/api/app/me/addresses/:id`         |
| Hapus address       | DELETE | `/api/app/me/addresses/:id`         |
| Set address default | PATCH  | `/api/app/me/addresses/:id/default` |
| Baca tanda tangan aktif | GET | `/api/app/me/signature`           |
| Upload/ganti tanda tangan | POST | `/api/app/me/signature`         |
| Nonaktifkan tanda tangan | DELETE | `/api/app/me/signature`        |

**Out of scope:**

- Ganti email — perlu verifikasi, unik → modul terpisah (iterasi mendatang).
- Email verification & password reset — flow publik, bukan self-service authed.
- Manajemen akun orang lain (admin) → `application/users` (TBD).
- Device/session management UI → data ada di `refresh_tokens`, belum dibuat UI.
- 2FA / MFA — belum diimplementasi.

---

## 2. Arsitektur & Flow

```
me.route.ts           ← requireActive diwarisi dari app.routes.ts
  └─ me.controller.ts
        └─ me.service.ts
              └─ prisma  (Account, User, RefreshToken)
              └─ src/lib/s3.ts      (putObject, deleteObject, presignUrl, generateKey)
              └─ src/lib/image.ts   (toWebp)
              └─ src/lib/password.ts (hashPassword, verifyPassword)
  └─ address.route.ts
        └─ address.controller.ts
              └─ address.service.ts
                    └─ prisma  (User → Address)
  └─ signature.route.ts   ← bodyLimit 3 MB pada POST
        └─ signature.controller.ts
              └─ signature.service.ts
                    └─ prisma  (User → UserSignature)
                    └─ src/lib/s3.ts, src/lib/image.ts (toWebp 800px / q90)
```

### Tanda tangan — riwayat non-destruktif

- Maksimal **satu** baris aktif per user (`deactivated_at IS NULL`), dijamin partial unique index `user_signatures_one_active_per_user`.
- Upload: validasi MIME (`File.type`) → ukuran ≤ 2 MB → **magic bytes** (PNG/JPEG/WebP; Bun menurunkan `File.type` dari ekstensi nama file, jadi isi file harus dicek terpisah) → `toWebp` → `putObject("signatures/{accountId}/{uuid}.webp")` → `$transaction` (`updateMany` nonaktifkan yang lama + `create` baru).
- Object S3 dihapus **hanya** bila transaksi gagal. Setelah commit, object lama tetap disimpan (riwayat/audit) — DELETE hanya menonaktifkan baris, tidak menghapus object.
- Upload paralel yang kalah balapan → P2002 → 409 `SIGNATURE_UPLOAD_CONFLICT`.
- Hard-delete user → baris `user_signatures` ikut terhapus (FK `ON DELETE CASCADE`); object S3 tidak disentuh.

### Upload foto — flow detail

```mermaid
sequenceDiagram
    participant FE as Frontend
    participant MW as authenticate + requireActive
    participant C as MeController
    participant S as MeService
    participant S3 as S3 (private bucket)
    participant DB as Postgres

    FE->>MW: POST /api/app/me/photo (multipart)
    MW->>MW: verify PASETO + check account.status=ACTIVE
    MW->>C: next()
    C->>C: validate mime (jpeg/png/webp) + size ≤5MB
    C->>S: uploadPhoto(accountId, buffer)
    S->>S: toWebp(buffer, {maxSize:512, quality:80})
    S->>S3: deleteObject(oldKey) [best-effort, non-blocking]
    S->>S: key = generateKey("accounts", accountId, "webp")
    S->>S3: putObject(key, webpBuffer, "image/webp")
    S->>DB: user.update({ photo: key })
    S-->>C: presignUrl(key)
    C-->>FE: 200 { status:"success", data: { photo: presignedUrl } }
```

### Address set-default — single-default guarantee

```mermaid
sequenceDiagram
    participant FE as Frontend
    participant C as AddressController
    participant S as AddressService
    participant DB as Postgres

    FE->>C: PATCH /api/app/me/addresses/:id/default
    C->>S: setDefault(accountId, addressId)
    S->>DB: address.findFirst({ id, user_id }) → ownership check
    alt tidak ditemukan / bukan milik sendiri
        S-->>C: throw NotFoundError("Address not found")
    end
    S->>DB: $transaction([
    DB->>DB:   address.updateMany({ user_id, is_default:true } → false)
    DB->>DB:   address.update({ id } → { is_default:true })
    DB-->>S: ])
    S-->>C: AddressDTO
    C-->>FE: 200 { status:"success", data: {...} }
```

---

## 3. DTO / Schema (SSOT)

> Source of truth: `src/modules/application/me/me.schema.ts`, `src/modules/application/me/address/address.schema.ts`, dan `@hris/shared/me/signature/signature.schema` (di-re-export oleh `signature/signature.schema.ts`)

### 3.1 `RequestMeProfileSchema` — PATCH /api/app/me

```ts
export const RequestMeProfileSchema = z.object({
    first_name: z.string().min(1).max(100).optional(),
    last_name: z.string().min(1).max(100).nullable().optional(),
    phone: z.string().min(1).max(20).nullable().optional(),
    whatsapp: z.string().min(1).max(20).nullable().optional(),
});
export type RequestMeProfileDTO = z.input<typeof RequestMeProfileSchema>;
```

| Field        | Type             | Required | Constraint      | Catatan                                                    |
| ------------ | ---------------- | -------- | --------------- | ---------------------------------------------------------- |
| `first_name` | `string`         | ❌       | min(1) max(100) | absent = tidak diubah; `null` tidak boleh (NOT NULL di DB) |
| `last_name`  | `string \| null` | ❌       | min(1) max(100) | `null` = clear                                             |
| `phone`      | `string \| null` | ❌       | min(1) max(20)  | `null` = clear; max(20) sesuai `User.phone VarChar(20)`    |
| `whatsapp`   | `string \| null` | ❌       | min(1) max(20)  | `null` = clear                                             |

Konvensi PATCH: **absent = tidak diubah**, `null` = clear eksplisit. Lihat [`docs/CONVENTIONS.md`](../../CONVENTIONS.md).

### 3.2 `RequestMePasswordSchema` — PATCH /api/app/me/password

```ts
export const RequestMePasswordSchema = z.object({
    current_password: z.string().min(1).max(128),
    new_password: z.string().min(8).max(128),
});
export type RequestMePasswordDTO = z.input<typeof RequestMePasswordSchema>;
```

| Field              | Required | Constraint      | Catatan                 |
| ------------------ | -------- | --------------- | ----------------------- |
| `current_password` | ✅       | min(1) max(128) | salah → 401 (bukan 422) |
| `new_password`     | ✅       | min(8) max(128) |                         |

### 3.3 `RequestAddressSchema` — POST /api/app/me/addresses

```ts
export const RequestAddressSchema = z.object({
    label: z.string().min(1).max(100),
    street: z.string().min(1).max(255),
    city: z.string().min(1).max(100),
    province: z.string().min(1).max(100),
    postal_code: z.string().min(1).max(10).nullable().optional(),
    is_default: z.boolean().default(false),
});
export type RequestAddressDTO = z.input<typeof RequestAddressSchema>;
```

| Field         | Required | Constraint      | Catatan                                                         |
| ------------- | -------- | --------------- | --------------------------------------------------------------- |
| `label`       | ✅       | min(1) max(100) | e.g. "Rumah", "Kantor" — NOT NULL di DB                         |
| `street`      | ✅       | min(1) max(255) |                                                                 |
| `city`        | ✅       | min(1) max(100) |                                                                 |
| `province`    | ✅       | min(1) max(100) | NOT NULL di DB                                                  |
| `postal_code` | ❌       | min(1) max(10)  | nullable; absent atau `null` = tidak ada kode pos               |
| `is_default`  | ❌       | boolean         | default: `false`; `true` → unset `is_default` address lain (tx) |

### 3.4 `RequestUpdateAddressSchema` — PATCH /api/app/me/addresses/:id

Catatan: Update address cukup me-reuse `RequestAddressSchema.partial()` di layer routes, tidak ada eksport schema/DTO terpisah.

Semua field optional (partial). `label`/`province` jika dikirim tetap min(1) — tidak boleh string kosong.

### 3.5 `RequestAddressParamSchema` — path param `:id`

```ts
export const RequestAddressParamSchema = z.object({ id: z.string().guid() });
```

Non-uuid → 422.

### 3.6 Response Shapes (contract BE→FE)

```ts
// AddressData — reused di list & item
export const AddressSchema = z.object({
    id: z.string().guid(),
    label: z.string(),
    street: z.string(),
    city: z.string(),
    province: z.string(),
    postal_code: z.string().nullable(),
    is_default: z.boolean(),
    created_at: z.string(), // ISO 8601 UTC
    updated_at: z.string(), // ISO 8601 UTC
});
export type AddressDTO = z.infer<typeof AddressSchema>;

// GET /api/app/me → 200
// PATCH /api/app/me → 200
export const ResponseMeProfileSchema = z.object({
    account: z.object({
        id: z.string().guid(),
        email: z.string().email(),
        status: z.enum(["PENDING", "ACTIVE", "SUSPENDED"]),
        role: z.object({
            slug: z.string(),
            name: z.string(), // "<Divisi> · <Posisi>"
            division: z.object({ name: z.string(), slug: z.string() }),
            position: z.object({ name: z.string(), slug: z.string() }),
        }),
        created_at: z.string(),
    }),
    profile: z.object({
        first_name: z.string(),
        last_name: z.string().nullable(),
        photo: z.string().nullable(), // presigned GET URL (TTL = S3_PRESIGNED_TTL_SEC) | null
        phone: z.string().nullable(),
        whatsapp: z.string().nullable(),
    }),
});
export type ResponseMeProfileDTO = z.infer<typeof ResponseMeProfileSchema>;

// POST /api/app/me/photo → 200
export const ResponsePhotoSchema = z.object({ photo: z.string() });
export type ResponsePhotoDTO = z.infer<typeof ResponsePhotoSchema>;

// DELETE /api/app/me/photo → 200
// PATCH /api/app/me/password → 200
// DELETE /api/app/me/addresses/:id → 200
export const ResponseOkSchema = z.object({ ok: z.literal(true) });
export type ResponseOkDTO = z.infer<typeof ResponseOkSchema>;

// GET /api/app/me/addresses → 200
export const ResponseAddressListSchema = z.array(AddressSchema);
export type ResponseAddressListDTO = z.infer<typeof ResponseAddressListSchema>;

// POST /api/app/me/addresses → 201
// PATCH /api/app/me/addresses/:id → 200
// PATCH /api/app/me/addresses/:id/default → 200
export const ResponseAddressItemSchema = AddressSchema;
export type ResponseAddressItemDTO = z.infer<typeof ResponseAddressItemSchema>;

// @hris/shared/me/signature/signature.schema
// GET /api/app/me/signature → 200 (data: ResponseSignatureDTO | null)
// POST /api/app/me/signature → 201 (data: ResponseSignatureDTO)
export const ResponseSignatureSchema = z.object({
    id: z.string().guid(),
    url: z.string().min(1), // presigned GET URL (TTL = S3_PRESIGNED_TTL_SEC); file_key tidak pernah dikirim
    created_at: zDate,
});
export type ResponseSignatureDTO = z.infer<typeof ResponseSignatureSchema>;
// DELETE /api/app/me/signature → 200 { ok: true }
```

---

## 4. Routing

Semua endpoint protected: `authenticate` + `requireActive` (keduanya di-mount di `app.routes.ts`).

| #   | Method | Path                                | Body / Param                   | Status | Error utama             |
| --- | ------ | ----------------------------------- | ------------------------------ | ------ | ----------------------- |
| 1   | GET    | `/api/app/me`                       | —                              | 200    | 401, 403                |
| 2   | PATCH  | `/api/app/me`                       | `Partial<RequestMeProfileDTO>` | 200    | 401, 403, 422           |
| 3   | POST   | `/api/app/me/photo`                 | multipart `file`               | 200    | 400, 401, 403, 413, 502 |
| 4   | DELETE | `/api/app/me/photo`                 | —                              | 200    | 401, 403, 502           |
| 5   | PATCH  | `/api/app/me/password`              | `RequestMePasswordDTO`         | 200    | 401, 403, 422           |
| 6   | GET    | `/api/app/me/addresses`             | —                              | 200    | 401, 403                |
| 7   | POST   | `/api/app/me/addresses`             | `RequestAddressDTO`            | 201    | 401, 403, 422           |
| 8   | PATCH  | `/api/app/me/addresses/:id`         | `Partial<RequestAddressDTO>`   | 200    | 401, 403, 404, 422      |
| 9   | DELETE | `/api/app/me/addresses/:id`         | —                              | 200    | 401, 403, 404           |
| 10  | PATCH  | `/api/app/me/addresses/:id/default` | —                              | 200    | 401, 403, 404           |
| 11  | GET    | `/api/app/me/signature`             | —                              | 200    | 401, 403                |
| 12  | POST   | `/api/app/me/signature`             | multipart `file`               | 201    | 401, 403, 409, 413, 422, 500, 502 |
| 13  | DELETE | `/api/app/me/signature`             | —                              | 200    | 401, 403, 404           |

Konvensi response shape (`{ status: "success", data: T }`) → [`docs/CONVENTIONS.md`](../../CONVENTIONS.md).

---

## 5. Database / Index

```prisma
model User {
  id         String    @id @default(uuid())
  account_id String    @unique
  first_name String    @db.VarChar(100)
  last_name  String?   @db.VarChar(100)
  photo      String?                        // key S3 (bukan URL) — e.g. "accounts/{id}/{uuid}.webp"
  phone      String?   @db.VarChar(20)
  whatsapp   String?   @db.VarChar(20)
  created_at DateTime  @default(now())
  updated_at DateTime  @updatedAt
  deleted_at DateTime?
  addresses  Address[]
  account    Account   @relation(fields: [account_id], references: [id], onDelete: Cascade)

  @@index([first_name])
  @@index([deleted_at])
  @@map("users")
}

model Address {
  id          String   @id @default(uuid())
  user_id     String
  label       String   @db.VarChar(100)
  street      String   @db.VarChar(255)
  city        String   @db.VarChar(100)
  province    String   @db.VarChar(100)
  postal_code String?  @db.VarChar(10)
  is_default  Boolean  @default(false)
  created_at  DateTime @default(now())
  updated_at  DateTime @updatedAt
  user        User     @relation(fields: [user_id], references: [id], onDelete: Cascade)

  @@index([user_id])
  @@index([user_id, is_default])  // dipakai oleh updateMany({ where: { user_id, is_default: true } })
  @@map("addresses")
}

model UserSignature {
  id             String    @id @default(uuid())
  user_id        String
  file_key       String    @db.VarChar(255)   // key S3 — e.g. "signatures/{accountId}/{uuid}.webp"
  created_at     DateTime  @default(now())
  deactivated_at DateTime?                    // NULL = aktif
  user           User      @relation(fields: [user_id], references: [id], onDelete: Cascade)

  @@index([user_id, created_at])
  @@unique([user_id], where: raw("deactivated_at IS NULL"), map: "user_signatures_one_active_per_user")
  @@map("user_signatures")
}
```

**Index coverage:**

| Query                                                               | Where clause              | Index                               |
| ------------------------------------------------------------------- | ------------------------- | ----------------------------------- |
| `user.findUnique({ account_id })`                                   | `User.account_id`         | `@unique` ✅                        |
| `address.findMany({ user_id })`                                     | `Address.user_id`         | `@@index([user_id])` ✅             |
| `address.findFirst({ id, user_id })` (ownership)                    | PK + `user_id`            | `@id` ✅                            |
| `address.updateMany({ user_id, is_default: true })` (unset default) | `user_id` + `is_default`  | `@@index([user_id, is_default])` ✅ |
| `account.findUnique({ id })` (requireActive)                        | PK                        | `@id` ✅                            |
| `refreshToken.updateMany({ account_id, revoked_at: null })`         | `RefreshToken.account_id` | `@@index([account_id])` ✅          |
| `userSignature.findFirst/updateMany({ user_id, deactivated_at: null })` | `user_id` + aktif | partial unique `user_signatures_one_active_per_user` ✅ |

---

## 6. Error Catalog

| HTTP | Code                  | Message                             | Trigger                                                           |
| ---- | --------------------- | ----------------------------------- | ----------------------------------------------------------------- |
| 400  | `VALIDATION_ERROR`    | `"Unsupported image type"`          | Foto bukan `image/jpeg`, `image/png`, atau `image/webp`           |
| 401  | `UNAUTHORIZED`        | `"Bearer token required"`           | Missing `Authorization` header                                    |
| 401  | `UNAUTHORIZED`        | `"Invalid or expired access token"` | Token invalid / expired                                           |
| 401  | `UNAUTHORIZED`        | `"Account not found"`               | Subject token tidak ada di DB (akun terhapus) → FE wajib re-login |
| 401  | `UNAUTHORIZED`        | `"Current password is incorrect"`   | `current_password` salah                                          |
| 403  | `FORBIDDEN`           | `"Account is not active"`           | `account.status !== "ACTIVE"`                                     |
| 404  | `NOT_FOUND`           | `"Address not found"`               | `:id` tidak ada atau bukan milik user ini                         |
| 404  | `NOT_FOUND`           | `"Tanda tangan tidak ditemukan"`    | DELETE signature saat tidak ada tanda tangan aktif                |
| 409  | `SIGNATURE_UPLOAD_CONFLICT` | `"Upload tanda tangan lain sedang diproses, coba lagi"` | Upload signature paralel kalah balapan (P2002) |
| 413  | `IMAGE_TOO_LARGE`     | `"Ukuran tanda tangan maksimal 2 MB"` | File signature > 2 MB                                          |
| 413  | `PAYLOAD_TOO_LARGE`   | `"Ukuran multipart tanda tangan melebihi batas"` | Body multipart signature > 3 MB (`bodyLimit`)      |
| 422  | `VALIDATION_ERROR`    | `"File tanda tangan wajib diisi"`   | Field `file` signature kosong / bukan file                        |
| 422  | `VALIDATION_ERROR`    | `"Format tanda tangan harus PNG, JPEG, atau WebP"` | MIME di luar allowlist **atau** magic bytes bukan PNG/JPEG/WebP |
| 413  | `PAYLOAD_TOO_LARGE`   | `"Image too large"`                 | File > 5MB                                                        |
| 422  | `VALIDATION_ERROR`    | `"Validation failed"` + `details`   | Body gagal Zod parse                                              |
| 500  | `IMAGE_PROCESS_ERROR` | `"Image processing failed"`         | sharp gagal memproses buffer                                      |
| 502  | `S3_UPLOAD_ERROR`     | `"Failed to upload file"`           | S3 `putObject` gagal                                              |
| 502  | `S3_DELETE_ERROR`     | `"Failed to delete file"`           | S3 `deleteObject` gagal (non-404)                                 |

Lihat [`docs/ERROR_HANDLING.md`](../../ERROR_HANDLING.md) untuk error shape & konvensi FE.

---

## 7. Testing

```
src/test/me/
├── me.service.test.ts        # unit service (real DB, S3 mock)
├── me.route.test.ts          # integration route
├── address/
│   ├── address.service.test.ts
│   └── address.route.test.ts
└── signature/
    ├── signature.service.test.ts   # riwayat, rollback transaksi nyata, race 409, magic bytes
    └── signature.route.test.ts     # 401, 201/200/404, 413 ×2, 422 ×4, isolasi akun
```

Regresi terkait: `src/test/user/user.service.test.ts` (`hardDelete` cascade `user_signatures`, S3 tidak disentuh) dan `src/test/lib/image.test.ts` (alpha PNG tetap transparan).

```bash
cd api && bun test src/test/me
```

**Mock strategy:** `putObject`, `deleteObject`, `presignUrl` (dari `src/lib/s3.ts`) dan `toWebp` (dari `src/lib/image.ts`) di-mock via `mock.module` sebelum import — DB tetap real (pola kodebase).

**Test fixtures:** `TEST_SUPERADMIN_ID` dan `TEST_STAFF_ID` di-seed di `src/test/setup.ts` dengan row `User` aktif — digunakan route test yang melewati `requireActive`.

**Coverage minimum:**

| Area              | Case                                                                                               |
| ----------------- | -------------------------------------------------------------------------------------------------- |
| `getProfile`      | Shape lengkap (account + profile + role + division + position); presigned URL muncul saat `photo` key ada |
| `updateProfile`   | Absent field skip; `null` clear field; `first_name: null` → 422                                    |
| Photo upload      | `toWebp` dipanggil; key format `accounts/{id}/{uuid}.webp`; foto lama dihapus                      |
| Photo delete      | `deleteObject` dipanggil; `user.photo` → `null`                                                    |
| Change password   | Happy path: semua refresh token ter-revoke; `current_password` salah → 401                         |
| Address create    | 201; `is_default: true` unset address lain dalam tx                                                |
| Address list      | Hanya milik sendiri                                                                                |
| Address ownership | Update/delete milik orang lain → 404                                                               |
| Set-default       | Tepat satu address `is_default: true` setelah operasi                                              |
| Param `:id`       | Non-uuid → 422                                                                                     |
| Auth gate         | Tanpa Bearer → 401; account SUSPENDED → 403                                                        |
| Contract          | Response lolos `Response*Schema.safeParse()`                                                       |
| Signature         | Upload menonaktifkan yang lama (riwayat); DELETE → 404 bila tidak aktif; isi bukan gambar → 422    |

---

## 8. Checklist Tambah Fitur

- [ ] Update `me.schema.ts` / `address.schema.ts`
- [ ] Tulis test lebih dulu (TDD) — lihat coverage minimum di atas
- [ ] Perbarui service + controller
- [ ] Tambah/update Prisma index + buat migration jika perlu
- [ ] Update README.md section 3/4/5/6 yang berubah
- [ ] Update `frontend-integration.md` (schema BE + FE mirror + service + hooks)
- [ ] `rtk tsc --noEmit` — 0 error
- [ ] `bun test src/test/me` — semua pass
- [ ] Postman collection: belum ada untuk HRIS. Buat saat dibutuhkan.

---

## 9. Referensi Silang

- [`docs/CONVENTIONS.md`](../../CONVENTIONS.md) — response shape, casing, PATCH convention (`null` vs absent)
- [`docs/ERROR_HANDLING.md`](../../ERROR_HANDLING.md) — error shape & katalog global
- [`docs/auth/README.md`](../../auth/README.md) — PASETO flow, 401/refresh cycle, `requireActive` rationale
- [`docs/lib/storage/README.md`](../../lib/storage/README.md) — S3 lib API (`putObject`, `deleteObject`, `presignUrl`, `generateKey`)
- [`docs/application/rbac/README.md`](../rbac/README.md) — RBAC (Division, Position, Role) — sumber `account.role` di response profil
- **Spec:** [`docs/superpowers/specs/2026-06-17-me-self-service-design.md`](../../superpowers/specs/2026-06-17-me-self-service-design.md)
- **Plan:** [`docs/superpowers/plans/2026-06-17-me-self-service.md`](../../superpowers/plans/2026-06-17-me-self-service.md)
- **Spec (signature):** `docs/superpowers/specs/2026-10-13-user-signatures-design.md` (root repo)
- **Plan (signature):** `docs/superpowers/plans/2026-10-13-user-signatures.md` (root repo)
