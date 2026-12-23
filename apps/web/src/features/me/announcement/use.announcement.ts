import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import { apiErrorCode, type ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";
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
 * resets to its first fetch (no old cursor is reused, AC50), and the detail and the home card refetch. A 200 repeat is
 * the same success as a 201 (AC28). A 409 `VERSION_NOT_CURRENT` has its own notice on the page (AC25); the act-as refusal
 * has the global toast; any other error gets one toast.
 */
export function useActionAcknowledgeAnnouncement() {
    const queryClient = useQueryClient();
    const setNotif = useSetAtom(notificationAtom);
    const setError = useSetAtom(errorAtom);

    return useMutation<ResponseAnnouncementAcknowledgementDTO, ApiClientError, AcknowledgeAnnouncementInput>({
        mutationFn: ({ id, version_id, content_hash }) => announcementService.acknowledge(id, { version_id, content_hash }),
        onSuccess: () => {
            setNotif({ title: "Pengumuman", message: "Terima kasih. Konfirmasi Anda sudah tercatat." });
            // The feed is reset to its initial state, so the next visit fetches the first page with no cursor (AC50).
            // The detail and the card are only marked stale and refetch.
            return Promise.all([
                queryClient.resetQueries({ queryKey: [OWN_ANNOUNCEMENT_KEY, "feed"] }),
                queryClient.invalidateQueries({ queryKey: [OWN_ANNOUNCEMENT_KEY], type: "all" }),
            ]);
        },
        onError: (err) => {
            const code = apiErrorCode(err);
            if (code === "VERSION_NOT_CURRENT" || code === "ACT_AS_BLOCKED") return;
            setError({ message: err.message || "Konfirmasi gagal disimpan. Coba lagi." });
        },
    });
}
