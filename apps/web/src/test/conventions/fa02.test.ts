import { test, expect } from "vitest";
import { makeFa02 } from "../../../scripts/conventions/fa02-api-call-in-service.js";
import { project } from "./_fixture.js";

const HOOK = "src/features/unit/use.unit.ts";

test("FA02: flags apiFetch in a hook", () => {
    const p = project({ [HOOK]: `import { apiFetch } from "@/lib/api";\nexport const useUnit = () => apiFetch("/x");` });
    const v = makeFa02([]).check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.rule).toBe("FA02");
});

test("FA02: flags apiFetchBlob in a component", () => {
    const p = project({ "src/features/unit/components/a.tsx": `export const a = () => apiFetchBlob("/x");` });
    expect(makeFa02([]).check(p)).toHaveLength(1);
});

test("FA02: passes in *.service.ts, lib/api.ts, and test files", () => {
    const p = project({
        "src/features/unit/unit.service.ts": `export const list = () => apiFetch("/x");`,
        "src/features/auth/auth.service.ts": `export const login = () => apiFetch("/x");`,
        "src/lib/api.ts": `export const apiFetchBlob = () => apiFetch("/y");`,
        "src/test/unit/a.test.ts": `apiFetch("/x");`,
    });
    expect(makeFa02([]).check(p)).toEqual([]);
});

test("FA02: baseline hides a known call; a second call in the same file fails", () => {
    const p = project({ [HOOK]: `a(); apiFetch("/1"); apiFetch("/2");` });
    const v = makeFa02([`${HOOK}::apiFetch`]).check(p);
    expect(v).toHaveLength(1);
});

test("FA02: a stale baseline entry fails", () => {
    const p = project({ [HOOK]: `export const useUnit = () => 1;` });
    const v = makeFa02([`${HOOK}::apiFetch`]).check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("Stale baseline entry");
});
