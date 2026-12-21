import type { RedisOptions } from "ioredis";
import { env } from "./env.js";

export const bullConnection: RedisOptions = {
  host:     env.REDIS_HOST,
  port:     env.REDIS_PORT,
  password: env.REDIS_PASSWORD || undefined,
  db:       env.REDIS_DB,
};

const prefix = env.NODE_ENV === "test" ? "test-" : "";

export const QUEUES = {
  ACTIVITY_LOG:          `${prefix}activity-log-cleanup`,
  REFRESH_TOKEN_CLEANUP: `${prefix}refresh-token-cleanup`,
} as const;
