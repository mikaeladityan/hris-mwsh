import { unwrapBff } from "@/lib/bff-result";
import type {
    QueryRbacAccountDTO,
    RequestRbacAccountRoleDTO,
    ResponseRbacAccountListDTO,
} from "@/lib/contract-types";
import { accountAssignRoleFn, accountListFn } from "./account.functions";

// Gate `system:account:assign`.
export const list = async (params: QueryRbacAccountDTO): Promise<ResponseRbacAccountListDTO> =>
    unwrapBff(await accountListFn({
        data: { query: { search: params.search, role_id: params.role_id, page: params.page, take: params.take } },
    }));

// BE revokes the target's refresh tokens in the same transaction. The response body is not read.
export const assignRole = async (id: string, body: RequestRbacAccountRoleDTO): Promise<void> => {
    unwrapBff(await accountAssignRoleFn({ data: { params: { id }, body } }));
};
