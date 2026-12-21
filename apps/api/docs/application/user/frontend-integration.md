# User Management — Frontend Integration

Backend: `apps/api/src/modules/application/user/`.
Frontend: `apps/web/src/features/user/`; route `/user`.
API base: `/api/app/users`.

## Contract and authorization

Schemas/DTOs come from `@hris/shared/user/user.schema`; enums from
`@hris/shared/enums`. Request derivatives are inline at consumers.
The existing local `user.schema.ts` facade remains legacy debt; new consumers
should import shared contracts directly.

Dates travel as ISO strings and shared `zDate` parses Date values.
First names are trimmed and nonempty; blank last names normalize to null.
Pagination permits take 1–500. Role options use the shared
`rbac/role/role-options.schema` contract (`ResponseRoleOptionDTO`:
`id`, `slug`, `name`, `is_system`). Roles in hidden Divisions are not in the list.

All endpoints require authentication and an active account. The success
envelope is unwrapped by `apiFetch`.

| Method | Relative path | Permission | Input | Data / status |
|---|---|---|---|---|
| GET | / | user:read | QueryUserDTO | PaginatedResponse<ResponseUserDTO, QueryUserDTO> / 200 |
| GET | /role-options | user:read | — | ResponseRoleOptionDTO[] / 200 |
| GET | /:id | user:read | GUID | ResponseUserDTO / 200 |
| POST | / | user:create | RequestUserDTO without status | ResponseUserDTO / 201 |
| PATCH | /:id/profile | user:update | first_name / last_name, partial | ResponseUserDTO / 200 |
| PATCH | /:id/role | user:update | role_id | ResponseUserDTO / 200 |
| PATCH | /:id/status | user:update | status | ResponseUserDTO / 200 |
| POST | /:id/reset-password | user:update | password | { success: true } / 200 |
| DELETE | /:id/hard | user:delete | GUID | { message: string } / 200 |

401 = unauthenticated; 403 = permission, protected-target, self-target or
delegation rejection; 422 = invalid input; 404 = missing user or Role;
409 = duplicate email, hard-delete conflict, or `ROLE_DIVISION_HIDDEN`.
Profile PATCH requires at least one defined field. Suspend/unsuspend use
status. Reset accepts an admin-supplied password without echoing it.
Hard-delete requires SUSPENDED.

Role assignment rules for `POST /` and `PATCH /:id/role`:

- System Roles (Position `is_system`) and the `developer` Role are rejected
  for every actor (403). Assign them through RBAC only.
- Delegation: a non-system actor can assign only a Role whose keys the actor
  holds now in the DB. Otherwise the API returns 403 with the missing keys.
- A Role in a hidden Division returns 409 with code `ROLE_DIVISION_HIDDEN`.
- `PATCH /:id/role` revokes the refresh tokens of the target account.

