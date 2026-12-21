# Module: Auth (PASETO v3.local + Refresh Token Rotation)

**Base path**: `/api/auth` (di-mount di `app.ts` via `app.route("/api/auth", authRoute)`; auth & infra di luar namespace core feature `/api/app/[module]`)
**Source**: `api/src/modules/auth/` (di luar `modules/application/` — infra module)
**Tests**: `api/src/test/auth/*.test.ts`, `api/src/lib/{password,paseto}.test.ts`
**Prisma models**: `Account`, `User`, `Division`, `Position`, `Role`, `Address`, `RefreshToken`, `SuspiciousActivity`

> **⚠️ BREAKING MIGRATION:** Account terhubung ke Role (Jabatan) lewat `accounts.role_id`. Role = Division × Position dan menyimpan `permissions String[]`. Position hanya master posisi (rank, flag lintas divisi). Lihat [`docs/application/rbac/README.md`](../application/rbac/README.md) untuk full design.
**Library**: [`paseto`](https://www.npmjs.com/package/paseto) (panva) v3.local

Modul otentikasi stateless berbasis **PASETO v3.local** dengan refresh-token rotation + reuse detection. Mendukung dua transport klien sekaligus: browser SPA (httpOnly cookie + Authorization header) dan mobile native (Authorization header only). Tidak ada session di Redis — verifikasi access token cuma decrypt + cek `exp` (zero DB hit di hot path).

> **Catatan khusus**:
>
> - **Stateless hot path**. `GET /api/auth/me` dan endpoint terproteksi lainnya tidak menyentuh DB untuk verify bearer — cuma `paseto.V3.decrypt`. Refresh token & logout-lah yang butuh DB.
> - **v3.local, bukan v4.local**. Library `paseto` (panva) belum implementasi v4.local. v3.local memakai AES-256-CTR + HMAC-SHA384 (NIST-approved), karakteristik publik identik: opaque, simetris, server-only verify.
> - **Refresh token wajib di-track**. Stateless tidak berarti tanpa state — refresh token MUST punya row di `refresh_tokens` untuk: revocation (logout/ganti password), rotation, reuse detection (deteksi pencurian token).
> - **CSRF middleware sengaja dibuang**. Access token dikirim via `Authorization: Bearer` (browser tidak auto-attach header → no CSRF risk). Untuk refresh-cookie di SPA, defense memakai `SameSite=Strict` + `Origin` allowlist (`middleware/origin.ts`), bukan synchronizer token.

---

## 1. Scope & Fitur

> **⚠️ REGISTER DIHAPUS (2026-07-15):** `POST /api/auth/register` sudah tidak ada — app internal, endpoint publik pembuat akun ditutup. Akun dibuat oleh admin via [Management User](../application/user/README.md) (`POST /api/app/users`, gated `requireSystem`). Request ke `/register` → framework 404. Referensi register yang tersisa di dokumen ini bersifat historis.

| Fitur                        | Endpoint                | Catatan                                                  |
| :--------------------------- | :---------------------- | :------------------------------------------------------- |
| Login (issue token pair)     | `POST /api/auth/login`      | Issue access + refresh + httpOnly cookie. Wrong creds → 401. |
| Rotate refresh token         | `POST /api/auth/refresh`    | Origin-guarded di production. Reuse detection aktif.     |
| Logout (revoke family)       | `POST /api/auth/logout`     | Idempotent. Revoke semua token aktif dalam family.       |
| Get current user             | `GET /api/auth/me`          | Bearer token wajib. Stateless verify.                    |

### Out of scope (tidak dihandle di sini)

- **RBAC / role-based authorization** — Dihandle di modul `rbac` (`Division`, `Position`, `Role`). Token embed `perms: string[]` dari `role.permissions`; enforcement via `requirePerm()` middleware. Lihat [`docs/application/rbac/README.md`](../application/rbac/README.md).
- **Email verification & password reset** — belum diimplementasikan.
- **OAuth / social login** — modul terpisah saat dibutuhkan.
- **Account lockout / brute-force protection** — login attempts dibatasi dengan key email+IP yang di-hash dan limiter per-IP; limiter global dan `/refresh` memakai namespace Redis terpisah.
- **Multi-factor (TOTP/SMS)** — belum diimplementasikan.
- **Device management UI** ("show me my logged-in devices") — data sudah ada di `refresh_tokens` (`user_agent`, `ip`, `family_id`), endpoint listing belum dibuat.

---

## 2. Arsitektur & Flow

### Layer map

```text
┌───────────────── auth.route.ts ──────────────────────┐
│ Hono router + validate("json", <Schema>)             │
│   /login · /refresh · /logout · /me                  │
│   middleware: originGuard (refresh), authMiddleware  │
└──────────────────────┬───────────────────────────────┘
                       ▼
┌─────────────── auth.controller.ts ───────────────────┐
│ - Parse body via getValidated<T>()                   │
│ - Get device meta (UA + IP via getConnInfo)          │
│ - Issue/clear httpOnly cookie (SameSite=Strict)      │
│ - Call authService.{login,refresh,logout,me}         │
└──────────────────────┬───────────────────────────────┘
                       ▼
┌──────────────── auth.service.ts ─────────────────────┐
│ - Bun.password (argon2id) hash/verify                │
│ - paseto.V3.encrypt/decrypt (access + refresh)       │
│ - prisma.refreshToken: create/findUnique/update      │
│ - Reuse detection → revoke entire family             │
└──────────────────────┬───────────────────────────────┘
                       ▼
              Prisma → PostgreSQL
              (Redis hanya untuk rate limit & BullMQ)
```

### Mermaid: Login flow

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant FE as Frontend
    participant R as /api/auth/login
    participant S as authService
    participant DB as Prisma/PG

    U->>FE: submit email+password
    FE->>R: POST /api/auth/login {email,password}
    R->>R: validate(loginSchema)
    R->>S: login(input, device)
    S->>DB: findUnique Account by email
    DB-->>S: account | null
    alt account missing OR inactive OR password wrong
        S-->>R: throw UnauthorizedError
        R-->>FE: 401 "Invalid credentials"
    else valid
        S->>S: Bun.password.verify(hash, plain)
        S->>S: newJti(), newFamilyId()
        S->>DB: refreshToken.create({jti, family_id, account_id, expires_at, ua, ip})
        S->>S: V3.encrypt access (sub, role, perms, type=access)
        S->>S: V3.encrypt refresh (sub, jti, fid, type=refresh)
        S-->>R: {user, accessToken, refreshToken, ttls}
        R->>R: setCookie REFRESH-TOKEN (HttpOnly; SameSite=Strict; Path=/api/auth)
        R-->>FE: 200 {data:{user, tokens, ttls}}
    end
```

### Mermaid: Refresh flow + reuse detection

```mermaid
sequenceDiagram
    autonumber
    actor C as Client
    participant R as /api/auth/refresh
    participant O as originGuard
    participant S as authService
    participant DB as Prisma/PG

    C->>R: POST /api/auth/refresh (body.refreshToken OR cookie)
    R->>O: check Origin (production only)
    O-->>R: ok | 403
    R->>S: refresh(refreshToken, device)
    S->>S: V3.decrypt → claims{sub,jti,fid,type}
    S->>DB: findUnique RefreshToken by jti
    DB-->>S: record | null
    alt record null
        S-->>R: throw "Refresh token not recognized"
    else record.revoked_at OR replaced_by_id set
        Note over S,DB: REUSE DETECTED (token theft)
        S->>DB: updateMany refreshToken WHERE family_id=X AND revoked_at IS NULL<br/>SET revoked_at=now()
        S-->>R: throw "Refresh token reuse detected" (401)
    else record.expires_at <= now
        S-->>R: throw "Refresh token expired" (401)
    else valid
        S->>S: newJti()
        S->>DB: refreshToken.create({jti:new, family_id:same, account_id, ...})
        S->>DB: refreshToken.update WHERE id=old SET revoked_at=now, replaced_by_id=new
        S->>S: V3.encrypt new access + new refresh
        S-->>R: {accessToken, refreshToken, ttls}
        R-->>C: 200 + Set-Cookie (new refresh)
    end
```

### Mermaid: Logout flow

```mermaid
sequenceDiagram
    autonumber
    actor C as Client
    participant R as /api/auth/logout
    participant S as authService
    participant DB as Prisma/PG

    C->>R: POST /api/auth/logout (cookie or body.refreshToken)
    R->>S: logout(refreshToken)
    alt token undefined OR garbage
        S-->>R: return (no-op)
    else valid
        S->>S: V3.decrypt → claims.fid
        S->>DB: updateMany refreshToken WHERE family_id=fid AND revoked_at IS NULL<br/>SET revoked_at=now()
    end
    S-->>R: void
    R->>R: deleteCookie REFRESH-TOKEN
    R-->>C: 200 {data:{ok:true}}
```

---

## 3. DTO / Schemas (end-to-end SSOT)

**Source**: `api/src/modules/auth/auth.schema.ts`. Semua DTO ditarik dari Zod schema yang sama (Single Source of Truth). **FE wajib mirror schema ini 1:1** — lihat `./frontend-integration.md`.

### 3.1 ~~`RequestRegisterSchema`~~ — DIHAPUS (2026-07-15)

`RequestRegisterSchema` + `RequestRegisterDTO` sudah dihapus dari `@hris/shared/auth/auth.schema` bersama endpoint-nya. Pembuatan akun memakai `RequestUserSchema` di [Management User](../application/user/README.md#3-dto--schemas-ssot).

### 3.2 `RequestLoginSchema` — POST /api/auth/login

**Zod chain**:

```ts
export const RequestLoginSchema = z.object({
    email: z.string().email().max(100),
    password: z.string().min(1).max(128),
});

export type RequestLoginDTO = z.infer<typeof RequestLoginSchema>;
```

**Field detail**:

| Field      | Type     | Required | Default | Constraint               | Catatan                                                |
| :--------- | :------- | :------- | :------ | :----------------------- | :----------------------------------------------------- |
| `email`    | `string` | ✅       | —       | `email()`, `max(100)`    | —                                                      |
| `password` | `string` | ✅       | —       | `min(1)`, `max(128)`     | `min(1)` di login (bukan 8) supaya wrong-creds tidak leak constraint via 422. |

### 3.3 `RequestRefreshSchema` — POST /api/auth/refresh

**Zod chain**:

```ts
export const RequestRefreshSchema = z.object({
    refreshToken: z.string().min(1).optional(),
});

export type RequestRefreshDTO = z.infer<typeof RequestRefreshSchema>;
```

**Field detail**:

| Field          | Type     | Required | Default | Constraint  | Catatan                                                                     |
| :------------- | :------- | :------- | :------ | :---------- | :-------------------------------------------------------------------------- |
| `refreshToken` | `string` | ❌       | —       | `min(1)`    | Optional di body — server fallback ke cookie `REFRESH-TOKEN`. Wajib salah satu (body ATAU cookie); kalau dua-duanya kosong → 401 "Refresh token required". |

### 3.4 Response shapes (TS)

Semua response sukses dibungkus `ApiResponse.sendSuccess` (`api/src/lib/api.response.ts`):

```ts
type ApiSuccessResponse<T> = {
    query?: unknown;
    status: "success";
    data: T;
};
```

Error pakai `errorHandler` (`api/src/middleware/error.handler.ts`):

```ts
type ApiErrorResponse = {
    success: false;
    error: string;        // err.name (mis. "UnauthorizedError", "ValidationError")
    message: string;
    details?: unknown;    // hanya untuk ZodError
    requestId: string;
};
```

Payload data per endpoint:

```ts
// POST /api/auth/login → 200  (+Set-Cookie REFRESH-TOKEN)
type LoginResponseData = {
    user: {
        id: string;
        email: string;
        status: "PENDING" | "ACTIVE" | "SUSPENDED";
        role: string;                // Role.slug
        position: { name: string; slug: string }; // master Position dari Role
        division: { name: string; slug: string }; // Division dari Role
        permissions: string[];       // Role.permissions (String[])
        is_system: boolean;          // Role.position.is_system
        profile: { first_name: string; last_name: string | null; photo: string | null };
    };
    accessToken: string;             // "v3.local.<base64url>"
    refreshToken: string;            // "v3.local.<base64url>"
    accessTokenExpiresIn: number;    // detik
    refreshTokenExpiresIn: number;   // detik
};

// POST /api/auth/refresh → 200
type RefreshResponseData = {
    accessToken: string;
    refreshToken: string;
    accessTokenExpiresIn: number;
    refreshTokenExpiresIn: number;
};

// POST /api/auth/logout → 200
type LogoutResponseData = { ok: true };

// GET /api/auth/me → 200
type MeResponseData = {
    account: {
        id: string;
        email: string;
        status: "PENDING" | "ACTIVE" | "SUSPENDED";
        role: string;                // Role.slug
        position: { name: string; slug: string }; // master Position dari Role
        division: { name: string; slug: string }; // Division dari Role
        permissions: string[];       // Role.permissions (String[])
        is_system: boolean;          // Role.position.is_system
        profile: { first_name: string; last_name: string | null; photo: string | null };
        created_at: string;
    };
};
```

### 3.5 PASETO claims (internal — tidak terlihat klien)

```ts
type AccessClaims  = { sub: string; role: string; perms: string[]; type: "access" };
type RefreshClaims = { sub: string; jti: string; fid: string; type: "refresh" };
```

`sub` = `Account.id`. `role` = `Role.slug`. `perms` = `Role.permissions` snapshot saat login (token = cache; no DB query di hot path). `jti` = ID unik refresh row. `fid` = `family_id` (mengikat satu chain rotation). Klien tidak perlu (dan tidak bisa) baca claims — token opaque karena v3.local di-encrypt.

---

## 4. Routing untuk integrasi Frontend

### 4.1 Endpoint table

| #  | Method | Path             | Body / Query                                | Response (status)             | Error utama                                                            |
| :- | :----- | :--------------- | :------------------------------------------ | :---------------------------- | :--------------------------------------------------------------------- |
| 1  | POST   | `/api/auth/login`    | `RequestLoginDTO`                           | `200` `{user, tokens, ttls}` + `Set-Cookie REFRESH-TOKEN` | `422` Zod, `401` "Invalid credentials" |
| 2  | POST   | `/api/auth/refresh`  | `RequestRefreshDTO` body **atau** cookie `REFRESH-TOKEN` | `200` `{tokens, ttls}` + `Set-Cookie` | `422` Zod, `401` reuse/unknown/expired/invalid, `403` Origin (prod)    |
| 3  | POST   | `/api/auth/logout`   | `{refreshToken?}` body **atau** cookie      | `200` `{ok:true}` + `Clear-Cookie` | — (idempotent: invalid/missing token tetap 200)                       |
| 4  | GET    | `/api/auth/me`       | (none)                                      | `200` `{user}`                | `401` "Bearer token required" / "Invalid or expired access token" / "Invalid credentials"      |

> `POST /api/auth/register` dihapus 2026-07-15 — request → framework 404.

### 4.2 Header & auth contract

**Klien kirim:**
- `Content-Type: application/json` untuk semua endpoint dengan body.
- `Authorization: Bearer <accessToken>` untuk `/api/auth/me` (dan endpoint protected lainnya yang nanti dipasangi `authMiddleware`).
- `Origin: https://<allowed-origin>` untuk `/api/auth/refresh` di production (allowlist di `CORS_ORIGINS`).
- `Cookie: REFRESH-TOKEN=<token>` opsional di `/api/auth/refresh` dan `/api/auth/logout` (browser auto-attach kalau pakai `withCredentials`/`credentials: "include"`).

**Server set:**
- `Set-Cookie: REFRESH-TOKEN=<token>; HttpOnly; SameSite=Strict; Path=/api/auth; Max-Age=<ttl>` di response login & refresh (production juga `Secure` + `Domain` kalau `COOKIE_DOMAIN` di-set).
- Logout mengirim clear-cookie dengan atribut path/domain yang sama agar cookie production benar-benar terhapus.
- Cookie hanya dikirim ke path `/api/auth/*`, bukan ke seluruh app — minimalkan attack surface.

**CORS:**
- `allowMethods` & `allowHeaders` ada di `corsConfig` (`api/src/config/env.ts`). Default sudah include `Content-Type`, `Authorization`.
- `credentials: true` aktif → klien browser **wajib** pakai `credentials: "include"` / `withCredentials: true` saat call endpoint yang butuh cookie.

### 4.3 Konvensi response

Body response **selalu** punya bentuk `{status: "success", data: ...}` (success) atau `{success: false, error, message, requestId}` (error). FE wajib:

1. Cek HTTP status code dulu (201/200 vs 4xx/5xx).
2. Parse JSON; ambil `data` (success) atau `message` (error).
3. Tampilkan `error.message` ke user; log `requestId` untuk korelasi server.

### 4.4 TanStack Query snippet

Detail wiring (queryKey, mutationKey, invalidation, hook split) ada di **[`./frontend-integration.md`](./frontend-integration.md)**. Tabel di atas ini sumber kebenaran tunggal untuk path + status code; jangan duplikasi.

---

## 5. Database / Indexes

Skema DB menggunakan **pemisahan credentials vs profile**: model `Account` menyimpan email/password/status/role, sedangkan model `User` menyimpan profil (nama, foto, telepon, dll). **RBAC sepenuhnya tabel-based** (configurable) — bukan enum. Seed RBAC membuat Division `system`, Position system (`superadmin`, `developer`) dengan Role system-nya, dan Position level (`c-level`, `manager`, `kepala-unit`, `staff`).

### 5.1 Model `Account`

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

- `email` unique constraint → P2002 saat duplicate register → service map ke `ConflictError(409)`.
- `password` bertipe Text (argon2id hash bisa >255 char tergantung parameter).
- `status` enum `STATUS` (`PENDING`, `ACTIVE`, `SUSPENDED`). Account dibuat oleh management user dan hanya account `ACTIVE` yang dapat login.

### 5.2 Model `User` (profile)

```prisma
model User {
  id         String    @id @default(uuid())
  account_id String    @unique
  first_name String    @db.VarChar(100)
  last_name  String?   @db.VarChar(100)
  photo      String?
  phone      String?
  whatsapp   String?
  created_at DateTime  @default(now())
  updated_at DateTime  @updatedAt
  deleted_at DateTime?
  addresses  Address[]
  account    Account   @relation(fields: [account_id], references: [id], onDelete: Cascade)

  @@index([first_name])
  @@index([first_name, last_name])
  @@index([deleted_at])
  @@index([first_name, deleted_at])
  @@map("users")
}
```

- `account_id` @unique → relasi 1:1 dengan `Account`.
- `first_name` wajib; `last_name` nullable.
- `onDelete: Cascade` dari `Account` → delete account otomatis drop profil.

### 5.3 Model `Division`, `Position` & `Role` (RBAC)

> Desain lengkap dan migrasi ada di [`docs/application/rbac/README.md`](../application/rbac/README.md).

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

  @@index([name])
  @@index([rank])
  @@map("positions")
}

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

