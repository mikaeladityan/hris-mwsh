import { describe, expect, it } from "vitest";
import {
    collapsibleIds,
    divisionPath,
    filterTree,
    findDivision,
    findRole,
    flattenTree,
    sortRoles,
    toChartNodes,
    toggleCollapsed,
    validParentOptions,
    type DivisionNode,
    type DivisionRole,
} from "@/features/rbac/division/division-tree";

const role = (id: string, division: string, position: string, rank: number | null, accounts: number, isSystem = false): DivisionRole => ({
    id,
    slug: id,
    name: `${division} · ${position}`,
    position: { id: `p-${position}`, name: position, slug: position.toLowerCase(), rank, is_system: isSystem, is_cross_division: false },
    account_count: accounts,
});
const node = (id: string, name: string, parent: string | null, roles: DivisionRole[] = [], children: DivisionNode[] = []): DivisionNode => ({
    id, name, slug: id, parent_id: parent, roles, children,
});

const TREE: DivisionNode[] = [
    node("operasi", "Operasi", null, [role("operasi-manager", "Operasi", "Manager", 2, 1)], [
        node("produksi", "Produksi", "operasi", [role("produksi-kepala", "Produksi", "Kepala Unit", 3, 2)], [
            node("mixing", "Mixing", "produksi", [role("mixing-staff", "Mixing", "Staff", 4, 3)]),
            node("filling", "Filling", "produksi", [
                role("filling-staff", "Filling", "Staff", 4, 0),
                role("filling-kepala", "Filling", "Kepala Unit", 3, 1),
            ]),
        ]),
        node("pengadaan", "Pengadaan", "operasi", [], [node("impor", "Impor", "pengadaan")]),
    ]),
    node("system", "System", null, [
        role("superadmin", "System", "Super Admin", null, 0, true),
        role("developer", "System", "Developer", null, 1, true),
    ]),
];

const ids = (nodes: DivisionNode[]) => flattenTree(nodes).map((division) => division.id);

describe("flattenTree, findDivision, findRole, divisionPath", () => {
    it("flattens depth-first with depth and name path", () => {
        expect(flattenTree(TREE).map((d) => [d.id, d.depth, d.path.join(" / ")])).toEqual([
            ["operasi", 0, "Operasi"],
            ["produksi", 1, "Operasi / Produksi"],
            ["mixing", 2, "Operasi / Produksi / Mixing"],
            ["filling", 2, "Operasi / Produksi / Filling"],
            ["pengadaan", 1, "Operasi / Pengadaan"],
            ["impor", 2, "Operasi / Pengadaan / Impor"],
            ["system", 0, "System"],
        ]);
    });

    it("finds a Division, a Role with its Division, and a path", () => {
        expect(findDivision(TREE, "impor")?.name).toBe("Impor");
        expect(findDivision(TREE, "missing")).toBeUndefined();
        const hit = findRole(TREE, "filling-kepala");
        expect(hit?.role.position.name).toBe("Kepala Unit");
        expect(hit?.division.id).toBe("filling");
        expect(findRole(TREE, "missing")).toBeUndefined();
        expect(divisionPath(TREE, "filling")).toEqual(["Operasi", "Produksi", "Filling"]);
        expect(divisionPath(TREE, "missing")).toEqual([]);
    });
});

describe("validParentOptions", () => {
    it("excludes the Division itself and every descendant", () => {
        expect(validParentOptions(TREE, "produksi").map((option) => option.value)).toEqual(["operasi", "pengadaan", "impor", "system"]);
    });

    it("labels each option with the full path", () => {
        expect(validParentOptions(TREE, "produksi").find((option) => option.value === "impor")?.label).toBe("Operasi / Pengadaan / Impor");
    });

    it("offers every active Division for a new Division or an unknown id", () => {
        expect(validParentOptions(TREE, null)).toHaveLength(7);
        expect(validParentOptions(TREE, "missing")).toHaveLength(7);
    });

    it("never offers a hidden Division because the tree holds active Divisions only", () => {
        const withoutHidden = TREE.filter((division) => division.id !== "system");
        expect(validParentOptions(withoutHidden, "mixing").map((option) => option.value)).not.toContain("system");
    });
});

