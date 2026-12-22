import { describe, expect, it } from "vitest";
import type { ResponsePermissionItemDTO } from "@/lib/contract-types";
import { groupPermissions } from "@/features/rbac/permission/use.permission";

const permission = (key: string, group?: string): ResponsePermissionItemDTO => ({
    key,
    description: key,
    module: "leave",
    ...(group ? { group } : {}),
});

describe("permission catalog grouping", () => {
    it("uses catalog groups to keep all three leave categories independent", () => {
        const grouped = groupPermissions([
            permission("leave:annual:read", "Cuti — Tahunan"),
            permission("leave:sick:read", "Cuti — Sakit"),
            permission("leave:special:read", "Cuti — Khusus"),
        ]);

        expect(grouped.map((group) => group.module)).toEqual([
            "Cuti — Tahunan",
            "Cuti — Sakit",
            "Cuti — Khusus",
        ]);
        expect(grouped.every((group) => group.items.length === 1)).toBe(true);
    });

    it("falls back to the existing module presentation label", () => {
        expect(groupPermissions([permission("leave:other:read")])[0]?.module).toBe("leave");
    });
});
