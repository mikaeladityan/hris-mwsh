import { describe, expect, test } from "vitest";
import type { ResponsePermissionItemDTO } from "@hris/shared/rbac/permission/permission.schema";
import {
    applyScopeLevel,
    buildPermissionMeta,
    canDelegatePermission,
    clearWithDependents,
    permissionDiff,
    replacePermissionSelection,
    scopeLevelOf,
    selectWithPrerequisites,
    togglePermissionScope,
    withoutNewRetired,
    withPrerequisites,
} from "@/features/rbac/role/permission-selection";

describe("permission selection", () => {
    test("toggles an all-selected scope off and an incomplete scope on", () => {
        expect([...togglePermissionScope(new Set(["a", "b"]), ["a", "b"])].sort()).toEqual([]);
        expect([...togglePermissionScope(new Set(["a"]), ["a", "b"])].sort()).toEqual(["a", "b"]);
    });

    test("computes sorted added and removed keys without touching unrelated scopes", () => {
        const diff = permissionDiff(new Set(["a", "outside"]), new Set(["b", "outside"]));
        expect(diff).toEqual({ added: ["b"], removed: ["a"] });
    });
});

describe("copy from another Role", () => {
    test("replaces the selection with the source keys and reports the diff against the saved set", () => {
        const initial = new Set(["a", "b"]);
        const result = replacePermissionSelection(initial, ["b", "c", "c"]);
        expect([...result.selected].sort()).toEqual(["b", "c"]);
        expect(result.diff).toEqual({ added: ["c"], removed: ["a"] });
        expect([...initial].sort()).toEqual(["a", "b"]);
    });

    test("an empty source clears the selection", () => {
        const result = replacePermissionSelection(new Set(["a"]), []);
        expect(result.selected.size).toBe(0);
        expect(result.diff).toEqual({ added: [], removed: ["a"] });
    });
});

describe("access level per scope", () => {
    const user = ["user:read", "user:create", "user:update", "user:delete"];

    test("Kelola selects view and manage keys and clears full keys (AC1)", () => {
        const next = applyScopeLevel(new Set(["user:delete", "outside"]), user, "manage");
        expect([...next].sort()).toEqual(["outside", "user:create", "user:read", "user:update"]);
    });

    test("Penuh selects every key; Tidak ada clears the scope only (AC2)", () => {
        expect([...applyScopeLevel(new Set(), user, "full")].sort()).toEqual([...user].sort());
        expect([...applyScopeLevel(new Set([...user, "outside"]), user, "none")]).toEqual(["outside"]);
    });

    test("scopeLevelOf names the level, or custom when the selection matches none (AC3)", () => {
        expect(scopeLevelOf(new Set(), user)).toBe("none");
        expect(scopeLevelOf(new Set(["user:read"]), user)).toBe("view");
        expect(scopeLevelOf(new Set(["user:read", "user:create", "user:update"]), user)).toBe("manage");
        expect(scopeLevelOf(new Set(user), user)).toBe("full");
        expect(scopeLevelOf(new Set(["user:read", "user:delete"]), user)).toBe("custom");
    });
});

describe("automatic prerequisites", () => {
    test("selecting a write key adds its read key and reports it (AC4)", () => {
        const result = selectWithPrerequisites(new Set(), "user:update");
        expect([...result.selected].sort()).toEqual(["user:read", "user:update"]);
        expect(result.added).toEqual(["user:read"]);
    });

    test("already selected prerequisites are not reported again", () => {
        const result = selectWithPrerequisites(new Set(["activity_log:read"]), "activity_log:clean");
        expect(result.added).toEqual([]);
    });

    test("clearing a needed key lists and clears its selected dependents", () => {
        const selected = new Set(["user:read", "user:create", "user:delete", "outside"]);
        const result = clearWithDependents(selected, "user:read");
        expect(result.dependents.sort()).toEqual(["user:create", "user:delete"]);
        expect([...result.selected]).toEqual(["outside"]);
    });

    test("clearing a key nobody needs reports no dependents", () => {
        const result = clearWithDependents(new Set(["user:delete", "user:read"]), "user:delete");
        expect(result.dependents).toEqual([]);
        expect([...result.selected]).toEqual(["user:read"]);
    });
});

describe("delegation in the editor", () => {
    const holder = (perms: string[], isSystem = false) => ({
        isSuperAdmin: isSystem,
        perms,
        has: (key: string) => isSystem || perms.includes(key),
    });

    test("a static key stays delegable only when the actor holds it", () => {
        expect(canDelegatePermission("user:update", holder(["user:update"]))).toBe(true);
        expect(canDelegatePermission("user:update", holder(["user:read"]))).toBe(false);
        expect(canDelegatePermission("user:update", holder([], true))).toBe(true);
    });

    test("a key outside the registry needs a system position or the same key", () => {
        expect(canDelegatePermission("payroll:read", holder([], true))).toBe(true);
        expect(canDelegatePermission("payroll:read", holder(["payroll:read"]))).toBe(true);
        expect(canDelegatePermission("payroll:read", holder(["user:read"]))).toBe(false);
    });
});

