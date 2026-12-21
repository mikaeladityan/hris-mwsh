import { queryOptions } from "@tanstack/react-query";
import * as masterUserService from "./user.service";
import type { QueryMasterUserDTO } from "./user.schema";

const FIVE_MIN = 5 * 60_000;

export const masterUserQueries = {
    list: (params?: QueryMasterUserDTO) =>
        queryOptions({
            queryKey: ["master.user", params ?? {}],
            queryFn: () => masterUserService.list(params),
            staleTime: FIVE_MIN,
        }),
};
