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
