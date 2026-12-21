import { env } from "./config/env.js";
import { logger } from "./lib/logger.js";
import app from "./app.js";
import { closeRedisConnection, redisClient } from "./config/redis.js";
import { closeDatabase, initializeDatabase } from "./config/prisma.js";

logger.debug("Environment loaded", {
    PORT: env.PORT,
    HOSTNAME: env.HOSTNAME,
    NODE_ENV: env.NODE_ENV,
    DATABASE_URL: env.DATABASE_URL ? "defined" : "missing",
    REDIS_HOST: env.REDIS_HOST,
});

// Guard: PASETO_LOCAL_KEY must be set in non-development environments
if (!env.isDevelopment && !env.PASETO_LOCAL_KEY) {
    logger.error("PASETO_LOCAL_KEY is required in production/test. Set it in your .env file.");
    process.exit(1);
}

const server = Bun.serve({
    fetch: app.fetch,
    hostname: env.HOSTNAME,
    port: env.PORT,
});

logger.info(`Server running at http://${env.HOSTNAME}:${env.PORT}`);

const initialize = async () => {
    try {
        await initializeDatabase();
        logger.info("Database connected");

        // ioredis auto-connects on creation — ping to verify
        const pong = await redisClient.ping();
        logger.info(`Redis connected (${pong})`);
    } catch (error) {
        logger.error("Initialization failed", {
            error: error instanceof Error ? error.message : String(error),
        });
        process.exit(1);
    }
};

const shutdown = async () => {
    logger.info("Shutting down server...");
    const FORCE_EXIT_MS = 5_000;

    const cleanup = async () => {
        server.stop(true);
        await closeRedisConnection();
        await closeDatabase();
        logger.info("Shutdown complete");
    };

    const forceExit = new Promise<void>((resolve) => {
        setTimeout(() => {
            logger.warn("Forced exit after timeout");
            resolve();
        }, FORCE_EXIT_MS);
    });

    try {
        await Promise.race([cleanup(), forceExit]);
    } catch (error) {
        logger.error("Error during shutdown", {
            message: error instanceof Error ? error.message : "Unknown error",
        });
    } finally {
        process.exit(0);
    }
};

process.on("SIGINT", shutdown);
process.on("SIGTERM", shutdown);

initialize();
