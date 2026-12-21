import { apiFetch } from "@/lib/api";
import type {
    QueryNotificationDTO,
    ResponseNotificationDTO,
    ResponseNotificationListDTO,
    ResponseNotificationUnreadCountDTO,
} from "@hris/shared/me/notification/notification.schema";

const BASE_PATH = "/me/notifications";

export const list = async (params: Pick<QueryNotificationDTO, "page" | "take">): Promise<ResponseNotificationListDTO> =>
    apiFetch<ResponseNotificationListDTO>(BASE_PATH, { searchParams: params });

export const unreadCount = async (): Promise<ResponseNotificationUnreadCountDTO> =>
    apiFetch<ResponseNotificationUnreadCountDTO>(`${BASE_PATH}/unread-count`);

export const markRead = async (slug: string): Promise<ResponseNotificationDTO> =>
    apiFetch<ResponseNotificationDTO>(`${BASE_PATH}/${encodeURIComponent(slug)}/read`, { method: "POST" });
