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
