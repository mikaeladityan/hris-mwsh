# RBAC / Division — Frontend Integration (Scope Level)

**Kontrak BE→FE** untuk scope ini: schema, endpoint routing, service, queryOptions factory, hook layer, dan flow Mermaid. **Komponen React/JSX** → [frontend-dev-flow](../../../../../../.claude/skills/frontend-dev-flow/SKILL.md). **Testing FE** → [frontend-testing](../../../../../../.claude/skills/frontend-testing/SKILL.md).

**Backend scope path**: `apps/api/src/modules/application/rbac/division/`
**Frontend feature path**: `apps/web/src/features/rbac/division/`
**Endpoint base**: `/api/app/rbac/divisions`

**Dependencies**:

- Konvensi global modul ([`../frontend-integration.md`](../frontend-integration.md)).
- BE scope doc ([`./README.md`](./README.md)) — schema verbatim, gate, error catalog.
- Auth global ([`AUTH.md`](../../../AUTH.md)).

Pohon Divisi organisasi. Setiap Division punya satu induk (`parent_id`) atau menjadi Divisi puncak.

---

## 1. Shared Schema

**Import**: `@hris/shared/rbac/division/division.schema`. Schema verbatim ada di [README §3](./README.md#3-dto--schemas-end-to-end-ssot). FE tidak membuat mirror.

| Export                            | Dipakai untuk                                         |
| :-------------------------------- | :---------------------------------------------------- |
| `RequestDivisionSchema` / `RequestDivisionDTO` | Body POST, body PATCH (partial). Field `name`, `parent_id`. |
| `ResponseDivisionSchema` / `ResponseDivisionDTO` | Respons POST, PATCH, GET `/:id`.                     |
| `ResponseDivisionListSchema` / `ResponseDivisionListDTO` | Respons GET `/` (`{ items, total, page, take, query }`). |
| `ResponseDivisionTreeNodeSchema` / `ResponseDivisionTreeNodeDTO` | Satu node GET `/tree` (rekursif). Respons = array node. |
| `QueryDivisionSchema` / `QueryDivisionDTO` | Query GET `/` (`page`, `take`, `search`, `parent_id`). |
| `ChangeVisibilityQuerySchema` / `ChangeVisibilityQueryDTO` | Query `action=hide\|show`.                        |

| Field (request) | Type             | Catatan                                                                   |
| :-------------- | :--------------- | :------------------------------------------------------------------------ |
| `name`          | `string`         | trim, 1..100, minimal satu huruf atau angka.                              |
| `parent_id`     | `string \| null` | GUID. `null` = Divisi puncak. Tidak dikirim pada PATCH = induk tidak berubah. |

---

## 2. Routing — Endpoint Table

| #   | Method | Path              | Gate                     | Input                              | Response (status)                         | Error utama           |
| :-- | :----- | :---------------- | :----------------------- | :--------------------------------- | :---------------------------------------- | :-------------------- |
| 1   | GET    | `/`               | `READ_ANY`               | `QueryDivisionDTO`                 | `ResponseDivisionListDTO` (200)           | 401 / 403 / 422       |
| 2   | GET    | `/tree`           | `READ_ANY`               | —                                  | `ResponseDivisionTreeNodeDTO[]` (200)     | 401 / 403             |
| 3   | GET    | `/:id`            | `READ_ANY`               | —                                  | `ResponseDivisionDTO` (200)               | 404                   |
| 4   | POST   | `/`               | `system:division:manage` | `RequestDivisionDTO`               | `ResponseDivisionDTO` (**201**)           | 403 / 404 / 409 / 422 |
| 5   | PATCH  | `/:id`            | `system:division:manage` | `Partial<RequestDivisionDTO>`      | `ResponseDivisionDTO` (200)               | 403 / 404 / 409 / 422 |
| 6   | PATCH  | `/:id/visibility` | `system:division:manage` | `ChangeVisibilityQueryDTO` (query) | `{ message }` (200)                       | 403 / 404 / 409       |
| 7   | DELETE | `/:id/hard`       | `system:division:manage` | —                                  | `{ message }` (200)                       | 403 / 404 / 409       |

FE tidak membaca body respons #6 dan #7.

### 2.1 `GET /tree`

- Respons adalah array root node. Setiap node memuat `roles` dan `children`.
- Hanya Division aktif. Division tersembunyi dan sub-divisinya tidak tampil.
- `roles[]` memuat `id`, `slug`, `name` (`"<Divisi> · <Posisi>"`), `position` (`rank`, `is_system`, `is_cross_division`) dan `account_count`.
- `roles[]` tidak memuat email atau nama Account. Daftar Account ada di [`../account/frontend-integration.md`](../account/frontend-integration.md).

---

## 3. Service

**File**: `apps/web/src/features/rbac/division/division.service.ts` (snapshot working tree; FE track memiliki file ini).

```ts
import { z } from "zod";
import { apiFetch } from "@/lib/api";
import {
    ResponseDivisionListSchema,
    ResponseDivisionSchema,
    ResponseDivisionTreeNodeSchema,
    type QueryDivisionDTO,
    type RequestDivisionDTO,
    type ResponseDivisionDTO,
    type ResponseDivisionListDTO,
    type ResponseDivisionTreeNodeDTO,
} from "@hris/shared/rbac/division/division.schema";
import { parseRbacResponse } from "../rbac-response";

const BASE = "/rbac/divisions";
// FE-only list wrapper: the tree endpoint returns the active root nodes.
const TreeSchema = z.array(ResponseDivisionTreeNodeSchema);

export const list = async (params: QueryDivisionDTO = {}): Promise<ResponseDivisionListDTO> =>
    parseRbacResponse(ResponseDivisionListSchema, await apiFetch<unknown>(BASE, {
        searchParams: { page: params.page, take: params.take, search: params.search, parent_id: params.parent_id },
    }));

export const tree = async (): Promise<ResponseDivisionTreeNodeDTO[]> =>
    parseRbacResponse(TreeSchema, await apiFetch<unknown>(`${BASE}/tree`));

export const create = async (body: RequestDivisionDTO): Promise<ResponseDivisionDTO> =>
    parseRbacResponse(ResponseDivisionSchema, await apiFetch<unknown>(BASE, { method: "POST", json: body }));

export const update = async (id: string, body: Partial<RequestDivisionDTO>): Promise<ResponseDivisionDTO> =>
    parseRbacResponse(ResponseDivisionSchema, await apiFetch<unknown>(`${BASE}/${id}`, { method: "PATCH", json: body }));

// hide = soft-delete, show = restore. BE 409s on a no-op or when the Division still has children or accounts.
export const changeVisibility = (id: string, action: "hide" | "show"): Promise<{ message: string }> =>
    apiFetch(`${BASE}/${id}/visibility`, { method: "PATCH", searchParams: { action } });

export const hardDelete = (id: string): Promise<{ message: string }> =>
    apiFetch(`${BASE}/${id}/hard`, { method: "DELETE" });
```

---

## 4. queryOptions Factory

**File**: `apps/web/src/features/rbac/division/division.queries.ts`

```ts
import { queryOptions } from "@tanstack/react-query";
import type { QueryDivisionDTO } from "@hris/shared/rbac/division/division.schema";
import { RBAC_KEYS } from "../rbac-keys";
import * as divisionService from "./division.service";

export const divisionQueries = {
    list: (params: QueryDivisionDTO = {}) =>
        queryOptions({
            queryKey: [...RBAC_KEYS.division, "list", params] as const,
            queryFn: () => divisionService.list(params),
            staleTime: 60_000,
        }),
    tree: () =>
        queryOptions({
            queryKey: [...RBAC_KEYS.division, "tree"] as const,
            queryFn: () => divisionService.tree(),
            staleTime: 30_000,
        }),
};
```

---

## 5. Hooks

**File**: `apps/web/src/features/rbac/division/use.division.ts`

| Hook                 | Jenis  | Isi                                                     |
| :------------------- | :----- | :------------------------------------------------------ |
| `useDivisionTree()`  | READ   | `divisionQueries.tree()`                                |
| `useDivisions(params)` | READ | `divisionQueries.list(params)` (picker Induk)           |
| `useFormDivision()`  | WRITE  | `create`, `update`                                      |
| `useActionDivision()` | ACTION | `hide`, `hardDelete`                                   |

Setiap mutasi sukses meng-invalidate `RBAC_KEYS.division`, `RBAC_KEYS.role`, `RBAC_KEYS.account` dan `["user.role-options"]`. Nama Divisi tampil di nama Role, di baris Account dan di dropdown Role modul User.

---

## 6. End-to-End Flow (Mermaid)

### 6.1 Pindah induk

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant H as useFormDivision
    participant S as divisionService
    participant BE as Backend
    participant Q as QueryClient

    U->>H: update.mutate({ id, body: { parent_id } })
    H->>S: update(id, body)
    S->>BE: PATCH /api/app/rbac/divisions/:id
    alt 200
        BE-->>S: ResponseDivisionDTO
        H->>Q: invalidate rbac.division, rbac.role, rbac.account, user.role-options
    else 409 DIVISION_CYCLE
        BE-->>S: { code: "DIVISION_CYCLE" }
        H-->>U: toast error, pohon tidak berubah
    else 404 induk
        BE-->>S: "Divisi induk tidak ditemukan"
        H-->>U: toast error, muat ulang pohon
    end
```

---

## 7. Edge Cases & Per-Scope Quirks

- **Picker "Induk"**: keluarkan Division itu sendiri, semua keturunannya, dan Division tersembunyi dari pilihan. Jika FE tetap mengirim nilai itu, API mengembalikan 409 `DIVISION_CYCLE` (diri sendiri atau keturunan) atau 404 `Divisi induk tidak ditemukan` (tersembunyi atau tidak ada).
- **Sumber data picker**: pakai node dari `GET /tree` atau `GET /` (keduanya hanya Division aktif). Hitung keturunan dari `children` di pohon.
- **Divisi puncak**: kirim `parent_id: null`.
- **Divisi System** (slug `system`): sembunyikan aksi pindah, hide dan hapus. API mengembalikan 409 untuk ketiga aksi itu.
- **Hide**: ditolak (409) jika ada sub-divisi aktif atau Account di Role Division itu.
- **Show**: ditolak (409) jika induk masih tersembunyi. UI tidak punya daftar Division tersembunyi (follow-up #114).
- **Hard delete**: ditolak (409) jika ada sub-divisi (termasuk tersembunyi) atau Role.
- **Nama duplikat**: 409 jika nama sama dengan saudara di induk yang sama. Nama sama di induk lain boleh.
- **Slug**: tampilkan read-only. Jangan render field slug di form.

---

## 8. Cross-link

- BE scope doc: [./README.md](./README.md)
- Role FE doc: [../role/frontend-integration.md](../role/frontend-integration.md)
- Module-level konvensi FE: [../frontend-integration.md](../frontend-integration.md)
