// @vitest-environment jsdom
// T28, AC72 (BR35): the bell of the employee shell shows the unread count and opens /me/notifications.
import { cleanup, render, screen } from "@testing-library/react";
import type { AnchorHTMLAttributes } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { EmployeeBell } from "@/components/employee-shell/bell";

const state = vi.hoisted(() => ({ count: { data: undefined as { unread_count: number } | undefined } }));

vi.mock("@tanstack/react-router", async importOriginal => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, search: _search, children, ...props }: AnchorHTMLAttributes<HTMLAnchorElement> & { to: string; search?: object }) => (
        <a href={to} {...props}>
            {children}
        </a>
    ),
}));
vi.mock("@/features/me/notification/use.notification", () => ({ useNotificationCount: () => state.count }));

beforeEach(() => {
    state.count = { data: { unread_count: 0 } };
});
afterEach(cleanup);

describe("AC72: the bell of the employee shell", () => {
    it("shows the unread count in the badge and in the accessible name", () => {
        state.count = { data: { unread_count: 3 } };
        render(<EmployeeBell />);
        expect(screen.getByTestId("employee-bell-badge").textContent).toBe("3");
        expect(screen.getByRole("link", { name: "Notifikasi, 3 belum dibaca" })).toBeTruthy();
    });

    it("opens the shell page /me/notifications, not a popover", () => {
        render(<EmployeeBell />);
        expect(screen.getByRole("link", { name: "Notifikasi" }).getAttribute("href")).toBe("/me/notifications");
    });

    it("shows no badge when nothing is unread, and while the count loads", () => {
        render(<EmployeeBell />);
        expect(screen.queryByTestId("employee-bell-badge")).toBeNull();
        cleanup();
        state.count = { data: undefined };
        render(<EmployeeBell />);
        expect(screen.queryByTestId("employee-bell-badge")).toBeNull();
    });

    it("caps a large count at 99+", () => {
        state.count = { data: { unread_count: 150 } };
        render(<EmployeeBell />);
        expect(screen.getByTestId("employee-bell-badge").textContent).toBe("99+");
    });
});
