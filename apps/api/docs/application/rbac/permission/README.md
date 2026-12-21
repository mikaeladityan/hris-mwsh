# Scope: Permission

**Base path:** `/api/app/rbac/permissions`
**Source:** `api/src/modules/application/rbac/permission/`
**Tests:** `api/src/test/rbac/permission.route.test.ts`
**Prisma model:** — (tidak ada tabel Permission; keys didefinisikan di `src/lib/permissions.ts`)
**Status:** 🚧 Implementasi pending

Read-only scope. Endpoint ini mengembalikan daftar permission key (developer-defined) ke frontend. UI editor permission memakai daftar ini saat admin mengatur `permissions` Role (Jabatan).

**Tidak ada operasi tulis di scope ini.** Permission key lifecycle = developer tambah di `src/lib/permissions.ts` → deploy → tersedia di API.

### Out of scope
- Atur permission Role → [`role/`](../role/README.md) (`PUT /roles/:id/permissions`)
- Definisi permission key → `packages/shared/src/rbac/permissions.ts` (developer-controlled, re-export di `src/lib/permissions.ts`)

---

## 1. Scope & Fitur

| Fitur | Endpoint | Permission |
|---|---|---|
| List available permission keys | `GET /permissions` | `READ_ANY` |

`READ_ANY` = salah satu dari `system:division:manage`, `system:position:manage`, `system:role:manage`, `system:account:assign` (`rbac.shared.ts`).

### Key modul RBAC

| Key | Deskripsi | Mengatur |
|---|---|---|
| `system:division:manage` | Kelola divisi | Pohon Divisi |
| `system:position:manage` | Kelola posisi & urutan rank | Master Posisi, urutan rank, flag lintas divisi |
| `system:role:manage` | Kelola jabatan & hak akses | Role dan `permissions`-nya (key baru) |
| `system:account:assign` | Assign akun ke jabatan | Assign Account ke Role |

Deskripsi di atas sama dengan registry `packages/shared/src/rbac/permissions.ts`.

---

## 2. Arsitektur & Flow

```
permission.route.ts
  ├── authenticate
  ├── READ_ANY (requireAnyPerm)
  └── permission.controller.ts
        └── getAllPermissions() dari src/lib/permissions.ts
              (zero DB — pure in-memory)
```

### Flow

```mermaid
sequenceDiagram
    participant Admin
    participant Route
    participant Controller
    participant Lib

    Admin->>Route: GET /permissions
    Route->>Route: authenticate + READ_ANY
    Route->>Controller: listPermissions(c)
    Controller->>Lib: getAllPermissions()
    Lib-->>Controller: Array<{ key, description, module }>
    Controller-->>Admin: 200 { data: [...] }
```

**Zero DB query.** Response stabil antar request; berubah hanya saat deploy baru.

---

## 3. DTO / Schema

```typescript
// permission/permission.schema.ts (minimal — response only)

export const ResponsePermissionItemSchema = z.object({
  key:         z.string(),
  description: z.string(),
  module:      z.string(),
});

export const ResponsePermissionSchema = z.object({
  data: z.array(ResponsePermissionItemSchema),
});
export type ResponsePermissionItemDTO = z.infer<typeof ResponsePermissionItemSchema>;
export type ResponsePermissionDTO = z.infer<typeof ResponsePermissionSchema>;
```

**Response:**

```typescript
{
  data: Array<{
    key:         string;  // e.g. "inventory:view"
    description: string;  // e.g. "Lihat data inventory"
    module:      string;  // e.g. "INVENTORY"
  }>
}
```

Tidak ada request body, tidak ada query params, tidak ada pagination — list kecil, statis.

---

## 4. Routing

| Method | Path | Body/Query | Status | Error utama |
|---|---|---|---|---|
| GET | `/permissions` | — | 200 | 401, 403 |

---

## 5. Database / Index

Tidak ada model Prisma untuk Permission. Keys disimpan di `src/lib/permissions.ts`:

```typescript
// src/lib/permissions.ts (ringkasan)
export function getAllPermissions(): Array<{ key: string; description: string; module: string }> {
  return Object.entries(_PERMISSIONS).flatMap(([module, perms]) =>
    Object.values(perms).map((p) => ({ ...p, module }))
  );
}
```

Field `permissions String[]` pada tabel `roles` menyimpan key string (misal `"supplier:read"`). Validitas key dicek saat `PUT /roles/:id/permissions` (422 jika key tidak ada di registry).

---

## 6. Error Catalog

| HTTP | Code | Message | Trigger |
|---|---|---|---|
| 401 | `UNAUTHORIZED` | `Token tidak valid` | Tidak ada access token / expired |
| 403 | `FORBIDDEN` | `One permission required: system:division:manage, system:position:manage, system:role:manage, system:account:assign` | Tidak punya satu pun key `READ_ANY` |

Tidak ada 404/409 — endpoint read-only dari konstanta.

---

## 7. Testing

```bash
bun test src/test/rbac/permission.route.test.ts --serial
```

Suite minimal:
- `GET /permissions` → 200, array berisi semua keys dari `getAllPermissions()`
- `GET /permissions` tanpa auth → 401
- `GET /permissions` tanpa permission → 403
- `GET /permissions` dengan setiap key `READ_ANY` saja → 200

---

## 8. Checklist Tambah Permission Key Baru

Saat modul baru ditambahkan (mis. Finance):

- [ ] Tambah entry di `src/lib/permissions.ts` (`FINANCE: { ... }`)
- [ ] Tambah tipe ke `PermissionKey` union kalau dipakai di `requirePerm()`
- [ ] Instruksikan admin menambah key baru ke Role via `PUT /roles/:id/permissions`
- [ ] Tidak perlu migrasi DB (String[] fleksibel)
- [ ] `rtk tsc --noEmit`
- [ ] `bun test src/test/rbac/`

---

## 9. Referensi Silang

- Module index: [`../README.md`](../README.md)
- Role scope: [`../role/README.md`](../role/README.md)
- Permission constants: `src/lib/permissions.ts`
- Design spec: [`docs/superpowers/specs/2026-06-16-rbac-division-position-design.md`](../../../superpowers/specs/2026-06-16-rbac-division-position-design.md)
- Design spec struktur organisasi: [`docs/superpowers/specs/2026-10-16-rbac-org-structure-design.md`](../../../../../../docs/superpowers/specs/2026-10-16-rbac-org-structure-design.md)
- Frontend integration: [`./frontend-integration.md`](./frontend-integration.md)
