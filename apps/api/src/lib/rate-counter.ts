import { redisClient } from "../config/redis.js";

// INCR and EXPIRE in one Lua script, so a crash can never leave a counter without a TTL.
// A key that already lacks a TTL (TTL -1) gets one on the next call. A later call never extends the window.
const COUNT_SCRIPT = `
local count = redis.call('INCR', KEYS[1])
local ttl = redis.call('TTL', KEYS[1])
if ttl < 0 then
  redis.call('EXPIRE', KEYS[1], ARGV[1])
  ttl = tonumber(ARGV[1])
end
return { count, ttl }
`;

export type RateCount = { count: number; ttl: number };

/** Counts one hit of `key` in a fixed window of `windowSec` seconds. `ttl` is the seconds until the window ends. */
export async function countWithinWindow(key: string, windowSec: number): Promise<RateCount> {
    const [count, ttl] = (await redisClient.eval(COUNT_SCRIPT, 1, key, String(windowSec))) as [number, number];
    return { count, ttl };
}
