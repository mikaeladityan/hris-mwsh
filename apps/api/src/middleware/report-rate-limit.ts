import type { MiddlewareHandler } from "hono";
import { clientIpIdentity } from "../lib/table-report.js";
import { rateLimiter } from "./rate.limit.js";

// S15: a table report takes 30 requests per minute per account and per client IP. The account budget runs first,
// then the IP budget. The IP bucket namespace is `<namespace>-ip`, so the Redis keys of each report stay as they were.
// NODE_ENV=test skips both budgets (L190). The factory lives in middleware/ because it reads rate.limit.ts,
// which reaches the auth module; lib/ stays below both (A08).
export const limitTableReports = (namespace: string): MiddlewareHandler => {
    const limitPerAccount = rateLimiter({ namespace, maxRequests: 30, interval: 60, temporaryBlockDuration: 0, enableBlocking: false });
    const limitPerIp = rateLimiter({
        namespace: `${namespace}-ip`,
        maxRequests: 30,
        interval: 60,
        temporaryBlockDuration: 0,
        enableBlocking: false,
        identify: clientIpIdentity,
    });
    return async (c, next) => {
        await limitPerAccount(c, async () => { await limitPerIp(c, next); });
    };
};
