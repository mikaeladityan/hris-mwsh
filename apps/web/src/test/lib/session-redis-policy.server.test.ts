// T11 (session persistence): the startup warning for an evicting Redis policy (SP-BR18, flow.md → Redis durability). A warning, never a block.
import { describe, expect, it, vi } from "vitest";
import { warnOnEvictingRedisPolicy } from "@/lib/session-redis-policy.server";

const redisWith = (answer: () => Promise<unknown>) => ({ config: vi.fn(answer) });

describe("warnOnEvictingRedisPolicy", () => {
  it("is silent for noeviction", async () => {
    const warn = vi.fn();
    await warnOnEvictingRedisPolicy(redisWith(async () => ["maxmemory-policy", "noeviction"]), warn);
    expect(warn).not.toHaveBeenCalled();
  });

  it.each(["allkeys-lru", "volatile-lru", "allkeys-lfu", "volatile-ttl", "allkeys-random"])("warns once for %s and names the policy", async (policy) => {
    const warn = vi.fn();
    await warnOnEvictingRedisPolicy(redisWith(async () => ["maxmemory-policy", policy]), warn);
    expect(warn).toHaveBeenCalledTimes(1);
    expect(String(warn.mock.calls[0]?.[0])).toContain("maxmemory-policy");
    expect(String(warn.mock.calls[0]?.[0])).toContain(policy);
  });

  it("asks CONFIG GET maxmemory-policy", async () => {
    const redis = redisWith(async () => ["maxmemory-policy", "noeviction"]);
    await warnOnEvictingRedisPolicy(redis, vi.fn());
    expect(redis.config).toHaveBeenCalledWith("GET", "maxmemory-policy");
  });

  it("does not throw and warns that the value could not be checked when CONFIG is refused (managed Redis)", async () => {
    const warn = vi.fn();
    await expect(
      warnOnEvictingRedisPolicy(redisWith(async () => Promise.reject(new Error("ERR unknown command 'CONFIG'"))), warn),
    ).resolves.toBeUndefined();
    expect(warn).toHaveBeenCalledTimes(1);
    expect(String(warn.mock.calls[0]?.[0])).toMatch(/could not|cannot/i);
  });

  it("does not put the Redis error text with a secret in the warning", async () => {
    const warn = vi.fn();
    await warnOnEvictingRedisPolicy(redisWith(async () => Promise.reject(new Error("redis://:s3cretpass@host"))), warn);
    expect(JSON.stringify(warn.mock.calls)).not.toContain("s3cretpass");
  });
});
