import { describe, expect, it } from "vitest";
import type { ResponsePermissionItemDTO } from "@hris/shared/rbac/permission/permission.schema";
import { groupPermissions } from "@/features/rbac/permission/use.permission";

const permission = (key: string, group?: string): ResponsePermissionItemDTO => ({
    key,
    description: key,
    module: "purchase",
    ...(group ? { group } : {}),
});

describe("permission catalog grouping", () => {
    it("uses catalog groups to keep all three PO categories independent", () => {
        const grouped = groupPermissions([
            permission("purchase:po:fragrance:read", "Purchase Order — Fragrance"),
            permission("purchase:po:import:read", "Purchase Order — Import"),
            permission("purchase:po:local:read", "Purchase Order — Local"),
        ]);

        expect(grouped.map((group) => group.module)).toEqual([
            "Purchase Order — Fragrance",
            "Purchase Order — Import",
            "Purchase Order — Local",
        ]);
        expect(grouped.every((group) => group.items.length === 1)).toBe(true);
    });

    it("falls back to the existing module presentation label", () => {
        expect(groupPermissions([permission("purchase:other:read")])[0]?.module).toBe("purchase");
    });
});
