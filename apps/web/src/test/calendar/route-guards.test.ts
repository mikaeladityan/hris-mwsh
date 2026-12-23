// T42: each calendar route has the guard key of the "Screens" table of calendar/ui.md (FS01, FQ04).
// The guard is UX only; the API `RequirePerm` stays the authority. A route file holds no logic, so the test reads its source.
import { describe, expect, it } from "vitest";

const sources = import.meta.glob<string>("/src/app/\\(application\\)/calendar/**/*.tsx", { query: "?raw", import: "default", eager: true });

const GUARDS: Array<[string, string]> = [
    ["/src/app/(application)/calendar/index.tsx", "PERMISSIONS.calendar.read"],
    ["/src/app/(application)/calendar/$id.tsx", "PERMISSIONS.calendar.read"],
    ["/src/app/(application)/calendar/changes/index.tsx", "PERMISSIONS.calendar.read"],
    ["/src/app/(application)/calendar/changes/new.tsx", "PERMISSIONS.calendar.manage"],
    ["/src/app/(application)/calendar/changes/import.tsx", "PERMISSIONS.calendar.manage"],
    ["/src/app/(application)/calendar/changes/$id.tsx", "PERMISSIONS.calendar.read"],
    ["/src/app/(application)/calendar/source/index.tsx", "PERMISSIONS.calendar.read"],
    ["/src/app/(application)/calendar/source/import.tsx", "PERMISSIONS.calendar.manage"],
];

describe("calendar route guards (ui.md Screens)", () => {
    it.each(GUARDS)("%s calls requirePermission with %s", (file, key) => {
        expect(sources[file], `${file} exists`).toBeDefined();
        expect(sources[file]).toContain(`requirePermission(context.store, ${key})`);
    });

    it("has no route outside the Screens table", () => {
        expect(Object.keys(sources).sort()).toEqual(GUARDS.map(([file]) => file).sort());
    });
});
