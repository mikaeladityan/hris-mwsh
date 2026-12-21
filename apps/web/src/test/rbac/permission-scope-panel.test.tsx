// @vitest-environment jsdom
import { fireEvent, render, screen, within } from "@testing-library/react";
import { expect, test, vi } from "vitest";
import { getAllPermissions } from "@hris/shared/rbac/permissions";
import { getPermissionScopes } from "@/features/rbac/permission/permission-scopes";
import { PermissionScopePanel } from "@/features/rbac/role/components/permission-scope-panel";
import { buildPermissionMeta } from "@/features/rbac/role/permission-selection";

test("a scope panel keeps the original selection keys on a toggle and on Pilih sisanya", () => {
    const key = "user:create";
    const onToggle = vi.fn();
    const onToggleScope = vi.fn();
    render(<PermissionScopePanel
        scopes={getPermissionScopes(getAllPermissions().filter((item) => item.key === "user:read" || item.key === key))}
        selected={new Set([key])}
        onToggle={onToggle}
        onToggleScope={onToggleScope}
        onScopeLevel={vi.fn()}
        delegable={() => true}
    />);
    const checkbox = screen.getByRole("checkbox", { name: /Tambah user baru/ });
    expect(checkbox.getAttribute("data-state")).toBe("checked");
    fireEvent.click(checkbox);
    expect(onToggle).toHaveBeenCalledWith(key);
    fireEvent.click(screen.getByRole("button", { name: "Pilih sisanya" }));
    expect(onToggleScope).toHaveBeenCalledWith(["user:read", key]);
});

// #111 access level control, auto-added notice, and blocked prerequisites.
test("the level control sets the scope level and shows the current level", () => {
    const onScopeLevel = vi.fn();
    const items = [
        { key: "user:read", description: "Lihat user", module: "user" },
        { key: "user:create", description: "Tambah user", module: "user" },
        { key: "user:delete", description: "Hapus user", module: "user" },
    ];
    render(<PermissionScopePanel
        scopes={getPermissionScopes(items)}
        selected={new Set(["user:read"])}
        onToggle={vi.fn()}
        onToggleScope={vi.fn()}
        onScopeLevel={onScopeLevel}
        delegable={() => true}
    />);
    const group = screen.getByRole("radiogroup", { name: "Level akses User" });
    expect(within(group).getByRole("radio", { name: "Lihat" }).getAttribute("aria-checked")).toBe("true");
    fireEvent.click(within(group).getByRole("radio", { name: "Kelola" }));
    expect(onScopeLevel).toHaveBeenCalledWith(["user:read", "user:create", "user:delete"], "manage");
});

test("a custom selection shows Kustom and a key the actor cannot delegate shows as blocked", () => {
    const items = [
        { key: "user:read", description: "Lihat user", module: "user" },
        { key: "user:delete", description: "Hapus user", module: "user" },
        { key: "user:create", description: "Tambah user", module: "user" },
    ];
    render(<PermissionScopePanel
        scopes={getPermissionScopes(items)}
        selected={new Set(["user:read", "user:delete"])}
        onToggle={vi.fn()}
        onToggleScope={vi.fn()}
        onScopeLevel={vi.fn()}
        delegable={(key) => key !== "user:delete"}
    />);
    expect(screen.getByText("Kustom")).toBeDefined();
    expect(screen.getByText("Tidak bisa didelegasikan")).toBeDefined();
});

test("a scope shows its breadcrumb and description", () => {
    render(<PermissionScopePanel
        scopes={getPermissionScopes([{ key: "system:settings:manage", description: "Kelola pengaturan sistem", module: "system" }])}
        selected={new Set()}
        onToggle={vi.fn()}
        onToggleScope={vi.fn()}
        onScopeLevel={vi.fn()}
        delegable={() => true}
    />);
    const section = screen.getByRole("region", { name: "System — Pengaturan" });
    expect(within(section).getByText("System / Pengaturan")).toBeDefined();
    expect(within(section).getByText("Mengubah pengaturan yang berlaku untuk seluruh sistem.")).toBeDefined();
});

// API-shaped fixtures with level, depends_on, and retired (GET /rbac/permissions).
const apiItems = [
    { key: "payroll:slip:read", description: "Lihat slip", module: "payroll", level: "view" as const, depends_on: [] },
    { key: "payroll:slip:approve", description: "Setujui slip", module: "payroll", level: "full" as const, depends_on: ["payroll:slip:read"] },
    { key: "payroll:old:read", description: "Laporan lama", module: "payroll", level: "view" as const, depends_on: [], retired: true },
];

test("a retired key shows the badge; it can be unticked but not ticked (AC45)", () => {
    const onToggle = vi.fn();
    const meta = buildPermissionMeta(apiItems);
    const scopes = getPermissionScopes(apiItems);
    const { rerender } = render(<PermissionScopePanel scopes={scopes} selected={new Set()} onToggle={onToggle} onToggleScope={vi.fn()} onScopeLevel={vi.fn()} delegable={() => true} meta={meta} />);
    expect(screen.getByText("Tidak dipakai lagi")).toBeDefined();
    const retiredBox = () => screen.getByRole("checkbox", { name: /Laporan lama/ });
    expect(retiredBox().hasAttribute("disabled")).toBe(true);
    fireEvent.click(retiredBox());
    expect(onToggle).not.toHaveBeenCalled();

    rerender(<PermissionScopePanel scopes={scopes} selected={new Set(["payroll:old:read"])} onToggle={onToggle} onToggleScope={vi.fn()} onScopeLevel={vi.fn()} delegable={() => true} meta={meta} />);
    expect(retiredBox().hasAttribute("disabled")).toBe(false);
    fireEvent.click(retiredBox());
    expect(onToggle).toHaveBeenCalledWith("payroll:old:read");
});

test("the level control uses the item levels from the API (AC52)", () => {
    const onScopeLevel = vi.fn();
    const meta = buildPermissionMeta(apiItems);
    render(<PermissionScopePanel
        scopes={getPermissionScopes(apiItems)}
        selected={new Set(["payroll:slip:read", "payroll:slip:approve"])}
        onToggle={vi.fn()}
        onToggleScope={vi.fn()}
        onScopeLevel={onScopeLevel}
        delegable={(key) => key !== "payroll:slip:approve"}
        meta={meta}
    />);
    expect(screen.getByText("Tidak bisa didelegasikan")).toBeDefined();
    const group = screen.getByRole("radiogroup", { name: "Level akses Lainnya" });
    fireEvent.click(within(group).getByRole("radio", { name: "Lihat" }));
    expect(onScopeLevel).toHaveBeenCalledWith(["payroll:slip:read", "payroll:slip:approve", "payroll:old:read"], "view");
});
