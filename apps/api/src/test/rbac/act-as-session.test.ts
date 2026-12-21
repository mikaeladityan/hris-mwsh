import { afterEach, describe, expect, test } from "bun:test";
import { redisClient } from "../../config/redis.js";
import {
    ACT_AS_SESSION_MAX_MS,
    endActAsSession,
    readActAsSession,
    startActAsSession,
} from "../../lib/rbac/act-as-session.js";

// ADR 0007: one Redis key per actor; compare-and-delete on `sid` (PLAN r1 F1).
const actor = `00000000-0000-4000-8000-${String(Date.now()).slice(-12).padStart(12, "0")}`;
const target = "11111111-1111-4111-8111-111111111111";
const target2 = "22222222-2222-4222-8222-222222222222";
const key = `act-as:session:${actor}`;

afterEach(async () => {
    await redisClient.del(key);
});

describe("start", () => {
    test("stores the session for at most 60 minutes and sets a cleanup TTL of one extra day", async () => {
        const now = new Date("2026-11-17T09:00:00.000Z");
        const { session, replaced } = await startActAsSession(actor, target, now);

        expect(replaced).toBeNull();
        expect(session.target_account_id).toBe(target);
        expect(session.started_at).toBe("2026-11-17T09:00:00.000Z");
        expect(session.expires_at).toBe(new Date(now.getTime() + ACT_AS_SESSION_MAX_MS).toISOString());
        expect(ACT_AS_SESSION_MAX_MS).toBe(60 * 60 * 1000);
        expect(await readActAsSession(actor)).toEqual(session);
        const ttl = await redisClient.ttl(key);
        expect(ttl).toBeGreaterThan(3600 + 86_400 - 60);
        expect(ttl).toBeLessThanOrEqual(3600 + 86_400);
    });

    test("a second start replaces the key and returns the old session once", async () => {
        const first = await startActAsSession(actor, target);
        const second = await startActAsSession(actor, target2);

        expect(second.replaced).toEqual(first.session);
        expect(second.session.sid).not.toBe(first.session.sid);
        expect((await readActAsSession(actor))?.target_account_id).toBe(target2);
    });
});

describe("end (compare-and-delete on sid)", () => {
    test("returns true once for two parallel calls with one sid", async () => {
        const { session } = await startActAsSession(actor, target);

        const results = await Promise.all([
            endActAsSession(actor, session.sid),
            endActAsSession(actor, session.sid),
        ]);

        expect(results.filter(Boolean)).toHaveLength(1);
        expect(await readActAsSession(actor)).toBeNull();
    });

    test("returns false for an old sid and keeps the new session", async () => {
        const first = await startActAsSession(actor, target);
        const second = await startActAsSession(actor, target2);

        expect(await endActAsSession(actor, first.session.sid)).toBe(false);
        expect(await readActAsSession(actor)).toEqual(second.session);
    });

    test("returns false when no key exists, also when repeated", async () => {
        expect(await endActAsSession(actor, "no-such-sid")).toBe(false);
        expect(await endActAsSession(actor, "no-such-sid")).toBe(false);
    });
});

describe("read", () => {
    test("returns null without a key and for a damaged value", async () => {
        expect(await readActAsSession(actor)).toBeNull();
        await redisClient.set(key, "not-json");
        expect(await readActAsSession(actor)).toBeNull();
    });
});
