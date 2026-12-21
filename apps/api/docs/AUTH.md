# Auth Contract — HRIS

Dokumen global ringkasan auth contract untuk BE↔FE. Detail implementasi ada di [`docs/auth/README.md`](auth/README.md).

---

## Mekanisme

- **Access token:** PASETO v3.local, Bearer header `Authorization: Bearer <token>`
- **Refresh token:** httpOnly cookie (`REFRESH-TOKEN` by default, configurable via `REFRESH_COOKIE_NAME`) + body-token fallback (native mobile)
- **Tidak ada CSRF token** — defense via `SameSite=Strict` + `Origin` allowlist (`middleware/origin.ts`)
- **Tidak ada session** — access token diverifikasi cukup dengan decrypt + cek `exp`, nol DB hit

---

## Token Claims

```ts
type AccessTokenClaims = {
    sub:       string;   // account UUID
    email:     string;   // email aktif account
    role:      string;   // Role.slug (Jabatan): "superadmin" atau "<slug divisi>-<slug posisi>"
    perms:     string[]; // permission keys: ["supplier:read", "inventory:fg:write", ...]
    is_system: boolean;
    exp:       string;   // ISO 8601 UTC
};
```

---

## Auth Flow (FE)

```
GET /api/app/* → 401 Unauthorized
  └─ FE kirim POST /api/auth/refresh (cookie auto-sent)
        ├─ 200 → simpan access_token baru → retry request
        └─ 401/403 → redirect ke /login
```

---

## Endpoint Auth

| Method | Path | Auth |
|---|---|---|
| POST | `/api/auth/login` | ❌ Public |
| POST | `/api/auth/refresh` | httpOnly cookie |
| POST | `/api/auth/logout` | Refresh cookie/body token; idempotent |
| GET | `/api/auth/me` | Bearer required |
| Semua `/api/app/**` | — | Bearer required + `requireActive` |

---

## Permission Model

- Permission key format: `<module>:<resource>:<action>` atau `<module>:<action>`
- Contoh: `supplier:read`, `supplier:create`, `inventory:fg:write`
- Disimpan di `Role.permissions String[]` (Postgres array). Role (Jabatan) = Division × Position. Position tidak menyimpan permission.
- `requirePerm("key")` middleware cek bahwa `perms` array token mengandung key tersebut
- 403 jika key tidak ada; 401 jika token tidak ada/expired

---

## FE Rules

1. **Simpan access token di memory** (bukan localStorage/sessionStorage) untuk keamanan XSS
2. **Refresh sekali, lalu retry** — jangan infinite retry
3. **`perms` array dari claims** menentukan conditional render UI (bukan BE)
4. FE schema token: parse claims dengan `z.object({ sub, email, role, perms, is_system, exp })`

---

## Cross-references

- Detail implementasi auth module: [`docs/auth/README.md`](auth/README.md)
- RBAC (Division, Position, Role) / permissions: [`docs/application/rbac/README.md`](application/rbac/README.md)
- Convention error shape: [`docs/ERROR_HANDLING.md`](ERROR_HANDLING.md)
