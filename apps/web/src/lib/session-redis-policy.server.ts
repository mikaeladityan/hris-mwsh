// A startup check of the session Redis (SP-BR18, flow.md → Redis durability). A warning, never a block: the release
// checklist owns the hard check. A Redis that evicts keys can delete a live session and sign a person out.

/** The one ioredis call that the check needs. */
export interface RedisConfigLike {
  config(get: "GET", name: string): Promise<unknown>;
}

const POLICY = "maxmemory-policy";
const REQUIRED = "noeviction";

/** `CONFIG GET` answers `[name, value]`. */
const policyOf = (answer: unknown): string | undefined =>
  Array.isArray(answer) && typeof answer[1] === "string" ? answer[1] : undefined;

/** Never throws. The warning has no Redis URL, no password, and no error text. */
export async function warnOnEvictingRedisPolicy(redis: RedisConfigLike, warn: (message: string) => void): Promise<void> {
  let policy: string | undefined;
  try {
    policy = policyOf(await redis.config("GET", POLICY));
  } catch {
    // Managed Redis often forbids CONFIG. The release checklist checks the provider setting instead.
    warn(`Session Redis: ${POLICY} could not be checked (CONFIG is refused). Check it in the provider console: it must be ${REQUIRED}.`);
    return;
  }
  if (policy !== undefined && policy !== REQUIRED) {
    warn(`Session Redis: ${POLICY} is ${policy}. It must be ${REQUIRED}, or a memory limit can sign people out.`);
  }
}
