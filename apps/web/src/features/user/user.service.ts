import { apiFetch } from "@/lib/api";
import { ResponseRoleOptionSchema, type ResponseRoleOptionDTO } from "@hris/shared/rbac/role/role-options.schema";
import type { PaginatedResponse } from "@hris/shared";
import type {
    QueryUserDTO,
    ResponseUserDTO,
} from "./user.schema";
import { ResponseUserSchema } from "./user.schema";
import type { RequestUserDTO } from "./user.schema";
import { ResponseUserListItemSchema, type ResponseUserListItemDTO } from "@hris/shared/user/act-as-grant.schema";

type ResponseUserListDTO = PaginatedResponse<ResponseUserListItemDTO, QueryUserDTO>;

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
        items: Array.isArray(value.items) ? value.items.map((item) => ResponseUserListItemSchema.parse(item)) : [],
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

/** Role choices for the user screens (`GET /users/role-options`). */
export const listRoleOptions = async (): Promise<ResponseRoleOptionDTO[]> => {
    const response: unknown = await apiFetch(`${BASE}/role-options`);
    return ResponseRoleOptionSchema.array().parse(response);
};
