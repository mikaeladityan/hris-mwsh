import { readFileSync, readdirSync } from "node:fs";
import { join, relative } from "node:path";
import { describe, expect, test } from "vitest";

// BR49, BR31, T18, AB27 (attendance): nothing of a punch stays on the phone, and no worker caches personal data.
// A rule here reads source text, so each check has a positive control that proves it can fail.
const ROOT = process.cwd();

const sourceFiles = (dir: string): string[] =>
    readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
        const full = join(dir, entry.name);
        if (entry.isDirectory()) return sourceFiles(full);
        return /\.(ts|tsx)$/.test(entry.name) ? [full] : [];
    });

const read = (path: string): string => readFileSync(path, "utf8");
const featureFiles = sourceFiles(join(ROOT, "src/features/attendance"));
const routeFiles = [
    ...sourceFiles(join(ROOT, "src/app/(employee)/me/attendance")),
    ...sourceFiles(join(ROOT, "src/app/api/attendance")),
];
const attendanceSources = [...featureFiles, ...routeFiles].map((file) => [relative(ROOT, file), read(file)] as const);

// Cache Storage, IndexedDB, a background queue, or a worker registration: none belongs in the attendance code.
const FORBIDDEN_STORAGE = /\bcaches\s*\.|\bindexedDB\b|\bIDBDatabase\b|serviceWorker\s*\.\s*register|BackgroundSync|\bsyncManager\b|\.sendBeacon\s*\(|Workbox/;
// A write to Web Storage. Only the device id of BR38 may do it.
const STORAGE_WRITE = /\b(?:local|session)Storage\s*\.\s*setItem\s*\(/;

describe("attendance code stores nothing on the phone", () => {
    test("positive control: the patterns match what they must forbid", () => {
        expect(FORBIDDEN_STORAGE.test("await caches.open('x')")).toBe(true);
        expect(FORBIDDEN_STORAGE.test("indexedDB.open('queue')")).toBe(true);
        expect(FORBIDDEN_STORAGE.test("navigator.serviceWorker.register('/sw.js')")).toBe(true);
        expect(FORBIDDEN_STORAGE.test("navigator.sendBeacon('/x', data)")).toBe(true);
        expect(STORAGE_WRITE.test("window.localStorage.setItem('k', 'v')")).toBe(true);
        expect(FORBIDDEN_STORAGE.test("const cached = 1")).toBe(false);
    });

    test("finds the attendance sources", () => {
        expect(attendanceSources.length).toBeGreaterThan(20);
    });

    test("no attendance file uses Cache Storage, IndexedDB, a queue, a beacon, or registers a worker (BR31, BR49)", () => {
        const hits = attendanceSources.filter(([, source]) => FORBIDDEN_STORAGE.test(source)).map(([path]) => path);
        expect(hits).toEqual([]);
    });

    test("only the device id writes to Web Storage, and it writes the random id only (BR38, BR49)", () => {
        const writers = attendanceSources.filter(([, source]) => STORAGE_WRITE.test(source)).map(([path]) => path);
        expect(writers).toEqual(["src/features/attendance/device-id.ts"]);
        const deviceId = read(join(ROOT, "src/features/attendance/device-id.ts"));
        expect(deviceId).not.toMatch(/photo|latitude|longitude|position|challenge|idempotency/i);
    });
});

describe("the service worker caches nothing of the app (AB27, T18)", () => {
    const worker = read(join(ROOT, "public/sw.js"));

    test("positive control: the check can fail", () => {
        expect(/addEventListener\(\s*["']fetch["']/.test('self.addEventListener("fetch", fn)')).toBe(true);
        expect(/\bcaches\b/.test("caches.open('x')")).toBe(true);
    });

    test("sw.js has no fetch handler and no Cache Storage call, so it stores no response, no API data, and no selfie (AC72, AC73)", () => {
        expect(worker).not.toMatch(/addEventListener\(\s*["']fetch["']/);
        expect(worker).not.toMatch(/\bcaches\b|\bcache\.(put|add|addAll)\b|importScripts|\bfetch\s*\(/);
    });

    test("no source outside public/sw.js registers a second worker for the scope", () => {
        const registrations = sourceFiles(join(ROOT, "src"))
            .filter((file) => !relative(ROOT, file).startsWith("src/test/"))
            .filter((file) => /serviceWorker\s*\.\s*register\s*\(/.test(read(file)))
            .map((file) => relative(ROOT, file));
        for (const file of registrations) expect(read(join(ROOT, file))).toMatch(/\/sw\.js/);
    });
});
