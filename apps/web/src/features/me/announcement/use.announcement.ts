import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ApiClientError } from "@/lib/api-error";
import type { RequestAnnouncementAcknowledgeDTO, ResponseAnnouncementAcknowledgementDTO } from "@/lib/contract-types";
import * as announcementService from "./announcement.service";
import { OWN_ANNOUNCEMENT_KEY, ownAnnouncementQueries } from "./announcement.queries";

export function useOwnAnnouncementFeed() {
    return useInfiniteQuery(ownAnnouncementQueries.feed());
}

export function useOwnAnnouncement(id: string) {
    return useQuery(ownAnnouncementQueries.detail(id));
}

/** The home card read (BR29): one fetch, `filter=pending`, `take=5`. */
export function useRequiredAnnouncements() {
    return useQuery(ownAnnouncementQueries.pending());
}

export interface AcknowledgeAnnouncementInput extends RequestAnnouncementAcknowledgeDTO {
    id: string;
}

/**
 * Acknowledges the exact version that the screen shows. On success the whole feature key is invalidated: the feed
 * resets to its first fetch (no old cursor is reused, AC50), and the detail and the home card refetch.
 */
export function useActionAcknowledgeAnnouncement() {
    const queryClient = useQueryClient();

    return useMutation<ResponseAnnouncementAcknowledgementDTO, ApiClientError, AcknowledgeAnnouncementInput>({
        mutationFn: ({ id, version_id, content_hash }) => announcementService.acknowledge(id, { version_id, content_hash }),
        onSuccess: () => queryClient.invalidateQueries({ queryKey: [OWN_ANNOUNCEMENT_KEY], type: "all" }),
    });
}
