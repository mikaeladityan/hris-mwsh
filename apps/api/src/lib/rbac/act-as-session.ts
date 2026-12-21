import { randomBytes } from "node:crypto";
import { redisClient } from "../../config/redis.js";
import { logActivityFor } from "../activity-logger.js";

/**
 * The act-as session store (ADR 0007, docs/modules/act-as/data.md → Session store).
 * One Redis key per actor. The session is valid until `expires_at`; the key TTL only cleans up.
 */
export const ACT_AS_SESSION_MAX_MS = 60 * 60 * 1000;
const CLEANUP_TTL_SEC = 86_400;

export type ActAsSession = {
    sid: string;
    target_account_id: string;
    started_at: string;
    expires_at: string;
};

const sessionKey = (actorId: string) => `act-as:session:${actorId}`;

// SET replaces the key and returns the old value in one step, so a replaced session is reported once.
const START_SCRIPT = `
local old = redis.call('GET', KEYS[1])
redis.call('SET', KEYS[1], ARGV[1], 'EX', ARGV[2])
return old
`;

// Delete the key only when its session still has this sid. A new start or a parallel end wins by order.
const END_SCRIPT = `
local value = redis.call('GET', KEYS[1])
if not value then return 0 end
local ok, session = pcall(cjson.decode, value)
if not ok or type(session) ~= 'table' or session.sid ~= ARGV[1] then return 0 end
return redis.call('DEL', KEYS[1])
`;

function parseSession(value: string | null): ActAsSession | null {
    if (!value) return null;
    try {
        const parsed = JSON.parse(value) as Partial<ActAsSession>;
        if (!parsed.sid || !parsed.target_account_id || !parsed.started_at || !parsed.expires_at) return null;
        return parsed as ActAsSession;
    } catch {
        return null;
    }
}

export async function readActAsSession(actorId: string): Promise<ActAsSession | null> {
    return parseSession(await redisClient.get(sessionKey(actorId)));
}

/** Stores a new session of at most 60 minutes. `replaced` is the old session of the actor, once. */
export async function startActAsSession(
    actorId: string,
    targetAccountId: string,
    now: Date = new Date(),
): Promise<{ session: ActAsSession; replaced: ActAsSession | null }> {
    const session: ActAsSession = {
        sid: randomBytes(16).toString("hex"),
        target_account_id: targetAccountId,
        started_at: now.toISOString(),
        expires_at: new Date(now.getTime() + ACT_AS_SESSION_MAX_MS).toISOString(),
    };
    const ttlSec = Math.ceil(ACT_AS_SESSION_MAX_MS / 1000) + CLEANUP_TTL_SEC;
    const old = (await redisClient.eval(START_SCRIPT, 1, sessionKey(actorId), JSON.stringify(session), String(ttlSec))) as string | null;
    return { session, replaced: parseSession(old) };
}

/** True only for the one call that deletes the key. False for an old `sid` or a missing key. */
export async function endActAsSession(actorId: string, sid: string): Promise<boolean> {
    return (await redisClient.eval(END_SCRIPT, 1, sessionKey(actorId), sid)) === 1;
}

export type ActAsEndReason = "diganti" | "waktu habis" | "tidak berhak lagi";

/**
 * Ends the session and writes its end entry (BR11). Only the call that deletes the key writes the
 * entry, so two parallel end paths write one (PLAN r1 F1). Returns whether this call ended it.
 */
export async function endActAsSessionLogged(input: {
    actorId: string;
    actorEmail: string;
    targetEmail: string;
    sid: string;
    reason?: ActAsEndReason;
}): Promise<boolean> {
    const ended = await endActAsSession(input.actorId, input.sid);
    if (ended) {
        const suffix = input.reason ? ` (${input.reason})` : "";
        await logActivityFor(input.actorEmail, "LOGOUT", `Selesai act-as sebagai ${input.targetEmail}${suffix}`);
    }
    return ended;
}
