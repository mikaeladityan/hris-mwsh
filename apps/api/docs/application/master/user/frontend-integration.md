# Master/User — Frontend Integration

**Kontrak BE→FE** untuk thin master/user selector.

**Backend path**: `api/src/modules/application/master/user/`
**Frontend feature path**: `app/src/features/master/user/`
**Endpoint base**: `/api/app/master/users`
**Status FE**: 🚧 TBD

**Dependencies**:

- Konvensi global: [`docs/CONVENTIONS.md`](../../../../CONVENTIONS.md)
- BE scope doc: [`./README.md`](./README.md)
- Auth global: [`docs/AUTH.md`](../../../../AUTH.md)

---

## 1. Schema BE (verbatim)

### 1.1 `QueryMasterUserSchema`

```ts
import { z } from "zod";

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
```

### 1.2 `ResponseMasterUserSchema`

```ts
export const ResponseMasterUserSchema = z.object({
    id: z.string().guid(),
    email: z.string(),
    first_name: z.string(),
    last_name: z.string().nullable(),
});
export type ResponseMasterUserDTO = z.infer<typeof ResponseMasterUserSchema>;
```

### 1.3 Field Table

| Field        | Type           | Notes                           |
| ------------ | -------------- | ------------------------------- |
| `id`         | uuid           | selector value                  |
| `email`      | string         | secondary label / disambiguator |
| `first_name` | string         | primary label                   |
| `last_name`  | string \| null | `null` allowed                  |

---

## 2. FE Schema Mirror

**File**: `app/src/features/master/user/user.schema.ts` 🚧 TBD

Memuat schema yang sama dengan backend.
**Diff vs BE: empty**.

---

## 3. Routing

| Method | Path                    | Body / Query         | Response (status)                                                                              | Error utama   |
| ------ | ----------------------- | -------------------- | ---------------------------------------------------------------------------------------------- | ------------- |
| GET    | `/api/app/master/users` | `QueryMasterUserDTO` | `{ items: Array<ResponseMasterUserDTO>; total: number; page: number; take: number }` (**200**) | 401, 403, 422 |

**Header**: `Authorization: Bearer <accessToken>` (auto-inject via `@/lib/api`). **TANPA CSRF**.

---

## 4. Service

**File**: `app/src/features/master/user/user.service.ts` 🚧 TBD

```ts
import { apiFetch } from "@/lib/api";
import type { QueryMasterUserDTO, ResponseMasterUserDTO } from "./user.schema";

const BASE = "/master/users";

export const list = (
    params: QueryMasterUserDTO,
): Promise<{
    items: Array<ResponseMasterUserDTO>;
    total: number;
    page: number;
    take: number;
}> => apiFetch(BASE, { searchParams: params });
```

**WRITE/ACTION = N/A (read-only selector)** — tidak ada create/update/delete.

---

## 5. queryOptions Factory

**File**: `app/src/features/master/user/user.queries.ts` 🚧 TBD

```ts
import { queryOptions } from "@tanstack/react-query";
import * as masterUserService from "./user.service";
import type { QueryMasterUserDTO } from "./user.schema";

export const masterUserQueries = {
    list: (params: QueryMasterUserDTO) =>
        queryOptions({
            queryKey: ["master.user", params],
            queryFn: () => masterUserService.list(params),
        }),
};
```

_(Route loader tidak diperlukan jika dipanggil on-demand di combobox)._

---

## 6. Hooks

**File**: `app/src/features/master/user/use.user.ts` 🚧 TBD

```ts
import { useState, useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { useDebounce } from "@/shared/hooks";
import { masterUserQueries } from "./user.queries";
import type { QueryMasterUserDTO } from "./user.schema";

// READ
export function useMasterUser(params: QueryMasterUserDTO) {
    const q = useQuery(masterUserQueries.list(params));
    return {
        users: q.data?.items ?? [],
        total: q.data?.total ?? 0,
        isLoading: q.isLoading,
        isError: q.isError,
        isFetching: q.isFetching,
    };
}

// TableState — debounced search via TanStack Router (for a selector: local debounce + params)
export function useMasterUserSelect() {
    const [searchInput, setSearchInput] = useState("");
    const debounced = useDebounce(searchInput, 500);
    const params = useMemo<QueryMasterUserDTO>(
        () => ({ search: debounced || undefined, page: 1, take: 20 }),
        [debounced],
    );
    const { users, isLoading } = useMasterUser(params);

    return {
        search: searchInput,
        setSearch: setSearchInput,
        options: users,
        isLoading,
    };
}
```

**WRITE (useForm) = N/A**
**ACTION = N/A**
**Query-wrapper = N/A** (read-only)

---

## 7. Select Flow (Mermaid)

```mermaid
sequenceDiagram
    participant UI as Combobox / Typeahead
    participant H as useMasterUserSelect
    participant S as masterUserService
    participant BE as Backend

    UI->>H: Ketik search
    H->>H: debounce 500ms
    H->>S: list({ search, page: 1, take: 20 })
    S->>BE: GET /api/app/master/users (Bearer)
    BE-->>S: 200 { items, total }
    S-->>H: data
    H-->>UI: options
```

---

## 8. Edge Cases

- **Debounce**: 500ms lokal agar tidak membanjiri request ke backend.
- **Empty search**: Mengembalikan halaman pertama data.
- **Data filter**: BE tidak memuat Account yang status-nya bukan `ACTIVE`. BE juga tidak memuat Account yang Role-nya punya Position system atau slug `developer`.
- **Labeling**: Karena `last_name` nullable, UI merender label dengan `first_name + (last_name ? " " + last_name : "")`.
- **Akses**: Butuh `master:user:read`. Jika 403, UI form-selector menunjukkan state "Tidak punya akses memilih user".

---

## 9. Cross-link

- BE README: [`./README.md`](./README.md)
- Konvensi: [`docs/CONVENTIONS.md`](../../../../CONVENTIONS.md)
- AUTH: [`docs/AUTH.md`](../../../../AUTH.md)
- Consumers: belum ada consumer di `apps/web`.
