# Module: User Management

**Base path**: `/api/app/users`
**Source**: `src/modules/application/user/`
**Tests**: `src/test/user/`
**Prisma models**: `Account`, `User`, `Role`

Modul administrasi akun HRIS: pemegang permission `user:*` mengelola siklus akun — buat, ubah profil, ganti Role (Jabatan), kelola status, reset password, dan hapus. Dirancang terpisah dari self-service `/me` (user kelola data sendiri).

> **Auth guard**: Setiap endpoint memiliki permission-specific guard — `user:read`, `user:create`, `user:update`, `user:delete`. Middleware `requirePerm` menangani granular authorization per route (lihat §0).

---

## 0. Meta

| Key           | Value                                                             |
| ------------- | ----------------------------------------------------------------- |
| Base path     | `/api/app/users`                                                  |
| Source        | `src/modules/application/user/`                                   |
| Tests         | `src/test/user/`                                                  |
| Prisma models | `Account`, `User`, `Role` (→ `Division`, `Position`)              |
| Middleware    | `authenticate` → `requireActive` → `requirePerm(<key>)` per route |

### 0.1 Permission Guard (sejak 2026-07-15)

Sejak migrasi `requireSystem` → `requirePerm`, setiap endpoint user punya permission key sendiri:

| Endpoint                   | Permission key |
| -------------------------- | -------------- |
| `GET /` (list)             | `user:read`    |
| `GET /:id` (detail)        | `user:read`    |
| `GET /role-options`        | `user:read`    |
| `POST /` (create)          | `user:create`  |
| `PATCH /:id/profile`       | `user:update`  |
| `PATCH /:id/role`          | `user:update`  |
| `PATCH /:id/status`        | `user:update`  |
| `POST /:id/reset-password` | `user:update`  |
| `DELETE /:id/hard`         | `user:delete`  |

Permission keys berasal dari `packages/shared/src/rbac/permissions.ts` (`PERMISSIONS.user`). `requirePerm` menolak token tanpa izin dengan 403.

`GET /role-options` mengembalikan Role untuk selector User (`ResponseRoleOptionDTO[]`: `id`, `slug`, `name`, `is_system`). Role dari Division tersembunyi tidak ikut. Endpoint ini tidak mengekspos permission Role.

> **Endpoint lama dihapus**: `GET /api/app/users/position-options` dan `PATCH /api/app/users/:id/position` sudah tidak ada. Pakai `GET /role-options` dan `PATCH /:id/role`.

---

## 1. Scope & Fitur

| Fitur                                         | Method | Endpoint                            | Catatan                                                                                                                                                                   |
| --------------------------------------------- | ------ | ----------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| List & filter user                            | GET    | `/api/app/users`                    | Paginated, search name/email, filter `role_id`/`status`. **Exclude** akun aktor sendiri + semua akun dengan Role slug `developer`                                       |
| Detail user                                   | GET    | `/api/app/users/:id`                | Account + User + Role                                                                                                                                                     |
| Buat user baru                                | POST   | `/api/app/users`                    | Account + User dalam satu request. Field `role_id`; aturan delegasi dan `ROLE_DIVISION_HIDDEN` berlaku                                                                    |
| Update profil user                            | PATCH  | `/api/app/users/:id/profile`        | first_name, last_name                                                                                                                                                     |
| Ganti Role user                               | PATCH  | `/api/app/users/:id/role`           | Body `{ role_id }`. Aturan delegasi dan `ROLE_DIVISION_HIDDEN` berlaku. Revoke token otomatis                                                                             |
| Ubah status user (termasuk suspend/unsuspend) | PATCH  | `/api/app/users/:id/status`         | Body `{ status }`. `SUSPENDED` = suspend (+revoke semua token); `ACTIVE` = unsuspend. Tidak ada endpoint suspend/unsuspend terpisah.                                      |
| Reset password                                | POST   | `/api/app/users/:id/reset-password` | Body `{ password }`; server tidak generate/kembalikan password. FE web men-generate temp password client-side dan menampilkannya sekali (lihat frontend-integration §7.3) |
| Hard delete                                   | DELETE | `/api/app/users/:id/hard`           | Hanya jika status SUSPENDED (via `PATCH /:id/status`), cascade via Prisma. Guard atomik `deleteMany` (anti-TOCTOU)                                                        |

