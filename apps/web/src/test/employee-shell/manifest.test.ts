import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

// AC53 (BR29, ADR 0039 §8): the manifest makes the employee shell installable. `public/sw.js` stays the push-only worker:
// it has no `fetch` listener and no offline cache.
const PUBLIC_DIR = resolve(__dirname, "../../../public");
const read = (file: string) => readFileSync(resolve(PUBLIC_DIR, file), "utf8");

/** The custom property values of the `:root` block in `styles.css` (the tokens of the app). */
function tokenValue(name: string): string {
    const css = readFileSync(resolve(__dirname, "../../styles.css"), "utf8");
    const match = new RegExp(`^\\s*--${name}:\\s*(#[0-9a-fA-F]{3,8})\\s*;`, "m").exec(css);
    if (!match?.[1]) throw new Error(`token --${name} not found in styles.css`);
    return match[1].toLowerCase();
}

/** True when a worker source adds a network handler or touches a cache. */
function hasNetworkHandlerOrCache(source: string): boolean {
    const fetchListener = /addEventListener\(\s*["']fetch["']/.test(source) || /\bonfetch\b/.test(source);
    const cacheUse = /\bcaches\s*\./.test(source) || /\bcacheStorage\b/i.test(source);
    return fetchListener || cacheUse;
}

/** The width and height in the header of a PNG file (the IHDR chunk: bytes 16 to 23). */
function pngSize(file: string): string {
    const bytes = readFileSync(resolve(PUBLIC_DIR, file));
    return `${bytes.readUInt32BE(16)}x${bytes.readUInt32BE(20)}`;
}

describe("web app manifest (AC53, AC151)", () => {
    const manifest = JSON.parse(read("manifest.json")) as Record<string, unknown>;

    it("has a name, a short name, and an id", () => {
        expect(manifest.name).toBe("HRIS");
        expect(manifest.short_name).toBe("HRIS");
        expect(manifest.id).toBe("/me");
    });

    it("starts at the employee shell and runs standalone", () => {
        expect(manifest.start_url).toBe("/me/home");
        expect(manifest.display).toBe("standalone");
        expect(manifest.scope).toBe("/");
    });

    it("lists the icons 192 and 512 (any) and 512 (maskable); each file has the declared size", () => {
        const icons = manifest.icons as { src: string; sizes: string; type: string; purpose: string }[];
        expect(icons.map((icon) => [icon.sizes, icon.purpose, icon.type])).toEqual([
            ["192x192", "any", "image/png"],
            ["512x512", "any", "image/png"],
            ["512x512", "maskable", "image/png"],
        ]);
        for (const icon of icons) {
            expect(pngSize(icon.src.replace(/^\//, ""))).toBe(icon.sizes);
        }
    });

    it("the root head links the manifest and an apple-touch-icon of 180x180", () => {
        const root = readFileSync(resolve(__dirname, "../../app/__root.tsx"), "utf8");
        expect(root).toContain("rel: 'manifest', href: '/manifest.json'");
        expect(root).toContain("rel: 'apple-touch-icon', href: '/apple-touch-icon.png'");
        expect(pngSize("apple-touch-icon.png")).toBe("180x180");
    });

    it("takes its colors from the tokens of styles.css", () => {
        expect(String(manifest.theme_color).toLowerCase()).toBe(tokenValue("primary"));
        expect(String(manifest.background_color).toLowerCase()).toBe(tokenValue("background"));
    });
});

describe("sw.js stays push-only (AC53, N12)", () => {
    it("has no fetch listener and no offline cache", () => {
        expect(hasNetworkHandlerOrCache(read("sw.js"))).toBe(false);
    });

    it("positive control: the check fails on a worker with a fetch listener", () => {
        const fixture = `self.addEventListener("fetch", function (event) { event.respondWith(fetch(event.request)); });`;
        expect(hasNetworkHandlerOrCache(fixture)).toBe(true);
    });

    it("positive control: the check fails on a worker that opens a cache", () => {
        const fixture = `self.addEventListener("install", function (event) { event.waitUntil(caches.open("v1")); });`;
        expect(hasNetworkHandlerOrCache(fixture)).toBe(true);
    });

    it("the app never registers a worker from the shell code", () => {
        const root = readFileSync(resolve(__dirname, "../../app/__root.tsx"), "utf8");
        expect(root.includes("serviceWorker.register")).toBe(false);
    });
});
