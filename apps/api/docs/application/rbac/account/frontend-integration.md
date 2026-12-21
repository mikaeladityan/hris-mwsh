# RBAC / Account — Frontend Integration (Scope Level)

**Kontrak BE→FE** untuk daftar Account dan assign Role: schema, endpoint routing, service, queryOptions factory, hook layer, dan flow Mermaid. **Komponen React/JSX** → [frontend-dev-flow](../../../../../../.claude/skills/frontend-dev-flow/SKILL.md). **Testing FE** → [frontend-testing](../../../../../../.claude/skills/frontend-testing/SKILL.md).

**Backend scope path**: `apps/api/src/modules/application/rbac/account/`
**Frontend feature path**: `apps/web/src/features/rbac/account/`
**Endpoint base**: `/api/app/rbac/accounts`

**Dependencies**:

- Konvensi global modul ([`../frontend-integration.md`](../frontend-integration.md)).
- BE scope doc ([`./README.md`](./README.md)) — schema verbatim, aturan proteksi 1–5, delegasi, error catalog.
- Auth global ([`AUTH.md`](../../../AUTH.md)).

Kedua endpoint memakai gate `system:account:assign` saja. Jangan panggil endpoint ini jika user tidak memegang key itu (kecuali `is_system`).

---

## 1. Shared Schema

