// @vitest-environment jsdom
import { render, screen, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { UserRound } from "lucide-react";
import { EmployeeShell } from "@/components/employee-shell/employee-shell";
import { EMPLOYEE_NAV_ITEMS, type EmployeeNavItem } from "@/components/employee-shell/bottom-nav";

// The shell test needs no router: `Link` becomes a plain anchor that keeps the typed `to`. `bottom-nav.test.tsx` uses a real router.
vi.mock("@tanstack/react-router", async importOriginal => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useRouterState: () => "/me",
    useRouter: () => ({}),
    useCanGoBack: () => false,
    Link: ({ to, children, className }: { to: string; children: ReactNode; className?: string }) => (
        <a href={to} className={className}>
            {children}
        </a>
    ),
}));

const ITEMS: readonly EmployeeNavItem[] = [{ label: "Akun", to: "/me", icon: UserRound }];

describe("employee shell layout (ADR 0039, BR27)", () => {
    it("renders a top bar, the page, and a bottom navigation in one column", () => {
        render(
            <EmployeeShell navItems={ITEMS}>
                <p>Isi halaman</p>
            </EmployeeShell>,
        );
        const column = screen.getByTestId("employee-column");
        expect(within(column).getByRole("banner")).toBeTruthy();
        expect(within(column).getByRole("main").textContent).toBe("Isi halaman");
        expect(within(column).getByRole("navigation", { name: "Navigasi utama" })).toBeTruthy();
        // One column: the shell has no second region next to the column (no sidebar, no complementary landmark).
        expect(screen.queryByRole("complementary")).toBeNull();
    });

    it("shows the bell slot in the top bar and takes no space when it is empty", () => {
        const { rerender } = render(
            <EmployeeShell navItems={ITEMS} bell={<button type="button">Notifikasi</button>}>
                <p>x</p>
            </EmployeeShell>,
        );
        expect(within(screen.getByRole("banner")).getByRole("button", { name: "Notifikasi" })).toBeTruthy();
        rerender(
            <EmployeeShell navItems={ITEMS}>
                <p>x</p>
            </EmployeeShell>,
        );
        expect(within(screen.getByRole("banner")).queryByRole("button")).toBeNull();
    });
});

describe("AC161: the page head (BR27)", () => {
    it("has no background and no border, and scrolls with the page", () => {
        render(
            <EmployeeShell navItems={ITEMS}>
                <p>Isi halaman</p>
            </EmployeeShell>,
        );
        const head = screen.getByRole("banner");
        expect(head.className).not.toMatch(/(^|\s)(bg-|border)/);
        expect(screen.getByTestId("employee-scroll").contains(head)).toBe(true);
        expect(screen.getByTestId("employee-scroll").contains(screen.getByRole("main"))).toBe(true);
    });

    it("on the dark panel it keeps the title for a screen reader only, and the bell", () => {
        render(
            <EmployeeShell navItems={ITEMS} overlayHead bell={<button type="button">Notifikasi</button>}>
                <p>x</p>
            </EmployeeShell>,
        );
        const head = screen.getByRole("banner");
        expect(within(head).getByRole("heading", { level: 1 }).className).toContain("sr-only");
        expect(within(head).getByRole("button", { name: "Notifikasi" })).toBeTruthy();
        expect(head.className).toContain("absolute");
    });
});

describe("AC60: a wide viewport shows the same single column", () => {
    it("limits the column to a maximum width and centers it", () => {
        render(
            <EmployeeShell navItems={ITEMS}>
                <p>x</p>
            </EmployeeShell>,
        );
        const column = screen.getByTestId("employee-column");
        // jsdom has no layout: the width rule is the class of the column and of its centered parent (ADR 0039 §1).
        expect(column.className).toContain("max-w-md");
        expect(column.className).toContain("w-full");
        expect(column.parentElement?.className).toContain("justify-center");
        // The page does not switch to a desktop layout from `md` up: the column has no `md:`/`lg:` width override.
        expect(/(^|\s)(md|lg|xl):(w|max-w)-/.test(column.className)).toBe(false);
    });
});

describe("AC61: the banner slot", () => {
    it("shows a banner above the page content when a module reports one", () => {
        render(
            <EmployeeShell navItems={ITEMS} banner={<div role="alert">Konfirmasi pemberitahuan privasi</div>}>
                <p>Isi halaman</p>
            </EmployeeShell>,
        );
        const slot = screen.getByTestId("employee-banner-slot");
        expect(within(slot).getByRole("alert").textContent).toBe("Konfirmasi pemberitahuan privasi");
        const main = screen.getByRole("main");
        // DOM order: the banner comes before the page content.
        expect(slot.compareDocumentPosition(main) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    });

    it.each([false, true])("AC166: the banner floats over the page, outside the scroll area (overlayHead %s)", (overlayHead) => {
        render(
            <EmployeeShell navItems={ITEMS} overlayHead={overlayHead} banner={<div role="alert">Konfirmasi</div>}>
                <p>Isi halaman</p>
            </EmployeeShell>,
        );
        const slot = screen.getByTestId("employee-banner-slot");
        expect(slot.className).toContain("absolute");
        expect(slot.className).toContain("pointer-events-none");
        expect(screen.getByTestId("employee-scroll").contains(slot)).toBe(false);
        expect(screen.getByTestId("employee-column").contains(slot)).toBe(true);
    });

    it("renders no slot and no banner text when nothing reports", () => {
        render(
            <EmployeeShell navItems={ITEMS}>
                <p>Isi halaman</p>
            </EmployeeShell>,
        );
        expect(screen.queryByTestId("employee-banner-slot")).toBeNull();
        expect(screen.queryByRole("alert")).toBeNull();
    });
});

describe("bottom navigation lists only routes that exist (N11)", () => {
    it("renders the items it receives as links with their path", () => {
        render(
            <EmployeeShell navItems={ITEMS}>
                <p>x</p>
            </EmployeeShell>,
        );
        const nav = screen.getByRole("navigation", { name: "Navigasi utama" });
        expect(within(nav).getByRole("link", { name: "Akun" }).getAttribute("href")).toBe("/me");
    });

    it("has no entry for the privacy notice: it is an item under Akun (ADR 0039 §9)", () => {
        const targets = EMPLOYEE_NAV_ITEMS.map(item => String(item.to));
        expect(targets).not.toContain("/me/privacy-notice");
    });

    it("lists Beranda first, then Jadwal, Absensi, Permohonan, Pengumuman, and Akun (BR27, AC60, permohonan T114)", () => {
        expect(EMPLOYEE_NAV_ITEMS.map(item => [item.label, String(item.to)])).toEqual([
            ["Beranda", "/me/home"],
            ["Jadwal", "/me/schedule"],
            ["Absensi", "/me/attendance"],
            ["Permohonan", "/me/permohonan"],
            ["Pengumuman", "/me/announcements"],
            ["Akun", "/me"],
        ]);
    });
});
