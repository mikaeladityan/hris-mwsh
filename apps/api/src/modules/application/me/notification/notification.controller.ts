import type { Context } from "hono";
import { sendSuccess } from "../../../../lib/api.response.js";
import { getValidated } from "../../../../lib/validator.js";
import { logActivity } from "../../../../lib/activity-logger.js";
import type { RequestUser } from "../../../../types/index.js";
import * as notificationService from "./notification.service.js";
import type { ParamNotificationDTO, QueryNotificationDTO } from "./notification.schema.js";

const reader = (c: Context): RequestUser => c.get("user") as RequestUser;

export async function listNotificationsHandler(c: Context) {
    const query = getValidated<QueryNotificationDTO>(c, "query");
    return sendSuccess(c, await notificationService.listNotifications(reader(c), query), 200);
}

export async function countUnreadNotificationsHandler(c: Context) {
    return sendSuccess(c, await notificationService.countUnreadNotifications(reader(c)), 200);
}

export async function markNotificationReadHandler(c: Context) {
    const { slug } = getValidated<ParamNotificationDTO>(c, "param");
    const { data, changed } = await notificationService.markNotificationRead(reader(c), slug);
    // A repeat on a read row changed nothing and logs nothing.
    if (changed) await logActivity(c, "UPDATE", "Notifikasi dibaca");
    return sendSuccess(c, data, 200);
}