- Role (Jabatan) = pasangan unik Division × Position. Permission disimpan di `Role.permissions`.
- Position adalah master posisi lintas Division: `rank` dan `is_cross_division`. Position tidak menyimpan permission.
- `Role.slug` = nilai yang masuk ke PASETO `AccessClaims.role`.
- `Role.permissions` = daftar key yang masuk ke `AccessClaims.perms[]`.
- `Role.position.is_system` = nilai `AccessClaims.is_system`.

### 5.4 Model `RefreshToken`

```prisma
model RefreshToken {
  id             String    @id @default(cuid())
  jti            String    @unique @db.VarChar(64)
  family_id      String    @db.VarChar(32)
  account_id     String
  account        Account   @relation(fields: [account_id], references: [id], onDelete: Cascade)
  expires_at     DateTime
  revoked_at     DateTime?
  replaced_by_id String?
  user_agent     String?   @db.VarChar(500)
  ip             String?   @db.VarChar(45)
  created_at     DateTime  @default(now())

  @@index([account_id])
  @@index([family_id])
  @@index([expires_at])
  @@map("refresh_tokens")
}
```

- `jti` unique → primary lookup saat refresh (`findUnique`).
- `family_id` index → cepat `updateMany WHERE family_id=X` saat reuse detection / logout.
- `account_id` index → bisa support "revoke all sessions for account" di masa depan.
- `expires_at` index → cron cleanup (TBD: tambah scheduled job untuk delete row `expires_at < now()`).
- `onDelete: Cascade` dari `Account` → delete account otomatis drop semua refresh token miliknya.
- Semua field memakai **snake_case** (sinkron dengan Prisma mapping).