describe("sortRoles", () => {
    it("puts system Roles first, then rank ascending, then Positions without rank, then name", () => {
        const roles = [
            role("c", "X", "Staff", 4, 0),
            role("d", "X", "Tanpa Rank", null, 0),
            role("a", "X", "Super Admin", null, 0, true),
            role("b", "X", "Manager", 2, 0),
            role("e", "X", "Developer", null, 0, true),
        ];
        expect(sortRoles(roles).map((r) => r.id)).toEqual(["e", "a", "b", "c", "d"]);
        expect(roles.map((r) => r.id)).toEqual(["c", "d", "a", "b", "e"]);
    });
});

describe("filterTree", () => {
    it("keeps the matching Roles' Divisions and their ancestors, case-insensitive", () => {
        const result = filterTree(TREE, "  KEPALA ");
        expect(ids(result.nodes)).toEqual(["operasi", "produksi", "filling"]);
        expect([...result.roleIds].sort()).toEqual(["filling-kepala", "produksi-kepala"]);
        expect(result.divisionIds.size).toBe(0);
    });

    it("matches Division names", () => {
        const result = filterTree(TREE, "impor");
        expect(ids(result.nodes)).toEqual(["operasi", "pengadaan", "impor"]);
        expect([...result.divisionIds]).toEqual(["impor"]);
    });

    it("keeps Roles found by the account search", () => {
        const result = filterTree(TREE, "budi", new Set(["mixing-staff"]));
        expect(ids(result.nodes)).toEqual(["operasi", "produksi", "mixing"]);
        expect([...result.roleIds]).toEqual(["mixing-staff"]);
    });

    it("returns the full tree for an empty term and nothing for no match", () => {
        const all = filterTree(TREE, "  ");
        expect(all.nodes).toEqual(TREE);
        expect(all.roleIds.size + all.divisionIds.size).toBe(0);
        expect(filterTree(TREE, "zzz").nodes).toEqual([]);
    });
});

describe("collapse state", () => {
    it("lists every Division that has children", () => {
        expect([...collapsibleIds(TREE)].sort()).toEqual(["operasi", "pengadaan", "produksi"]);
    });

    it("toggles one id without changing the input set", () => {
        const start = new Set(["produksi"]);
        expect([...toggleCollapsed(start, "pengadaan")].sort()).toEqual(["pengadaan", "produksi"]);
        expect([...toggleCollapsed(start, "produksi")]).toEqual([]);
        expect([...start]).toEqual(["produksi"]);
    });
});

describe("toChartNodes", () => {
    it("adds counts, sorts Roles and hides the children of a collapsed Division", () => {
        const [operasi, system] = toChartNodes(TREE, new Set(["produksi"]));
        expect(operasi?.depth).toBe(0);
        expect(operasi?.childCount).toBe(2);
        expect(operasi?.descendantCount).toBe(5);
        expect(operasi?.accountCount).toBe(1);
        const produksi = operasi?.children[0];
        expect(produksi?.collapsed).toBe(true);
        expect(produksi?.children).toEqual([]);
        expect(produksi?.childCount).toBe(2);
        expect(produksi?.descendantCount).toBe(2);
        expect(system?.roles.map((r) => r.id)).toEqual(["developer", "superadmin"]);
        expect(system?.accountCount).toBe(1);
    });

    it("sorts Roles inside a visible child by rank", () => {
        const filling = toChartNodes(TREE, new Set())[0]?.children[0]?.children[1];
        expect(filling?.id).toBe("filling");
        expect(filling?.roles.map((r) => r.id)).toEqual(["filling-kepala", "filling-staff"]);
        expect(filling?.depth).toBe(2);
    });
});
