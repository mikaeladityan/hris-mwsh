import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/rbac/permission/permission.functions", () => ({ permissionListFn: vi.fn() }));

import * as fns from "@/features/rbac/permission/permission.functions";
import * as permissionService from "@/features/rbac/permission/permission.service";

afterEach(() => vi.clearAllMocks());

describe("permissionService", () => {
    it("list calls permissionListFn without input and returns the catalog", async () => {
        const catalog = [{ key: "item:fg:read", description: "Read", module: "item" }];
        vi.mocked(fns.permissionListFn).mockResolvedValueOnce({ ok: true, data: catalog } as never);
        await expect(permissionService.list()).resolves.toEqual(catalog);
        expect(fns.permissionListFn).toHaveBeenCalledWith({ data: {} });
    });
});
