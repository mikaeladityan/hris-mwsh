// @vitest-environment jsdom
// T111, AC7, AC4, AC24: the balance cards and the lapse line of the employee tab `Saldo Cuti`.
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LeaveEmployeeBalance } from "@/features/leave/components/leave-employee-balance";
import type { ResponseLeaveMyBalancesDTO } from "@/lib/contract-types";

const state = vi.hoisted(() => ({ balances: {} as Record<string, unknown>, refetch: vi.fn() }));

vi.mock("@/features/leave/use.leave", () => ({
    useMyLeaveBalances: () => state.balances,
}));

const balances = (over: Partial<ResponseLeaveMyBalancesDTO> = {}): ResponseLeaveMyBalancesDTO => ({
    balances: [
        { bucket: "ANNUAL", balance_units: 48, held_units: 12, available_units: 36 },
        { bucket: "COMPENSATORY", balance_units: 2, held_units: 0, available_units: 2 },
    ],
    next_expiry: { bucket: "ANNUAL", expires_on: "2027-09-10", units: 12 },
    ...over,
});

const loaded = (data: ResponseLeaveMyBalancesDTO) => ({ data, isLoading: false, isError: false, refetch: state.refetch });

beforeEach(() => {
    state.refetch.mockReset();
    state.balances = loaded(balances());
});
afterEach(cleanup);

// The card of a bucket is found by its title, so swapped contents fail (tofe-r1-s38-F1).
const cardOf = (title: string): HTMLElement => {
    const card = screen.getByText(title).closest('[data-testid="leave-balance-card"]');
    expect(card).not.toBeNull();
    return card as HTMLElement;
};

describe("AC7: the balance cards", () => {
    it("shows one card per bucket with the available and the held days", () => {
        render(<LeaveEmployeeBalance />);
        const annual = within(cardOf("Cuti Tahunan"));
        expect(annual.getByText("18 hari tersedia")).toBeTruthy();
        expect(annual.getByText("6 hari ditahan")).toBeTruthy();
        const compensatory = within(cardOf("Cuti Pengganti"));
        expect(compensatory.getByText("1 hari tersedia")).toBeTruthy();
        expect(compensatory.queryByText(/ditahan/)).toBeNull();
    });

    it("shows the total balance next to the available days (tofe-r1-s6-F4)", () => {
        render(<LeaveEmployeeBalance />);
        expect(within(cardOf("Cuti Tahunan")).getByText("24 hari saldo")).toBeTruthy();
        expect(within(cardOf("Cuti Pengganti")).getByText("1 hari saldo")).toBeTruthy();
    });

    it("follows the bucket of the DTO, not the order of the cards", () => {
        state.balances = loaded(
            balances({
                balances: [
                    { bucket: "COMPENSATORY", balance_units: 2, held_units: 0, available_units: 2 },
                    { bucket: "ANNUAL", balance_units: 48, held_units: 12, available_units: 36 },
                ],
            }),
        );
        render(<LeaveEmployeeBalance />);
        expect(within(cardOf("Cuti Tahunan")).getByText("18 hari tersedia")).toBeTruthy();
        expect(within(cardOf("Cuti Pengganti")).getByText("1 hari tersedia")).toBeTruthy();
    });

    it("shows no held line when nothing is held", () => {
        render(<LeaveEmployeeBalance />);
        expect(screen.getAllByText(/ditahan/)).toHaveLength(1);
    });

    it("shows half days as 0,5 hari", () => {
        state.balances = loaded(
            balances({
                balances: [
                    { bucket: "ANNUAL", balance_units: 1, held_units: 0, available_units: 1 },
                    { bucket: "COMPENSATORY", balance_units: 0, held_units: 0, available_units: 0 },
                ],
                next_expiry: null,
            }),
        );
        render(<LeaveEmployeeBalance />);
        expect(screen.getByText("0,5 hari tersedia")).toBeTruthy();
        expect(screen.getByText("0 hari tersedia")).toBeTruthy();
    });
});

describe("AC4: the lapse line", () => {
    it("shows the earliest lapse under the card of its bucket only", () => {
        render(<LeaveEmployeeBalance />);
        expect(within(cardOf("Cuti Tahunan")).getByText("6 hari hangus pada 10 September 2027")).toBeTruthy();
        expect(within(cardOf("Cuti Pengganti")).queryByText(/hangus pada/)).toBeNull();
    });

    it("shows no line when nothing lapses", () => {
        state.balances = loaded(balances({ next_expiry: null }));
        render(<LeaveEmployeeBalance />);
        expect(screen.queryByText(/hangus pada/)).toBeNull();
    });
});

describe("states", () => {
    it("shows skeleton cards while it loads", () => {
        state.balances = { data: undefined, isLoading: true, isError: false, refetch: state.refetch };
        render(<LeaveEmployeeBalance />);
        expect(screen.getByTestId("leave-balance-skeleton")).toBeTruthy();
    });

    it("shows an alert with Coba Lagi on error and retries", () => {
        state.balances = { data: undefined, isLoading: false, isError: true, refetch: state.refetch };
        render(<LeaveEmployeeBalance />);
        expect(screen.getByText("Saldo cuti gagal dimuat.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(state.refetch).toHaveBeenCalledTimes(1);
    });
});
