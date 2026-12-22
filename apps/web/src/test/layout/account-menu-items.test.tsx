// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { Provider, createStore } from "jotai";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AnchorHTMLAttributes } from "react";
import { DropdownMenu, DropdownMenuContent } from "@/components/ui/dropdown-menu";
import { AccountMenuItems } from "@/components/layout/account-menu-items";
import type { AuthUser } from "@/features/auth/auth.schema";
import { currentUserAtom } from "@/features/auth/auth.store";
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
const USER: AuthUser = {
    id: "1", email: "menu@example.com", status: "ACTIVE", role: "staff", permissions: [],
    profile: { first_name: "Menu", last_name: null, photo: null },
};
let store = createStore();
afterEach(cleanup);
beforeEach(() => { state.permissions = []; store = createStore(); store.set(currentUserAtom, USER); });

function renderMenu() {
    render(
        <Provider store={store}>
            <DropdownMenu open>
                <DropdownMenuContent>
                    <AccountMenuItems />
                </DropdownMenuContent>
            </DropdownMenu>
        </Provider>,
    );
}

describe("account menu items", () => {
    it("links an account without an employee_id to the backoffice profile pages (BR28, BR30)", () => {
        renderMenu();
        expect(screen.getByRole("menuitem", { name: "Profil Saya" }).getAttribute("href")).toBe("/account");
        expect(screen.getByRole("menuitem", { name: "Daftar Alamat" }).getAttribute("href")).toBe("/account/address");
        expect(screen.queryByRole("menuitem", { name: "Buka Aplikasi Karyawan" })).toBeNull();
        expect(screen.queryByRole("menuitem", { name: "Jadwal Saya" })).toBeNull();
        expect(screen.queryByRole("menuitem", { name: "Struktur Organisasi" })).toBeNull();
    });

    it("AC52: an account with an employee_id gets the shell pages, Jadwal Saya, and Buka Aplikasi Karyawan", () => {
        store.set(currentUserAtom, { ...USER, employee_id: "0198f0c2-7a1e-7c3b-9d1e-2f6a8b4c5d70" });
        renderMenu();
        expect(screen.getByRole("menuitem", { name: "Profil Saya" }).getAttribute("href")).toBe("/me");
        expect(screen.getByRole("menuitem", { name: "Daftar Alamat" }).getAttribute("href")).toBe("/me/address");
        expect(screen.getByRole("menuitem", { name: "Jadwal Saya" }).getAttribute("href")).toBe("/me/schedule");
        expect(screen.getByRole("menuitem", { name: "Buka Aplikasi Karyawan" }).getAttribute("href")).toBe("/me/schedule");
    });

    it("adds Struktur Organisasi for a holder of a system management key", () => {
        state.permissions = [PERMISSIONS.system.accountAssign];
        renderMenu();
        expect(screen.getByRole("menuitem", { name: "Struktur Organisasi" }).getAttribute("href")).toBe("/settings");
        expect(screen.queryByRole("menuitem", { name: "Pengaturan" })).toBeNull();
    });
});