### 5.6 Migrations

Auth schema changes are deployed through Prisma migrations. Routine refresh rotation does not add a logging activity enum or activity row; refresh session state is represented by `refresh_tokens`.

---

## 6. Error catalog

Verbatim dari `auth.service.ts` & middleware:

| HTTP | Class              | Message                              | Trigger                                                                  |
| :--- | :----------------- | :----------------------------------- | :----------------------------------------------------------------------- |
| 422  | `ValidationError`  | `"Validation failed"` + `details.issues[]` | Body tidak match Zod schema (email invalid, password kosong, dll).         |
| 401  | `UnauthorizedError` | `"Invalid credentials"`             | Login dengan email tidak ada, account tidak aktif, atau password salah; pesan sengaja sama untuk hindari enumeration. `/api/auth/me` juga memakai kontrak ini jika account hilang atau tidak aktif. |
| 401  | `UnauthorizedError` | `"Refresh token required"`           | `/api/auth/refresh` tanpa body refreshToken **dan** tanpa cookie.            |
| 401  | `UnauthorizedError` | `"Invalid refresh token"`            | V3.decrypt gagal (token rusak/forged).                                   |
| 401  | `UnauthorizedError` | `"Refresh token not recognized"`     | Decrypt sukses tapi `jti` tidak ada di DB (token tidak pernah diissue / sudah ke-purge). |
| 401  | `UnauthorizedError` | `"Refresh token reuse detected"`     | Token yang sudah `revoked_at` ATAU `replaced_by_id` dipakai lagi → **family seluruhnya di-revoke**. |
| 401  | `UnauthorizedError` | `"Refresh token expired"`            | `record.expires_at <= now()`.                                             |
| 401  | `UnauthorizedError` | `"Bearer token required"`            | `/api/auth/me` tanpa header `Authorization` atau bukan scheme `Bearer`.      |
| 401  | `UnauthorizedError` | `"Empty bearer token"`               | Header `Authorization: Bearer ` (kosong).                                |
| 401  | `UnauthorizedError` | `"Invalid or expired access token"`  | V3.decrypt access token gagal (rusak/forged/expired/wrong type).         |
| 403  | `ForbiddenError`   | `"Origin header required"`           | `/api/auth/refresh` di production tanpa header `Origin`.                     |
| 403  | `ForbiddenError`   | `"Origin not allowed"`               | `Origin` tidak ada di `CORS_ORIGINS` allowlist.                          |

