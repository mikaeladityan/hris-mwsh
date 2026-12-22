// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AnchorHTMLAttributes } from "react";
import { DropdownMenu, DropdownMenuContent } from "@/components/ui/dropdown-menu";
import { AccountMenuItems } from "@/components/layout/account-menu-items";
import { PERMISSIONS } from "@/shared/permissions";

const state = vi.hoisted(() => ({ permissions: [] as string[] }));
vi.mock("@tanstack/react-router", () => ({
    Link: ({ to, ...props }: AnchorHTMLAttributes<HTMLAnchorElement> & { to: string }) => <a href={to} {...props} />,
}));
vi.mock("@/features/auth/use.permissions", () => ({
    usePermissions: () => ({
        has: (key: string) => state.permissions.includes(key),
        hasAny: (keys: string[]) => keys.some((key) => state.permissions.includes(key)),
        hasAll: (keys: string[]) => keys.every((key) => state.permissions.includes(key)),
    }),
}));
afterEach(cleanup);
beforeEach(() => { state.permissions = []; });

function renderMenu() {
    render(
        <DropdownMenu open>
            <DropdownMenuContent>
                <AccountMenuItems />
            </DropdownMenuContent>
        </DropdownMenu>,
    );
}

describe("account menu items", () => {
    it("links every signed-in user to Profil Saya and Daftar Alamat", () => {
        renderMenu();
        expect(screen.getByRole("menuitem", { name: "Profil Saya" }).getAttribute("href")).toBe("/me");
        expect(screen.getByRole("menuitem", { name: "Daftar Alamat" }).getAttribute("href")).toBe("/me/address");
        expect(screen.queryByRole("menuitem", { name: "Struktur Organisasi" })).toBeNull();
    });

    it("adds Struktur Organisasi for a holder of a system management key", () => {
        state.permissions = [PERMISSIONS.system.accountAssign];
        renderMenu();
        expect(screen.getByRole("menuitem", { name: "Struktur Organisasi" }).getAttribute("href")).toBe("/settings");
        expect(screen.queryByRole("menuitem", { name: "Pengaturan" })).toBeNull();
    });
});
