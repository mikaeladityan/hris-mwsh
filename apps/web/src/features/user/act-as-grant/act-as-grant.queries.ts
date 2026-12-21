import { queryOptions } from "@tanstack/react-query";
import * as grantService from "./act-as-grant.service";

export const ACT_AS_GRANT_KEY = "user.act-as-grant";

export const actAsGrantQueries = {
    detail: (accountId: string) =>
        queryOptions({
            queryKey: [ACT_AS_GRANT_KEY, accountId],
            queryFn: () => grantService.get(accountId),
        }),
};
