import { Hono } from "hono";
import { env } from "../../config/env.js";
import { originGuard } from "../../middleware/origin.js";
import { authenticate } from "../../middleware/auth.js";
import { rateLimiter } from "../../middleware/rate.limit.js";
import { validate } from "../../lib/validator.js";
import { RequestLoginSchema, RequestRefreshSchema } from "./auth.schema.js";
import {
    loginHandler,
    refreshHandler,
    logoutHandler,
    meHandler,
} from "./auth.controller.js";
import type { RequestUser } from "../../types/index.js";

type Variables = { user: RequestUser };

const authRoute = new Hono<{ Variables: Variables }>();

authRoute.post('/login',    validate('json', RequestLoginSchema),                            loginHandler);
authRoute.post('/refresh',  rateLimiter({ namespace: "auth-refresh", maxRequests: 60, interval: 60, temporaryBlockDuration: 120, enableBlocking: env.isProduction }), originGuard, validate('json', RequestRefreshSchema), refreshHandler);
authRoute.post('/logout',   originGuard, validate('json', RequestRefreshSchema),             logoutHandler);
authRoute.get("/me", authenticate, meHandler);

export default authRoute;