---

## 7. Testing

**Lokasi:**
- `api/src/lib/password.test.ts` — unit, no DB
- `api/src/lib/paseto.test.ts` — unit, no DB
- `api/src/test/auth/auth.schema.test.ts` — unit, no DB
- `api/src/test/auth/auth.service.test.ts` — integration, real DB `erp_v1_test`
- `api/src/test/auth/auth.route.test.ts` — integration via `app.request()`, real DB + Redis index 15

**Total**: 60 tests.

**Setup:**
- `api/.env.test` — DB terpisah `erp_v1_test`, Redis DB index 15, PASETO key test-only.
- `api/src/test/setup.ts` — `resetDatabase()`, `flushRedis()`.
- `api/src/test/preload.ts` — global `beforeAll` + `afterAll` cleanup via `bunfig.toml` preload.
- DB test otomatis dibersihkan di akhir run (`afterAll` global).

**Command:**

```bash
cd api
bun test                                         # semua suite
bun test src/lib                                 # unit lib only
bun test src/test/auth/auth.route.test.ts        # satu file
bun test --watch                                 # watch mode
```

**Cakupan suite:**

| Suite                              | Lokasi                              | Fokus                                                                                      |
| :--------------------------------- | :---------------------------------- | :----------------------------------------------------------------------------------------- |
| `password.test.ts`                 | `api/src/lib/`                      | argon2id format, verify happy/wrong, salt unik per hash.                                   |
| `paseto.test.ts`                   | `api/src/lib/`                      | Roundtrip claims (incl. `role`/`perms`), type mismatch (access ≠ refresh), expired, tampered, garbage, format check. |
| `auth.schema.test.ts`              | `api/src/test/auth/`                | Validasi Zod matrix per schema (valid + edge case rejection); incl. `first_name`/`last_name`. |
| `auth.service.test.ts`             | `api/src/test/auth/`                | Real-DB: login happy + wrong creds + **non-active account**, refresh rotation + **reuse detection** + expired + unknown jti, logout family revoke, me. Akun di-seed langsung via Prisma (`createAccount` helper — register sudah tidak ada). |
| `auth.route.test.ts`               | `api/src/test/auth/`                | End-to-end HTTP via `app.request()`: **register → 404**, status code, cookie attr (HttpOnly/SameSite=Strict), bearer guard, cookie-based refresh, idempotent logout, post-logout refresh 401. |

