# Master / User (Thin Selector)

Modul read-only untuk memilih user di form aplikasi. **Status: Contract only, BE not yet implemented.**

## 0. Meta

| Key           | Value                                                                |
| ------------- | -------------------------------------------------------------------- |
| Base path     | `/api/app/master/users`                                              |
| Source        | `src/modules/application/master/user/` (planned)                     |
| Tests         | `src/test/master/user/` (planned)                                    |
| Prisma models | `Account`, `User`, `Role` (→ `Position`)                             |
| Middleware    | `authenticate` → `requireActive` → `requirePerm('master:user:read')` |

## 1. Scope & Fitur

| Fitur                          | Method | Endpoint                |
| ------------------------------ | ------ | ----------------------- |
| List & search users (selector) | GET    | `/api/app/master/users` |

**Out of scope:** Mutations (create/update/delete) diurus di modul `user`, self-service di modul `me`, hydration-by-id/status override tidak diperlukan (YAGNI).

## 2. Arsitektur & Flow

Layer map: `route` → `controller` → `service` → `prisma`

### List flow

```mermaid
sequenceDiagram
    participant FE as Frontend
    participant C as Controller
    participant S as Service
    participant DB as Prisma (Account ⋈ User ⋈ Role ⋈ Position)

    FE->>C: GET /api/app/master/users
    C->>S: list(query)
    S->>DB: find + count (thin select)
    DB-->>S: data
    S-->>C: { items, total, page, take }
    C-->>FE: 200 OK
```

## 3. DTO / Schema (SSOT)

Menggunakan nama `MasterUser` untuk menghindari collision dengan DTO dari modul `user` yang berat. Tidak ada `Request*`/`Param*` schema karena ini endpoint read-only untuk list tanpa `:id`. List berupa `Array<ResponseMasterUserDTO>` pada consumer.

```ts
import { z } from "zod";

// ─── Query ────────────────────────────────────────────────────────
export const QueryMasterUserSchema = z.object({
    search: z.string({ message: "Pencarian harus berupa teks" }).optional(), // ILIKE pada first_name, last_name, email
    page: z.coerce
        .number({ message: "Halaman harus berupa angka" })
        .int("Halaman harus berupa angka bulat")
        .min(1, "Halaman minimal 1")
        .default(1)
        .optional(),
    take: z.coerce
        .number({ message: "Jumlah data harus berupa angka" })
        .int("Jumlah data harus berupa angka bulat")
        .min(1, "Jumlah data minimal 1")
        .max(100, "Jumlah data maksimal 100")
        .default(20)
        .optional(),
});
export type QueryMasterUserDTO = z.input<typeof QueryMasterUserSchema>;

// ─── Response (thin) ──────────────────────────────────────────────
export const ResponseMasterUserSchema = z.object({
    id: z.string().guid(),
    email: z.string(),
    first_name: z.string(),
    last_name: z.string().nullable(),
});
export type ResponseMasterUserDTO = z.infer<typeof ResponseMasterUserSchema>;
```

### Field Table

| Field        | Type           | Source            | Notes                           |
| ------------ | -------------- | ----------------- | ------------------------------- |
| `id`         | uuid           | `Account.id`      | selector value                  |
| `email`      | string         | `Account.email`   | secondary label / disambiguator |
| `first_name` | string         | `User.first_name` | primary label                   |
| `last_name`  | string \| null | `User.last_name`  | `null` allowed                  |

## 4. Routing

| Method | Path | Request Body | Query                | Response                             | Middleware                                                           | Error         |
| ------ | ---- | ------------ | -------------------- | ------------------------------------ | -------------------------------------------------------------------- | ------------- |
| GET    | `/`  | —            | `QueryMasterUserDTO` | `{ items, total, page, take }` (200) | `authenticate` → `requireActive` → `requirePerm('master:user:read')` | 401, 403, 422 |

_Response wrapper:_ `{ status: "success", data: ... }`

## 5. Database / Index

**Tidak ada migration.** Endpoint ini menggunakan kolom dan index yang sudah ada.

Kolom yang digunakan dalam where/orderBy/join: `account.status`, `account.role_id`, `role.slug`, `role.position_id`, `position.is_system`, `user.first_name`, `user.last_name`, `account.email`.

Filter: list hanya memuat Account `ACTIVE` dengan profil `User`. List tidak memuat Account yang Role-nya punya Position system (`role.position.is_system`) atau slug `developer` (`role.slug`).

Index yang sudah menutupi: `Account [email, status]`, `[role_id]`; `User [first_name]`, `[first_name, last_name]`; `Role.slug @unique`, `Role [position_id]`.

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
  @@index([deleted_at])
}

model Role {
  id          String    @id @default(uuid())
  slug        String    @unique @db.VarChar(200)
  position_id String
  position    Position  @relation(fields: [position_id], references: [id])
  // ...
  @@index([position_id])
}

model Position {
  id        String  @id @default(uuid())
  slug      String  @unique @db.VarChar(100)
  is_system Boolean @default(false)
  // ...
}
```

## 6. Error Catalog

| HTTP | Code               | Trigger                             |
| ---- | ------------------ | ----------------------------------- |
| 401  | `UNAUTHORIZED`     | No/invalid token                    |
| 403  | `FORBIDDEN`        | Missing `master:user:read`          |
| 422  | `VALIDATION_ERROR` | Bad query param (e.g. `take > 100`) |

## 7. Testing

- **Service unit** (`src/test/master/user/service.test.ts`): filter ACTIVE/non-restricted, search name/email, paginate, total matches where.
- **Route integration** (`src/test/master/user/route.test.ts`): 200 happy path (thin shape), 401 no token, 403 missing perm, 422 invalid take.

Command jalankan: `rtk bun test src/test/master/user/`

## 8. Checklist menambah fitur

- [ ] Schema (Zod)
- [ ] TDD (tests ditulis sebelum code)
- [ ] Index DB (tidak ada migration baru)
- [ ] Dokumentasi & Postman
- [ ] `rtk tsc --noEmit`
- [ ] Run test

## 9. Referensi Silang

- `docs/CONVENTIONS.md`
- `docs/ERROR_HANDLING.md`
- `docs/AUTH.md`
- `docs/application/user/README.md`
- `docs/application/rbac/role/README.md`
- `frontend-integration.md`
