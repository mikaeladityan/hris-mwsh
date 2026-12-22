// T42: each privacy-notice route has the guard key of the "Screens" table of privacy-notice/ui.md (FS01, FQ04).
// The guard is UX only; the API `RequirePerm` stays the authority. A route file holds no logic, so the test reads its source.
import { describe, expect, it } from "vitest";

const sources = import.meta.glob<string>("/src/app/\\(application\\)/privacy-notice/**/*.tsx", { query: "?raw", import: "default", eager: true });

const GUARDS: Array<[string, string]> = [
    ["/src/app/(application)/privacy-notice/index.tsx", "PERMISSIONS.privacyNotice.read"],
    ["/src/app/(application)/privacy-notice/new.tsx", "PERMISSIONS.privacyNotice.manage"],
    ["/src/app/(application)/privacy-notice/$id.tsx", "PERMISSIONS.privacyNotice.read"],
];

describe("privacy-notice route guards (ui.md Screens)", () => {
    it.each(GUARDS)("%s calls requirePermission with %s", (file, key) => {
        expect(sources[file], `${file} exists`).toBeDefined();
        expect(sources[file]).toContain(`requirePermission(context.store, ${key})`);
    });

    it("has no route outside the Screens table (the employee page belongs to the employee shell)", () => {
        expect(Object.keys(sources).sort()).toEqual(GUARDS.map(([file]) => file).sort());
    });
});