The old Position-based options and assign paths are removed. See [README §0.1](README.md#01-permission-guard-sejak-2026-07-15).
The response field `position` is now `role: { id, slug, name, is_system }`.

## Current source excerpts

These excerpts reflect implementation, not proof of complete coverage.
The list parser validates items but casts pagination metadata and maps
non-array items to an empty list; complete envelope validation remains a gap.

### packages/shared/src/user/user.schema.ts

```ts
import { z } from "zod";
import { zDate, zQueryNumber } from "../lib/boundary.js";
import { STATUS } from "../enums.js";

export const RequestUserSchema = z.object({
  email: z
    .string({ message: "Email harus berupa teks" })
    .email("Format email tidak valid")
    .max(100, "Email maksimal 100 karakter")
    .transform((v) => v.toLowerCase()),
  password: z
    .string({ message: "Password harus berupa teks" })
    .min(8, "Password minimal 8 karakter")
    .max(128, "Password maksimal 128 karakter")
    .regex(/[A-Z]/, "Password harus memiliki setidaknya satu huruf besar")
    .regex(/[a-z]/, "Password harus memiliki setidaknya satu huruf kecil")
    .regex(/[0-9]/, "Password harus memiliki setidaknya satu angka")
    .regex(
      /[^A-Za-z0-9]/,
      "Password harus memiliki setidaknya satu karakter spesial",
    ),
  role_id: z
    .string({ message: "Jabatan wajib dipilih" })
    .guid("ID jabatan tidak valid"),
  first_name: z
    .string({ message: "Nama depan harus berupa teks" })
    .trim()
    .min(1, "Nama depan tidak boleh kosong")
    .max(100, "Nama depan maksimal 100 karakter"),
  last_name: z
    .string({ message: "Nama belakang harus berupa teks" })
    .trim()
    .max(100, "Nama belakang maksimal 100 karakter")
    .transform((value) => value === "" ? null : value)
    .nullable()
    .optional(),
  status: z.enum(STATUS, {
    message: "Status tidak valid",
  }),
});
export type RequestUserDTO = z.input<typeof RequestUserSchema>;

export const ResponseUserSchema = z.object({
  id: z.string({ message: "ID harus berupa teks" }).guid(),
  email: z.string({ message: "Email harus berupa teks" }),
  status: z.enum(STATUS, {
    message: "Status tidak valid",
  }),
  is_restricted: z.boolean({ message: "is_restricted harus berupa boolean" }),
  role: z.object({
    id: z.string().guid(),
    slug: z.string(),
    name: z.string(),
    is_system: z.boolean(),
  }),
  profile: z.object({
    first_name: z.string(),
    last_name: z.string().nullable(),
    photo: z.string().nullable(),
    phone: z.string().nullable(),
    whatsapp: z.string().nullable(),
  }),
  created_at: zDate,
  updated_at: zDate,
});
export type ResponseUserDTO = z.infer<typeof ResponseUserSchema>;

export const QueryUserSchema = z.object({
  search: z.string({ message: "Pencarian harus berupa teks" }).optional(),
  role_id: z
    .string({ message: "Jabatan wajib dipilih" })
    .guid("ID jabatan tidak valid")
    .optional(),
  status: z
    .enum(STATUS, { message: "Status tidak valid" })
    .optional(),
  page: zQueryNumber
    .pipe(z.number().int().min(1))
    .default(1)
    .optional(),
  take: zQueryNumber
    .pipe(z.number().int().min(1).max(500))
    .default(20)
    .optional(),
});
export type QueryUserDTO = z.infer<typeof QueryUserSchema>;

export const ParamUserSchema = z.object({
  id: z.guid({ message: "ID harus berupa teks" }),
});
export type ParamUserDTO = z.infer<typeof ParamUserSchema>;
```

### apps/web/src/features/user/user.service.ts

```ts
import { apiFetch } from "@/lib/api";
import type { PaginatedResponse } from "@hris/shared";
import type {
    QueryUserDTO,
    ResponseUserDTO,
} from "./user.schema";
import { ResponseUserSchema } from "./user.schema";
import type { RequestUserDTO } from "./user.schema";

type ResponseUserListDTO = PaginatedResponse<ResponseUserDTO, QueryUserDTO>;

const BASE = "/users";

export const list = async (params: QueryUserDTO = {}): Promise<ResponseUserListDTO> => {
    const payload: unknown = await apiFetch(BASE, {
        searchParams: {
            search: params.search,
            role_id: params.role_id,
            status: params.status,
            page: params.page as number | undefined,
            take: params.take as number | undefined,
        },
    });
    if (!payload || typeof payload !== "object" || !("items" in payload)) {
        throw new Error("Respons daftar user tidak valid");
    }
    const value = payload as Record<string, unknown>;
    return {
        ...(value as Omit<ResponseUserListDTO, "items">),
        items: Array.isArray(value.items) ? value.items.map((item) => ResponseUserSchema.parse(item)) : [],
    };
};

export const detail = async (id: string): Promise<ResponseUserDTO> =>
    ResponseUserSchema.parse(await apiFetch<unknown>(`${BASE}/${id}`));

export const create = async (body: Omit<RequestUserDTO, "status">): Promise<ResponseUserDTO> =>
    ResponseUserSchema.parse(await apiFetch<unknown>(BASE, { method: "POST", json: body }));

export const updateProfile = (
    id: string,
    body: Partial<Pick<RequestUserDTO, "first_name" | "last_name">>,
): Promise<ResponseUserDTO> =>
    apiFetch<unknown>(`${BASE}/${id}/profile`, { method: "PATCH", json: body }).then((value) => ResponseUserSchema.parse(value));

export const changeRole = (
    id: string,
    body: Pick<RequestUserDTO, "role_id">,
): Promise<ResponseUserDTO> =>
    apiFetch<unknown>(`${BASE}/${id}/role`, { method: "PATCH", json: body }).then((value) => ResponseUserSchema.parse(value));

export const changeStatus = (
    id: string,
    body: Pick<RequestUserDTO, "status">,
): Promise<ResponseUserDTO> =>
    apiFetch<unknown>(`${BASE}/${id}/status`, { method: "PATCH", json: body }).then((value) => ResponseUserSchema.parse(value));

export const resetPassword = (id: string, password: string): Promise<{ success: true }> =>
    apiFetch<{ success: true }>(`${BASE}/${id}/reset-password`, {
        method: "POST",
        json: { password },
    });

export const hardDelete = (id: string): Promise<{ message: string }> =>
    apiFetch(`${BASE}/${id}/hard`, { method: "DELETE" });
```

### apps/web/src/features/user/user.queries.ts

```ts
import { queryOptions } from "@tanstack/react-query";
import * as userService from "./user.service";
import type { QueryUserDTO } from "./user.schema";

export const userQueries = {
    list: (params: QueryUserDTO = {}) =>
        queryOptions({
            queryKey: ["user.list", params],
            queryFn: () => userService.list(params),
        }),
    detail: (id: string) =>
        queryOptions({
            queryKey: ["user.detail", id],
            queryFn: () => userService.detail(id),
        }),
};
```

### apps/web/src/features/user/user.role.ts

```ts
import { queryOptions, useQuery } from "@tanstack/react-query";
import { apiFetch } from "@/lib/api";
import { ResponseRoleOptionSchema, type ResponseRoleOptionDTO } from "@hris/shared/rbac/role/role-options.schema";

export const ROLE_OPTIONS_QUERY_KEY = ["user.role-options"] as const;

export const listRoleOptions = async (): Promise<ResponseRoleOptionDTO[]> => {
    const response: unknown = await apiFetch("/users/role-options");
    return ResponseRoleOptionSchema.array().parse(response);
};

export const toRoleSelectOptions = (items: readonly ResponseRoleOptionDTO[]): { value: string; label: string }[] =>
    items.map((role) => ({ value: role.id, label: role.name }));

export const roleOptionQueries = {
    options: () =>
        queryOptions({
            queryKey: ROLE_OPTIONS_QUERY_KEY,
            queryFn: listRoleOptions,
            staleTime: 5 * 60 * 1000,
        }),
};

/** Role dropdown options `{ value, label }` for `SelectForm` / `SelectFilter`. */
export function useRoleOptions() {
    const { data, isLoading } = useQuery(roleOptionQueries.options());
    return { options: toRoleSelectOptions(data ?? []), isLoading };
}
```

### apps/web/src/features/user/use.user.ts

```ts
import { useCallback, useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useSetAtom } from "jotai";
import { errorAtom, notificationAtom } from "@/shared/store";
import type { ApiClientError } from "@/lib/api";
import { FetchError } from "@/lib/utils/error";
import { useDebounce } from "@/shared/hooks";
import { userQueries } from "./user.queries";
import * as userService from "./user.service";
import { invalidateKeys, RBAC_KEYS } from "@/features/rbac/rbac-keys";
import type {
    QueryUserDTO,
    ResponseUserDTO,
} from "./user.schema";
import type { RequestUserDTO } from "./user.schema";

// `useSearch` resolves `from` against the route ID (group included);
// `useNavigate` resolves `from` against the fullPath (group stripped).
const ROUTE_ID = "/(application)/user/";
const ROUTE_PATH = "/user/";

// A new account or a Role change moves account counts in the RBAC chart, Role sheets and RBAC account lists.
const RBAC_ACCOUNT_VIEWS = [RBAC_KEYS.division, RBAC_KEYS.role, RBAC_KEYS.account] as const;

// 6.1 READ
export function useUserList(params: QueryUserDTO = {}) {
    return useQuery(userQueries.list(params));
}

export function useUserDetail(id: string) {
    return useQuery(userQueries.detail(id));
}

// 6.2 WRITE — create + update profile
export function useFormUser(id?: string) {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const invalidate = () => qc.invalidateQueries({ queryKey: ["user.list"], type: "all" });

    const create = useMutation<ResponseUserDTO, ApiClientError, Omit<RequestUserDTO, "status">>({
        mutationFn: (body) => userService.create(body),
        onSuccess: () => {
            setNotif({ title: "Tambah User", message: "User berhasil dibuat" });
            invalidate();
            invalidateKeys(qc, RBAC_ACCOUNT_VIEWS);
        },
        onError: (err) => setErr({ message: err.message }),
    });

    const updateProfile = useMutation<
        ResponseUserDTO,
        ApiClientError,
        Partial<Pick<RequestUserDTO, "first_name" | "last_name">>
    >({
        mutationFn: (body) => {
            if (!id) throw new Error("id required");
            return userService.updateProfile(id, body);
        },
        onSuccess: () => {
            setNotif({ title: "Update Profil", message: "Profil berhasil diperbarui" });
            if (id) qc.invalidateQueries({ queryKey: ["user.detail", id], type: "all" });
            invalidate();
        },
        onError: (err) => setErr({ message: err.message }),
    });

    return { create, updateProfile };
}

// 6.3 ACTION — changeRole, changeStatus, resetPassword, hardDelete
export function useActionUser(id: string) {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const invalidate = () => {
        qc.invalidateQueries({ queryKey: ["user.list"], type: "all" });
        qc.invalidateQueries({ queryKey: ["user.detail", id], type: "all" });
    };

    const changeRole = useMutation<
        ResponseUserDTO,
        ApiClientError,
        Pick<RequestUserDTO, "role_id">
    >({
        mutationFn: (body) => userService.changeRole(id, body),
        onSuccess: () => {
            setNotif({ title: "Ganti Jabatan", message: "Jabatan berhasil diubah" });
            invalidate();
            invalidateKeys(qc, RBAC_ACCOUNT_VIEWS);
        },
        onError: (err) => setErr({ message: err.message }),
    });

    const changeStatus = useMutation<
        ResponseUserDTO,
        ApiClientError,
        Pick<RequestUserDTO, "status">
    >({
        mutationFn: (body) => userService.changeStatus(id, body),
        onSuccess: () => {
            setNotif({ title: "Ubah Status", message: "Status berhasil diubah" });
            invalidate();
        },
        onError: (err) => setErr({ message: err.message }),
    });

    // Caller generates the temp password, shows it ONCE; intentionally no notif here.
    const resetPassword = useMutation<{ success: true }, ApiClientError, string>({
        mutationFn: (password) => userService.resetPassword(id, password),
        onError: (err) => FetchError(err, setErr),
    });

    const hardDelete = useMutation<{ message: string }, ApiClientError, void>({
        mutationFn: () => userService.hardDelete(id),
        onSuccess: () => {
            setNotif({ title: "Hapus Permanen", message: "User dihapus secara permanen" });
            invalidate();
        },
        onError: (err) => FetchError(err, setErr),
    });

    return { changeRole, changeStatus, resetPassword, hardDelete };
}

// 6.4 TableState — URL state via TanStack Router
export function useUserTableState() {
    const navigate = useNavigate({ from: ROUTE_PATH });
    const search = useSearch({ from: ROUTE_ID });
    const patch = useCallback(
        (next: Partial<QueryUserDTO>) =>
            navigate({
                from: ROUTE_PATH,
                search: (prev: QueryUserDTO) => ({ ...prev, ...next }),
            }),
        [navigate],
    );

    const [searchInput, setSearchInput] = useState(search.search ?? "");
    const debouncedSearch = useDebounce(searchInput, 500);
    useEffect(() => {
        patch({ search: debouncedSearch || undefined, page: 1 });
    }, [debouncedSearch, patch]);

    const queryParams = useMemo<QueryUserDTO>(
        () => ({
            take: search.take ?? 20,
            page: search.page ?? 1,
            search: search.search,
            role_id: search.role_id,
            status: search.status,
        }),
        [search],
    );

    return {
        search: searchInput,
        setSearch: setSearchInput,
        status: search.status,
        roleId: search.role_id,
        page: search.page ?? 1,
        take: search.take ?? 20,
        queryParams,
        setPage: (p: number) => patch({ page: p }),
        setPageSize: (t: number) => patch({ take: t, page: 1 }),
        setStatus: (s?: QueryUserDTO["status"]) => patch({ status: s, page: 1 }),
        setRole: (rid?: string) => patch({ role_id: rid, page: 1 }),
    };
}

// 6.5 Query-wrapper — bundle list + derived totals for the page consumer
export function useUserQuery(params: QueryUserDTO) {
    const q = useUserList(params);
    return {
        items: q.data?.items ?? [],
        total: q.data?.total ?? 0,
        isLoading: q.isLoading,
        isFetching: q.isFetching,
        isError: q.isError,
    };
}
```

## UI integration and verification

The route guards user:read and prefetches the shared userQueries.list factory.
Create controls require user:create; update controls require user:update;
hard-delete controls require user:delete. Role lookup requires user:read.
List/detail invalidation uses type: "all"; dialogs map server validation through
handleApiFormError. Create and Role changes also invalidate the RBAC query roots
`rbac.division`, `rbac.role` and `rbac.account`. List excludes the actor and developer accounts, while
protected accounts are marked restricted.

```mermaid
sequenceDiagram
    participant Page
    participant Hook
    participant Service
    participant API
    Page->>Hook: authorized submit
    Hook->>Service: shared request DTO
    Service->>API: authenticated request
    API-->>Service: response envelope / error
    Service-->>Hook: parsed response / error
    Hook-->>Page: invalidate queries / form error
```

Real-response integration tests and applicable browser checks remain required
evidence. Generic user pickers use the [master selector](../master/user/frontend-integration.md).

## References

- [Backend contract](README.md)
- [Conventions](../../CONVENTIONS.md)
- [Authentication](../../auth/README.md)
- [Self-service](../me/frontend-integration.md)
- Postman collection: belum ada untuk HRIS. Buat saat dibutuhkan.
