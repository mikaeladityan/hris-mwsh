// Shell-load steps of the Web Push control (ui.md → Behavior at app start, N6): one TanStack Query function, not an effect.
// The steps run once per page load. The page also runs them again on a `resync` message of the service worker.
import { ApiClientError } from "@/lib/api-error";
import type {
    RequestPushSubscriptionDTO,
    ResponsePushConfigDTO,
    ResponsePushSubscriptionDTO,
} from "@/lib/contract-types";
import { isInternalNavigationUrl } from "@/components/layout/navigation-target";
import {
    SERVICE_WORKER_URL,
    bytesToBase64Url,
    clearPushMarker,
    hashEndpoint,
    readPushMarker,
    subscribePush,
    toRegisterBody,
    writePushMarker,
    type MarkerStorage,
    type PushSubscriptionLike,
} from "./push-browser";

// The query factory that runs this file is `pushSyncQueries` in `push.queries.ts` (FA06).

export type BrowserSubscription = PushSubscriptionLike & { unsubscribe(): Promise<boolean> };

/** What the sync needs from the browser. A test passes a fake. */
export type PushBrowserPort = {
    permission(): NotificationPermission;
    currentSubscription(): Promise<BrowserSubscription | null>;
    subscribe(publicKey: string): Promise<BrowserSubscription>;
    storage: MarkerStorage;
};

export type PushSyncDeps = {
    /** Id of the signed-in account (the marker value). */
    accountId: string;
    port: PushBrowserPort;
    config(): Promise<ResponsePushConfigDTO>;
    status(endpointHash: string): Promise<ResponsePushSubscriptionDTO>;
    register(body: RequestPushSubscriptionDTO): Promise<ResponsePushSubscriptionDTO>;
};

export type PushSyncResult = "idle" | "in-sync" | "cleared" | "resubscribed" | "refused" | "re-registered";

const subscriptionKey = (subscription: PushSubscriptionLike): string | null => {
    const key = subscription.options.applicationServerKey;
    return key ? bytesToBase64Url(new Uint8Array(key)) : null;
};

/**
 * Steps 1 to 4 of `ui.md`. The caller runs it only when the browser supports Push, the permission is `granted`, and the
 * session is not act-as. A refused subscribe is a normal result (`refused`), not an error: the control shows `off`.
 */
export async function runPushSync(deps: PushSyncDeps): Promise<PushSyncResult> {
    const { port } = deps;
    const subscription = await port.currentSubscription();
    // Step 1: no subscription, nothing to check.
    if (!subscription) return "idle";

    // Step 4: the marker is empty or names another account. Drop this browser subscription (BR40, AB9).
    if (readPushMarker(port.storage) !== deps.accountId) {
        await subscription.unsubscribe().catch(() => false);
        clearPushMarker(port.storage);
        return "cleared";
    }

    const config = await deps.config();
    if (!config.enabled || !config.public_key) return "idle";

    // Step 3: the VAPID key changed. Subscribe again with the new key, silently (AC75).
    if (subscriptionKey(subscription) !== config.public_key) {
        await subscription.unsubscribe().catch(() => false);
        try {
            const fresh = await port.subscribe(config.public_key);
            await deps.register(toRegisterBody(fresh));
            writePushMarker(port.storage, deps.accountId);
            return "resubscribed";
        } catch {
            clearPushMarker(port.storage);
            return "refused";
        }
    }

    // Step 2 and step 3b: the same key. 200 is in sync; 404 means a rotated endpoint, so register it again.
    try {
        await deps.status(await hashEndpoint(subscription.endpoint));
        return "in-sync";
    } catch (error) {
        if (!(error instanceof ApiClientError) || error.status !== 404) throw error;
        await deps.register(toRegisterBody(subscription));
        return "re-registered";
    }
}

/** The browser port of the real page. */
export function browserPort(): PushBrowserPort {
    const current = async (): Promise<BrowserSubscription | null> => {
        const registration = await navigator.serviceWorker.getRegistration(SERVICE_WORKER_URL);
        return (await registration?.pushManager.getSubscription()) ?? null;
    };
    return {
        permission: () => Notification.permission,
        currentSubscription: current,
        subscribe: async (publicKey) => {
            const registration = await navigator.serviceWorker.ready;
            return subscribePush(registration, publicKey);
        },
        storage: localStorage,
    };
}

export type RegionState = "hidden" | "checking" | "ios-install" | "denied" | "off" | "on";

export type RegionInput = {
    isActAs: boolean;
    supported: boolean;
    iosInstall: boolean;
    permission: NotificationPermission;
    config: { loading: boolean; enabled: boolean };
    syncPending: boolean;
    browser: { loading: boolean; hash: string | null };
    status: { loading: boolean; registered: boolean };
};

/** The state of the footer region (ui.md → Region states). Pure: the component only renders it. */
export function deriveRegionState(input: RegionInput): RegionState {
    if (input.isActAs) return "hidden";
    if (input.config.loading) return "checking";
    if (!input.config.enabled) return "hidden";
    if (input.iosInstall) return "ios-install";
    if (!input.supported) return "hidden";
    if (input.permission === "denied") return "denied";
    if (input.syncPending || input.browser.loading) return "checking";
    if (input.browser.hash === null) return "off";
    if (input.status.loading) return "checking";
    return input.status.registered ? "on" : "off";
}

/**
 * The second check of a link (the first one is in `public/sw.js`): one leading "/", no "//", no backslash, and no
 * control character. A browser strips a tab or a newline from a URL, so "/" + tab + "/host" would become "//host".
 */
export function isSafePushLink(link: unknown): link is string {
    if (typeof link !== "string" || !isInternalNavigationUrl(link)) return false;
    for (let i = 0; i < link.length; i += 1) {
        const code = link.charCodeAt(i);
        if (code < 32 || code === 127) return false;
    }
    return true;
}

/** Reacts to a message of the service worker. A message of another shape is ignored. */
export function handlePushMessage(data: unknown, handlers: { navigate(link: string): void; resync(): void }): void {
    if (typeof data !== "object" || data === null || !("type" in data)) return;
    if (data.type === "resync") {
        handlers.resync();
        return;
    }
    if (data.type === "navigate" && "link" in data && isSafePushLink(data.link)) handlers.navigate(data.link);
}
