import { test, expect } from "vitest";
import { makeFa02 } from "../../../scripts/conventions/fa02-api-call-in-service.js";
import { project } from "./_fixture.js";

const HOOK = "src/features/unit/use.unit.ts";

test("FA02: flags a server function call in a hook", () => {
    const p = project({ [HOOK]: `import { unitListFn } from "./unit.functions";\nexport const useUnit = () => unitListFn({ data: {} });` });
    const v = makeFa02([]).check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.rule).toBe("FA02");
});

test("FA02: flags a server function call in a component", () => {
    const p = project({ "src/features/unit/components/a.tsx": `export const a = () => unitDownloadFn({ data: {} });` });
    expect(makeFa02([]).check(p)).toHaveLength(1);
});

test("FA02: passes in *.service.ts, *.functions.ts, and test files", () => {
    const p = project({
        "src/features/unit/unit.service.ts": `export const list = () => unitListFn({ data: {} });`,
        "src/features/auth/auth.service.ts": `export const login = () => loginFn({ data: {} });`,
        "src/features/unit/unit.functions.ts": `export const b = () => unitListFn({ data: {} });`,
        "src/test/unit/a.test.ts": `unitListFn({ data: {} });`,
    });
    expect(makeFa02([]).check(p)).toEqual([]);
});

test("FA02: a call that is not a server function name passes", () => {
    const p = project({ [HOOK]: `export const useUnit = () => format(1);` });
    expect(makeFa02([]).check(p)).toEqual([]);
});

test("FA02: baseline hides a known call; a second call in the same file fails", () => {
    const p = project({ [HOOK]: `a(); unitListFn(); unitListFn();` });
    const v = makeFa02([`${HOOK}::unitListFn`]).check(p);
    expect(v).toHaveLength(1);
});

test("FA02: a stale baseline entry fails", () => {
    const p = project({ [HOOK]: `export const useUnit = () => 1;` });
    const v = makeFa02([`${HOOK}::unitListFn`]).check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("Stale baseline entry");
});
