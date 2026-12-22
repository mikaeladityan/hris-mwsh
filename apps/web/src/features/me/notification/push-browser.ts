// Browser side of Web Push: support detection, subscribe, the endpoint hash, and the local marker (ui.md → Push control).
// No server import and no token: the browser only holds the subscription and an opaque account slug.
import type { RequestPushSubscriptionDTO } from "@/lib/contract-types";
import { settleWithin } from "@/lib/settle-within";

/** The browser step of the logout gets 2 seconds, like the push call of the BFF (BR40, AC76). */
export const DROP_PUSH_TIMEOUT_MS = 2_000;

/** Local marker: the slug of the account that turned push on in this browser. */
export const PUSH_MARKER_KEY = "hris:push:account";

/** The service worker file (`public/sw.js`), scope `/`. */
export const SERVICE_WORKER_URL = "/sw.js";

export type MarkerStorage = Pick<Storage, "getItem" | "setItem" | "removeItem">;

/** The part of a `PushSubscription` that the register body needs. A test passes a plain object. */
export type PushSubscriptionLike = {
    endpoint: string;
    options: { applicationServerKey: ArrayBuffer | null };
    getKey(name: "p256dh" | "auth"): ArrayBuffer | null;
};

export const bytesToBase64Url = (bytes: Uint8Array): string => {
    let binary = "";
    for (const byte of bytes) binary += String.fromCharCode(byte);
    return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
};

export const base64UrlToBytes = (text: string): Uint8Array<ArrayBuffer> => {
    const padded = text.replace(/-/g, "+").replace(/_/g, "/").padEnd(Math.ceil(text.length / 4) * 4, "=");
    const binary = atob(padded);
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
    return bytes;
};

/** Lower-case hex SHA-256 of the UTF-8 endpoint: the path value of the status and delete routes (api.md). */
export async function hashEndpoint(endpoint: string): Promise<string> {
    const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(endpoint));
    return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join("");
}

export const isPushMarker = (value: unknown): value is string => typeof value === "string" && value.length > 0;

export function readPushMarker(storage: MarkerStorage): string | null {
    const value: unknown = storage.getItem(PUSH_MARKER_KEY);
    return isPushMarker(value) ? value : null;
}

export const writePushMarker = (storage: MarkerStorage, accountSlug: string): void =>
    storage.setItem(PUSH_MARKER_KEY, accountSlug);

export const clearPushMarker = (storage: MarkerStorage): void => storage.removeItem(PUSH_MARKER_KEY);

/** BR46: the control shows only when the browser supports service workers, the Push API, and notifications. */
export function isPushSupported(): boolean {
    return (
        typeof window !== "undefined" &&
        "serviceWorker" in navigator &&
        "PushManager" in window &&
        "Notification" in window &&
        typeof crypto !== "undefined" &&
        "subtle" in crypto
    );
}

/** iOS and iPadOS (iPadOS 13+ reports as Mac with touch) that did not open the app from the Home Screen (BR46). */
export function needsIosInstall(): boolean {
    if (typeof navigator === "undefined") return false;
    const iosDevice =
        /iPad|iPhone|iPod/.test(navigator.userAgent) || (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
    const standalone = "standalone" in navigator && navigator.standalone === true;
    return iosDevice && !standalone;
}

export const ensureServiceWorker = (): Promise<ServiceWorkerRegistration> =>
    navigator.serviceWorker.register(SERVICE_WORKER_URL, { scope: "/" }).then(() => navigator.serviceWorker.ready);

/** Subscribes with the VAPID public key. The prompt of the browser needs a user gesture: call it from a click. */
export const subscribePush = (registration: ServiceWorkerRegistration, publicKey: string): Promise<PushSubscription> =>
    registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: base64UrlToBytes(publicKey) });

/** The body of `PUT /me/push/subscriptions`. It throws when the browser gives no key: the caller shows the error toast. */
export function toRegisterBody(subscription: PushSubscriptionLike): RequestPushSubscriptionDTO {
    const p256dh = subscription.getKey("p256dh");
    const auth = subscription.getKey("auth");
    const serverKey = subscription.options.applicationServerKey;
    if (!p256dh || !auth || !serverKey) throw new Error("The push subscription has no key");
    return {
        endpoint: subscription.endpoint,
        keys: { p256dh: bytesToBase64Url(new Uint8Array(p256dh)), auth: bytesToBase64Url(new Uint8Array(auth)) },
        application_server_key: bytesToBase64Url(new Uint8Array(serverKey)),
    };
}

/** Drops the browser subscription. It answers `false` when there was none. A failure is not an error for the caller. */
export async function unsubscribeBrowser(): Promise<boolean> {
    if (!isPushSupported()) return false;
    const registration = await navigator.serviceWorker.getRegistration(SERVICE_WORKER_URL);
    const subscription = await registration?.pushManager.getSubscription();
    return subscription ? subscription.unsubscribe() : false;
}

/**
 * Logout step of the browser (BR40): drop the subscription and the local marker, and answer the endpoint hash that
 * `logoutFn` passes on to the BFF. It answers `undefined` when this browser has no subscription or no support.
 * The step ends after `DROP_PUSH_TIMEOUT_MS`. A slow or failed unsubscribe still gives the hash, so the BFF removes the row.
 */
export async function dropPushSubscription(
    storage: MarkerStorage = localStorage,
    timeoutMs: number = DROP_PUSH_TIMEOUT_MS,
): Promise<string | undefined> {
    clearPushMarker(storage);
    if (!isPushSupported()) return undefined;
    let hash: string | undefined;
    const drop = async () => {
        const registration = await navigator.serviceWorker.getRegistration(SERVICE_WORKER_URL);
        const subscription = await registration?.pushManager.getSubscription();
        if (!subscription) return;
        hash = await hashEndpoint(subscription.endpoint);
        await subscription.unsubscribe();
    };
    await settleWithin(drop(), timeoutMs);
    return hash;
}
