import { unwrapBff } from "@/lib/bff-result";
import type {
    QueryNotificationDTO,
    ResponseNotificationDTO,
    ResponseNotificationListDTO,
    ResponseNotificationUnreadCountDTO,
} from "@hris/shared/me/notification/notification.schema";
import { notificationListFn, notificationMarkReadFn, notificationUnreadCountFn } from "./notification.functions";

export const list = async (params: Pick<QueryNotificationDTO, "page" | "take">): Promise<ResponseNotificationListDTO> =>
    unwrapBff(await notificationListFn({ data: { query: params } })) as unknown as ResponseNotificationListDTO;

export const unreadCount = async (): Promise<ResponseNotificationUnreadCountDTO> =>
    unwrapBff(await notificationUnreadCountFn({ data: {} })) as unknown as ResponseNotificationUnreadCountDTO;

// The API wrapper encodes the slug as one path segment.
export const markRead = async (slug: string): Promise<ResponseNotificationDTO> =>
    unwrapBff(await notificationMarkReadFn({ data: { params: { slug } } })) as unknown as ResponseNotificationDTO;