---

## 8. Postman testing

Postman collection: belum ada untuk HRIS. Buat saat dibutuhkan.

### 8.1 Variable koleksi

| Key             | Value default                  | Catatan                                              |
| :-------------- | :----------------------------- | :--------------------------------------------------- |
| `base_url`      | `http://localhost:3000`        | —                                                    |
| `access_token`  | `""`                           | Auto-set oleh test script di Login & Refresh.        |
| `refresh_token` | `""`                           | Auto-set oleh test script di Login & Refresh.        |

### 8.2 Header global

| Header          | Value                              | Berlaku di                                |
| :-------------- | :--------------------------------- | :---------------------------------------- |
| `Content-Type`  | `application/json`                 | Login, Refresh, Logout                    |
| `Authorization` | `Bearer {{access_token}}`          | Me (dan endpoint protected lainnya nanti) |

### 8.3 Contoh request body

Expected error format (contoh `409` dari endpoint lain):

```json
{
    "success": false,
    "error": "ConflictError",
    "message": "...",
    "requestId": "..."
}
```

**Login** (`POST {{base_url}}/api/auth/login`):

```json
{
    "email": "user@example.com",
    "password": "password123"
}
```

Tests tab (auto-save tokens):

```js
const body = pm.response.json();
pm.collectionVariables.set("access_token", body.data.accessToken);
pm.collectionVariables.set("refresh_token", body.data.refreshToken);
```

