import { unwrapBff } from "@/lib/bff-result";
import type {
    QueryNotificationDTO,
    ResponseNotificationDTO,
    ResponseNotificationListDTO,
    ResponseNotificationUnreadCountDTO,
} from "@/lib/contract-types";
import { notificationListFn, notificationMarkReadFn, notificationUnreadCountFn } from "./notification.functions";

// The wire carries `created_at` and `read_at` as ISO strings; the callers read them as such.
export const list = async (params: Pick<QueryNotificationDTO, "page" | "take">): Promise<ResponseNotificationListDTO> =>
    unwrapBff(await notificationListFn({ data: { query: params } }));

export const unreadCount = async (): Promise<ResponseNotificationUnreadCountDTO> =>
    unwrapBff(await notificationUnreadCountFn({ data: {} }));

// The API wrapper encodes the slug as one path segment.
export const markRead = async (slug: string): Promise<ResponseNotificationDTO> =>
    unwrapBff(await notificationMarkReadFn({ data: { params: { slug } } }));
