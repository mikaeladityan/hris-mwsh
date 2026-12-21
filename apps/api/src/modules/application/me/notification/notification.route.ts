import { Hono } from "hono";
import { validate } from "../../../../lib/validator.js";
import { forbidActAs } from "../../../../middleware/act-as.js";
import { ParamNotificationSchema, QueryNotificationSchema } from "./notification.schema.js";
import {
    countUnreadNotificationsHandler,
    listNotificationsHandler,
    markNotificationReadHandler,
} from "./notification.controller.js";

// Self-service under `me/`: no requirePerm (S01 exception). Every query is scoped to the token account (BR32).
const notificationRoute = new Hono();

notificationRoute.get("/", validate("query", QueryNotificationSchema), listNotificationsHandler);

// Static path before the dynamic `/:slug/read`.
notificationRoute.get("/unread-count", countUnreadNotificationsHandler);

// Act-as never changes the target's read state (AC45).
notificationRoute.post(
    "/:slug/read",
    forbidActAs,
    validate("param", ParamNotificationSchema),
    markNotificationReadHandler,
);

export default notificationRoute;
