import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ApiClientError } from "@/lib/api-error";
import type { ResponseNotificationDTO } from "@/lib/contract-types";
import * as notificationService from "./notification.service";
import { NOTIFICATION_KEY, notificationQueries } from "./notification.queries";

export function useNotificationCount() {
    return useQuery(notificationQueries.count());
}

export function useNotificationList() {
    return useInfiniteQuery(notificationQueries.list());
}

/** One page of the notifications of the shell page `/me/notifications`. */
export function useNotificationPage(page: number) {
    return useQuery(notificationQueries.page(page));
}

/** Marks one own row read. A failure shows no toast: the next refresh shows the server state (ui.md). */
export function useActionNotificationRead() {
    const queryClient = useQueryClient();

    return useMutation<ResponseNotificationDTO, ApiClientError, string>({
        mutationFn: (slug) => notificationService.markRead(slug),
        onSuccess: () => queryClient.invalidateQueries({ queryKey: [NOTIFICATION_KEY], type: "all" }),
    });
}
