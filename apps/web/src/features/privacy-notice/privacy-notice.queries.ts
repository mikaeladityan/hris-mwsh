import { queryOptions } from "@tanstack/react-query";
import type { QueryPrivacyNoticeVersionListDTO } from "@/lib/contract-types";
import * as privacyNoticeService from "./privacy-notice.service";

/** Root of every privacy notice query key; a mutation invalidates this root (FD05). */
export const PRIVACY_NOTICE_KEY = ["privacy-notice"] as const;

// `ui.md` → List loading mode: the list and the version (steps and history, full) have staleTime 30 s.
const STALE_TIME = 30_000;

export const privacyNoticeQueries = {
    list: (params: QueryPrivacyNoticeVersionListDTO) =>
        queryOptions({
            queryKey: [...PRIVACY_NOTICE_KEY, "list", params] as const,
            queryFn: () => privacyNoticeService.list(params),
            staleTime: STALE_TIME,
        }),
    detail: (id: string) =>
        queryOptions({
            queryKey: [...PRIVACY_NOTICE_KEY, "detail", id] as const,
            queryFn: () => privacyNoticeService.detail(id),
            staleTime: STALE_TIME,
        }),
    /** The status of the signed-in employee (endpoint 9). It stays under the same root, so every save marks it stale. */
    mine: () =>
        queryOptions({
            queryKey: [...PRIVACY_NOTICE_KEY, "me"] as const,
            queryFn: () => privacyNoticeService.mine(),
            staleTime: STALE_TIME,
        }),
};
