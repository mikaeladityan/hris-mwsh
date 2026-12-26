/** @vitest-environment jsdom */
// AC7, AC19, AC24, AC26: the HR detail `/cuti/saldo/$employeeId` (leave ui.md → Balance detail). The real component, ledger columns, and
// `DataTable`; fakes only for the data hooks, the adjust panel, the router link, and the page title.
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { LeaveLedgerEntryHrDTO, ResponseLeaveBalanceDetailDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
    detail: { data: undefined as unknown, error: null as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    ledger: { data: undefined as unknown, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/leave/use.leave", () => ({
    useLeaveBalanceDetail: () => mocks.detail,
    useLeaveBalanceLedger: () => mocks.ledger,
}));
vi.mock("@/features/leave/components/leave-adjust-panel", () => ({
    LeaveAdjustPanel: ({ open, employeeId }: { open: boolean; employeeId: string }) =>
        open ? createElement("div", { "data-testid": "adjust-panel" }, employeeId) : null,
}));

import { LeaveBalanceDetail } from "@/features/leave/components/leave-balance-detail";

const EMPLOYEE = "11111111-1111-4111-8111-111111111111";

const detail: ResponseLeaveBalanceDetailDTO = {
    employee_id: EMPLOYEE,
    employee_number: "EMP-0123",
    employee_name: "Reffy",
    status: "ACTIVE",
    balances: [
        { bucket: "ANNUAL", balance_units: 48, held_units: 12, available_units: 36 },
        { bucket: "COMPENSATORY", balance_units: 2, held_units: 0, available_units: 2 },
    ],
    lots: [
        {
            id: "lot-1",
            bucket: "ANNUAL",
            source: "GRANT",
            period_start: "2026-03-10",
            period_end: "2027-03-09",
            period_no: 1,
            granted_units: 24,
            units_left: 12,
            held_units: 12,
            expires_on: "2027-09-10",
        },
    ],
};

const entry = (over: Partial<LeaveLedgerEntryHrDTO> = {}): LeaveLedgerEntryHrDTO => ({
    id: "e1",
    occurred_on: "2027-01-11",
    kind: "ADJUST",
    bucket: "ANNUAL",
    balance_units: -3,
    held_units: 0,
    reference_type: "ADJUST_KEY",
    reference_label: null,
    reference_date: null,
    reason: "Koreksi saldo akhir tahun",
    actor_name: "Dewi HR",
    ...over,
});

function renderDetail(options: { permissions?: string[]; employeeId?: string } = {}) {
    const onSearch = vi.fn();
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "hr",
        permissions: options.permissions ?? [PERMISSIONS.leave.balanceRead, PERMISSIONS.leave.balanceAdjust],
        is_system: false,
        employee_id: options.employeeId ?? "99999999-9999-4999-8999-999999999999",
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    render(
        <JotaiProvider store={store}>
            <LeaveBalanceDetail employeeId={EMPLOYEE} search={{ page: 1 }} onSearch={onSearch} />
        </JotaiProvider>,
    );
    return { onSearch };
}

beforeEach(() => {
    Object.assign(mocks.detail, { data: detail, error: null, isLoading: false, isError: false });
    Object.assign(mocks.ledger, { data: { items: [entry()], total: 40, page: 1, take: 25 }, isLoading: false, isFetching: false, isError: false });
    mocks.detail.refetch.mockReset();
});
afterEach(cleanup);

describe("LeaveBalanceDetail", () => {
    it("shows the header, the two balance cards, and the open groups of days (AC7, AC4)", () => {
        renderDetail();
        expect(screen.getByRole("heading", { level: 1 }).textContent).toContain("Reffy");
        expect(screen.getByRole("heading", { level: 1 }).textContent).toContain("EMP-0123");
        const cards = screen.getAllByTestId("leave-balance-card");
        expect(cards).toHaveLength(2);
        expect(cards[0]?.textContent).toContain("18 hari tersedia");
        expect(cards[0]?.textContent).toContain("24 hari saldo");
        expect(cards[0]?.textContent).toContain("6 hari ditahan");
        const lots = within(screen.getByRole("region", { name: "Rincian Saldo" }));
        expect(lots.getByText("10 Sep 2027")).toBeTruthy();
        expect(lots.getByText("6 hari")).toBeTruthy();
    });

    it("shows the ledger with signed days, the actor, and the reason (AC26)", () => {
        renderDetail();
        const ledger = within(screen.getByRole("region", { name: "Riwayat" }));
        expect(ledger.getByText("-1,5 hari")).toBeTruthy();
        expect(ledger.getByText("Dewi HR")).toBeTruthy();
        expect(ledger.getByText("Koreksi saldo akhir tahun")).toBeTruthy();
    });

    it("renders a reason with markup as plain text, never as elements (L-AB10)", () => {
        const markup = '<img src=x onerror="alert(1)"><script>alert(2)</script>';
        Object.assign(mocks.ledger, { data: { items: [entry({ reason: markup })], total: 1, page: 1, take: 25 } });
        renderDetail();
        const ledger = screen.getByRole("region", { name: "Riwayat" });
        expect(within(ledger).getByText(markup)).toBeTruthy();
        expect(ledger.querySelector("img")).toBeNull();
        expect(ledger.querySelector("script")).toBeNull();
    });

    it("opens the adjust panel with `Sesuaikan Saldo` (AC18)", () => {
        renderDetail();
        expect(screen.queryByTestId("adjust-panel")).toBeNull();
        fireEvent.click(screen.getByRole("button", { name: "Sesuaikan Saldo" }));
        expect(screen.getByTestId("adjust-panel").textContent).toBe(EMPLOYEE);
    });

    it("hides `Sesuaikan Saldo` without leave:balance:adjust and for the own balance (AC19)", () => {
        renderDetail({ permissions: [PERMISSIONS.leave.balanceRead] });
        expect(screen.queryByRole("button", { name: "Sesuaikan Saldo" })).toBeNull();
        cleanup();
        renderDetail({ employeeId: EMPLOYEE });
        expect(screen.queryByRole("button", { name: "Sesuaikan Saldo" })).toBeNull();
    });

    it("pages the ledger through the URL", () => {
        const { onSearch } = renderDetail();
        fireEvent.click(screen.getByRole("button", { name: /Halaman berikutnya|Berikutnya|next/i }));
        expect(onSearch).toHaveBeenCalledWith({ page: 2 });
    });

    it("shows `Karyawan tidak ditemukan` for a 404 (an employee out of scope)", () => {
        Object.assign(mocks.detail, { data: undefined, isError: true, error: new ApiClientError(404, "x") });
        renderDetail();
        expect(screen.getByText("Karyawan tidak ditemukan")).toBeTruthy();
    });

    it("shows `Coba Lagi` for another error", () => {
        Object.assign(mocks.detail, { data: undefined, isError: true, error: new ApiClientError(500, "x") });
        renderDetail();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.detail.refetch).toHaveBeenCalledTimes(1);
    });

    it("shows `Belum ada riwayat saldo` for an empty ledger", () => {
        mocks.ledger.data = { items: [], total: 0, page: 1, take: 25 };
        renderDetail();
        expect(screen.getByText("Belum ada riwayat saldo")).toBeTruthy();
    });
});
