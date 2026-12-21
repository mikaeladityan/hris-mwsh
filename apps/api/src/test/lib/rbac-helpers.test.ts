import { describe, expect, test } from "bun:test";
import { buildTree, descendantIds, wouldCreateCycle } from "../../lib/rbac/division-tree.js";
import { DIVISION_TREE, POSITION_ORDER, RBAC_GRANT } from "../../lib/rbac/locks.js";
import { isProtectedRole, missingPermissions } from "../../lib/rbac/role-assignment.js";
import { roleDisplayName } from "../../lib/rbac/role-name.js";
import { nextAvailableSlug, slugLookupPrefix } from "../../lib/rbac/slug.js";

// a ─┬─ b ─┬─ c
//    │     └─ d
//    └─ e
// f
const rows = [
    { id: "a", parent_id: null },
    { id: "b", parent_id: "a" },
    { id: "c", parent_id: "b" },
    { id: "d", parent_id: "b" },
    { id: "e", parent_id: "a" },
    { id: "f", parent_id: null },
];

describe("locks", () => {
    test("uses the plan's fixed advisory lock keys", () => {
        expect([DIVISION_TREE, POSITION_ORDER, RBAC_GRANT]).toEqual([7_301_001, 7_301_002, 7_301_003]);
    });
});

describe("buildTree", () => {
    test("nests children under parents and keeps the input order", () => {
        const tree = buildTree(rows);
        expect(tree.map((node) => node.id)).toEqual(["a", "f"]);
        expect(tree[0]?.children.map((node) => node.id)).toEqual(["b", "e"]);
        expect(tree[0]?.children[0]?.children.map((node) => node.id)).toEqual(["c", "d"]);
        expect(tree[1]?.children).toEqual([]);
    });

    test("treats a row whose parent is not in the list as a root", () => {
        expect(buildTree([{ id: "x", parent_id: "missing" }]).map((node) => node.id)).toEqual(["x"]);
    });
});

describe("descendantIds", () => {
    test("returns every level below the node, without the node", () => {
        expect([...descendantIds(rows, "a")].sort()).toEqual(["b", "c", "d", "e"]);
        expect(descendantIds(rows, "c").size).toBe(0);
    });

    test("stops on a cycle in bad data", () => {
        const cyclic = [{ id: "p", parent_id: "q" }, { id: "q", parent_id: "p" }];
        expect([...descendantIds(cyclic, "p")]).toEqual(["q"]);
    });
});

describe("wouldCreateCycle", () => {
    test("rejects the node itself and any descendant as the new parent", () => {
        expect(wouldCreateCycle(rows, "a", "a")).toBe(true);
        expect(wouldCreateCycle(rows, "a", "c")).toBe(true);
        expect(wouldCreateCycle(rows, "b", "d")).toBe(true);
    });

    test("allows a root move, a sibling and another branch", () => {
        expect(wouldCreateCycle(rows, "b", null)).toBe(false);
        expect(wouldCreateCycle(rows, "e", "b")).toBe(false);
        expect(wouldCreateCycle(rows, "a", "f")).toBe(false);
    });
});

describe("roleDisplayName", () => {
    test("joins Division and Position with a middle dot", () => {
        expect(roleDisplayName({ name: "IC" }, { name: "Staff" })).toBe("IC · Staff");
    });
});

describe("nextAvailableSlug", () => {
    test("returns the base, then -2, -3 for taken values", () => {
        expect(nextAvailableSlug("ic-staff", [], 200)).toBe("ic-staff");
        expect(nextAvailableSlug("ic-staff", ["ic-staff"], 200)).toBe("ic-staff-2");
        expect(nextAvailableSlug("ic-staff", ["ic-staff", "ic-staff-2"], 200)).toBe("ic-staff-3");
    });

    test("cuts the base so the suffix fits the column", () => {
        const base = "a".repeat(100);
        const slug = nextAvailableSlug(base, [base], 100);
        expect(slug).toBe(`${"a".repeat(98)}-2`);
        expect(slug.length).toBe(100);
    });

    test("a base with a trailing dash matches the slug without the dash", () => {
        expect(nextAvailableSlug("staff-", [], 100)).toBe("staff");
        expect(nextAvailableSlug("staff-", ["staff"], 100)).toBe("staff-2");
        expect(slugLookupPrefix("staff-", 100)).toBe("staff");
    });

    test("slugLookupPrefix keeps room for a suffix", () => {
        expect(slugLookupPrefix("abcdefghij", 12)).toBe("abcd");
        expect(slugLookupPrefix("ab", 200)).toBe("ab");
    });
});

describe("missingPermissions", () => {
    test("lists required keys the holder lacks, once each", () => {
        expect(missingPermissions(["a", "b"], ["b", "c", "c"])).toEqual(["c"]);
        expect(missingPermissions(["a"], [])).toEqual([]);
    });
});

describe("isProtectedRole", () => {
    test("protects the developer slug and every system Position", () => {
        expect(isProtectedRole({ slug: "developer", position: { is_system: false } })).toBe(true);
        expect(isProtectedRole({ slug: "ops-head", position: { is_system: true } })).toBe(true);
        expect(isProtectedRole({ slug: "ops-head", position: { is_system: false } })).toBe(false);
    });
});
