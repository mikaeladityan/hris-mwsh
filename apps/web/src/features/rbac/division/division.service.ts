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
        searchParams: { page: params.page, take: params.take, search: params.search, parent_id: params.parent_id, visibility: params.visibility },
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
