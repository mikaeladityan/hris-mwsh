import { test, expect } from "vitest";
import { makeFa01 } from "../../../scripts/conventions/fa01-route-file-shape.js";
import { project } from "./_fixture.js";

const ROUTE = "src/app/(application)/master/unit/index.tsx";

const clean = `
import { createFileRoute } from "@tanstack/react-router";
export const Route = createFileRoute("/x")({
    beforeLoad: () => 1,
    pendingComponent: Pending,
    component: Page,
});
function Pending() { return null; }
function Page() { return <UnitPage />; }
`;

test("FA01: passes Route + page + pending component", () => {
    expect(makeFa01([]).check(project({ [ROUTE]: clean }))).toEqual([]);
});

test("FA01: passes a route with an inline component", () => {
    const p = project({ [ROUTE]: `export const Route = createFileRoute("/x")({ component: () => <A /> });` });
    expect(makeFa01([]).check(p)).toEqual([]);
});

test("FA01: flags an exported helper", () => {
    const p = project({ [ROUTE]: clean + `\nexport const buildKey = (a: string) => a;` });
    const v = makeFa01([]).check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.rule).toBe("FA01");
    expect(v[0]!.message).toContain("buildKey");
});

test("FA01: flags a business component besides the page component", () => {
    const p = project({ [ROUTE]: clean + `\nfunction UnitTable() { return null; }\nconst ROWS = 3;` });
    const v = makeFa01([]).check(p);
    expect(v.map((x) => x.message).join("|")).toContain("UnitTable");
    expect(v).toHaveLength(2);
});

test("FA01: ignores files outside (application) and type declarations", () => {
    const p = project({
        "src/app/(auth)/login.tsx": clean + `\nexport const x = 1;`,
        [ROUTE]: clean + `\nexport type Props = { a: string };\ninterface B { c: 1 }`,
    });
    expect(makeFa01([]).check(p)).toEqual([]);
});

test("FA01: baseline hides a known declaration; a stale entry fails", () => {
    const p = project({ [ROUTE]: clean + `\nfunction Extra() { return null; }` });
    expect(makeFa01([`${ROUTE}::Extra`]).check(p)).toEqual([]);
    const v = makeFa01([`${ROUTE}::Gone`]).check(project({ [ROUTE]: clean }));
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("Stale baseline entry");
});
