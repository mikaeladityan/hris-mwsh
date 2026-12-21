import type { Prisma } from "@prisma/client";
import prisma from "../../../../config/prisma.js";
import { NotFoundError } from "../../../../lib/errors.js";
import { GetPagination } from "../../../../lib/utils/pagination.js";
import type { RequestUser } from "../../../../types/index.js";
import type {
    QueryNotificationDTO,
    ResponseNotificationDTO,
    ResponseNotificationListDTO,
    ResponseNotificationUnreadCountDTO,
} from "./notification.schema.js";

type Reader = Pick<RequestUser, "id">;

/** BR32 scope filter: every query reads only the rows of the token account. */
const scopeWhere = (reader: Reader): Prisma.NotificationWhereInput => ({ account_id: reader.id });

const notificationSelect = {
    slug: true, type: true, title: true, message: true, link: true, created_at: true, read_at: true,
} satisfies Prisma.NotificationSelect;

type NotificationRow = Prisma.NotificationGetPayload<{ select: typeof notificationSelect }>;

const toNotification = (row: NotificationRow): ResponseNotificationDTO => ({
    slug: row.slug,
    type: row.type,
    title: row.title,
    message: row.message,
    link: row.link,
    created_at: row.created_at,
    read_at: row.read_at,
});

export async function listNotifications(reader: Reader, query: QueryNotificationDTO): Promise<ResponseNotificationListDTO> {
    const where = scopeWhere(reader);
    const { skip, take } = GetPagination(query.page, query.take);
    const [rows, total] = await Promise.all([
        prisma.notification.findMany({ where, select: notificationSelect, orderBy: [{ created_at: "desc" }, { id: "desc" }], skip, take }),
        prisma.notification.count({ where }),
    ]);
    return { items: rows.map(toNotification), total, page: query.page, take };
}

export async function countUnreadNotifications(reader: Reader): Promise<ResponseNotificationUnreadCountDTO> {
    return { unread_count: await prisma.notification.count({ where: { ...scopeWhere(reader), read_at: null } }) };
}

/**
 * Mark one own notification read. `updateMany` with `read_at: null` is the atomic guard: a repeat changes nothing and the row keeps
 * its first `read_at` (no check-then-act race). `changed` tells the controller whether to log the activity.
 * A slug outside the own rows is a 404 (AB4, AB6).
 */
export async function markNotificationRead(reader: Reader, slug: string): Promise<{ data: ResponseNotificationDTO; changed: boolean }> {
    const where = { ...scopeWhere(reader), slug };
    const updated = await prisma.notification.updateMany({ where: { ...where, read_at: null }, data: { read_at: new Date() } });
    const row = await prisma.notification.findFirst({ where, select: notificationSelect });
    if (!row) throw notificationNotFound();
    return { data: toNotification(row), changed: updated.count === 1 };
}

const notificationNotFound = (): NotFoundError => new NotFoundError("Notifikasi tidak ditemukan");
