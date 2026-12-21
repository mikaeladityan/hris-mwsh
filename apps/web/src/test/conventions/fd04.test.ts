import { test, expect } from "vitest";
import { makeFd04 } from "../../../scripts/conventions/fd04-validate-search-parse.js";
import { project } from "./_fixture.js";

const ROUTE = "src/app/(application)/master/unit/index.tsx";

const route = (validate: string): string =>
    `export const Route = createFileRoute("/x")({ validateSearch: ${validate}, component: Page });`;

test("FD04: flags validateSearch that calls <Schema>.parse(search)", () => {
    const p = project({ [ROUTE]: route("(search) => QueryUnitSchema.parse(search)") });
    const v = makeFd04([]).check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.rule).toBe("FD04");
});

test("FD04: flags a parse call inside a block body", () => {
    const p = project({ [ROUTE]: route("(search) => { const q = QuerySchema.parse(search); return q; }") });
    expect(makeFd04([]).check(p)).toHaveLength(1);
});

test("FD04: passes the lenient helper and a named validator", () => {
    const p = project({
        [ROUTE]: route("(search) => parseListSearch(QueryUnitSchema, search)"),
        "src/app/(application)/b.tsx": route("validateItemStockImportSearch"),
    });
    expect(makeFd04([]).check(p)).toEqual([]);
});

test("FD04: ignores files outside src/app and JSON.parse", () => {
    const p = project({
        "src/features/x/x.ts": route("(s) => Q.parse(s)"),
        [ROUTE]: route("(search) => JSON.parse(String(search.q))"),
    });
    expect(makeFd04([]).check(p)).toEqual([]);
});

test("FD04: baseline hides a known route; a stale entry fails", () => {
    const p = project({ [ROUTE]: route("(search) => Q.parse(search)") });
    expect(makeFd04([ROUTE]).check(p)).toEqual([]);
    const q = project({ [ROUTE]: route("(s) => parseListSearch(Q, s)") });
    const v = makeFd04([ROUTE]).check(q);
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("Stale baseline entry");
});

test("FD04: passes <Schema>.parse of an argument other than the validateSearch parameter", () => {
    const p = project({
        [ROUTE]: route("(search) => { const base = Q.parse(defaults); return { ...base, ...parseListSearch(Q, search) }; }"),
    });
    expect(makeFd04([]).check(p)).toEqual([]);
});

test("FD04: flags parse of the parameter in a nested expression", () => {
    const p = project({ [ROUTE]: route("(s) => ({ ...Q.parse(s) })") });
    expect(makeFd04([]).check(p)).toHaveLength(1);
});

test("FD04: flags parse of a property or spread of the parameter", () => {
    const p = project({
        [ROUTE]: route("(search) => ({ tab: TabSchema.parse(search.tab) })"),
        "src/app/(application)/b.tsx": route("(search) => Q.parse({ year: 1, ...search })"),
    });
    expect(makeFd04([]).check(p)).toHaveLength(2);
});

test("FD04: passes a property named like the parameter", () => {
    const p = project({ [ROUTE]: route('(search) => Q.parse({ search: "literal" })') });
    expect(makeFd04([]).check(p)).toEqual([]);
});

test("FD04: flags Q.parse(search), Q.parse(search.tab), Q.parse({ ...search }), and a shorthand property", () => {
    const p = project({
        [ROUTE]: route("(search) => Q.parse(search)"),
        "src/app/(application)/b.tsx": route("(search) => Q.parse(search.tab)"),
        "src/app/(application)/c.tsx": route("(search) => Q.parse({ ...search })"),
        "src/app/(application)/d.tsx": route("(search) => Q.parse({ search })"),
    });
    expect(makeFd04([]).check(p)).toHaveLength(4);
});
