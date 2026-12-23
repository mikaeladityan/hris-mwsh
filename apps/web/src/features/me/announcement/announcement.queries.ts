import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query";
import * as announcementService from "./announcement.service";

export const OWN_ANNOUNCEMENT_KEY = "me.announcement";

/** Rows per fetch of `/me/announcements` (ui.md → List loading mode; the API allows at most 20). */
export const OWN_ANNOUNCEMENT_TAKE = 10;
/** The home card shows at most five rows from one fetch (BR29). */
export const REQUIRED_CARD_TAKE = 5;

const STALE_TIME = 30_000;

export const ownAnnouncementQueries = {
    // Infinite list with an opaque cursor; the first fetch sends none (AC50).
    feed: () =>
        infiniteQueryOptions({
            queryKey: [OWN_ANNOUNCEMENT_KEY, "feed"],
            initialPageParam: undefined as string | undefined,
            queryFn: ({ pageParam }) => announcementService.list({ cursor: pageParam, take: OWN_ANNOUNCEMENT_TAKE }),
            getNextPageParam: (last) => last.next_cursor ?? undefined,
            staleTime: STALE_TIME,
        }),
    detail: (id: string) =>
        queryOptions({
            queryKey: [OWN_ANNOUNCEMENT_KEY, "detail", id],
            queryFn: () => announcementService.detail(id),
            staleTime: STALE_TIME,
        }),
    // One fetch, no paging: the home card (BR29).
    pending: () =>
        queryOptions({
            queryKey: [OWN_ANNOUNCEMENT_KEY, "pending"],
            queryFn: () => announcementService.list({ filter: "pending", take: REQUIRED_CARD_TAKE }),
            staleTime: STALE_TIME,
        }),
};
