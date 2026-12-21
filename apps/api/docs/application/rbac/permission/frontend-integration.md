# RBAC / Permission — Frontend Integration (Scope Level)

**Kontrak BE→FE** untuk scope ini: schema, endpoint routing, service (fungsi terekspor), queryOptions factory, hook layer, dan flow Mermaid. **Komponen React/JSX** → [frontend-dev-flow](../../../../.claude/skills/frontend-dev-flow/SKILL.md). **Testing FE** → [frontend-testing](../../../../.claude/skills/frontend-testing/SKILL.md).

**Backend scope path**: `api/src/modules/application/rbac/permission/`
**Frontend feature path**: `app/src/features/rbac/permission/`
**Endpoint base**: `/api/app/rbac/permissions`
**Status FE**: 🚧 TBD

**Dependencies**:

- Konvensi global modul ([`../frontend-integration.md`](../frontend-integration.md)) — auth Bearer, queryKey naming, error pattern, debounce, design tokens, status code.
- BE scope doc ([`./README.md`](./README.md)) — Zod schema source, endpoint detail, error catalog.
- Auth global ([`AUTH.md`](../../../AUTH.md)) — PASETO Bearer + 401-refresh (TANPA CSRF).

Scope ini bersifat **Read-Only**. Modul Permission menyediakan daftar kunci akses (permissions keys) yang tersedia di sistem, yang dikontrol via source code backend (`src/lib/permissions.ts`), untuk dipasang pada Role (Jabatan).

---

## 1. Schema BE (verbatim)

**Source**: `api/src/modules/application/rbac/permission/permission.schema.ts`. FE mirror WAJIB 1:1.

### 1.1 `ResponsePermissionItemSchema`

```ts
import { z } from "zod";

export const ResponsePermissionItemSchema = z.object({
  key: z.string(),
  description: z.string(),
  module: z.string()
});
```

**Field detail**:

| Field      | Type      | Required | Default       | Constraint                    | Error msg          | Catatan                         |
| :--------- | :-------- | :------- | :------------ | :---------------------------- | :----------------- | :------------------------------ |
| `key`      | `string`  | ✅       | —             | —                             | —                  | Digunakan di Guard FE.          |
| `description`| `string`| ✅       | —             | —                             | —                  | — |
| `module`   | `string`  | ✅       | —             | —                             | —                  | Untuk grouping di UI FE.        |

### 1.2 `ResponsePermissionSchema`

```ts
export const ResponsePermissionSchema = z.object({
  data: z.array(ResponsePermissionItemSchema)
});

export type ResponsePermissionItemDTO = z.infer<typeof ResponsePermissionItemSchema>;
export type ResponsePermissionDTO = z.infer<typeof ResponsePermissionSchema>;
```

---

## 2. FE Schema Mirror

**File**: `app/src/features/rbac/permission/permission.schema.ts` 🚧 TBD

```ts
import { z } from "zod";

export const ResponsePermissionItemSchema = z.object({
  key: z.string(),
  description: z.string(),
  module: z.string()
});

export const ResponsePermissionSchema = z.object({
  data: z.array(ResponsePermissionItemSchema)
});

export type ResponsePermissionItemDTO = z.infer<typeof ResponsePermissionItemSchema>;
export type ResponsePermissionDTO = z.infer<typeof ResponsePermissionSchema>;
```

**Diff vs BE**: empty.

---

## 3. Routing — Endpoint Table

| #   | Method | Path                 | Body / Query              | Body type | Response (status)                          | Error utama          |
| :-- | :----- | :------------------- | :------------------------ | :-------- | :----------------------------------------- | :------------------- |
| 1   | GET    | `/`                  | —                         | —         | `{ data: ResponsePermissionItemDTO[] }` (200) | 400                  |

**Header klien**: `Authorization: Bearer <accessToken>`.

---

## 4. Service — FULL CODE

**File**: `app/src/features/rbac/permission/permission.service.ts` 🚧 TBD

```ts
import { apiFetch } from "@/lib/api";
import type {
  ResponsePermissionDTO,
} from "./permission.schema";

const BASE = "/rbac/permissions";

export const list = (): Promise<ResponsePermissionDTO> =>
    apiFetch(BASE);
```

---

## 5. queryOptions Factory + Route Loader

**File**: `app/src/features/rbac/permission/permission.queries.ts` 🚧 TBD

```ts
import { queryOptions } from "@tanstack/react-query";
import * as permissionService from "./permission.service";

export const permissionQueries = {
    list: () =>
        queryOptions({
            queryKey: ["rbac.permission"],
            queryFn: () => permissionService.list(),
        }),
};
```