### Out of scope

- Edit email user — perlu verifikasi unik + email flow, belum diimplementasi.
- Upload foto profil user lain — operator mengelola foto melalui modul terpisah (iterasi mendatang).
- Self-service (ganti password sendiri, update profil sendiri) → [`me` module](../me/README.md).
- RBAC (kelola Division, Position, Role, assign lewat RBAC) → [`rbac` module](../rbac/README.md).
- **Bukan untuk form selector.** `GET /api/app/users` adalah list admin **berat** (`user:read`, payload penuh role+profile). Untuk memilih user di form mana pun, gunakan **thin master/user selector** (`GET /api/app/master/users`, perm `master:user:read`). Lihat [master/user](../master/user/README.md).

---

## 2. Arsitektur & Flow

### Layer map

```
user.route.ts
  authenticate → requireActive → requirePerm(key)
  validate("query" | "json", Schema)
  └─ user.controller.ts
        └─ user.service.ts
              └─ prisma (Account, User, Role, RefreshToken)
              └─ src/lib/rbac/role-assignment.ts (assertRoleAssignable)
              └─ src/lib/rbac/locks.ts (RBAC_GRANT)
              └─ src/lib/password.ts   (hashPassword)
              └─ src/lib/activity-logger.ts (logActivity)
```

### Privilege guard (dalam service)

Setiap mutasi pada akun yang ada (`PATCH`, reset password, hard delete):

1. Mutasi menolak target yang sama dengan aktor → 403.
2. Service membaca `target.role` dari DB. Jika target protected (Role slug `developer` atau Position `is_system`), service menolak dengan 403.

`POST /users` dan `PATCH /:id/role` juga memanggil `assertRoleAssignable(tx, { via: "user" })` (`src/lib/rbac/role-assignment.ts`) di dalam `$transaction`, setelah `takeLock(tx, RBAC_GRANT)`:

1. Role tujuan harus ada (404). Division Role tujuan tidak boleh tersembunyi (409 `ROLE_DIVISION_HIDDEN`).
2. `PATCH /:id/role` mengunci baris Account target (`SELECT … FOR UPDATE`).
3. Modul User menolak Role system atau Role `developer` untuk **semua** aktor (403). Assign Role system hanya lewat RBAC.
4. Aturan delegasi: untuk aktor non-system, semua permission Role tujuan harus ada di permission aktor saat ini di DB. Jika tidak, 403 dengan daftar key.
5. Permission dan `is_system` aktor dibaca dari DB, bukan dari token.

