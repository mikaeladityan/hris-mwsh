# RBAC / Position — Frontend Integration (Scope Level)

**Kontrak BE→FE** untuk master Posisi: schema, endpoint routing, service, queryOptions factory, hook layer, dan flow Mermaid. **Komponen React/JSX** → [frontend-dev-flow](../../../../../../.claude/skills/frontend-dev-flow/SKILL.md). **Testing FE** → [frontend-testing](../../../../../../.claude/skills/frontend-testing/SKILL.md).

**Backend scope path**: `apps/api/src/modules/application/rbac/position/`
**Frontend feature path**: `apps/web/src/features/rbac/position/`
**Endpoint base**: `/api/app/rbac/positions`

**Dependencies**:

- Konvensi global modul ([`../frontend-integration.md`](../frontend-integration.md)).
- BE scope doc ([`./README.md`](./README.md)) — schema verbatim, gate, error catalog.
- Auth global ([`AUTH.md`](../../../AUTH.md)).

Posisi adalah master level jabatan dengan urutan `rank`. Posisi tidak memegang permission. Permission ada di Role, lihat [`../role/frontend-integration.md`](../role/frontend-integration.md).

---

## 1. Shared Schema

**Import**: `@hris/shared/rbac/position/position.schema`. Schema verbatim ada di [README §3](./README.md#3-dto--schemas-end-to-end-ssot).

| Export                                               | Dipakai untuk                                    |
| :--------------------------------------------------- | :----------------------------------------------- |
| `RequestPositionSchema` / `RequestPositionDTO`       | Body POST, body PATCH (partial).                 |
| `RequestPositionOrderSchema` / `RequestPositionOrderDTO` | Body PUT `/order` (`{ ids }`).               |
| `ResponsePositionSchema` / `ResponsePositionDTO`     | Satu baris Posisi.                               |
| `QueryPositionSchema` / `QueryPositionDTO`           | Query GET `/` (`include_system`, `search`).      |

| Field (response)    | Type             | Catatan                                     |
| :------------------ | :--------------- | :------------------------------------------ |
| `rank`              | `number \| null` | 1..n untuk non-system. `null` untuk system. |
| `is_cross_division` | `boolean`        | Posisi lintas divisi.                       |
| `is_system`         | `boolean`        | Posisi system tidak bisa diubah atau dihapus. |
| `role_count`        | `number`         | Jumlah Role yang memakai Posisi ini.        |

---

## 2. Routing — Endpoint Table

| #   | Method | Path     | Gate                                                         | Input                         | Response (status)                 | Error utama           |
| :-- | :----- | :------- | :----------------------------------------------------------- | :---------------------------- | :-------------------------------- | :-------------------- |
| 1   | GET    | `/`      | `READ_ANY`                                                   | `QueryPositionDTO`            | `ResponsePositionDTO[]` (200)     | 401 / 403 / 422       |
| 2   | POST   | `/`      | `requireAnyPerm(system:position:manage, system:role:manage)` | `RequestPositionDTO`          | `ResponsePositionDTO` (**201**)   | 403 / 409 / 422       |
| 3   | PUT    | `/order` | `system:position:manage`                                     | `RequestPositionOrderDTO`     | `ResponsePositionDTO[]` (200)     | 403 / 409 / 422       |
| 4   | PATCH  | `/:id`   | `system:position:manage`                                     | `Partial<RequestPositionDTO>` | `ResponsePositionDTO` (200)       | 403 / 404 / 409 / 422 |
| 5   | DELETE | `/:id`   | `system:position:manage`                                     | —                             | `{ message }` (200)               | 403 / 404 / 409       |

- `GET /` mengembalikan bare array urut `rank`, tanpa paginasi.
- `GET /positions/:id` tidak ada.
- FE tidak membaca body respons #3 dan #5.

---

## 3. Service

**File**: `apps/web/src/features/rbac/position/position.service.ts` (snapshot working tree; FE track memiliki file ini).

```ts
import { z } from "zod";
import { apiFetch } from "@/lib/api";
import {
    ResponsePositionSchema,
    type QueryPositionDTO,
    type RequestPositionDTO,
    type RequestPositionOrderDTO,
    type ResponsePositionDTO,
} from "@hris/shared/rbac/position/position.schema";
import { parseRbacResponse } from "../rbac-response";

const BASE = "/rbac/positions";
// FE-only list wrapper: GET /rbac/positions returns every Position sorted by rank (no pagination).
const ListSchema = z.array(ResponsePositionSchema);

export const list = async (params: QueryPositionDTO = {}): Promise<ResponsePositionDTO[]> =>
    parseRbacResponse(ListSchema, await apiFetch<unknown>(BASE, {
        searchParams: { include_system: params.include_system, search: params.search },
    }));

export const create = async (body: RequestPositionDTO): Promise<ResponsePositionDTO> =>
    parseRbacResponse(ResponsePositionSchema, await apiFetch<unknown>(BASE, { method: "POST", json: body }));

export const update = async (id: string, body: Partial<RequestPositionDTO>): Promise<ResponsePositionDTO> =>
    parseRbacResponse(ResponsePositionSchema, await apiFetch<unknown>(`${BASE}/${id}`, { method: "PATCH", json: body }));

// PUT /order — `ids` must equal the current non-system Position set, else 409 POSITION_ORDER_STALE.
export const saveOrder = async (body: RequestPositionOrderDTO): Promise<void> => {
    await apiFetch<unknown>(`${BASE}/order`, { method: "PUT", json: body });
};

export const remove = (id: string): Promise<{ message: string }> =>
    apiFetch(`${BASE}/${id}`, { method: "DELETE" });
```

---

## 4. queryOptions Factory

**File**: `apps/web/src/features/rbac/position/position.queries.ts`

```ts
import { queryOptions } from "@tanstack/react-query";
import type { QueryPositionDTO } from "@hris/shared/rbac/position/position.schema";
import { RBAC_KEYS } from "../rbac-keys";
import * as positionService from "./position.service";

export const positionQueries = {
    list: (params: QueryPositionDTO = {}) =>
        queryOptions({
            queryKey: [...RBAC_KEYS.position, "list", params] as const,
            queryFn: () => positionService.list(params),
            staleTime: 30_000,
        }),
};
```

---

## 5. Hooks

**File**: `apps/web/src/features/rbac/position/use.position.ts`

| Hook                       | Jenis  | Isi                       | Invalidation saat sukses                                                     |
| :------------------------- | :----- | :------------------------ | :--------------------------------------------------------------------------- |
| `usePositions(params)`     | READ   | `positionQueries.list`    | —                                                                            |
| `useFormPosition()`        | WRITE  | `create`, `update`        | create: `rbac.position`. update: `rbac.position`, `rbac.division`, `rbac.role`, `rbac.account`, `user.role-options` |
| `useActionPositionOrder()` | ACTION | `saveOrder`               | `rbac.position`, `rbac.division`, `rbac.role`                                |
| `useActionPosition()`      | ACTION | `remove`                  | `rbac.position`                                                              |

---

## 6. End-to-End Flow (Mermaid)

### 6.1 Simpan urutan rank

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant H as useActionPositionOrder
    participant S as positionService
    participant BE as Backend
    participant Q as QueryClient

    U->>H: saveOrder.mutate({ ids })
    H->>S: saveOrder({ ids })
    S->>BE: PUT /api/app/rbac/positions/order
    alt 200
        H->>Q: invalidate rbac.position, rbac.division, rbac.role
        H-->>U: notif "Urutan rank posisi disimpan"
    else 409 POSITION_ORDER_STALE
        H-->>U: toast error
        H->>Q: invalidate rbac.position (muat ulang daftar)
    end
```

---

## 7. Edge Cases & Per-Scope Quirks

- **Rank create**: Posisi baru selalu di urutan terakhir (`rank = max + 1`). Form create tidak punya field rank.
- **`PUT /order`**: kirim id semua Posisi non-system dalam urutan baru. Jangan kirim Posisi system. Jika set id berbeda dari set di DB, API mengembalikan 409 `POSITION_ORDER_STALE`. Tampilkan toast, lalu muat ulang daftar.
- **`ids` ganda**: schema shared menolak id ganda (422).
- **Delete**: API memberi rank ulang 1..n untuk Posisi lain. Muat ulang daftar setelah delete.
- **Posisi dipakai Role**: delete ditolak (409). Tampilkan `role_count` agar user tahu alasannya.
- **Posisi system**: tampil hanya jika `include_system=true`. Sembunyikan aksi ubah dan hapus. API mengembalikan 403.
- **Gate create**: pemegang `system:role:manage` boleh membuat Posisi dari form Role. Ubah, urutkan dan hapus tetap perlu `system:position:manage`.
- **Nama duplikat**: 409 `Nama posisi sudah digunakan` (case-insensitive).

---

## 8. Cross-link

- BE scope doc: [./README.md](./README.md)
- Role FE doc: [../role/frontend-integration.md](../role/frontend-integration.md)
- Module-level konvensi FE: [../frontend-integration.md](../frontend-integration.md)
