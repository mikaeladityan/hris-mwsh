// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AnchorHTMLAttributes } from "react";
import { SidebarNav } from "@/components/layout/sidebar-nav";
import type { SidebarGroupConfig } from "@/components/layout/sidebar.config";
import { PERMISSIONS } from "@/shared/permissions";

const state = vi.hoisted(() => ({
    location: { pathname: "/", search: {} as Record<string, unknown> },
    permissions: [] as string[],
    groups: null as SidebarGroupConfig[] | null,
}));
vi.mock("@tanstack/react-router", () => ({
    useRouterState: ({ select }: { select: (router: { location: typeof state.location }) => unknown }) => select(state),
    Link: ({ to, search, onClick, ...props }: AnchorHTMLAttributes<HTMLAnchorElement> & { to: string; search?: Record<string, unknown> }) => {
        const query = new URLSearchParams(Object.entries(search ?? {}).filter(([, value]) => value !== undefined).map(([key, value]) => [key, String(value)])).toString();
        return <a href={`${to}${query ? `?${query}` : ""}`} {...props} onClick={(event) => { event.preventDefault(); onClick?.(event); }} />;
    },
}));
vi.mock("@/features/auth/use.permissions", () => ({
    usePermissions: () => ({ hasAny: (keys: string[]) => keys.some(key => state.permissions.includes(key)) }),
}));
// The anomaly count is a read of the Query cache (attendance); these cases test the tree, so the read is off.
vi.mock("@/features/attendance/use.attendance", () => ({ useAnomalySidebarBadge: (groups: unknown) => groups }));
// A tree override for the generic nested-branch cases.
vi.mock("@/components/layout/use.navigation", async (importOriginal) => {
    const original = await importOriginal<typeof import("@/components/layout/use.navigation")>();
    return {
        useNavigation: () => {
            const real = original.useNavigation();
            return state.groups ? { ...real, sidebarGroups: state.groups } : real;
        },
    };
});

const NESTED: SidebarGroupConfig[] = [{
    label: "Administrasi",
    items: [{
        title: "Karyawan",
        items: [
            { title: "Daftar Karyawan", url: "/employee" },
            { title: "Kontrak", url: "/employee/contract" },
        ],
    }],
}];

afterEach(cleanup);
beforeEach(() => {
    state.location = { pathname: "/", search: {} };
    state.permissions = [];
    state.groups = null;
});

describe("sidebar navigation", () => {
    it("shows only the Dashboard to a user without keys", () => {
        render(<SidebarNav />);
        expect(screen.getAllByRole("link").map((link) => link.textContent)).toEqual(["Dashboard"]);
    });

    it("shows the Administrasi items the user may open", () => {
        state.permissions = [PERMISSIONS.user.read, PERMISSIONS.activityLog.read];
        render(<SidebarNav />);
        expect(screen.getByText("Administrasi")).toBeTruthy();
        expect(screen.getByRole("link", { name: "Manajemen User" }).getAttribute("href")).toBe("/user");
        expect(screen.getByRole("link", { name: "Log Aktivitas" }).getAttribute("href")).toBe("/activity-log");
        expect(screen.queryByRole("link", { name: "Struktur Organisasi" })).toBeNull();
    });

    it("shows Pengumuman in the group Karyawan for announcement:read (T27)", () => {
        state.permissions = [PERMISSIONS.announcement.read];
        render(<SidebarNav />);
        expect(screen.getByText("Karyawan")).toBeTruthy();
        expect(screen.getByRole("link", { name: "Pengumuman" }).getAttribute("href")).toBe("/announcement");
        expect(screen.queryByRole("link", { name: "Daftar Karyawan" })).toBeNull();
    });

    it("marks only the current page active", () => {
        state.location = { pathname: "/user/abc", search: {} };
        state.permissions = [PERMISSIONS.user.read, PERMISSIONS.activityLog.read];
        render(<SidebarNav />);
        const current = screen.getAllByRole("link").filter((link) => link.getAttribute("aria-current") === "page");
        expect(current.map((link) => link.getAttribute("href"))).toEqual(["/user"]);
    });
});

describe("Data Master in the sidebar (BR38, BR39)", () => {
    it("shows Data Master with its six submenus, and no Pengaturan, to master-data:manage only (AC52, AC62, AC63)", () => {
        state.permissions = [PERMISSIONS.masterData.manage];
        render(<SidebarNav />);
        fireEvent.click(screen.getByRole("button", { name: "Data Master" }));
        expect(screen.getAllByRole("link").map((link) => link.textContent)).toEqual(["Dashboard", "Perusahaan & Lokasi", "Penempatan", "Kontrak & Status", "Kalender & Jadwal", "Privasi", "Jenis Cuti/Izin"]);
        expect(screen.queryByText("Pengaturan")).toBeNull();
    });

    it("shows Pengaturan and no Data Master to settings:read only (AC53)", () => {
        state.permissions = [PERMISSIONS.settings.read];
        render(<SidebarNav />);
        expect(screen.getByRole("link", { name: "Pengaturan" })).toBeTruthy();
        expect(screen.queryByText("Data Master")).toBeNull();
    });

    it.each([
        ["/master-data/locations", "Perusahaan & Lokasi"],
        ["/master-data/location-types", "Perusahaan & Lokasi"],
        ["/master-data/work-arrangements", "Penempatan"],
        ["/master-data/status-change-reasons", "Kontrak & Status"],
        ["/master-data/day-types", "Kalender & Jadwal"],
        ["/master-data/privacy-change-categories", "Privasi"],
    ])("opens the branch on %s and marks only %s active (AC56)", (pathname, title) => {
        state.location = { pathname, search: { active: true } };
        state.permissions = [PERMISSIONS.masterData.manage, PERMISSIONS.settings.read];
        render(<SidebarNav />);
        const current = screen.getAllByRole("link").filter((link) => link.getAttribute("aria-current") === "page");
        expect(current.map((link) => link.textContent)).toEqual([title]);
    });
});

describe("collapsed sidebar navigation", () => {
    it("opens nested navigation and closes after choosing a link", () => {
        state.groups = NESTED;
        const onNavigate = vi.fn();
        render(<SidebarNav collapsed onNavigate={onNavigate} />);
        fireEvent.click(screen.getByRole("button", { name: "Karyawan" }));
        expect(screen.getByRole("dialog")).toBeTruthy();
        fireEvent.click(screen.getByRole("link", { name: "Daftar Karyawan" }));
        expect(onNavigate).toHaveBeenCalledOnce();
        expect(screen.queryByRole("dialog")).toBeNull();
    });

    it("closes the flyout with Escape and returns focus to its trigger", async () => {
        state.groups = NESTED;
        render(<SidebarNav collapsed />);
        const trigger = screen.getByRole("button", { name: "Karyawan" });
        fireEvent.click(trigger);
        fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
        expect(screen.queryByRole("dialog")).toBeNull();
        await waitFor(() => expect(document.activeElement).toBe(trigger));
    });
});