describe("bulk prerequisites (code review §B r1 F1)", () => {
    test("adds the prerequisites of every key a bulk change added, once each", () => {
        const before = new Set<string>();
        const next = new Set(["user:create", "user:update", "activity_log:clean"]);
        const result = withPrerequisites(before, next);
        expect(result.added.sort()).toEqual(["activity_log:read", "user:read"]);
        expect(result.selected.has("user:read")).toBe(true);
    });

    test("a bulk change that removes keys adds nothing", () => {
        const result = withPrerequisites(new Set(["user:read", "user:delete"]), new Set(["user:read"]));
        expect(result.added).toEqual([]);
        expect([...result.selected]).toEqual(["user:read"]);
    });
});

// Level and prerequisites come from the item metadata when the API sends them.
const catalogItems: ResponsePermissionItemDTO[] = [
    { key: "payroll:slip:read", description: "Lihat slip", module: "payroll", level: "view", depends_on: [] },
    { key: "payroll:slip:approve", description: "Setujui slip", module: "payroll", level: "full", depends_on: ["payroll:slip:read"] },
    { key: "payroll:slip:edit", description: "Ubah slip", module: "payroll", level: "manage", depends_on: ["payroll:slip:read"] },
    { key: "payroll:old:read", description: "Lama", module: "payroll", level: "view", depends_on: [], retired: true },
];
const meta = buildPermissionMeta(catalogItems);

describe("selection from the item metadata (AC52, AC45)", () => {
    test("ticking a key adds its prerequisite from depends_on and reports it", () => {
        const result = selectWithPrerequisites(new Set(), "payroll:slip:approve", meta);
        expect([...result.selected].sort()).toEqual(["payroll:slip:approve", "payroll:slip:read"]);
        expect(result.added).toEqual(["payroll:slip:read"]);
    });

    test("unticking the read key lists the keys that need it", () => {
        const selected = new Set(["payroll:slip:read", "payroll:slip:approve", "payroll:slip:edit", "outside"]);
        const result = clearWithDependents(selected, "payroll:slip:read", meta);
        expect([...result.dependents].sort()).toEqual(["payroll:slip:approve", "payroll:slip:edit"]);
        expect([...result.selected]).toEqual(["outside"]);
    });

    test("the scope level uses the level of each item", () => {
        const keys = catalogItems.slice(0, 3).map((item) => item.key);
        expect([...applyScopeLevel(new Set(), keys, "manage", meta)].sort()).toEqual(["payroll:slip:edit", "payroll:slip:read"]);
        expect(scopeLevelOf(new Set(["payroll:slip:read", "payroll:slip:edit"]), keys, meta)).toBe("manage");
        expect(scopeLevelOf(new Set(["payroll:slip:read", "payroll:slip:approve"]), keys, meta)).toBe("custom");
    });

    test("a bulk change adds the prerequisites from depends_on", () => {
        const result = withPrerequisites(new Set(), new Set(["payroll:slip:approve"]), meta);
        expect([...result.selected].sort()).toEqual(["payroll:slip:approve", "payroll:slip:read"]);
        expect(result.added).toEqual(["payroll:slip:read"]);
    });

    test("a static key without level or depends_on in the item falls back to the static helpers", () => {
        const fallback = buildPermissionMeta([{ key: "user:create", description: "Tambah", module: "user" }, { key: "user:read", description: "Lihat", module: "user" }]);
        expect(fallback.level("user:create")).toBe("manage");
        expect(fallback.prerequisites("user:create")).toEqual(["user:read"]);
        expect(selectWithPrerequisites(new Set(), "user:create", fallback).added).toEqual(["user:read"]);
    });

    test("a retired key can be unticked but never newly ticked (AC45)", () => {
        expect(meta.retired("payroll:old:read")).toBe(true);
        expect(meta.retired("payroll:slip:read")).toBe(false);
        const before = new Set(["payroll:slip:read"]);
        // A bulk "Pilih semua" over the scope would add the retired key: it is dropped again.
        const ticked = new Set([...before, "payroll:old:read", "payroll:slip:edit"]);
        expect([...withoutNewRetired(before, ticked, meta)].sort()).toEqual(["payroll:slip:edit", "payroll:slip:read"]);
        // A held retired key stays selected until the admin unticks it.
        const held = new Set(["payroll:old:read"]);
        expect([...withoutNewRetired(held, new Set(["payroll:old:read", "payroll:slip:read"]), meta)].sort()).toEqual(["payroll:old:read", "payroll:slip:read"]);
        expect([...withoutNewRetired(held, new Set(), meta)]).toEqual([]);
    });
});
