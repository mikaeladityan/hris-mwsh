import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it, vi } from "vitest";

// `public/sw.js` is plain JavaScript with no import. The test runs its source in a fake worker scope.
const SW_PATH = resolve(__dirname, "../../../../public/sw.js");
const SOURCE = readFileSync(SW_PATH, "utf8");

const GENERIC_TITLE = "Ada notifikasi baru di HRIS";
const ORIGIN = "https://hris.example";

type Listener = (event: unknown) => void;
type FakeWindow = { url: string; focus: ReturnType<typeof vi.fn>; postMessage: ReturnType<typeof vi.fn> };

const makeWindow = (url = `${ORIGIN}/`): FakeWindow => ({
    url,
    focus: vi.fn(async () => undefined),
    postMessage: vi.fn(),
});

function loadWorker(windows: FakeWindow[] = []) {
    const listeners = new Map<string, Listener>();
    const self = {
        location: { origin: ORIGIN },
        addEventListener: (type: string, listener: Listener) => void listeners.set(type, listener),
        registration: { showNotification: vi.fn(async (_title: string, _options?: unknown) => undefined) },
        clients: {
            matchAll: vi.fn(async () => windows),
            openWindow: vi.fn(async (_url: string) => undefined),
        },
    };
    new Function("self", SOURCE)(self);
    return { self, listeners, windows };
}

/** Runs one event and waits for the promise that the worker gave to `waitUntil`. */
async function dispatch(listeners: Map<string, Listener>, type: string, event: Record<string, unknown>) {
    const waits: Promise<unknown>[] = [];
    const listener = listeners.get(type);
    if (!listener) throw new Error(`no ${type} listener`);
    listener({ ...event, waitUntil: (promise: Promise<unknown>) => waits.push(promise) });
    await Promise.all(waits);
    return waits.length;
}

const pushEvent = (raw: string | null | (() => never)) => ({
    data:
        raw === null
            ? null
            : {
                  json: () => {
                      if (typeof raw === "function") return raw();
                      return JSON.parse(raw) as unknown;
                  },
              },
});

const clickEvent = (link: unknown) => ({ notification: { close: vi.fn(), data: { link } } });