**Refresh** (`POST {{base_url}}/api/auth/refresh`):

```json
{
    "refreshToken": "{{refresh_token}}"
}
```

Tests tab (rotate stored tokens):

```js
const body = pm.response.json();
pm.collectionVariables.set("access_token", body.data.accessToken);
pm.collectionVariables.set("refresh_token", body.data.refreshToken);
```

**Logout** (`POST {{base_url}}/api/auth/logout`):

```json
{
    "refreshToken": "{{refresh_token}}"
}
```

**Me** (`GET {{base_url}}/api/auth/me`) — no body, header `Authorization: Bearer {{access_token}}`.

---

## 9. Activity log

Modul `lib/monitor.ts` (SessionMetrics) sudah dihapus saat migrasi dari session ke PASETO. Untuk audit trail otentikasi:

- **Data sudah tersimpan di `refresh_tokens`** — kolom `user_agent`, `ip`, `created_at`, `revoked_at`, `replaced_by_id`, `family_id` membentuk audit trail otomatis.
- **Tabel `logging_activities`** mencatat event `LOGIN` dan `LOGOUT` yang berhasil. Rotasi refresh rutin tidak ditulis ke tabel ini karena berfrekuensi tinggi; baris `refresh_tokens` menjadi audit trail sesi. Token invalid/reuse bukan activity event dan tidak menulis token mentah ke log.