**Route loader** (`app/src/app/(application)/rbac/permission/index.tsx`):

```ts
import { createFileRoute } from "@tanstack/react-router";
import { permissionQueries } from "@/features/rbac/permission/permission.queries";

export const Route = createFileRoute("/(application)/rbac/permission/")({
    loader: ({ context }) =>
        context.queryClient.ensureQueryData(permissionQueries.list()),
    component: RbacPermissionPage,
});
```

---

## 6. Hooks — 5 Hook Split FULL CODE

**File**: `app/src/features/rbac/permission/use.permission.ts` 🚧 TBD

```ts
import { useQuery } from "@tanstack/react-query";
import { permissionQueries } from "./permission.queries";
import type { ResponsePermissionItemDTO } from "./permission.schema";

// 6.1 READ
export function usePermission() {
    const list = useQuery({ ...permissionQueries.list() });
    return {
        permissions: list.data,
        isLoading: list.isLoading,
        isError: list.isError,
        isFetching: list.isFetching,
    };
}

// Custom Helper Hook untuk FE
export function usePermissionsByModule() {
    const { permissions, ...rest } = usePermission();
    const data = permissions?.data ?? [];
    const grouped = data.reduce<Record<string, ResponsePermissionItemDTO[]>>((acc, curr) => {
        if (!acc[curr.module]) acc[curr.module] = [];
        acc[curr.module].push(curr);
        return acc;
    }, {});
    return { grouped, permissions: data, ...rest };
}

// 6.2 WRITE
export const useFormPermission = () => { /* N/A (read-only) */ };

// 6.3 ACTION
export const useActionPermission = () => { /* N/A (read-only) */ };

// 6.4 TableState
export const usePermissionTableState = () => { /* N/A (read-only) */ };

// 6.5 Query-wrapper
export function usePermissionQuery() {
    const q = usePermission();
    return { data: q.permissions?.data ?? [], meta: q.permissions, ...q };
}
```

> **Catatan**: Karena entitas permission adalah list statis dari constant code (bukan tabel dinamis yang di-CRUD), operasi Form, Action, dan TableState dengan paginasi dinyatakan `N/A (read-only)`.

---

## 7. End-to-End Flow per Operasi (Mermaid)

### 7.1 Read List (No Mutation)

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant UI as UI (Access Form)
    participant H as usePermissionsByModule
    participant S as rbacPermissionService
    participant A as apiFetch (@/lib/api)
    participant BE as Backend

    UI->>H: mount / render
    H->>S: rbacPermissionService.list()
    S->>A: apiFetch GET endpoint
    A->>BE: Request + Authorization: Bearer
    BE-->>A: 200 OK {status,data}
    A-->>S: ResponsePermissionDTO (unwrapped)
    S-->>H: resolve
    H-->>UI: data list untuk Checkbox
```

---

## 8. Edge Cases & Per-Scope Quirks

- Daftar permission tidak memiliki database model sendiri; daftar tersebut didefinisikan secara konstan melalui Typescript di Backend (`api/src/lib/permissions.ts`), dan dipaparkan melalui modul `permission` ini agar frontend selalu mengetahui semua kunci yang valid yang dapat diatur ke Role (Jabatan).
- Permission dimiliki oleh Role (Jabatan), bukan oleh Position. Position hanya master posisi (rank, flag lintas divisi) dan tidak menyimpan permission.
- Frontend menampilkan key per `module` sebagai checkbox. Admin menyimpan daftar key ke Role lewat `PUT /api/app/rbac/roles/:id/permissions` (gate `system:role:manage`). Endpoint ini mengganti seluruh daftar key Role. Kontrak lengkap ada di [`../role/frontend-integration.md`](../role/frontend-integration.md).
- Aturan delegasi: aktor non-system hanya boleh menambah key yang aktor miliki saat ini. BE membaca permission aktor dari DB, bukan dari token. Menghapus key selalu boleh.
- Jika aktor menambah key yang tidak aktor miliki, BE mengembalikan 403 `Tidak dapat menambahkan hak akses yang tidak Anda miliki: <keys>`. Pesan menyebut setiap key yang ditolak.
- Jika Role adalah Role system, BE mengembalikan 422 `Jabatan system memiliki akses penuh otomatis. Daftar hak akses tidak dipakai.` UI menampilkan "Akses penuh (otomatis)" sebagai ganti editor permission.
- Key yang tidak ada di registry `packages/shared/src/rbac/permissions.ts` mendapat 422 `Permission key tidak valid: <keys>`.

---

## 9. Cross-link

- BE scope doc: [./README.md](./README.md)
- Module-level konvensi FE: [../frontend-integration.md](../frontend-integration.md)
