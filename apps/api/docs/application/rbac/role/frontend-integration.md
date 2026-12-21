# RBAC / Role — Frontend Integration (Scope Level)

**Kontrak BE→FE** untuk Role (Jabatan): schema, endpoint routing, service, queryOptions factory, hook layer, dan flow Mermaid. **Komponen React/JSX** → [frontend-dev-flow](../../../../../../.claude/skills/frontend-dev-flow/SKILL.md). **Testing FE** → [frontend-testing](../../../../../../.claude/skills/frontend-testing/SKILL.md).

**Backend scope path**: `apps/api/src/modules/application/rbac/role/`
**Frontend feature path**: `apps/web/src/features/rbac/role/`
**Endpoint base**: `/api/app/rbac/roles`

**Dependencies**:

- Konvensi global modul ([`../frontend-integration.md`](../frontend-integration.md)).
- BE scope doc ([`./README.md`](./README.md)) — schema verbatim, gate, lock, error catalog.
- Katalog permission ([`../permission/frontend-integration.md`](../permission/frontend-integration.md)).
- Auth global ([`AUTH.md`](../../../AUTH.md)).

Role = pasangan Division × Position yang memegang `permissions`. Nama tampilan = `"<Divisi> · <Posisi>"` (field `name` di respons).

---

## 1. Shared Schema

