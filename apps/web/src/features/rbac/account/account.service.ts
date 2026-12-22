import { unwrapBff } from "@/lib/bff-result";
import type {
    QueryRbacAccountDTO,
    RequestRbacAccountCompaniesDTO,
    RequestRbacAccountRoleDTO,
    ResponseRbacAccountCompaniesDTO,
    ResponseRbacAccountListDTO,
} from "@/lib/contract-types";
import { accountAssignRoleFn, accountCompaniesFn, accountListFn, accountReplaceCompaniesFn } from "./account.functions";

// Gate `system:account:assign`.
export const list = async (params: QueryRbacAccountDTO): Promise<ResponseRbacAccountListDTO> =>
    unwrapBff(await accountListFn({
        data: { query: { search: params.search, role_id: params.role_id, page: params.page, take: params.take } },
    }));

// BE revokes the target's refresh tokens in the same transaction. The response body is not read.
export const assignRole = async (id: string, body: RequestRbacAccountRoleDTO): Promise<void> => {
    unwrapBff(await accountAssignRoleFn({ data: { params: { id }, body } }));
};

// Company access of one account (ADR 0035). Gate `system:account:assign`.
export const companies = async (id: string): Promise<ResponseRbacAccountCompaniesDTO> =>
    unwrapBff(await accountCompaniesFn({ data: { params: { id } } }));

// Replaces the whole list (0–100 ids). The change applies on the next request of the account.
export const replaceCompanies = async (
    id: string,
    body: RequestRbacAccountCompaniesDTO,
): Promise<ResponseRbacAccountCompaniesDTO> => unwrapBff(await accountReplaceCompaniesFn({ data: { params: { id }, body } }));
