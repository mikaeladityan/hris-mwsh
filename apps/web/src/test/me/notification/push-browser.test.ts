import { afterEach, describe, expect, it, vi } from "vitest";
import {
    PUSH_MARKER_KEY,
    bytesToBase64Url,
    base64UrlToBytes,
    clearPushMarker,
    hashEndpoint,
    isPushMarker,
    readPushMarker,
    toRegisterBody,
    writePushMarker,
} from "@/features/me/notification/push-browser";

afterEach(() => vi.restoreAllMocks());

// Lower-case hex SHA-256 of the UTF-8 endpoint. The expected value comes from `shasum -a 256`, not from the unit.
const ENDPOINT = "https://fcm.googleapis.com/fcm/send/abc123";
const ENDPOINT_HASH = "d395ac524dac9139c469d2b782e9933fe7574b117a28ba61bf44291640ce27ce";

describe("hashEndpoint (data.md: endpoint_hash, AC53, AC68)", () => {
    it("is the lower-case hex SHA-256 of the UTF-8 endpoint, 64 characters", async () => {
        const hash = await hashEndpoint(ENDPOINT);
        expect(hash).toBe(ENDPOINT_HASH);
        expect(hash).toMatch(/^[0-9a-f]{64}$/);
    });

    it("hashes the UTF-8 bytes, so a non-ASCII endpoint gets the known digest", async () => {
        // printf '%s' 'https://push.example/é' | shasum -a 256
        expect(await hashEndpoint("https://push.example/é")).toBe(
            "ca9d73bc32643a84c3b3b2b8c934ae9d606053c2321fd2e45997f201f020dade",
        );
    });
});

describe("base64url helpers", () => {
    it("round-trips bytes without padding and with the url alphabet", () => {
        const bytes = new Uint8Array([251, 255, 254, 0, 1, 2]);
        const text = bytesToBase64Url(bytes);
        expect(text).toBe("-__-AAEC");
        expect(text).not.toMatch(/[+/=]/);
        expect(Array.from(base64UrlToBytes(text))).toEqual(Array.from(bytes));
    });
});

describe("local marker (ui.md → Behavior at app start)", () => {
    const memoryStorage = () => {
        const data = new Map<string, string>();
        return {
            getItem: (k: string) => data.get(k) ?? null,
            setItem: (k: string, v: string) => void data.set(k, v),
            removeItem: (k: string) => void data.delete(k),
        };
    };

    it("uses the key hris:push:account", () => {
        expect(PUSH_MARKER_KEY).toBe("hris:push:account");
    });

    it("writes and reads the account slug", () => {
        const storage = memoryStorage();
        writePushMarker(storage, "acc-1");
        expect(storage.getItem("hris:push:account")).toBe("acc-1");
        expect(readPushMarker(storage)).toBe("acc-1");
    });

    it("clears the marker", () => {
        const storage = memoryStorage();
        writePushMarker(storage, "acc-1");
        clearPushMarker(storage);
        expect(readPushMarker(storage)).toBeNull();
    });

    it("narrows with a type guard: only a non-empty string is a marker", () => {
        expect(isPushMarker("acc-1")).toBe(true);
        expect(isPushMarker("")).toBe(false);
        expect(isPushMarker(null)).toBe(false);
        expect(isPushMarker(42)).toBe(false);
        expect(isPushMarker({})).toBe(false);
    });

    it("treats an empty stored value as no marker", () => {
        const storage = memoryStorage();
        storage.setItem("hris:push:account", "");
        expect(readPushMarker(storage)).toBeNull();
    });
});

describe("toRegisterBody (RequestPushSubscription)", () => {
    const p256dh = new Uint8Array(65).fill(4);
    const auth = new Uint8Array(16).fill(9);
    const serverKey = new Uint8Array(65).fill(7);
    const subscription = {
        endpoint: ENDPOINT,
        options: { applicationServerKey: serverKey.buffer },
        getKey: (name: "p256dh" | "auth") => (name === "p256dh" ? p256dh.buffer : auth.buffer),
    };

    it("builds the contract body: endpoint, both keys, and the key the browser used", () => {
        const body = toRegisterBody(subscription);
        expect(body.endpoint).toBe(ENDPOINT);
        expect(body.keys.p256dh).toHaveLength(87);
        expect(body.keys.auth).toHaveLength(22);
        expect(body.application_server_key).toBe(bytesToBase64Url(serverKey));
        expect(Object.keys(body).sort()).toEqual(["application_server_key", "endpoint", "keys"]);
    });

    it("throws when the browser gives no key", () => {
        expect(() => toRegisterBody({ ...subscription, getKey: () => null })).toThrow();
    });

    it("throws when the subscription has no applicationServerKey", () => {
        expect(() => toRegisterBody({ ...subscription, options: { applicationServerKey: null } })).toThrow();
    });
});
