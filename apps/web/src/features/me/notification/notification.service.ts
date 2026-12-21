import { unwrapBff } from "@/lib/bff-result";
import type {
    QueryNotificationDTO,
    ResponseNotificationDTO,
    ResponseNotificationListDTO,
    ResponseNotificationUnreadCountDTO,
} from "@hris/shared/me/notification/notification.schema";
import { notificationListFn, notificationMarkReadFn, notificationUnreadCountFn } from "./notification.functions";

// The wire carries the dates as ISO strings; the shared DTO holds `Date`. The response is not parsed (Zod stays for
// forms), so these mappers make the DTO type true.
const toDate = (value: string | null): Date | null => (value === null ? null : new Date(value));

export const list = async (params: Pick<QueryNotificationDTO, "page" | "take">): Promise<ResponseNotificationListDTO> => {
    const result = unwrapBff(await notificationListFn({ data: { query: params } }));
    return {
        ...result,
        items: result.items.map((row) => ({ ...row, created_at: new Date(row.created_at), read_at: toDate(row.read_at) })),
    };
};

export const unreadCount = async (): Promise<ResponseNotificationUnreadCountDTO> =>
    unwrapBff(await notificationUnreadCountFn({ data: {} }));

// The API wrapper encodes the slug as one path segment.
export const markRead = async (slug: string): Promise<ResponseNotificationDTO> => {
    const row = unwrapBff(await notificationMarkReadFn({ data: { params: { slug } } }));
    return { ...row, created_at: new Date(row.created_at), read_at: toDate(row.read_at) };
};