**Import**: `@hris/shared/rbac/role/role.schema`. Schema verbatim ada di [README §3](./README.md#3-dto--schemas-end-to-end-ssot).

| Export                                                   | Dipakai untuk                                          |
| :------------------------------------------------------- | :----------------------------------------------------- |
| `RequestRoleSchema` / `RequestRoleDTO`                   | Body POST (`division_id`, `position_id`).              |
| `RequestRolePermissionSchema` / `RequestRolePermissionDTO` | Body PUT `/:id/permissions` (`{ permissions }`).     |
| `ResponseRoleSchema` / `ResponseRoleDTO`                 | Detail, create, update permissions.                    |
| `ResponseRoleListSchema` / `ResponseRoleListDTO`         | GET `/` (`{ items, total, page, take, query }`).       |
| `QueryRoleSchema` / `QueryRoleDTO`                       | Query GET `/`.                                         |

| Field (response)       | Catatan                                                              |
| :--------------------- | :------------------------------------------------------------------- |
| `name`                 | Nama tampilan dari server. Jangan susun ulang di FE.                 |
| `position.is_system`   | `true` = Role system (akses penuh otomatis, `permissions: []`).      |
| `permissions`          | Daftar key Role. Kosong untuk Role baru dan Role system.             |
| `account_count`        | Jumlah Account. Respons tidak memuat email atau nama Account.        |

---

## 2. Routing — Endpoint Table

| #   | Method | Path               | Gate                 | Input                      | Response (status)              | Error utama           |
| :-- | :----- | :----------------- | :------------------- | :------------------------- | :----------------------------- | :-------------------- |
| 1   | GET    | `/`                | `READ_ANY`           | `QueryRoleDTO`             | `ResponseRoleListDTO` (200)    | 401 / 403 / 422       |
| 2   | GET    | `/:id`             | `READ_ANY`           | —                          | `ResponseRoleDTO` (200)        | 404                   |
| 3   | POST   | `/`                | `system:role:manage` | `RequestRoleDTO`           | `ResponseRoleDTO` (**201**)    | 403 / 404 / 409 / 422 |
| 4   | PUT    | `/:id/permissions` | `system:role:manage` | `RequestRolePermissionDTO` | `ResponseRoleDTO` (200)        | 403 / 404 / 422       |
| 5   | DELETE | `/:id`             | `system:role:manage` | —                          | `{ message }` (200)            | 403 / 404 / 409       |

FE tidak membaca body respons #5.

---

## 3. Service

**File**: `apps/web/src/features/rbac/role/role.service.ts` (snapshot working tree; FE track memiliki file ini).

```ts
import { apiFetch } from "@/lib/api";
import {
    ResponseRoleListSchema,
    ResponseRoleSchema,
    type QueryRoleDTO,
    type RequestRoleDTO,
    type RequestRolePermissionDTO,
    type ResponseRoleDTO,
    type ResponseRoleListDTO,
} from "@hris/shared/rbac/role/role.schema";
import { parseRbacResponse } from "../rbac-response";

const BASE = "/rbac/roles";

export const list = async (params: QueryRoleDTO = {}): Promise<ResponseRoleListDTO> =>
    parseRbacResponse(ResponseRoleListSchema, await apiFetch<unknown>(BASE, {
        searchParams: {
            division_id: params.division_id,
            position_id: params.position_id,
            search: params.search,
            page: params.page,
            take: params.take,
        },
    }));

// Detail carries `permissions` and `account_count`, never account names or emails (spec §7).
export const detail = async (id: string): Promise<ResponseRoleDTO> =>
    parseRbacResponse(ResponseRoleSchema, await apiFetch<unknown>(`${BASE}/${id}`));

export const create = async (body: RequestRoleDTO): Promise<ResponseRoleDTO> =>
    parseRbacResponse(ResponseRoleSchema, await apiFetch<unknown>(BASE, { method: "POST", json: body }));

// Replaces the full key set. BE rejects system Roles (422) and keys the actor does not hold (403).
export const updatePermissions = async (id: string, body: RequestRolePermissionDTO): Promise<ResponseRoleDTO> =>
    parseRbacResponse(ResponseRoleSchema, await apiFetch<unknown>(`${BASE}/${id}/permissions`, { method: "PUT", json: body }));

export const remove = (id: string): Promise<{ message: string }> =>
    apiFetch(`${BASE}/${id}`, { method: "DELETE" });
```

---

## 4. queryOptions Factory

**File**: `apps/web/src/features/rbac/role/role.queries.ts`

```ts
import { queryOptions } from "@tanstack/react-query";
import type { QueryRoleDTO } from "@hris/shared/rbac/role/role.schema";
import { RBAC_KEYS } from "../rbac-keys";
import * as roleService from "./role.service";

export const roleQueries = {
    list: (params: QueryRoleDTO = {}) =>
        queryOptions({
            queryKey: [...RBAC_KEYS.role, "list", params] as const,
            queryFn: () => roleService.list(params),
            staleTime: 30_000,
        }),
    detail: (id: string) =>
        queryOptions({
            queryKey: [...RBAC_KEYS.role, "detail", id] as const,
            queryFn: () => roleService.detail(id),
            staleTime: 0,
        }),
};
```

---

## 5. Hooks

**File**: `apps/web/src/features/rbac/role/use.role.ts`

| Hook                       | Jenis  | Isi                           | Invalidation saat sukses                                                 |
| :------------------------- | :----- | :---------------------------- | :----------------------------------------------------------------------- |
| `useRole(id)`              | READ   | `roleQueries.detail(id)`      | —                                                                        |
| `useRoles(params, enabled)` | READ  | `roleQueries.list(params)`    | —                                                                        |
| `useFormRole()`            | WRITE  | `create`, `updatePermissions` | create: `rbac.role`, `rbac.division`, `rbac.position`, `user.role-options`. updatePermissions: `rbac.role` |
| `useActionRole()`          | ACTION | `remove`                      | `rbac.role`, `rbac.division`, `rbac.position`, `user.role-options`       |

Editor permission: `apps/web/src/features/rbac/role/use.permission-editor.ts` dan `permission-selection.ts`.

---

## 6. End-to-End Flow (Mermaid)

### 6.1 Salin dari Jabatan…, lalu simpan

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant E as Permission editor
    participant S as roleService
    participant BE as Backend
    participant Q as QueryClient

    U->>E: pilih Role sumber
    E->>S: detail(sourceId)
    S->>BE: GET /api/app/rbac/roles/:sourceId
    BE-->>S: ResponseRoleDTO (permissions)
    E->>E: draft = permissions Role sumber
    U->>E: Simpan
    E->>S: updatePermissions(targetId, { permissions: draft })
    S->>BE: PUT /api/app/rbac/roles/:targetId/permissions
    alt 200
        E->>Q: invalidate rbac.role
    else 403 delegasi
        BE-->>S: "Tidak dapat menambahkan hak akses yang tidak Anda miliki: <keys>"
        E-->>U: toast error dengan daftar key
    end
```

---

## 7. Edge Cases & Per-Scope Quirks

- **Salin dari Jabatan…**: pakai `GET /roles/:id` dari Role sumber. Tidak ada endpoint salin. Simpan memakai `PUT /:id/permissions`, jadi aturan delegasi tetap berlaku.
- **Delegasi**: aktor non-system hanya boleh menambah key yang aktor pegang saat ini di DB. Menghapus key selalu boleh. Pesan 403 menyebut key yang ditolak; tampilkan pesan itu apa adanya.
- **Role system** (`position.is_system = true`): tampilkan "Akses penuh (otomatis)" sebagai ganti editor. `PUT /:id/permissions` mengembalikan 422. Sembunyikan aksi hapus (403).
- **Key tidak dikenal**: 422 `Permission key tidak valid: <keys>`. Ambil daftar key dari `GET /rbac/permissions`.
- **Create**: Division harus aktif (404 jika tersembunyi). Position system ditolak (403). Pasangan yang sudah ada → 409. Role baru punya `permissions: []`.
- **Delete**: ditolak (409) jika `account_count > 0`.
- **Data Account**: respons Role tidak memuat Account. Untuk daftar Account per Role, pakai `GET /rbac/accounts?role_id=` (gate `system:account:assign`).
- **Hidden Division**: `GET /roles` boleh memuat Role dari Division tersembunyi. Picker assign memakai `GET /api/app/users/role-options` atau tree, yang hanya memuat Division aktif.
- **Token lama**: setelah deploy, pemegang `system:position:manage` mendapat 403 pada endpoint Role sampai refresh pertama (maksimum `ACCESS_TOKEN_TTL_SEC`, 900 detik).

---

## 8. Cross-link

- BE scope doc: [./README.md](./README.md)
- Account FE doc: [../account/frontend-integration.md](../account/frontend-integration.md)
- Module-level konvensi FE: [../frontend-integration.md](../frontend-integration.md)