Aturan lengkap: [RBAC module — Assignment dan delegasi](../rbac/README.md#assignment-dan-delegasi).

### Mermaid: Create flow

```mermaid
sequenceDiagram
    autonumber
    actor FE as Frontend
    participant R as user.route
    participant C as UserController
    participant S as UserService
    participant DB as Prisma/PG

    FE->>R: POST /api/app/users (Bearer)
    R->>R: requirePerm(user:create)
    R->>R: validate(json, RequestUserSchema.omit({ status: true }))
    R->>C: createUserHandler(c)
    C->>S: UserService.create(data, actorId)
    S->>S: hashPassword(password)
    S->>DB: BEGIN TX; pg_advisory_xact_lock(RBAC_GRANT)
    S->>DB: assertRoleAssignable(role_id, via "user") — 404 / 409 / 403
    S->>DB: account.create(email, hash, ACTIVE, role_id, user: { first_name, last_name })
    DB-->>S: account + role + user | P2002
    alt sukses
        S-->>C: ResponseUserDTO
        C->>DB: logActivity(CREATE)
        C-->>FE: 201 { status:"success", data: ResponseUserDTO }
    else email duplikat (P2002)
        S-->>C: throw ConflictError("Email sudah digunakan")
        C-->>FE: 409
    end
```

### Mermaid: Reset password flow

```mermaid
sequenceDiagram
    autonumber
    actor FE as Frontend
    participant S as UserService
    participant DB as Prisma/PG

    FE->>S: POST /api/app/users/:id/reset-password { password } (Bearer)
    S->>DB: account.findFirst(id) + role
    S->>DB: if role.position.is_system || role.slug === developer → 403
    S->>S: Bun.password.hash(password) — password disuplai admin, bukan digenerate server
    S->>DB: account.update(password = hash)
    S->>DB: refreshToken.updateMany(revoked_at = now)
    S-->>FE: 200 { data: { success: true } }
```

---

## 3. DTO / Schemas (SSOT)

**Source**: `packages/shared/src/user/user.schema.ts` (single source di `@hris/shared`; BE `src/modules/application/user/user.schema.ts` hanya re-export, FE import langsung)

> **Iron Law**: Schema file hanya ekspor base schema. Route layer terapkan `.omit()` / `.pick()` / `.partial()`. Tidak ada `RequestCreate...` / `RequestUpdate...` / `RequestChange...` di schema file.

### 3.1 `RequestUserSchema` — Base Request (semua field yang mungkin)

```ts
export const RequestUserSchema = z.object({
  email: z
    .string({ message: "Email harus berupa teks" })
    .email("Format email tidak valid")
    .max(100, "Email maksimal 100 karakter")
    .transform((v) => v.toLowerCase()),
  password: z
    .string({ message: "Password harus berupa teks" })
    .min(8, "Password minimal 8 karakter")
    .max(128, "Password maksimal 128 karakter")
    .regex(/[A-Z]/, "Password harus memiliki setidaknya satu huruf besar")
    .regex(/[a-z]/, "Password harus memiliki setidaknya satu huruf kecil")
    .regex(/[0-9]/, "Password harus memiliki setidaknya satu angka")
    .regex(
      /[^A-Za-z0-9]/,
      "Password harus memiliki setidaknya satu karakter spesial",
    ),
  role_id: z
    .string({ message: "Jabatan wajib dipilih" })
    .guid("ID jabatan tidak valid"),
  first_name: z
    .string({ message: "Nama depan harus berupa teks" })
    .trim()
    .min(1, "Nama depan tidak boleh kosong")
    .max(100, "Nama depan maksimal 100 karakter"),
  last_name: z
    .string({ message: "Nama belakang harus berupa teks" })
    .trim()
    .max(100, "Nama belakang maksimal 100 karakter")
    .transform((value) => value === "" ? null : value)
    .nullable()
    .optional(),
  status: z.enum(STATUS, {
    message: "Status tidak valid",
  }),
});
export type RequestUserDTO = z.input<typeof RequestUserSchema>;
```

| Field         | Type             | Required | Constraint                                         | Dipakai oleh            |
| ------------- | ---------------- | -------- | -------------------------------------------------- | ----------------------- |
| `email`       | `string`         | ✅       | email format, max 100, lowercase                   | create                  |
| `password`    | `string`         | ✅       | min 8, max 128, huruf besar, kecil, angka, spesial | create, reset-password  |
| `role_id`     | `string`         | ✅       | UUID                                               | create, change role     |
| `first_name`  | `string`         | ✅       | min 1, max 100                                     | create, update profile  |
| `last_name`   | `string \| null` | ❌       | max 100; `null` = hapus                            | create, update profile  |
| `status`      | `enum`           | ✅       | ACTIVE/PENDING/SUSPENDED                           | change status           |

**Consumer-side usage (di `user.route.ts` — bukan di schema file)**:

```ts
// Create — semua kecuali status
validate("json", RequestUserSchema.omit({ status: true }));
// Update profile — first_name/last_name partial + min 1 field
validate(
    "json",
    RequestUserSchema.pick({ first_name: true, last_name: true })
        .partial()
        .refine(
            (d) =>
                Object.keys(d).some(
                    (k) => d[k as keyof typeof d] !== undefined,
                ),
            { message: "Minimal satu field harus diisi" },
        ),
);
// Change role
validate("json", RequestUserSchema.pick({ role_id: true }));
// Change status
validate("json", RequestUserSchema.pick({ status: true }));
// Reset password — reuses the same password validation rule as create (sejak 2026-07-09)
validate("json", RequestResetPasswordSchema); // = RequestUserSchema.pick({ password: true })
```

### 3.2 `ResponseUserSchema`

```ts
export const ResponseUserSchema = z.object({
  id: z.string({ message: "ID harus berupa teks" }).guid(),
  email: z.string({ message: "Email harus berupa teks" }),
  status: z.enum(STATUS, {
    message: "Status tidak valid",
  }),
  is_restricted: z.boolean({ message: "is_restricted harus berupa boolean" }),
  role: z.object({
    id: z.string().guid(),
    slug: z.string(),
    name: z.string(),
    is_system: z.boolean(),
  }),
  profile: z.object({
    first_name: z.string(),
    last_name: z.string().nullable(),
    photo: z.string().nullable(),
    phone: z.string().nullable(),
    whatsapp: z.string().nullable(),
  }),
  created_at: zDate,
  updated_at: zDate,
});
export type ResponseUserDTO = z.infer<typeof ResponseUserSchema>;
```

### 3.3 `QueryUserSchema`

```ts
export const QueryUserSchema = z.object({
  search: z.string({ message: "Pencarian harus berupa teks" }).optional(),
  role_id: z
    .string({ message: "Jabatan wajib dipilih" })
    .guid("ID jabatan tidak valid")
    .optional(),
  status: z
    .enum(STATUS, { message: "Status tidak valid" })
    .optional(),
  page: zQueryNumber
    .pipe(z.number().int().min(1))
    .default(1)
    .optional(),
  take: zQueryNumber
    .pipe(z.number().int().min(1).max(500))
    .default(20)
    .optional(),
});
export type QueryUserDTO = z.infer<typeof QueryUserSchema>;
```

| Param         | Type     | Default | Constraint               | Catatan                                       |
| ------------- | -------- | ------- | ------------------------ | --------------------------------------------- |
| `search`      | `string` | —       | —                        | ILIKE pada `first_name`, `last_name`, `email` |
| `role_id`     | `string` | —       | UUID                     | Filter eksak                                  |
| `status`      | `enum`   | —       | ACTIVE/PENDING/SUSPENDED |                                               |
| `page`        | `number` | `1`     | min 1                    |                                               |
| `take`        | `number` | `20`    | 1–500                    |                                               |

### 3.4 `ParamUserSchema`

```ts
export const ParamUserSchema = z.object({
    id: z.string({ message: "ID harus berupa teks" }).guid("ID tidak valid"),
});
export type ParamUserDTO = z.input<typeof ParamUserSchema>;
```

### 3.5 Enum referensi

```prisma
enum STATUS {
  PENDING
  ACTIVE
  SUSPENDED
}
```

---

## 4. Routing

Semua endpoint di-guard: `authenticate` → `requireActive` → `requirePerm(key)`.

| #   | Method | Path                                | Body/Query                                                 | Body type | Response                      | Error utama   |
| --- | ------ | ----------------------------------- | ---------------------------------------------------------- | --------- | ----------------------------- | ------------- |
| 1   | GET    | `/api/app/users`                    | `QueryUserDTO`                                             | —         | paginated list (**200**)      | 422           |
| 1a  | GET    | `/api/app/users/role-options`       | —                                                          | —         | `ResponseRoleOptionDTO[]` (**200**) | 403     |
| 2   | GET    | `/api/app/users/:id`                | —                                                          | —         | user detail (**200**)         | 404           |
| 3   | POST   | `/api/app/users`                    | `Omit<RequestUserDTO, 'status'>`                           | JSON      | user detail (**201**)         | 403, 404, 409, 422 |
| 4   | PATCH  | `/api/app/users/:id/profile`        | `Partial<Pick<RequestUserDTO, 'first_name'\|'last_name'>>` | JSON      | updated profile (**200**)     | 403, 404, 422 |
| 5   | PATCH  | `/api/app/users/:id/role`           | `Pick<RequestUserDTO, 'role_id'>`                          | JSON      | updated user (**200**)        | 403, 404, 409, 422 |
| 6   | PATCH  | `/api/app/users/:id/status`         | `Pick<RequestUserDTO, 'status'>`                           | JSON      | updated status (**200**)      | 403, 404, 422 |
| 7   | POST   | `/api/app/users/:id/reset-password` | `RequestResetPasswordDTO` (`{ password }`)                 | JSON      | `{ success: true }` (**200**) | 403, 404, 422 |
| 8   | DELETE | `/api/app/users/:id/hard`           | —                                                          | —         | permanent delete (**200**)    | 403, 404, 409 |

> Suspend/unsuspend memakai endpoint #6 (`PATCH /:id/status`) — body `{ "status": "SUSPENDED" }` (revoke semua token) / `{ "status": "ACTIVE" }`. Endpoint `/suspend` & `/unsuspend` terpisah sudah dihapus.

### Konvensi response

```jsonc
// sukses
{ "status": "success", "data": <payload> }

// error
{ "status": "error", "message": "<pesan>", "code": "<CODE>" }
```

---

## 5. Database / Indexes

Modul tidak punya migration sendiri. Migrasi RBAC `prisma/migrations/20261016120000_rbac_org_structure/` mengganti nama `accounts.position_id` menjadi `role_id`.

```prisma
model Account {
  id          String   @id @default(uuid())
  email       String   @unique @db.VarChar(100)
  password    String   @db.Text
  status      STATUS   @default(PENDING)
  role_id     String
  role        Role     @relation(fields: [role_id], references: [id])
  user        User?
  // ...
  @@index([role_id])
  @@index([email, status])
}

model User {
  id         String    @id @default(uuid())
  account_id String    @unique
  first_name String    @db.VarChar(100)
  last_name  String?   @db.VarChar(100)
  // ...
  @@index([first_name])
  @@index([first_name, last_name])
}

model Role {
  id          String    @id @default(uuid())
  slug        String    @unique @db.VarChar(200)
  division_id String
  position_id String    // Position.is_system menandai Role system
  permissions String[]
  // ...
  @@unique([division_id, position_id])
}
```

**Query list** menggunakan `ILIKE` pada `user.first_name`, `user.last_name`, `account.email` — index `[first_name]`, `[first_name, last_name]` sudah cukup untuk name search. Email search memanfaatkan `[email, status]`.

---

## 6. Error Catalog

| HTTP | Code               | Pesan                                                              | Trigger                                      |
| ---- | ------------------ | ------------------------------------------------------------------ | -------------------------------------------- |
| 403  | `FORBIDDEN`        | `"Permission required: user:read"` dll                             | Token tidak punya permission key yang sesuai |
| 403  | `FORBIDDEN`        | `"Tidak dapat mengelola akun sendiri"`                             | Target = aktor                               |
| 403  | `FORBIDDEN`        | `"Tidak dapat mengelola user dengan jabatan Developer atau System"` | Target memegang Role `developer` atau Role system |
| 403  | `FORBIDDEN`        | `"Jabatan Developer atau System hanya dapat ditetapkan melalui RBAC"` | `POST /` atau `PATCH /:id/role` dengan Role system / `developer` (semua aktor) |
| 403  | `FORBIDDEN`        | `"Jabatan tujuan memuat hak akses di luar akses Anda: <keys>"`     | Aturan delegasi (`POST /`, `PATCH /:id/role`) |
| 403  | `FORBIDDEN`        | `"Akun Anda tidak aktif"`                                          | Account aktor tidak `ACTIVE` di DB (`POST /`, `PATCH /:id/role`) |
| 404  | `NOT_FOUND`        | `"User tidak ditemukan"`                                           | Account tidak ada                            |
| 404  | `NOT_FOUND`        | `"Jabatan tidak ditemukan"`                                        | `role_id` tidak ada                          |
| 409  | `ROLE_DIVISION_HIDDEN` | `"Divisi jabatan ini disembunyikan"`                           | `POST /` atau `PATCH /:id/role` — Division Role tujuan tersembunyi |
| 409  | `CONFLICT`         | `"User harus di-suspend terlebih dahulu"`                          | hardDelete target tidak SUSPENDED            |
| 409  | `CONFLICT`         | `"Email sudah digunakan"`                                          | Prisma P2002 pada `account.email`            |
| 422  | `VALIDATION_ERROR` | `"Validation failed"`                                              | Zod parse fail — `details` array             |

---

## 7. Testing

Lokasi: `src/test/user/`

### 7.1 Service test (`user.service.test.ts`)

| Suite            | Test cases                                                                                                                                                                     |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `list`           | paginated default, search by name, filter by `role_id`, filter by status, **exclude akun aktor**, **exclude Role slug `developer`**, pagination shape                          |
| `listRoleOptions` | Role dari Division tersembunyi tidak ikut                                                                                                                                     |
| `getById`        | found (semua status), not found                                                                                                                                                |
| `create`         | sukses (Account+User tx), email duplikat → 409, Role tidak ada → 404, Role system → 403, delegasi → 403, Division tersembunyi → 409                                           |
| `update`         | sukses, target Developer → 403, target not found → 404                                                                                                                         |
| `changeRole`     | sukses + token revoke, target Developer → 403, Role tujuan tidak ada → 404, delegasi → 403, Division tersembunyi → 409                                                        |
| `changeStatus`   | sukses SUSPENDED + token revoke, ACTIVE tanpa revoke, target Developer → 403                                                                                                   |
| `resetPassword`  | sukses (admin/FE-supplied password, hashed) + token revoke, target Developer → 403                                                                                             |
| `hardDelete`     | purge SUSPENDED + cascade, non-SUSPENDED → 409, target protected → 403, unknown → 404. Delete via `deleteMany` guard `status: "SUSPENDED"` (anti-TOCTOU vs unsuspend konkuren) |

### 7.2 Route test (`user.route.test.ts`)

| Suite                           | Test cases                                                          |
| ------------------------------- | ------------------------------------------------------------------- |
| `GET /api/app/users`            | 401 tanpa token, 403 tanpa `user:read`, 200 list                    |
| `GET /api/app/users/role-options` | 401, 403, 200 tanpa Role dari Division tersembunyi                |
| `POST /api/app/users`           | 401/403 tanpa `user:create`; 201; 422 untuk field lama `position_id`; 403 delegasi; 403 Role system (juga untuk aktor system); 409 Division tersembunyi |
| `PATCH /api/app/users/:id/role` | 401/403 tanpa `user:update`; 200; 403 delegasi, Role system, akun sendiri; 409 Division tersembunyi |
| `PATCH /:id/status (suspend)`   | 200 suspend user ACTIVE, 403 tanpa `user:update`, 401 tanpa token   |
| `PATCH /:id/status (unsuspend)` | 200 unsuspend user SUSPENDED, 200 idempoten (ACTIVE→ACTIVE)         |
| `DELETE /:id/hard`              | 200 delete user SUSPENDED, 409 user ACTIVE, 403 tanpa `user:delete` |

### 7.3 Menjalankan test

```bash
cd apps/api && bun test --serial src/test/user/user.service.test.ts src/test/user/user.route.test.ts src/test/lib/role-assignment.test.ts
```

---

## 8. Activity Log

| Operasi                                  | LogActivity | Deskripsi                                          |
| ---------------------------------------- | ----------- | -------------------------------------------------- |
| Create user                              | `CREATE`    | `User created: <email> (<role.name>)`              |
| Update profil                            | `UPDATE`    | `User profile updated: <email>`                    |
| Ganti Role                               | `UPDATE`    | `User role changed: <id> → <role.name>`            |
| Ubah status (termasuk suspend/unsuspend) | `UPDATE`    | `User status changed: <id> → <STATUS>`             |
| Reset password                           | `UPDATE`    | `User password reset: <id>`                        |
| Hard delete                              | `CLEAN`     | `User hard-deleted: <id>`                          |

---

## 9. Checklist saat menambah fitur

- [ ] Tambah field di schema Zod yang relevan.
- [ ] Tulis test **sebelum** implementasi (TDD).
- [ ] Update endpoint table §4 + Postman.
- [ ] Update doc ini (DTO §3, error catalog §6).
- [ ] `rtk tsc --noEmit` clean.
- [ ] `rtk bun test src/test/user/` semua pass.

---

## 10. Referensi

- Konvensi global: [`docs/CONVENTIONS.md`](../../CONVENTIONS.md)
- Error format: [`docs/ERROR_HANDLING.md`](../../ERROR_HANDLING.md)
- Auth (PASETO Bearer + refresh): [`docs/auth/README.md`](../../auth/README.md)
- Self-service: [`docs/application/me/README.md`](../me/README.md)
- RBAC (Division, Position, Role): [`docs/application/rbac/README.md`](../rbac/README.md)
- FE contract: [`frontend-integration.md`](frontend-integration.md)
