/** @vitest-environment jsdom */
// AC17, BR17 (permohonan ui.md → Own detail, Forms): the sheet of a cancellation request. The real form and submit flow; fakes only
// for the write hook and the router. Each claim of the server is a checkbox; the reason is optional.
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { PermohonanCancellationClaimDTO } from "@/lib/contract-types";

const mocks = vi.hoisted(() => ({
    write: {
        submit: vi.fn(),
        resend: vi.fn(),
        settle: vi.fn(() => true),
        periksaData: vi.fn(),
        uncertain: false,
        lockedByOther: false,
        isSaving: false,
    },
}));
vi.mock("@/features/permohonan/use.permohonan", () => ({
    usePermohonanCancellationSlot: () => ({}),
    useFormPermohonanCancellation: () => mocks.write,
}));

import { CancellationSheet } from "@/features/permohonan/components/cancellation-sheet";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

const ID = "11111111-1111-4111-8111-111111111111";
const DAYS: PermohonanCancellationClaimDTO[] = [
    { work_date: "2027-01-14", day_part: "FULL", active: true },
    { work_date: "2027-01-15", day_part: "MORNING", active: true },
];

const renderSheet = (onOpenChange = vi.fn()) => {
    render(
        <JotaiProvider store={createStore()}>
            <CancellationSheet requestId={ID} days={DAYS} open onOpenChange={onOpenChange} />
        </JotaiProvider>,
    );
    return onOpenChange;
};

beforeEach(() => {
    mocks.write.submit.mockResolvedValue({ sent: true, response: {} });
    Object.assign(mocks.write, { uncertain: false, lockedByOther: false, isSaving: false });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("CancellationSheet", () => {
    it("lists each future day with its part as a checkbox, none chosen at first", () => {
        renderSheet();
        expect(screen.getAllByRole("checkbox")).toHaveLength(2);
        expect(screen.getByRole("checkbox", { name: /14 Jan 2027.*Penuh/ })).toBeTruthy();
        expect(screen.getByRole("checkbox", { name: /15 Jan 2027.*Pagi/ })).toBeTruthy();
    });

    it("refuses to send without a chosen day and says so at the list", async () => {
        renderSheet();
        fireEvent.click(screen.getByRole("button", { name: "Ajukan Pembatalan" }));
        expect(await screen.findByText("Pilih minimal satu tanggal")).toBeTruthy();
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });

    it("sends the chosen days and the reason, and closes the sheet after the save", async () => {
        const onOpenChange = renderSheet();
        fireEvent.click(screen.getByRole("checkbox", { name: /15 Jan 2027/ }));
        fireEvent.change(screen.getByLabelText(/^Alasan/), { target: { value: "Rencana berubah" } });
        fireEvent.click(screen.getByRole("button", { name: "Ajukan Pembatalan" }));
        await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledTimes(1));
        expect(mocks.write.submit).toHaveBeenCalledWith({ id: ID, body: { days: [{ work_date: "2027-01-15", day_part: "MORNING" }], reason: "Rencana berubah" } });
        await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    });

    it("sends nothing when a chosen day left the list, and asks the user to review the choice (tofe-r1-s21-F1)", async () => {
        const view = render(
            <JotaiProvider store={createStore()}>
                <CancellationSheet requestId={ID} days={DAYS} open onOpenChange={vi.fn()} />
            </JotaiProvider>,
        );
        fireEvent.click(screen.getByRole("checkbox", { name: /14 Jan 2027/ }));
        fireEvent.click(screen.getByRole("checkbox", { name: /15 Jan 2027/ }));
        // The server list reloads and the first day is gone.
        view.rerender(
            <JotaiProvider store={createStore()}>
                <CancellationSheet requestId={ID} days={DAYS.slice(1)} open onOpenChange={vi.fn()} />
            </JotaiProvider>,
        );
        fireEvent.click(screen.getByRole("button", { name: "Ajukan Pembatalan" }));
        expect(await screen.findByText("Pilihan tanggal berubah. Tinjau kembali tanggal yang dibatalkan.")).toBeTruthy();
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });

    it("refuses a reason above 1,000 characters with the shared bound (tofe-r1-s21-F2)", async () => {
        renderSheet();
        fireEvent.click(screen.getByRole("checkbox", { name: /14 Jan 2027/ }));
        fireEvent.change(screen.getByLabelText(/^Alasan/), { target: { value: "x".repeat(1001) } });
        fireEvent.click(screen.getByRole("button", { name: "Ajukan Pembatalan" }));
        // Wait for the message first: `waitFor` on `not.toHaveBeenCalled` ends at once (tofe-r2-r2-s17-F3).
        expect(await screen.findByText("Alasan maksimal 1.000 karakter")).toBeTruthy();
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });

    it("omits an empty reason", async () => {
        renderSheet();
        fireEvent.click(screen.getByRole("checkbox", { name: /14 Jan 2027/ }));
        fireEvent.click(screen.getByRole("button", { name: "Ajukan Pembatalan" }));
        await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledTimes(1));
        expect(mocks.write.submit).toHaveBeenCalledWith({ id: ID, body: { days: [{ work_date: "2027-01-14", day_part: "FULL" }] } });
    });

    it("shows the `DAY_PASSED` answer at the day list and keeps the sheet open (AC17)", async () => {
        mocks.write.submit.mockRejectedValue(
            new ApiClientError(422, "Tanggal sudah lewat", { success: false, code: "DAY_PASSED", message: "Tanggal sudah lewat" }),
        );
        const onOpenChange = renderSheet();
        fireEvent.click(screen.getByRole("checkbox", { name: /14 Jan 2027/ }));
        fireEvent.click(screen.getByRole("button", { name: "Ajukan Pembatalan" }));
        expect(await screen.findByText("Tanggal sudah lewat")).toBeTruthy();
        expect(onOpenChange).not.toHaveBeenCalledWith(false);
    });

    it("locks the days and the reason after a lost answer, and `Kirim Ulang` resends without a new submit (DS-M07, tofe-r1-s50-F2)", async () => {
        mocks.write.uncertain = true;
        mocks.write.resend.mockResolvedValue({ sent: true, response: {} });
        const onOpenChange = renderSheet();
        const day = screen.getByRole("checkbox", { name: /14 Jan 2027/ });
        // The fieldset disables the fields: `:disabled` follows it, the `disabled` property does not.
        expect(day.matches(":disabled")).toBe(true);
        expect(screen.getByLabelText(/^Alasan/).matches(":disabled")).toBe(true);
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(mocks.write.resend).toHaveBeenCalledTimes(1));
        expect(mocks.write.submit).not.toHaveBeenCalled();
        await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    });
});
