import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query";
import { nextListPage } from "@hris/shared/lib/boundary";
import * as notificationService from "./notification.service";

// Page size of the bell list; the API default is the list take default of ADR 0026.
const NOTIFICATION_LIST_TAKE_DEFAULT = 50;

/** Page size of the employee shell page `/me/notifications` (schedule ui.md: paged 25, BR35). */
export const NOTIFICATION_PAGE_TAKE = 25;

export const NOTIFICATION_KEY = "me.notification";

const LIST_STALE_TIME = 30_000;
const COUNT_POLL_MS = 60_000;

export const notificationQueries = {
    // The bell badge. It overrides the global `refetchOnWindowFocus: false` (ui.md → States).
    count: () =>
        queryOptions({
            queryKey: [NOTIFICATION_KEY, "count"],
            queryFn: () => notificationService.unreadCount(),
            refetchInterval: COUNT_POLL_MS,
            refetchOnWindowFocus: true,
        }),
    list: () =>
        infiniteQueryOptions({
            queryKey: [NOTIFICATION_KEY, "list"],
            initialPageParam: 1,
            queryFn: ({ pageParam }) =>
                notificationService.list({ page: pageParam, take: NOTIFICATION_LIST_TAKE_DEFAULT }),
            getNextPageParam: (last) => nextListPage(last),
            staleTime: LIST_STALE_TIME,
        }),
    // One page of the shell page `/me/notifications`. The page number is part of the key, so cached pages never mix (FD05).
    page: (page: number) =>
        queryOptions({
            queryKey: [NOTIFICATION_KEY, "page", { page, take: NOTIFICATION_PAGE_TAKE }],
            queryFn: () => notificationService.list({ page, take: NOTIFICATION_PAGE_TAKE }),
            staleTime: LIST_STALE_TIME,
        }),
};
