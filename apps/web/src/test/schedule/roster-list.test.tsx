/** @vitest-environment jsdom */
// T68, AC16, AC30, AC122 (screen): "Jadwal Mingguan" `/schedule/rosters`. The real list, table, and search helpers; fakes for the
// list read, the permissions, the router link, and the page title.
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ResponseScheduleRosterListItemDTO } from "@/lib/contract-types";
import { defaultRosterStatus, toRosterListQuery, validateRosterListSearch } from "@/features/schedule/roster-list.search";

const mocks = vi.hoisted(() => ({
    perms: new Set<string>(),
    seen: [] as unknown[],
    items: [] as unknown[],
    isError: false,
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children }: { to: string; params?: { id: string }; children: ReactNode }) => createElement("a", { href: params ? to.replace("$id", params.id) : to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/auth/use.permissions", () => ({ usePermissions: () => ({ has: (key: string) => mocks.perms.has(key) }) }));
vi.mock("@/features/schedule/use.schedule", () => ({
    useScheduleRosters: (query: unknown) => {
        mocks.seen.push(query);
        return { data: { items: mocks.items, total: mocks.items.length }, isLoading: false, isFetching: false, isError: mocks.isError, refetch: vi.fn() };
    },
}));

import { RosterList } from "@/features/schedule/components/roster-list";

const row = (over: Partial<ResponseScheduleRosterListItemDTO> = {}): ResponseScheduleRosterListItemDTO => ({
    id: "11111111-1111-4111-8111-111111111111",
    location: { id: "22222222-2222-4222-8222-222222222222", code: "O1", name: "Office 1", time_zone: "Asia/Jakarta", company_id: "33333333-3333-4333-8333-333333333333" },
    period_start: "2026-12-21",
    period_end: "2026-12-27",
    revision_no: 1,
    revision_kind: "NORMAL",
    status: "SUBMITTED",
    is_current: true,
    employee_count: 10,
    ...over,
});

beforeEach(() => {
    mocks.perms = new Set(["schedule:roster:approve"]);
    mocks.seen = [];
    mocks.items = [row()];
    mocks.isError = false;
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("the search helpers (BR55, AC122)", () => {
    it("opens on the rows that wait for approval for an approver and on the rows ready to lock for the lock key", () => {
        expect(defaultRosterStatus({ approve: true, lock: true })).toBe("SUBMITTED");
        expect(defaultRosterStatus({ approve: false, lock: true })).toBe("APPROVED");
        expect(defaultRosterStatus({ approve: false, lock: false })).toBeUndefined();
    });

    it("sends the default by key without a status in the URL, and no status for Semua", () => {
        expect(toRosterListQuery({ page: 1 }, 25, "SUBMITTED")).toEqual({ page: 1, take: 25, status: "SUBMITTED" });
        expect(toRosterListQuery({ page: 2, status: "ALL" }, 25, "SUBMITTED")).toEqual({ page: 2, take: 25 });
        expect(toRosterListQuery({ page: 1, status: "LOCKED", period_from: "2026-12-01" }, 25, "SUBMITTED")).toEqual({ page: 1, take: 25, status: "LOCKED", period_from: "2026-12-01" });
    });

    it("drops a bad value from the URL", () => {
        expect(validateRosterListSearch({ page: "0", status: "NOPE", location_id: "x", period_from: "2026-13" })).toEqual({ page: 1 });
        expect(validateRosterListSearch({ page: "3", status: "ALL" })).toEqual({ page: 3, status: "ALL" });
    });
});

describe("AC16, AC30: the list screen", () => {
    it("shows the row with the location first, the period, the revision, the status in words, and the employee count; no Buat button", () => {
        render(<RosterList search={{ page: 1 }} onSearch={vi.fn()} />);

        const table = within(screen.getByRole("table"));
        expect(table.getAllByRole("columnheader")[0]?.textContent).toMatch(/Lokasi/);
        expect(table.getByRole("link", { name: "Office 1" }).getAttribute("href")).toBe("/schedule/rosters/11111111-1111-4111-8111-111111111111");
        expect(table.getByText("Diajukan")).toBeTruthy();
        expect(table.getAllByText("Revisi", { selector: "span.text-sm" })).toHaveLength(1);
        expect(screen.queryByRole("button", { name: /Buat/ })).toBeNull();
        expect(screen.queryByText("Draft")).toBeNull();
    });

    it("has no approve button in the row: Setujui goes through the grid page so the approver sees the plan (AC23)", () => {
        render(<RosterList search={{ page: 1 }} onSearch={vi.fn()} />);

        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
        expect(screen.getByRole("link", { name: "Office 1" }).getAttribute("href")).toContain("/schedule/rosters/");
    });

    it("reads the default status by key and marks the choice", () => {
        render(<RosterList search={{ page: 1 }} onSearch={vi.fn()} />);

        expect(mocks.seen.at(-1)).toMatchObject({ status: "SUBMITTED" });
        expect(screen.getByRole("radio", { name: "Menunggu Persetujuan" }).getAttribute("aria-checked")).toBe("true");
    });

    it("a status choice writes the URL and starts at page 1", () => {
        const onSearch = vi.fn();
        render(<RosterList search={{ page: 3 }} onSearch={onSearch} />);

        fireEvent.click(screen.getByRole("radio", { name: "Semua" }));

        expect(onSearch).toHaveBeenCalledWith({ page: 1, status: "ALL" });
    });

    it("an account with no approval or lock key sees every status", () => {
        mocks.perms = new Set();
        render(<RosterList search={{ page: 1 }} onSearch={vi.fn()} />);

        expect(mocks.seen.at(-1)).toEqual({ page: 1, take: 25 });
        expect(screen.getByRole("radio", { name: "Semua" }).getAttribute("aria-checked")).toBe("true");
    });

    it("states the empty and the error case", () => {
        mocks.items = [];
        render(<RosterList search={{ page: 1, status: "ALL" }} onSearch={vi.fn()} />);
        expect(screen.getByText(/Belum ada jadwal mingguan/)).toBeTruthy();
        cleanup();

        mocks.isError = true;
        render(<RosterList search={{ page: 1 }} onSearch={vi.fn()} />);
        expect(screen.getByRole("button", { name: /Coba lagi/i })).toBeTruthy();
    });
});
