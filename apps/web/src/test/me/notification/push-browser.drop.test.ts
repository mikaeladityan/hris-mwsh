/** @vitest-environment jsdom */
import { afterEach, describe, expect, it, vi } from "vitest";
import { dropPushSubscription } from "@/features/me/notification/push-browser";

const ENDPOINT = "https://fcm.googleapis.com/fcm/send/abc123";
const ENDPOINT_HASH = "d395ac524dac9139c469d2b782e9933fe7574b117a28ba61bf44291640ce27ce";

const memoryStorage = (initial: Record<string, string> = {}) => {
    const data = new Map(Object.entries(initial));
    return {
        getItem: (k: string) => data.get(k) ?? null,
        setItem: (k: string, v: string) => void data.set(k, v),
        removeItem: (k: string) => void data.delete(k),
    };
};

function stubBrowser(subscription: { endpoint: string; unsubscribe: () => Promise<boolean> } | null) {
    vi.stubGlobal("PushManager", class {});
    vi.stubGlobal("Notification", class {});
    Object.defineProperty(navigator, "serviceWorker", {
        configurable: true,
        value: { getRegistration: async () => ({ pushManager: { getSubscription: async () => subscription } }) },
    });
}

afterEach(() => {
    vi.unstubAllGlobals();
    Reflect.deleteProperty(navigator, "serviceWorker");
});

describe("dropPushSubscription (logout step of the browser, BR40, AC60)", () => {
    it("unsubscribes, clears the marker, and answers the hash of the endpoint", async () => {
        const unsubscribe = vi.fn(async () => true);
        stubBrowser({ endpoint: ENDPOINT, unsubscribe });
        const storage = memoryStorage({ "hris:push:account": "acc-1" });

        expect(await dropPushSubscription(storage)).toBe(ENDPOINT_HASH);
        expect(unsubscribe).toHaveBeenCalledTimes(1);
        expect(storage.getItem("hris:push:account")).toBeNull();
    });

    it("answers undefined and still clears the marker when the browser has no subscription", async () => {
        stubBrowser(null);
        const storage = memoryStorage({ "hris:push:account": "acc-1" });

        expect(await dropPushSubscription(storage)).toBeUndefined();
        expect(storage.getItem("hris:push:account")).toBeNull();
    });

    it("stops waiting for a slow unsubscribe after 2 seconds and still answers the hash, so the logout goes on (BR40)", async () => {
        vi.useFakeTimers();
        try {
            let markUnsubscribeCalled: () => void = () => undefined;
            const unsubscribeCalled = new Promise<void>((resolve) => {
                markUnsubscribeCalled = resolve;
            });
            const unsubscribe = vi.fn(() => {
                markUnsubscribeCalled();
                return new Promise<boolean>(() => undefined);
            });
            stubBrowser({ endpoint: ENDPOINT, unsubscribe });
            const storage = memoryStorage({ "hris:push:account": "acc-1" });

            let result: string | undefined;
            let done = false;
            const pending = dropPushSubscription(storage).then((hash) => {
                result = hash;
                done = true;
            });
            // The hash uses the real crypto.subtle (real async work). Wait for the unsubscribe call so the
            // hash exists before the fake time runs; else the 2-second limit can fire first (machine speed).
            await unsubscribeCalled;
            await vi.advanceTimersByTimeAsync(1_999);
            expect(done).toBe(false);
            await vi.advanceTimersByTimeAsync(1);
            await pending;

            expect(done).toBe(true);
            expect(result).toBe(ENDPOINT_HASH);
            expect(storage.getItem("hris:push:account")).toBeNull();
            expect(vi.getTimerCount()).toBe(0);
        } finally {
            vi.useRealTimers();
        }
    });

    it("still answers the hash when the unsubscribe throws", async () => {
        stubBrowser({ endpoint: ENDPOINT, unsubscribe: vi.fn(async () => Promise.reject(new Error("push service down"))) });
        expect(await dropPushSubscription(memoryStorage())).toBe(ENDPOINT_HASH);
    });

    it("answers undefined without support (no service worker in the browser)", async () => {
        const storage = memoryStorage({ "hris:push:account": "acc-1" });
        expect(await dropPushSubscription(storage)).toBeUndefined();
        expect(storage.getItem("hris:push:account")).toBeNull();
    });
});
