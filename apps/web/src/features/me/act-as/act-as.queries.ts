import { queryOptions } from "@tanstack/react-query";
import type { QueryActAsTargetDTO } from "@/lib/contract-types";
import * as actAsService from "./act-as.service";

export const ACT_AS_KEY = "me.act-as";

export const actAsQueries = {
    status: () =>
        queryOptions({
            queryKey: [ACT_AS_KEY, "status"],
            queryFn: () => actAsService.status(),
        }),
    targets: (params: QueryActAsTargetDTO) =>
        queryOptions({
            queryKey: [ACT_AS_KEY, "targets", params],
            queryFn: () => actAsService.listTargets(params),
            staleTime: 30_000,
        }),
};
