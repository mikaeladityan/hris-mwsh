import { Hono } from "hono";
import rbacRoute from "./rbac/rbac.route.js";
import masterRoute from "./master/master.route.js";
import meRoute from "./me/me.route.js";
import userRoute from "./user/user.route.js";
import activityLogRoute from "./activity-log/activity-log.route.js";
import { authenticate } from "../../middleware/auth.js";
import { requireActive } from "../../middleware/active.js";

// Chained so the typed registrations reach AppType; every mount keeps its path.
const appRoutes = new Hono()
    .use(authenticate)
    .use(requireActive)
    .route("/rbac", rbacRoute)
    .route("/master", masterRoute)
    .route("/me", meRoute)
    .route("/users", userRoute)
    .route("/activity-logs", activityLogRoute);

export default appRoutes;