Sementara itu, untuk analisa security incident:

```sql
-- 5 reuse detection terakhir (anomali)
SELECT a.email, rt.family_id, rt.revoked_at, rt.user_agent, rt.ip
FROM refresh_tokens rt
JOIN accounts a ON a.id = rt.account_id
WHERE rt.revoked_at IS NOT NULL AND rt.replaced_by_id IS NULL  -- revoked tapi tidak via rotation
ORDER BY rt.revoked_at DESC LIMIT 5;

-- Sesi aktif per account
SELECT a.email, COUNT(*) FILTER (WHERE rt.revoked_at IS NULL AND rt.expires_at > NOW()) AS active_sessions
FROM accounts a LEFT JOIN refresh_tokens rt ON rt.account_id = a.id
GROUP BY a.email;
```

---

## 10. Checklist saat menambah fitur auth

- [ ] Update `auth.schema.ts` (Zod) → otomatis re-derive TS DTO via `z.infer`.
- [ ] Tambah / ubah method di `auth.service.ts`, jaga **error message verbatim** (sinkron dengan section 6 docs).
- [ ] Tambah handler di `auth.controller.ts` — pastikan `ApiResponse.sendSuccess(c, data, <code>)` pakai status code yang benar (201 untuk create resource baru, 200 untuk read/update/action, 202 untuk async).
- [ ] Register route di `auth.route.ts` dengan urutan middleware yang benar: `originGuard` (kalau cookie-bearing), `validate("json", schema)`, `authMiddleware` (kalau protected).
- [ ] Update unit + integration test di `api/src/test/auth/auth.service.test.ts` & `api/src/test/auth/auth.route.test.ts` — wajib cover happy + error path.
- [ ] Update Prisma model kalau perlu kolom baru → `bunx prisma db push` (dev) / `migrate dev --name xxx` (kalau workflow migrasi sudah aktif), lalu `bunx prisma generate`.
- [ ] `bun run typecheck` hijau.
- [ ] `bun test` hijau (60+ tests masih lulus, plus tambahanmu).
- [ ] Update dokumen ini (section 1 tabel fitur, section 4 endpoint table, section 6 error catalog).
- [ ] Update `frontend-integration.md` (schema mirror, service method, hook).
- [ ] Postman collection: belum ada untuk HRIS. Buat saat dibutuhkan.

