import { describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { bytesToBase64Url, hashEndpoint, readPushMarker } from "@/features/me/notification/push-browser";
import { isSafePushLink } from "@/features/me/notification/push-link";
import {
    deriveRegionState,
    handlePushMessage,
    runPushSync,
    type BrowserSubscription,
    type PushSyncDeps,
} from "@/features/me/notification/push-sync";

const ENDPOINT = "https://fcm.googleapis.com/fcm/send/abc123";
const NEW_ENDPOINT = "https://fcm.googleapis.com/fcm/send/new456";
const OLD_KEY = new Uint8Array(65).fill(1);
const NEW_KEY = new Uint8Array(65).fill(2);
const OLD_PUBLIC = bytesToBase64Url(OLD_KEY);
const NEW_PUBLIC = bytesToBase64Url(NEW_KEY);

const memoryStorage = (initial: Record<string, string> = {}) => {
    const data = new Map(Object.entries(initial));
    return {
        getItem: (k: string) => data.get(k) ?? null,
        setItem: (k: string, v: string) => void data.set(k, v),
        removeItem: (k: string) => void data.delete(k),
    };
};

const fakeSubscription = (endpoint: string, key: Uint8Array): BrowserSubscription => ({
    endpoint,
    options: { applicationServerKey: key.buffer as ArrayBuffer },
    getKey: (name: "p256dh" | "auth") => (name === "p256dh" ? new Uint8Array(65).fill(4).buffer : new Uint8Array(16).fill(9).buffer),
    unsubscribe: vi.fn(async () => true),
});

function setup(options: {
    subscription: BrowserSubscription | null;
    marker?: string;
    publicKey?: string;
    enabled?: boolean;
    status?: "found" | "missing" | "error";
    subscribeFails?: boolean;
}) {
    const storage = memoryStorage(options.marker === undefined ? {} : { "hris:push:account": options.marker });
    const fresh = fakeSubscription(NEW_ENDPOINT, NEW_KEY);
    const port = {
        permission: () => "granted" as const,
        currentSubscription: vi.fn(async () => options.subscription),
        subscribe: vi.fn(async (_key: string) => {
            if (options.subscribeFails) throw new DOMException("denied", "NotAllowedError");
            return fresh;
        }),
        storage,
    };
    const deps: PushSyncDeps = {
        accountId: "acc-1",
        port,
        config: vi.fn(async () => ({ enabled: options.enabled ?? true, public_key: options.publicKey ?? OLD_PUBLIC })),
        status: vi.fn(async (hash: string) => {
            if (options.status === "missing") throw new ApiClientError(404, "Not found");
            if (options.status === "error") throw new ApiClientError(500, "boom");
            return { endpoint_hash: hash, created_at: "2026-12-22T01:00:00.000Z" };
        }),
        register: vi.fn(async (body) => ({ endpoint_hash: await hashEndpoint(body.endpoint), created_at: "2026-12-22T01:00:00.000Z" })),
    };
    return { deps, port, storage, fresh };
}

describe("runPushSync step 1 (ui.md → Behavior at app start)", () => {
    it("does nothing when the browser has no subscription", async () => {
        const { deps } = setup({ subscription: null, marker: "acc-2" });
        expect(await runPushSync(deps)).toBe("idle");
        expect(deps.config).not.toHaveBeenCalled();
        expect(deps.register).not.toHaveBeenCalled();
    });
});

describe("runPushSync step 2: marker equals the account and the row exists", () => {
    it("does nothing more when the status check answers 200", async () => {
        const sub = fakeSubscription(ENDPOINT, OLD_KEY);
        const { deps } = setup({ subscription: sub, marker: "acc-1" });
        expect(await runPushSync(deps)).toBe("in-sync");
        expect(deps.status).toHaveBeenCalledWith(await hashEndpoint(ENDPOINT));
        expect(sub.unsubscribe).not.toHaveBeenCalled();
        expect(deps.register).not.toHaveBeenCalled();
    });

    it("rethrows a status error that is not 404", async () => {
        const { deps } = setup({ subscription: fakeSubscription(ENDPOINT, OLD_KEY), marker: "acc-1", status: "error" });
        await expect(runPushSync(deps)).rejects.toMatchObject({ status: 500 });
        expect(deps.register).not.toHaveBeenCalled();
    });
});

describe("runPushSync step 3b: same key, status 404 (rotated endpoint, A10)", () => {
    it("registers the subscription again, silently, and keeps the marker", async () => {
        const sub = fakeSubscription(ENDPOINT, OLD_KEY);
        const { deps, storage } = setup({ subscription: sub, marker: "acc-1", status: "missing" });
        expect(await runPushSync(deps)).toBe("re-registered");
        expect(deps.register).toHaveBeenCalledTimes(1);
        expect(vi.mocked(deps.register).mock.calls[0]?.[0]).toMatchObject({ endpoint: ENDPOINT, application_server_key: OLD_PUBLIC });
        expect(sub.unsubscribe).not.toHaveBeenCalled();
        expect(readPushMarker(storage)).toBe("acc-1");
    });
});

describe("runPushSync step 4 (AC73, BR40, AB9)", () => {
    it.each([
        ["names another account (AC73)", "acc-2"],
        ["is empty (AC73)", undefined],
    ])("drops the browser subscription and clears the marker when the marker %s", async (_name, marker) => {
        const sub = fakeSubscription(ENDPOINT, OLD_KEY);
        const { deps, storage } = setup({ subscription: sub, marker });
        expect(await runPushSync(deps)).toBe("cleared");
        expect(sub.unsubscribe).toHaveBeenCalledTimes(1);
        expect(readPushMarker(storage)).toBeNull();
        expect(deps.register).not.toHaveBeenCalled();
        expect(deps.status).not.toHaveBeenCalled();
    });

    it("clears the marker even when the unsubscribe fails", async () => {
        const sub = fakeSubscription(ENDPOINT, OLD_KEY);
        vi.mocked(sub.unsubscribe).mockRejectedValueOnce(new Error("gone"));
        const { deps, storage } = setup({ subscription: sub, marker: "acc-2" });
        expect(await runPushSync(deps)).toBe("cleared");
        expect(readPushMarker(storage)).toBeNull();
    });
});

describe("runPushSync step 3 (AC75, BR42)", () => {
    it("unsubscribes, subscribes with the new public key, registers it, and keeps the marker", async () => {
        const sub = fakeSubscription(ENDPOINT, OLD_KEY);
        const { deps, port, storage, fresh } = setup({ subscription: sub, marker: "acc-1", publicKey: NEW_PUBLIC });
        expect(await runPushSync(deps)).toBe("resubscribed");
        expect(sub.unsubscribe).toHaveBeenCalledTimes(1);
        expect(port.subscribe).toHaveBeenCalledWith(NEW_PUBLIC);
        expect(vi.mocked(deps.register).mock.calls[0]?.[0]).toMatchObject({
            endpoint: fresh.endpoint,
            application_server_key: NEW_PUBLIC,
        });
        expect(readPushMarker(storage)).toBe("acc-1");
        expect(deps.status).not.toHaveBeenCalled();
    });

    it("clears the marker and registers nothing when the browser refuses a subscribe without a tap (AC75)", async () => {
        const sub = fakeSubscription(ENDPOINT, OLD_KEY);
        const { deps, storage } = setup({ subscription: sub, marker: "acc-1", publicKey: NEW_PUBLIC, subscribeFails: true });
        expect(await runPushSync(deps)).toBe("refused");
        expect(readPushMarker(storage)).toBeNull();
        expect(deps.register).not.toHaveBeenCalled();
    });

    it("clears the marker when the register of the new subscription fails (AC75)", async () => {
        const sub = fakeSubscription(ENDPOINT, OLD_KEY);
        const { deps, storage } = setup({ subscription: sub, marker: "acc-1", publicKey: NEW_PUBLIC });
        vi.mocked(deps.register).mockRejectedValueOnce(new ApiClientError(422, "mismatch"));
        expect(await runPushSync(deps)).toBe("refused");
        expect(readPushMarker(storage)).toBeNull();
    });
});

describe("runPushSync when push is off on the server", () => {
    it("changes nothing when the config says enabled false", async () => {
        const sub = fakeSubscription(ENDPOINT, OLD_KEY);
        const { deps, storage } = setup({ subscription: sub, marker: "acc-1", enabled: false });
        expect(await runPushSync(deps)).toBe("idle");
        expect(sub.unsubscribe).not.toHaveBeenCalled();
        expect(readPushMarker(storage)).toBe("acc-1");
    });
});

describe("deriveRegionState (ui.md → Region states, AC69)", () => {
    const base = {
        isActAs: false,
        supported: true,
        iosInstall: false,
        permission: "default" as NotificationPermission,
        config: { loading: false, enabled: true },
        syncPending: false,
        browser: { loading: false, hash: null as string | null },
        status: { loading: false, registered: false },
    };

    it("is hidden in act-as", () => expect(deriveRegionState({ ...base, isActAs: true })).toBe("hidden"));
    it("is hidden when config says enabled false", () =>
        expect(deriveRegionState({ ...base, config: { loading: false, enabled: false } })).toBe("hidden"));
    it("is hidden when the browser has no Push support", () =>
        expect(deriveRegionState({ ...base, supported: false })).toBe("hidden"));
    it("is checking while the config loads", () =>
        expect(deriveRegionState({ ...base, config: { loading: true, enabled: false } })).toBe("checking"));
    it("is checking while the shell sync, the browser read, or the status check runs", () => {
        expect(deriveRegionState({ ...base, syncPending: true })).toBe("checking");
        expect(deriveRegionState({ ...base, browser: { loading: true, hash: null } })).toBe("checking");
        expect(deriveRegionState({ ...base, browser: { loading: false, hash: "h" }, status: { loading: true, registered: false } })).toBe(
            "checking",
        );
    });
    it("is ios-install on iOS outside the Home Screen, even without Push support", () =>
        expect(deriveRegionState({ ...base, supported: false, iosInstall: true })).toBe("ios-install"));
    it("is denied when the permission is denied", () => expect(deriveRegionState({ ...base, permission: "denied" })).toBe("denied"));
    it("is off with no browser subscription", () => expect(deriveRegionState(base)).toBe("off"));
    it("is off when the browser has a subscription but the server has no row", () =>
        expect(deriveRegionState({ ...base, permission: "granted", browser: { loading: false, hash: "h" } })).toBe("off"));
    it("is on when the browser subscription has a row of this account", () =>
        expect(
            deriveRegionState({
                ...base,
                permission: "granted",
                browser: { loading: false, hash: "h" },
                status: { loading: false, registered: true },
            }),
        ).toBe("on"));
});

describe("isSafePushLink (second check after sw.js, AC67)", () => {
    it.each(["/", "/settings/changes", "/me?n=1#top"])("accepts %s", (link) => expect(isSafePushLink(link)).toBe(true));
    it.each([
        "//other.example/a",
        "/\\other.example",
        "/a\\b",
        "https://other.example/a",
        "javascript:alert(1)",
        "settings",
        "",
        "/\t/other.example",
        "/a\nb",
        "/a\u007fb",
        42,
        null,
        undefined,
    ])("refuses %j", (link) => expect(isSafePushLink(link)).toBe(false));
});

describe("handlePushMessage (page side of the service worker messages)", () => {
    it("navigates for a navigate message with a safe path", () => {
        const handlers = { navigate: vi.fn(), resync: vi.fn() };
        handlePushMessage({ type: "navigate", link: "/settings/changes" }, handlers);
        expect(handlers.navigate.mock.calls).toEqual([["/settings/changes"]]);
        expect(handlers.resync).not.toHaveBeenCalled();
    });

    it.each(["//evil.example", "https://evil.example", "/\\evil", "/\t/evil", 5, undefined])(
        "does not navigate for the link %j",
        (link) => {
            const handlers = { navigate: vi.fn(), resync: vi.fn() };
            handlePushMessage({ type: "navigate", link }, handlers);
            expect(handlers.navigate).not.toHaveBeenCalled();
        },
    );

    it("runs the resync for a resync message", () => {
        const handlers = { navigate: vi.fn(), resync: vi.fn() };
        handlePushMessage({ type: "resync" }, handlers);
        expect(handlers.resync).toHaveBeenCalledTimes(1);
    });

    it.each([null, undefined, "navigate", 7, {}, { type: "other" }])("ignores %j", (data) => {
        const handlers = { navigate: vi.fn(), resync: vi.fn() };
        handlePushMessage(data, handlers);
        expect(handlers.navigate).not.toHaveBeenCalled();
        expect(handlers.resync).not.toHaveBeenCalled();
    });
});