describe("service worker source (AC70, BR47)", () => {
    it("registers a push listener (positive control: the checks below can fail)", () => {
        expect(SOURCE).toMatch(/addEventListener\(\s*["']push["']/);
    });

    it("has no fetch listener, no cache call, no importScripts, and no network call", () => {
        expect(SOURCE).not.toMatch(/addEventListener\(\s*["']fetch["']/);
        expect(SOURCE).not.toMatch(/\bonfetch\b/);
        expect(SOURCE).not.toMatch(/\bcaches\b/);
        expect(SOURCE).not.toMatch(/importScripts/);
        expect(SOURCE).not.toMatch(/\bfetch\s*\(/);
        expect(SOURCE).not.toMatch(/XMLHttpRequest|WebSocket|sendBeacon/);
        expect(SOURCE).not.toMatch(/\/api\//);
        expect(SOURCE).not.toMatch(/^\s*(import|export)\s/m);
    });

    it("registers exactly push, notificationclick, and pushsubscriptionchange", () => {
        const { listeners } = loadWorker();
        expect([...listeners.keys()].sort()).toEqual(["notificationclick", "push", "pushsubscriptionchange"]);
    });
});

describe("push event (AC66, BR43)", () => {
    it("shows the title, body, and link of a valid v1 payload", async () => {
        const { self, listeners } = loadWorker();
        const waits = await dispatch(
            listeners,
            "push",
            pushEvent(JSON.stringify({ v: 1, title: "Persetujuan baru", body: "Ada satu perubahan", link: "/settings/changes" })),
        );
        expect(waits).toBe(1);
        expect(self.registration.showNotification.mock.calls).toEqual([
            ["Persetujuan baru", { body: "Ada satu perubahan", icon: "/logo192.png", data: { link: "/settings/changes" } }],
        ]);
    });

    it.each([
        ["an empty payload (AC66)", null],
        ["an empty string", ""],
        ["a malformed JSON body (AC66)", "{not json"],
        ["a JSON value that is not an object", "42"],
        ["a payload with v other than 1 (AC66)", JSON.stringify({ v: 2, title: "Rahasia", body: "x", link: "/a" })],
        ["a payload with no v (AC66)", JSON.stringify({ title: "Rahasia" })],
        ["a payload with no title (AC66)", JSON.stringify({ v: 1, body: "x" })],
        ["a payload with a title that is not a string (AC66)", JSON.stringify({ v: 1, title: 7 })],
    ])("shows one notification with the generic title for %s", async (_name, raw) => {
        const { self, listeners } = loadWorker();
        const waits = await dispatch(listeners, "push", pushEvent(raw));
        expect(waits).toBe(1);
        expect(self.registration.showNotification.mock.calls).toEqual([
            [GENERIC_TITLE, { icon: "/logo192.png", data: { link: "/" } }],
        ]);
    });

    it("shows the generic title when reading the payload throws (AC66)", async () => {
        const { self, listeners } = loadWorker();
        await dispatch(
            listeners,
            "push",
            pushEvent(() => {
                throw new Error("bad");
            }),
        );
        expect(self.registration.showNotification).toHaveBeenCalledTimes(1);
        expect(self.registration.showNotification.mock.calls[0]?.[0]).toBe(GENERIC_TITLE);
    });

    it("drops a body or link that is not a string", async () => {
        const { self, listeners } = loadWorker();
        await dispatch(listeners, "push", pushEvent(JSON.stringify({ v: 1, title: "T", body: { x: 1 }, link: 5 })));
        expect(self.registration.showNotification.mock.calls).toEqual([
            ["T", { icon: "/logo192.png", data: { link: "/" } }],
        ]);
    });
});

describe("notificationclick (AC67, BR44, AB11)", () => {
    it.each([
        ["an absolute https URL (AC67)", "https://other.example/a"],
        ["a protocol-relative URL (AC67)", "//other.example/a"],
        ["a link with a backslash (AC67)", "/\\other.example"],
        ["a backslash inside the path", "/a\\b"],
        ["a slash then a backslash", "/\\/other.example"],
        ["a tab that the URL parser removes", "/\t/other.example"],
        ["a javascript: URL", "javascript:alert(1)"],
        ["a relative path with no leading slash", "settings/changes"],
        ["an empty link", ""],
        ["a link that is not a string", 42],
        ["a missing link", undefined],
    ])("opens the home page for %s", async (_name, link) => {
        const { self, listeners } = loadWorker();
        const event = clickEvent(link);
        await dispatch(listeners, "notificationclick", event);
        expect(event.notification.close).toHaveBeenCalledTimes(1);
        expect(self.clients.openWindow.mock.calls).toEqual([["/"]]);
    });

    it("opens /settings/changes in a new window when no window of the origin exists (AC67)", async () => {
        const { self, listeners } = loadWorker([]);
        await dispatch(listeners, "notificationclick", clickEvent("/settings/changes"));
        expect(self.clients.openWindow.mock.calls).toEqual([["/settings/changes"]]);
    });

    it("keeps the query string and hash of an in-app path", async () => {
        const { self, listeners } = loadWorker([]);
        await dispatch(listeners, "notificationclick", clickEvent("/settings/changes?x=1#top"));
        expect(self.clients.openWindow.mock.calls).toEqual([["/settings/changes?x=1#top"]]);
    });

    it("focuses an open window and posts a navigate message instead of opening a new one (AC67)", async () => {
        const open = makeWindow(`${ORIGIN}/dashboard`);
        const { self, listeners } = loadWorker([open]);
        await dispatch(listeners, "notificationclick", clickEvent("/settings/changes"));
        expect(open.focus).toHaveBeenCalledTimes(1);
        expect(open.postMessage.mock.calls).toEqual([[{ type: "navigate", link: "/settings/changes" }]]);
        expect(self.clients.openWindow).not.toHaveBeenCalled();
    });

    it("posts the home page, not the external link, to an open window (AC67)", async () => {
        const open = makeWindow();
        const { listeners } = loadWorker([open]);
        await dispatch(listeners, "notificationclick", clickEvent("https://other.example/a"));
        expect(open.postMessage.mock.calls).toEqual([[{ type: "navigate", link: "/" }]]);
    });

    it("ignores a window of another origin", async () => {
        const foreign = makeWindow("https://other.example/");
        const { self, listeners } = loadWorker([foreign]);
        await dispatch(listeners, "notificationclick", clickEvent("/me"));
        expect(foreign.focus).not.toHaveBeenCalled();
        expect(foreign.postMessage).not.toHaveBeenCalled();
        expect(self.clients.openWindow.mock.calls).toEqual([["/me"]]);
    });
});

describe("pushsubscriptionchange (BR47)", () => {
    it("only posts resync to the open windows, and calls nothing else", async () => {
        const first = makeWindow();
        const second = makeWindow(`${ORIGIN}/me`);
        const { self, listeners } = loadWorker([first, second]);
        await dispatch(listeners, "pushsubscriptionchange", {});
        expect(first.postMessage.mock.calls).toEqual([[{ type: "resync" }]]);
        expect(second.postMessage.mock.calls).toEqual([[{ type: "resync" }]]);
        expect(self.registration.showNotification).not.toHaveBeenCalled();
        expect(self.clients.openWindow).not.toHaveBeenCalled();
    });
});
