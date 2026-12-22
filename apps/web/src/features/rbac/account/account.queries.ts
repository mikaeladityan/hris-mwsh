import { queryOptions } from "@tanstack/react-query";
import type { QueryRbacAccountDTO } from "@/lib/contract-types";
import { RBAC_KEYS } from "../rbac-keys";
import * as accountService from "./account.service";

// Account rows hold names and emails: the key carries the signed-in account id so a later
// session in the same tab never reads rows that an earlier account loaded.
export const rbacAccountQueries = {
    list: (accountScope: string, params: QueryRbacAccountDTO) =>
        queryOptions({
            queryKey: [...RBAC_KEYS.account, accountScope, "list", params] as const,
            queryFn: () => accountService.list(params),
            staleTime: 15_000,
        }),
    // The company list of one account. The dialog reads it fresh on each open.
    companies: (accountScope: string, id: string) =>
        queryOptions({
            queryKey: [...RBAC_KEYS.account, accountScope, "companies", id] as const,
            queryFn: () => accountService.companies(id),
            staleTime: 0,
        }),
};
