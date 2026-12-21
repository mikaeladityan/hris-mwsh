import { unwrapBff } from "@/lib/bff-result";
import {
    ResponseRbacAccountListSchema,
    type QueryRbacAccountDTO,
    type RequestRbacAccountRoleDTO,
    type ResponseRbacAccountListDTO,
} from "@hris/shared/rbac/account/account.schema";
import { parseRbacResponse } from "../rbac-response";
import { accountAssignRoleFn, accountListFn } from "./account.functions";

// Gate `system:account:assign`. The parse drops every field outside the contract (no password, token or status).
export const list = async (params: QueryRbacAccountDTO): Promise<ResponseRbacAccountListDTO> =>
    parseRbacResponse(ResponseRbacAccountListSchema, unwrapBff(await accountListFn({
        data: { query: { search: params.search, role_id: params.role_id, page: params.page, take: params.take } },
    })));

// BE revokes the target's refresh tokens in the same transaction. The response body is not read.
export const assignRole = async (id: string, body: RequestRbacAccountRoleDTO): Promise<void> => {
    unwrapBff(await accountAssignRoleFn({ data: { params: { id }, body } }));
};
