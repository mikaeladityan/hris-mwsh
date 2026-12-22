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

    it("answers undefined without support (no service worker in the browser)", async () => {
        const storage = memoryStorage({ "hris:push:account": "acc-1" });
        expect(await dropPushSubscription(storage)).toBeUndefined();
        expect(storage.getItem("hris:push:account")).toBeNull();
    });
});
