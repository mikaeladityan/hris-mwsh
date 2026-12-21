import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAtomValue } from "jotai";
import { isActAsAtom } from "@/features/auth/auth.store";
import type { ApiClientError } from "@/lib/api-error";
import type {
    QueryActAsTargetDTO,
    RequestActAsSessionStartDTO,
    ResponseActAsSessionEndDTO,
} from "@hris/shared/me/act-as/act-as.schema";
import type { ResponseActAsOpenDTO } from "./act-as.schema";
import { ACT_AS_KEY, actAsQueries } from "./act-as.queries";
import * as actAsService from "./act-as.service";

// READ
export function useActAsStatus(enabled = true) {
    const options = actAsQueries.status();
    return useQuery({ queryKey: options.queryKey, queryFn: enabled ? options.queryFn : skipToken });
}

// The targets call answers 403 ACT_AS_BLOCKED with an act-as token (own token only, A1): it runs in the own session only.
export function useActAsTargets(params: QueryActAsTargetDTO, enabled = true) {
    const options = actAsQueries.targets(params);
    const isActAs = useAtomValue(isActAsAtom);
    return useQuery({
        queryKey: options.queryKey,
        queryFn: enabled && !isActAs ? options.queryFn : skipToken,
        staleTime: options.staleTime,
    });
}

// ACTION — start, resume, end. The tab state lives in `use.act-as-session.ts`; the token stays on the BFF.
export function useActionActAs() {
    const qc = useQueryClient();
    const invalidate = () => qc.invalidateQueries({ queryKey: [ACT_AS_KEY], type: "all" });

    const start = useMutation<ResponseActAsOpenDTO, ApiClientError, RequestActAsSessionStartDTO>({
        mutationKey: [ACT_AS_KEY, "start"],
        mutationFn: (body) => actAsService.startSession(body),
        onSuccess: () => void invalidate(),
    });
    const resume = useMutation<ResponseActAsOpenDTO, ApiClientError, void>({
        mutationKey: [ACT_AS_KEY, "resume"],
        mutationFn: () => actAsService.resumeSession(),
    });
    // The BFF holds the act-as token, so the call carries no argument.
    const end = useMutation<ResponseActAsSessionEndDTO, ApiClientError, void>({
        mutationKey: [ACT_AS_KEY, "end"],
        mutationFn: () => actAsService.endSession(),
        onSuccess: () => void invalidate(),
    });

    return { start, resume, end };
}