**Import**: `@hris/shared/rbac/account/account.schema`. Schema verbatim ada di [README §3](./README.md#3-dto--schemas-end-to-end-ssot).

| Export                                                         | Dipakai untuk                                          |
| :------------------------------------------------------------- | :----------------------------------------------------- |
| `QueryRbacAccountSchema` / `QueryRbacAccountDTO`               | Query GET `/` (`search`, `role_id`, `page`, `take`).   |
| `RequestRbacAccountRoleSchema` / `RequestRbacAccountRoleDTO`   | Body PATCH `/:id/role` (`{ role_id }`).                |
| `ResponseRbacAccountSchema` / `ResponseRbacAccountDTO`         | Satu baris Account.                                    |
| `ResponseRbacAccountListSchema` / `ResponseRbacAccountListDTO` | GET `/` (`{ items, total, page, take, query }`).       |

| Field (response) | Type             | Catatan                                             |
| :--------------- | :--------------- | :-------------------------------------------------- |
| `id`             | `string`         | Account id.                                         |
| `email`          | `string`         | —                                                   |
| `first_name`     | `string`         | `""` jika Account tidak punya profil.               |
| `last_name`      | `string \| null` | —                                                   |
| `role`           | `{ id, slug, name, is_system }` | `name` = `"<Divisi> · <Posisi>"`.     |

---

## 2. Routing — Endpoint Table

| #   | Method | Path        | Gate                    | Input                       | Response (status)                   | Error utama                 |
| :-- | :----- | :---------- | :---------------------- | :-------------------------- | :---------------------------------- | :-------------------------- |
| 1   | GET    | `/`         | `system:account:assign` | `QueryRbacAccountDTO`       | `ResponseRbacAccountListDTO` (200)  | 401 / 403 / 422             |
| 2   | PATCH  | `/:id/role` | `system:account:assign` | `RequestRbacAccountRoleDTO` | `ResponseRbacAccountDTO` (200)      | 403 / 404 / 409 / 422       |

- `take` maksimum 100.
- FE tidak membaca body respons #2.
- Endpoint assign lama berbasis Posisi sudah dihapus. Lihat [README](./README.md).

---

## 3. Service

**File**: `apps/web/src/features/rbac/account/account.service.ts` (snapshot working tree; FE track memiliki file ini).

```ts
import { apiFetch } from "@/lib/api";
import {
    ResponseRbacAccountListSchema,
    type QueryRbacAccountDTO,
    type RequestRbacAccountRoleDTO,
    type ResponseRbacAccountListDTO,
} from "@hris/shared/rbac/account/account.schema";
import { parseRbacResponse } from "../rbac-response";

const BASE = "/rbac/accounts";

// Gate `system:account:assign`. The parse drops every field outside the contract (no password, token or status).
export const list = async (params: QueryRbacAccountDTO): Promise<ResponseRbacAccountListDTO> =>
    parseRbacResponse(ResponseRbacAccountListSchema, await apiFetch<unknown>(BASE, {
        searchParams: { search: params.search, role_id: params.role_id, page: params.page, take: params.take },
    }));

// BE revokes the target's refresh tokens in the same transaction. The response body is not read.
export const assignRole = async (id: string, body: RequestRbacAccountRoleDTO): Promise<void> => {
    await apiFetch<unknown>(`${BASE}/${id}/role`, { method: "PATCH", json: body });
};
```

---

## 4. queryOptions Factory

**File**: `apps/web/src/features/rbac/account/account.queries.ts`

```ts
import { queryOptions } from "@tanstack/react-query";
import type { QueryRbacAccountDTO } from "@hris/shared/rbac/account/account.schema";
import { RBAC_KEYS } from "../rbac-keys";
import * as accountService from "./account.service";

// Account rows hold names and emails: the key carries the signed-in account id so a later
// session in the same tab never reads rows that an earlier account loaded.
export const rbacAccountQueries = {
    list: (accountScope: string, params: QueryRbacAccountDTO) =>
        queryOptions({
            queryKey: [...RBAC_KEYS.account, accountScope, "list", params] as const,
            queryFn: () => accountService.list(params),
            staleTime: 15_000,
        }),
};
```

---

## 5. Hooks

**File**: `apps/web/src/features/rbac/account/use.account.ts`

| Hook                                | Jenis  | Isi                                                                     | Invalidation saat sukses                                  |
| :---------------------------------- | :----- | :---------------------------------------------------------------------- | :-------------------------------------------------------- |
| `useRbacAccounts(params, enabled)`  | READ   | `rbacAccountQueries.list(user.id, params)`. Tidak fetch tanpa `system:account:assign`. | —                                |
| `useActionRbacAccount()`            | ACTION | `assignRole`                                                            | `rbac.account`, `rbac.division`, `rbac.role`, `user.list` |

---

## 6. End-to-End Flow (Mermaid)

### 6.1 Assign Account ke Role

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant H as useActionRbacAccount
    participant S as accountService
    participant BE as Backend
    participant Q as QueryClient

    U->>H: assignRole.mutate({ id, body: { role_id } })
    H->>S: assignRole(id, { role_id })
    S->>BE: PATCH /api/app/rbac/accounts/:id/role
    alt 200
        BE-->>S: ResponseRbacAccountDTO (tidak dibaca)
        H->>Q: invalidate rbac.account, rbac.division, rbac.role, user.list
        H-->>U: notif sukses; sesi akun target dicabut
    else 403 (akun sendiri, Role system, delegasi)
        H-->>U: toast pesan API
    else 409 ROLE_DIVISION_HIDDEN
        H-->>U: toast; muat ulang pohon
    end
```

---

## 7. Edge Cases & Per-Scope Quirks

- **Gate**: hanya pemegang `system:account:assign` (atau `is_system`) yang memanggil `GET /accounts`. Pemegang key RBAC lain melihat `account_count` dari tree dan Role saja.
- **Cache per sesi**: queryKey memuat id Account yang login. Sesi lain di tab yang sama tidak membaca data Account sesi sebelumnya.
- **Daftar per Role**: kirim `role_id`. Untuk picker, kirim `search` (email atau nama) dengan debounce.
- **Akun sendiri**: sembunyikan aksi assign untuk Account yang sedang login. API mengembalikan 403.
- **Role system**: aktor non-system tidak bisa memilih Role system dan tidak bisa mengubah Account dengan Role system (403).
- **Delegasi**: jika Role tujuan memuat key yang aktor tidak pegang, API mengembalikan 403 dengan daftar key. Tampilkan pesan apa adanya.
- **Divisi tersembunyi**: 409 `ROLE_DIVISION_HIDDEN`. Muat ulang tree, karena Divisi itu sudah tidak aktif.
- **Sesi target**: API mencabut refresh token target. Target tetap memakai access token lama sampai kedaluwarsa.

---

## 8. Cross-link

- BE scope doc: [./README.md](./README.md)
- Role FE doc: [../role/frontend-integration.md](../role/frontend-integration.md)
- User Management FE (jalur assign lain): [../../user/frontend-integration.md](../../user/frontend-integration.md)
- Module-level konvensi FE: [../frontend-integration.md](../frontend-integration.md)
