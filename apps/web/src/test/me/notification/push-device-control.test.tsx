/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

const router = vi.hoisted(() => ({ push: vi.fn() }));
vi.mock("@tanstack/react-router", () => ({ useRouter: () => ({ history: { push: router.push } }) }));
vi.mock("@/features/me/notification/push.service", () => ({
    config: vi.fn(),
    register: vi.fn(),
    status: vi.fn(),
    remove: vi.fn(),
}));

import { actAsSessionAtom, currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { PushDeviceControl, PushShellSync } from "@/features/me/notification/components/push-device-control";
import { bytesToBase64Url, hashEndpoint } from "@/features/me/notification/push-browser";
import * as pushService from "@/features/me/notification/push.service";
import { errorAtom, notificationAtom } from "@/shared/store";

const ENDPOINT = "https://fcm.googleapis.com/fcm/send/abc123";
const NEW_ENDPOINT = "https://fcm.googleapis.com/fcm/send/new456";
const PUBLIC_KEY_BYTES = new Uint8Array(65).fill(2);
const PUBLIC_KEY = bytesToBase64Url(PUBLIC_KEY_BYTES);
const OLD_PUBLIC_KEY_BYTES = new Uint8Array(65).fill(1);
const MARKER = "hris:push:account";
const USER: AuthUser = {
    id: "acc-1",
    email: "mika@example.test",
    status: "ACTIVE",
    role: "staff",
    permissions: [],
    profile: { first_name: "Mika", last_name: null, photo: null },
};
const summary = (hash: string) => ({ endpoint_hash: hash, created_at: "2026-12-22T01:00:00.000Z" });

type FakeSub = {
    endpoint: string;
    options: { applicationServerKey: ArrayBuffer };
    getKey: (name: "p256dh" | "auth") => ArrayBuffer;
    unsubscribe: ReturnType<typeof vi.fn>;
};

type BrowserOptions = {
    supported?: boolean;
    permission?: NotificationPermission;
    promptResult?: NotificationPermission;
    subscriptionKey?: Uint8Array | null; // null: the browser has no subscription
    subscribeFails?: boolean;
    userAgent?: string;
    standalone?: boolean;
};

function installBrowser(options: BrowserOptions = {}) {
    const { supported = true, permission = "default", promptResult = "granted", subscribeFails = false } = options;
    const holder: { sub: FakeSub | null } = { sub: null };
    const makeSub = (endpoint: string, key: Uint8Array): FakeSub => {
        const sub: FakeSub = {
            endpoint,
            options: { applicationServerKey: key.slice().buffer },
            getKey: (name) => (name === "p256dh" ? new Uint8Array(65).fill(4).buffer : new Uint8Array(16).fill(9).buffer),
            unsubscribe: vi.fn(async () => {
                holder.sub = null;
                return true;
            }),
        };
        return sub;
    };
    if (options.subscriptionKey) holder.sub = makeSub(ENDPOINT, options.subscriptionKey);
    const pushManager = {
        getSubscription: vi.fn(async () => holder.sub),
        subscribe: vi.fn(async (init: { applicationServerKey: Uint8Array }) => {
            if (subscribeFails) throw new DOMException("refused", "NotAllowedError");
            holder.sub = makeSub(NEW_ENDPOINT, init.applicationServerKey);
            return holder.sub;
        }),
    };
    const registration = { pushManager };
    const listeners: Array<(event: { data: unknown }) => void> = [];
    const serviceWorker = {
        register: vi.fn(async () => registration),
        ready: Promise.resolve(registration),
        getRegistration: vi.fn(async () => registration),
        addEventListener: vi.fn((_type: string, listener: (event: { data: unknown }) => void) => void listeners.push(listener)),
        removeEventListener: vi.fn((_type: string, listener: (event: { data: unknown }) => void) => {
            const index = listeners.indexOf(listener);
            if (index >= 0) listeners.splice(index, 1);
        }),
    };
    const requestPermission = vi.fn(async () => promptResult);
    if (supported) {
        vi.stubGlobal("PushManager", class {});
        Object.defineProperty(navigator, "serviceWorker", { configurable: true, value: serviceWorker });
    }
    vi.stubGlobal("Notification", Object.assign(class {}, { permission, requestPermission }));
    Object.defineProperty(navigator, "userAgent", { configurable: true, value: options.userAgent ?? "Mozilla/5.0 (X11; Linux) Chrome" });
    if (options.standalone !== undefined) Object.defineProperty(navigator, "standalone", { configurable: true, value: options.standalone });
    return {
        holder,
        pushManager,
        serviceWorker,
        requestPermission,
        post: (data: unknown) => listeners.slice().forEach((listener) => listener({ data })),
        listenerCount: () => listeners.length,
    };
}

function renderUi(ui: React.ReactElement, options: { actAs?: boolean } = {}) {
    const store = createStore();
    store.set(currentUserAtom, USER);
    if (options.actAs) {
        store.set(actAsSessionAtom, {
            target: { id: "t1", email: "t@example.test", name: "Target" },
            started_at: "2026-12-22T00:00:00.000Z",
            expires_at: "2026-12-22T01:00:00.000Z",
        });
    }
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const view = render(
        <JotaiProvider store={store}>
            <QueryClientProvider client={queryClient}>{ui}</QueryClientProvider>
        </JotaiProvider>,
    );
    return { store, queryClient, ...view };
}

const ENABLE = "Aktifkan Notifikasi Perangkat";
const DISABLE = "Matikan Notifikasi Perangkat";

beforeEach(() => {
    vi.mocked(pushService.config).mockResolvedValue({ enabled: true, public_key: PUBLIC_KEY });
    vi.mocked(pushService.status).mockRejectedValue(new ApiClientError(404, "Not found"));
    vi.mocked(pushService.register).mockImplementation(async (body) => summary(await hashEndpoint(body.endpoint)));
    vi.mocked(pushService.remove).mockImplementation(async (hash) => ({ endpoint_hash: hash }));
    localStorage.clear();
});
afterEach(() => {
    vi.unstubAllGlobals();
    Reflect.deleteProperty(navigator, "serviceWorker");
    Reflect.deleteProperty(navigator, "standalone");
    vi.resetAllMocks();
    router.push.mockReset();
});

describe("PushDeviceControl: state hidden (AC69, AC54)", () => {
    it("shows nothing when the browser has no Push support", async () => {
        installBrowser({ supported: false });
        const { container } = renderUi(<PushDeviceControl />);
        await waitFor(() => expect(container.innerHTML).toBe(""));
        expect(pushService.config).toHaveBeenCalled();
    });

    it("shows nothing when the config says enabled false", async () => {
        installBrowser();
        vi.mocked(pushService.config).mockResolvedValue({ enabled: false, public_key: null });
        const { container } = renderUi(<PushDeviceControl />);
        await waitFor(() => expect(container.innerHTML).toBe(""));
        expect(pushService.config).toHaveBeenCalled();
    });

    it("shows nothing in an act-as session", async () => {
        installBrowser();
        const { container } = renderUi(<PushDeviceControl />, { actAs: true });
        await act(async () => undefined);
        expect(container.innerHTML).toBe("");
        expect(screen.queryByRole("button")).toBeNull();
    });
});

describe("PushDeviceControl: state checking", () => {
    it("shows one skeleton line while the config loads", () => {
        installBrowser();
        vi.mocked(pushService.config).mockReturnValue(new Promise(() => undefined));
        const { container } = renderUi(<PushDeviceControl />);
        expect(container.querySelectorAll('[data-slot="skeleton"]')).toHaveLength(1);
        expect(screen.queryByRole("button")).toBeNull();
    });
});

describe("PushDeviceControl: state ios-install (AC69)", () => {
    it("shows the install guidance and no button on iOS outside the Home Screen", async () => {
        installBrowser({ supported: false, userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Safari", standalone: false });
        renderUi(<PushDeviceControl />);
        expect(
            await screen.findByText(
                "Untuk menerima notifikasi di iPhone atau iPad, tambahkan HRIS ke Layar Utama: ketuk Bagikan, lalu Tambah ke Layar Utama. Buka HRIS dari ikon itu.",
            ),
        ).toBeTruthy();
        expect(screen.queryByRole("button")).toBeNull();
    });
});

describe("PushDeviceControl: state denied (AC69)", () => {
    it("shows how to allow notifications again and no button", async () => {
        installBrowser({ permission: "denied" });
        renderUi(<PushDeviceControl />);
        expect(
            await screen.findByText(
                "Notifikasi diblokir di browser ini. Izinkan notifikasi untuk HRIS di pengaturan situs, lalu muat ulang halaman.",
            ),
        ).toBeTruthy();
        expect(screen.queryByRole("button")).toBeNull();
    });
});

describe("PushDeviceControl: state off", () => {
    it("shows the helper text and the enable button, and asks no permission on load", async () => {
        const browser = installBrowser();
        renderUi(<PushDeviceControl />);
        expect(await screen.findByText("Terima notifikasi di perangkat ini saat HRIS tertutup.")).toBeTruthy();
        expect((screen.getByRole("button", { name: ENABLE }) as HTMLButtonElement).disabled).toBe(false);
        expect(browser.requestPermission).not.toHaveBeenCalled();
        expect(browser.pushManager.subscribe).not.toHaveBeenCalled();
    });

    it("is also off when the browser has a subscription but the server has no row", async () => {
        installBrowser({ permission: "granted", subscriptionKey: PUBLIC_KEY_BYTES });
        renderUi(<PushDeviceControl />);
        expect(await screen.findByRole("button", { name: ENABLE })).toBeTruthy();
    });
});

describe("PushDeviceControl: state on (AC69)", () => {
    it("shows the active text and the disable button when this browser has a row", async () => {
        installBrowser({ permission: "granted", subscriptionKey: PUBLIC_KEY_BYTES });
        vi.mocked(pushService.status).mockImplementation(async (hash) => summary(hash));
        localStorage.setItem(MARKER, "acc-1");
        renderUi(
            <>
                <PushShellSync />
                <PushDeviceControl />
            </>,
        );
        expect(await screen.findByText("Notifikasi perangkat aktif.")).toBeTruthy();
        expect(screen.getByRole("button", { name: DISABLE })).toBeTruthy();
        expect(pushService.status).toHaveBeenCalledWith(await hashEndpoint(ENDPOINT));
    });
});

describe("enable (AC53, BR36)", () => {
    it("asks the permission only inside the click, subscribes with the config key, registers, writes the marker, and toasts", async () => {
        const browser = installBrowser();
        const { store } = renderUi(<PushDeviceControl />);
        fireEvent.click(await screen.findByRole("button", { name: ENABLE }));

        await waitFor(() => expect(pushService.register).toHaveBeenCalledTimes(1));
        expect(browser.requestPermission).toHaveBeenCalledTimes(1);
        expect(browser.pushManager.subscribe).toHaveBeenCalledTimes(1);
        const body = vi.mocked(pushService.register).mock.calls[0]?.[0];
        expect(body).toMatchObject({ endpoint: NEW_ENDPOINT, application_server_key: PUBLIC_KEY });
        expect(body?.keys.p256dh).toHaveLength(87);
        expect(body?.keys.auth).toHaveLength(22);
        expect(localStorage.getItem(MARKER)).toBe("acc-1");
        await waitFor(() => expect(store.get(notificationAtom).message).toBe("Notifikasi perangkat diaktifkan."));
    });

    it("skips the prompt when the permission is already granted", async () => {
        const browser = installBrowser({ permission: "granted" });
        renderUi(<PushDeviceControl />);
        fireEvent.click(await screen.findByRole("button", { name: ENABLE }));
        await waitFor(() => expect(pushService.register).toHaveBeenCalled());
        expect(browser.requestPermission).not.toHaveBeenCalled();
    });

    it("shows the denied guidance and registers nothing when the user blocks the prompt", async () => {
        installBrowser({ promptResult: "denied" });
        renderUi(<PushDeviceControl />);
        fireEvent.click(await screen.findByRole("button", { name: ENABLE }));
        expect(await screen.findByText(/Notifikasi diblokir di browser ini/)).toBeTruthy();
        expect(pushService.register).not.toHaveBeenCalled();
        expect(screen.queryByRole("button")).toBeNull();
    });

    it("disables the button while the request runs", async () => {
        installBrowser();
        vi.mocked(pushService.register).mockReturnValue(new Promise(() => undefined));
        renderUi(<PushDeviceControl />);
        fireEvent.click(await screen.findByRole("button", { name: ENABLE }));
        await waitFor(() => expect((screen.getByRole("button", { name: ENABLE }) as HTMLButtonElement).disabled).toBe(true));
    });

    it.each([
        ["PUSH_DEVICE_LIMIT", "Batas 10 perangkat tercapai. Matikan notifikasi di perangkat lain."],
        ["PUSH_KEY_MISMATCH", "Pengaturan notifikasi berubah. Muat ulang halaman, lalu coba lagi."],
    ])("maps the 422 code %s to its toast and drops the browser subscription", async (code, message) => {
        const browser = installBrowser();
        vi.mocked(pushService.register).mockRejectedValue(new ApiClientError(422, "refused", { code }));
        const { store } = renderUi(<PushDeviceControl />);
        fireEvent.click(await screen.findByRole("button", { name: ENABLE }));
        await waitFor(() => expect(store.get(errorAtom).message).toBe(message));
        expect(browser.holder.sub).toBeNull();
        expect(localStorage.getItem(MARKER)).toBeNull();
    });

    it("shows the generic error toast for another failure", async () => {
        installBrowser();
        vi.mocked(pushService.register).mockRejectedValue(new ApiClientError(500, "boom"));
        const { store } = renderUi(<PushDeviceControl />);
        fireEvent.click(await screen.findByRole("button", { name: ENABLE }));
        await waitFor(() => expect(store.get(errorAtom).message).toBe("Notifikasi perangkat gagal diaktifkan. Coba lagi."));
    });

    it("shows the generic error toast when the browser refuses to subscribe", async () => {
        installBrowser({ subscribeFails: true });
        const { store } = renderUi(<PushDeviceControl />);
        fireEvent.click(await screen.findByRole("button", { name: ENABLE }));
        await waitFor(() => expect(store.get(errorAtom).message).toBe("Notifikasi perangkat gagal diaktifkan. Coba lagi."));
        expect(pushService.register).not.toHaveBeenCalled();
    });
});

describe("disable (AC68, BR45)", () => {
    async function renderOn() {
        const browser = installBrowser({ permission: "granted", subscriptionKey: PUBLIC_KEY_BYTES });
        vi.mocked(pushService.status).mockImplementation(async (hash) => summary(hash));
        localStorage.setItem(MARKER, "acc-1");
        const view = renderUi(
            <>
                <PushShellSync />
                <PushDeviceControl />
            </>,
        );
        await screen.findByRole("button", { name: DISABLE });
        return { browser, ...view };
    }

    it("drops the browser subscription, deletes the row by hash, clears the marker, and toasts", async () => {
        const { browser, store } = await renderOn();
        const sub = browser.holder.sub;
        fireEvent.click(screen.getByRole("button", { name: DISABLE }));

        await waitFor(() => expect(pushService.remove).toHaveBeenCalledWith(expect.stringMatching(/^[0-9a-f]{64}$/)));
        expect(pushService.remove).toHaveBeenCalledWith(await hashEndpoint(ENDPOINT));
        expect(sub?.unsubscribe).toHaveBeenCalledTimes(1);
        expect(localStorage.getItem(MARKER)).toBeNull();
        await waitFor(() => expect(store.get(notificationAtom).message).toBe("Notifikasi perangkat dimatikan."));
    });

    it("treats a 404 of the delete as done", async () => {
        const { store } = await renderOn();
        vi.mocked(pushService.remove).mockRejectedValue(new ApiClientError(404, "Not found"));
        fireEvent.click(screen.getByRole("button", { name: DISABLE }));
        await waitFor(() => expect(store.get(notificationAtom).message).toBe("Notifikasi perangkat dimatikan."));
        expect(store.get(errorAtom).message).toBe("");
    });

    it("shows an error toast when the delete fails", async () => {
        const { store } = await renderOn();
        vi.mocked(pushService.remove).mockRejectedValue(new ApiClientError(500, "boom"));
        fireEvent.click(screen.getByRole("button", { name: DISABLE }));
        await waitFor(() => expect(store.get(errorAtom).message).toBe("Notifikasi perangkat gagal dimatikan. Coba lagi."));
    });
});

describe("PushShellSync: shell load (AC73, AC75, A10)", () => {
    it("drops the browser subscription of another account and clears its marker (AC73)", async () => {
        const browser = installBrowser({ permission: "granted", subscriptionKey: PUBLIC_KEY_BYTES });
        localStorage.setItem(MARKER, "acc-0");
        const sub = browser.holder.sub;
        renderUi(<PushShellSync />);
        await waitFor(() => expect(sub?.unsubscribe).toHaveBeenCalledTimes(1));
        expect(localStorage.getItem(MARKER)).toBeNull();
        expect(pushService.register).not.toHaveBeenCalled();
    });

    it("resubscribes with the new public key and registers it when the key changed (AC75)", async () => {
        const browser = installBrowser({ permission: "granted", subscriptionKey: OLD_PUBLIC_KEY_BYTES });
        localStorage.setItem(MARKER, "acc-1");
        renderUi(<PushShellSync />);
        await waitFor(() => expect(pushService.register).toHaveBeenCalledTimes(1));
        expect(vi.mocked(pushService.register).mock.calls[0]?.[0]).toMatchObject({
            endpoint: NEW_ENDPOINT,
            application_server_key: PUBLIC_KEY,
        });
        expect(browser.pushManager.subscribe).toHaveBeenCalledTimes(1);
        expect(localStorage.getItem(MARKER)).toBe("acc-1");
    });

    it("leaves the control in state off when the browser refuses the new subscribe (AC75)", async () => {
        installBrowser({ permission: "granted", subscriptionKey: OLD_PUBLIC_KEY_BYTES, subscribeFails: true });
        localStorage.setItem(MARKER, "acc-1");
        renderUi(
            <>
                <PushShellSync />
                <PushDeviceControl />
            </>,
        );
        expect(await screen.findByRole("button", { name: ENABLE })).toBeTruthy();
        expect(localStorage.getItem(MARKER)).toBeNull();
        expect(pushService.register).not.toHaveBeenCalled();
    });

    it("registers again, silently, when the key is the same and the status answers 404 (A10)", async () => {
        installBrowser({ permission: "granted", subscriptionKey: PUBLIC_KEY_BYTES });
        localStorage.setItem(MARKER, "acc-1");
        renderUi(<PushShellSync />);
        await waitFor(() => expect(pushService.register).toHaveBeenCalledTimes(1));
        expect(vi.mocked(pushService.register).mock.calls[0]?.[0]).toMatchObject({ endpoint: ENDPOINT });
    });

    it("runs no step in an act-as session, and no step without the permission", async () => {
        installBrowser({ permission: "granted", subscriptionKey: PUBLIC_KEY_BYTES });
        localStorage.setItem(MARKER, "acc-0");
        renderUi(<PushShellSync />, { actAs: true });
        await act(async () => undefined);
        expect(localStorage.getItem(MARKER)).toBe("acc-0");

        vi.unstubAllGlobals();
        const browser = installBrowser({ permission: "default", subscriptionKey: PUBLIC_KEY_BYTES });
        renderUi(<PushShellSync />);
        await act(async () => undefined);
        expect(browser.pushManager.getSubscription).not.toHaveBeenCalled();
    });
});

describe("PushShellSync: messages of the service worker (AC67)", () => {
    it("navigates for a navigate message with an in-app path", async () => {
        const browser = installBrowser();
        renderUi(<PushShellSync />);
        await waitFor(() => expect(browser.listenerCount()).toBe(1));
        browser.post({ type: "navigate", link: "/settings/changes" });
        expect(router.push.mock.calls).toEqual([["/settings/changes"]]);
    });

    it.each(["https://other.example/a", "//other.example/a", "/\\other.example", "/\t/other.example"])(
        "does not navigate for the link %j",
        async (link) => {
            const browser = installBrowser();
            renderUi(<PushShellSync />);
            await waitFor(() => expect(browser.listenerCount()).toBe(1));
            browser.post({ type: "navigate", link });
            expect(router.push).not.toHaveBeenCalled();
        },
    );

    it("removes the listener when it unmounts", async () => {
        const browser = installBrowser();
        const { unmount } = renderUi(<PushShellSync />);
        await waitFor(() => expect(browser.listenerCount()).toBe(1));
        unmount();
        expect(browser.listenerCount()).toBe(0);
    });

    it("runs the shell steps again for a resync message", async () => {
        const browser = installBrowser({ permission: "granted", subscriptionKey: PUBLIC_KEY_BYTES });
        vi.mocked(pushService.status).mockImplementation(async (hash) => summary(hash));
        localStorage.setItem(MARKER, "acc-1");
        renderUi(<PushShellSync />);
        await waitFor(() => expect(pushService.status).toHaveBeenCalledTimes(1));
        browser.post({ type: "resync" });
        await waitFor(() => expect(pushService.status).toHaveBeenCalledTimes(2));
    });
});
