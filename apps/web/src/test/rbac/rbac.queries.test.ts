import { expect, it, vi } from "vitest";

vi.mock("@/features/rbac/division/division.service", () => ({ list: vi.fn(), tree: vi.fn() }));
vi.mock("@/features/rbac/position/position.service", () => ({ list: vi.fn() }));
vi.mock("@/features/rbac/role/role.service", () => ({ list: vi.fn(), detail: vi.fn() }));
vi.mock("@/features/rbac/account/account.service", () => ({ list: vi.fn() }));

import { divisionQueries } from "@/features/rbac/division/division.queries";
import { positionQueries } from "@/features/rbac/position/position.queries";
import { roleQueries } from "@/features/rbac/role/role.queries";
import { rbacAccountQueries } from "@/features/rbac/account/account.queries";

it("every RBAC query key starts with its feature root", () => {
    expect(divisionQueries.tree().queryKey).toEqual(["rbac.division", "tree"]);
    expect(divisionQueries.hidden().queryKey).toEqual(["rbac.division", "hidden"]);
    expect(positionQueries.list({}).queryKey).toEqual(["rbac.position", "list", {}]);
    expect(roleQueries.detail("r1").queryKey).toEqual(["rbac.role", "detail", "r1"]);
    expect(roleQueries.list({ search: "staff" }).queryKey).toEqual(["rbac.role", "list", { search: "staff" }]);
});

it("filters change the key", () => {
    expect(positionQueries.list({ include_system: true }).queryKey).not.toEqual(positionQueries.list({}).queryKey);
    expect(roleQueries.list({ division_id: "d1" }).queryKey).not.toEqual(roleQueries.list({ division_id: "d2" }).queryKey);
    expect(roleQueries.detail("r1").queryKey).not.toEqual(roleQueries.list({}).queryKey);
});

it("account keys isolate the signed-in account and every filter", () => {
    const query = { role_id: "r1", page: 1, take: 100 };
    expect(rbacAccountQueries.list("acc-a", query).queryKey).toEqual(["rbac.account", "acc-a", "list", query]);
    expect(rbacAccountQueries.list("acc-a", query).queryKey).not.toEqual(rbacAccountQueries.list("acc-b", query).queryKey);
    expect(rbacAccountQueries.list("acc-a", query).queryKey).not.toEqual(rbacAccountQueries.list("acc-a", { ...query, search: "budi" }).queryKey);
});