---

## 11. Referensi silang

- **Frontend integration**: [`./frontend-integration.md`](./frontend-integration.md) — schema mirror, service functional, hooks, end-to-end Mermaid flow.
- **Konvensi global (project-wide)**:
    - [`../../api/docs/CONVENTIONS.md`](../../api/docs/CONVENTIONS.md) — casing, tanggal, pagination, envelope.
    - [`../../api/docs/ERROR_HANDLING.md`](../../api/docs/ERROR_HANDLING.md) — error contract & shape.
    - [`../../api/docs/AUTH.md`](../../api/docs/AUTH.md) — auth/authorization flow global (PASETO + refresh, tanpa CSRF).
    - [`../../api/docs/DATABASE.md`](../../api/docs/DATABASE.md) — ERD domain model.
- **Source code**:
    - Schema: `api/src/modules/auth/auth.schema.ts`
    - Service: `api/src/modules/auth/auth.service.ts`
    - Controller: `api/src/modules/auth/auth.controller.ts`
    - Route: `api/src/modules/auth/auth.route.ts`
    - PASETO wrapper: `api/src/lib/paseto.ts`
    - Password wrapper: `api/src/lib/password.ts`
    - Auth middleware: `api/src/middleware/auth.ts`
    - Origin guard: `api/src/middleware/origin.ts`
- **Spesifikasi**:
    - [PASETO v3 RFC draft](https://datatracker.ietf.org/doc/draft-paragon-paseto-rfc/) (AES-256-CTR + HMAC-SHA384).
    - [OWASP — Refresh Token Rotation & Reuse Detection](https://cheatsheetseries.owasp.org/cheatsheets/JSON_Web_Token_for_Java_Cheat_Sheet.html#refresh-tokens).
- **Library**: [`paseto`](https://github.com/panva/paseto) (panva), [`Bun.password`](https://bun.sh/docs/api/hashing#bun-password) (argon2id).
- **Konvensi proyek**: `api/CLAUDE.md` (Bun rules); skill `backend-dev-flow` (SOP backend) + `frontend-dev-flow` (SOP frontend) + `module-documentation` (generator dokumen ini). Catatan: auth = infra module, di luar `modules/application/` (lihat `backend-dev-flow`).
