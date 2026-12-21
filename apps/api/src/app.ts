import { Hono } from "hono";
import { cors } from "hono/cors";
import { secureHeaders } from "hono/secure-headers";
import { logger as honoLogger } from "hono/logger";
import { compress } from "hono/compress";
import { timeout } from "hono/timeout";
import { HTTPException } from "hono/http-exception";
import { getConnInfo } from "hono/bun";

import { errorHandler } from "./middleware/error.handler.js";
import { requestId } from "./middleware/request.js";
import { sanitizer } from "./middleware/sanitizer.js";
import { createRequestLogger, type RequestLogOmission } from "./middleware/request.logger.js";
import { rateLimiter } from "./middleware/rate.limit.js";
import { logger } from "./lib/logger.js";
import { corsConfig, env } from "./config/env.js";
import prisma from "./config/prisma.js";
import { redisClient } from "./config/redis.js";
import authRoute from "./modules/auth/auth.route.js";
import appRoutes from "./modules/application/app.routes.js";

type Variables = {
    requestId: string;
    user?: { id: string; role?: string; perms?: string[]; email?: string };
};

const app = new Hono<{ Variables: Variables }>();

app.onError(errorHandler);

app.use("*", requestId);

app.use(
    "*",
    secureHeaders({
        strictTransportSecurity: "max-age=63072000; includeSubDomains; preload",
        contentSecurityPolicy: {
            defaultSrc: ["'self'"],
            scriptSrc: ["'self'"],
            styleSrc: ["'self'"],
            imgSrc: ["'self'", "data:", "https:"],
            connectSrc: ["'self'", ...corsConfig.origins],
        },
        xFrameOptions: "DENY",
        xContentTypeOptions: "nosniff",
        xXssProtection: "1; mode=block",
        referrerPolicy: "strict-origin-when-cross-origin",
    }),
);

app.use(
    "*",
    cors({
        origin: (origin) => {
            // Dev: allow all origins for ergonomics — never do this in production
            if (env.isDevelopment) return origin;
            if (corsConfig.origins.includes(origin)) return origin;
            return null;
        },
        credentials: true,
        allowMethods: corsConfig.methods,
        allowHeaders: corsConfig.allowedHeaders,
        exposeHeaders: corsConfig.exposedHeaders,
        maxAge: corsConfig.maxAge,
    }),
);

app.use("*", compress());
// BR1: the body of a credential endpoint never reaches the request log — `/api/auth/*`, the password
// change, and the admin password reset. The path decides before the route runs, so a refused,
// invalid, or unauthenticated request is covered alike.
export const OMIT_BODY: readonly RequestLogOmission[] = [
    { path: /^\/api\/auth(\/|$)/ },
    { path: /^\/api\/app\/me\/password\/?$/ },
    { path: /^\/api\/app\/users\/[^/]+\/reset-password\/?$/ },
];
app.use("*", createRequestLogger({ omitBody: OMIT_BODY }));
app.use(
    "*",
    honoLogger((str) => logger.http(str)),
);
app.use("*", timeout(60000));
app.use("*", sanitizer);
app.use(
    "*",
    rateLimiter({
        namespace: "global",
        maxRequests: env.isDevelopment || env.isTest ? 10000 : 100,
        interval: env.isDevelopment || env.isTest ? 300 : 15,
        temporaryBlockDuration: env.isDevelopment || env.isTest ? 60 : 300,
        skipPaths: ["/health"],
        enableBlocking: env.isProduction,
        enableLogging: env.isProduction,
    }),
);

app.get("/health", async (c) => {
    const checks = {
        database: false,
        redis: false,
        timestamp: new Date().toISOString(),
        requestId: c.get("requestId"),
    };

    try {
        await prisma.$queryRaw`SELECT 1`;
        checks.database = true;
    } catch (error) {
        logger.error("Database health check failed", { error });
    }

    try {
        await redisClient.ping();
        checks.redis = true;
    } catch (error) {
        logger.error("Redis health check failed", { error });
    }

    if (!checks.database || !checks.redis) {
        throw new HTTPException(503, { message: "Service Unhealthy" });
    }

    const info = getConnInfo(c);
    return c.json({
        status: "healthy",
        ...checks,
        uptime: process.uptime(),
        ip: info.remote.address,
    });
});

// Auth & infra: /api/auth (di luar /api/app, infra). Semua modul application digrup
// di app.routes.ts dan di-mount sekali di /api/app (tambah modul baru di sana, bukan di sini).
const routes = app
    .route("/api/auth", authRoute)
    .route("/api/app", appRoutes);

export type AppType = typeof routes;

app.notFound((c) =>
    c.json(
        {
            success: false,
            error: "Not Found",
            message: "The requested resource does not exist",
            code: "NOT_FOUND",
            path: c.req.path,
            method: c.req.method,
            requestId: c.get("requestId"),
        },
        404,
    ),
);

export default app;
