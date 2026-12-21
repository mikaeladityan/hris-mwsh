import { describe, expect, test } from "vitest";
import type { ResponseRoleDTO } from "@hris/shared/rbac/role/role.schema";
import type { ResponseDivisionTreeNodeDTO } from "@hris/shared/rbac/division/division.schema";
import { collectActiveDivisionIds, filterCopyRoleOptions } from "@/features/rbac/role/copy-role";

const NOW = new Date("2026-10-16T00:00:00.000Z");

const makeRole = (overrides: Partial<ResponseRoleDTO> = {}): ResponseRoleDTO => ({
    id: "00000000-0000-4000-8000-000000000001",
    slug: "operasional-staff",
    name: "Operasional · Staff",
    division: { id: "div-active-1", name: "Operasional", slug: "operasional" },
    position: { id: "pos-1", name: "Staff", slug: "staff", rank: 3, is_system: false, is_cross_division: false },
    permissions: ["system:role:manage"],
    account_count: 1,
    created_at: NOW,
    updated_at: NOW,
    ...overrides,
});

describe("collectActiveDivisionIds", () => {
    test("collects all division IDs from a nested tree", () => {
        const tree: ResponseDivisionTreeNodeDTO[] = [
            {
                id: "div-root-1",
                name: "Supply Chain",
                slug: "supply-chain",
                parent_id: null,
                roles: [],
                children: [
                    {
                        id: "div-child-1",
                        name: "PPIC",
                        slug: "ppic",
                        parent_id: "div-root-1",
                        roles: [],
                        children: [
                            {
                                id: "div-grandchild-1",
                                name: "QC",
                                slug: "qc",
                                parent_id: "div-child-1",
                                roles: [],
                                children: [],
                            },
                        ],
                    },
                ],
            },
            {
                id: "div-root-2",
                name: "Purchasing",
                slug: "purchasing",
                parent_id: null,
                roles: [],
                children: [],
            },
        ];

        const ids = collectActiveDivisionIds(tree);
        expect(ids).toEqual(new Set(["div-root-1", "div-child-1", "div-grandchild-1", "div-root-2"]));
    });

    test("returns an empty set for an empty tree", () => {
        expect(collectActiveDivisionIds([])).toEqual(new Set());
    });
});

describe("filterCopyRoleOptions", () => {
    const activeDivisions = new Set(["div-active-1", "div-active-2"]);
    const currentRoleId = "role-current";

    test("excludes roles from hidden divisions", () => {
        const roleActive = makeRole({ id: "role-1", division: { id: "div-active-1", name: "Div A", slug: "div-a" } });
        const roleHidden = makeRole({ id: "role-2", division: { id: "div-hidden-1", name: "Hidden Div", slug: "hidden-div" } });

        const result = filterCopyRoleOptions([roleActive, roleHidden], currentRoleId, activeDivisions);
        expect(result.map((r) => r.id)).toEqual(["role-1"]);
    });

    test("excludes system roles", () => {
        const systemRole = makeRole({
            id: "role-sys",
            position: { id: "pos-sys", name: "Developer", slug: "developer", rank: null, is_system: true, is_cross_division: false },
        });
        const normalRole = makeRole({ id: "role-normal" });

        const result = filterCopyRoleOptions([systemRole, normalRole], currentRoleId, activeDivisions);
        expect(result.map((r) => r.id)).toEqual(["role-normal"]);
    });

    test("excludes the current role being edited", () => {
        const currentRole = makeRole({ id: currentRoleId });
        const otherRole = makeRole({ id: "role-other" });

        const result = filterCopyRoleOptions([currentRole, otherRole], currentRoleId, activeDivisions);
        expect(result.map((r) => r.id)).toEqual(["role-other"]);
    });

    test("returns empty array when active divisions set is empty", () => {
        const role = makeRole({ id: "role-1" });
        const result = filterCopyRoleOptions([role], currentRoleId, new Set());
        expect(result).toEqual([]);
    });
});
