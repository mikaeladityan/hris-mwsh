/** @vitest-environment jsdom */
// AC8, AC17, AC24, BR7, BR9, BR17 (permohonan ui.md → Own detail): the action bar follows the flags that the server computed
// for the caller (S10). The real component and confirm dialog; fakes only for the write hooks and the router.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponsePermohonanRequestDTO } from "@/lib/contract-types";

const write = () => ({
    submit: vi.fn(),
    resend: vi.fn(),
    settle: vi.fn(() => true),
    periksaData: vi.fn(),
    uncertain: false,
    lockedByOther: false,
    isSaving: false,
});
const mocks = vi.hoisted(() => ({
    cancel: {} as ReturnType<typeof write>,
    cancellation: {} as ReturnType<typeof write>,
}));
Object.assign(mocks.cancel, write());
Object.assign(mocks.cancellation, write());

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, search, children }: { to: string; search?: { ulang?: string }; children: ReactNode }) =>
        createElement("a", { href: to, "data-ulang": search?.ulang }, children),
    useNavigate: () => vi.fn(),
    useBlocker: () => ({ status: "idle" }),
}));
vi.mock("@/features/permohonan/use.permohonan", () => ({
    usePermohonanCancelSlot: () => ({}),
    useActionPermohonanCancel: () => mocks.cancel,
    usePermohonanCancellationSlot: () => ({}),
    useFormPermohonanCancellation: () => mocks.cancellation,
}));

import { PermohonanDetailActions } from "@/features/permohonan/components/permohonan-detail-actions";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

const ID = "11111111-1111-4111-8111-111111111111";
const request = (over: Partial<ResponsePermohonanRequestDTO> = {}): ResponsePermohonanRequestDTO =>
    ({
        id: ID,
        reference: "PMH-0000000A",
        kind: "TIME_OFF",
        status: "PENDING",
        time_off: { leave_type_id: ID, type_name: "Cuti Tahunan", deducts: "ANNUAL", start_date: "2027-01-11", end_date: "2027-01-15", day_part: "FULL", units: 10 },
        day_change: null,
        attendance: null,
        cancellation: null,
        can_decide: false,
        can_cancel: false,
        can_resubmit: false,
        cancellable_days: [],
        ...over,
    }) as ResponsePermohonanRequestDTO;

const renderActions = (value: ResponsePermohonanRequestDTO) =>
    render(
        <JotaiProvider store={createStore()}>
            <PermohonanDetailActions request={value} />
        </JotaiProvider>,
    );

beforeEach(() => {
    for (const hook of [mocks.cancel, mocks.cancellation]) {
        hook.submit.mockResolvedValue({ sent: true, response: request() });
        Object.assign(hook, { uncertain: false, lockedByOther: false, isSaving: false });
    }
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("PermohonanDetailActions", () => {
    it("shows no action when the server flags are all false", () => {
        renderActions(request());
        expect(screen.queryByRole("button")).toBeNull();
    });

    it("asks before it cancels a pending request, and names the dates (AC24, DS-W04)", async () => {
        renderActions(request({ can_cancel: true }));
        fireEvent.click(screen.getByRole("button", { name: "Batalkan Permohonan" }));
        const dialog = await screen.findByRole("dialog");
        expect(within(dialog).getByText("Batalkan permohonan cuti 11 sampai 15 Januari 2027?")).toBeTruthy();
        expect(mocks.cancel.submit).not.toHaveBeenCalled();
        fireEvent.click(within(dialog).getByRole("button", { name: "Kembali" }));
        expect(mocks.cancel.submit).not.toHaveBeenCalled();
    });

    it("sends the cancel with the id after the confirm", async () => {
        renderActions(request({ can_cancel: true }));
        fireEvent.click(screen.getByRole("button", { name: "Batalkan Permohonan" }));
        fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Batalkan Permohonan" }));
        await waitFor(() => expect(mocks.cancel.submit).toHaveBeenCalledWith({ id: ID }));
    });

    it("settles the attempt and shows no `Kirim Ulang` after a refusal", async () => {
        mocks.cancel.submit.mockRejectedValue(new ApiClientError(409, "Sudah diputuskan", { code: "ALREADY_DECIDED" }));
        renderActions(request({ can_cancel: true }));
        fireEvent.click(screen.getByRole("button", { name: "Batalkan Permohonan" }));
        fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Batalkan Permohonan" }));
        await waitFor(() => expect(mocks.cancel.settle).toHaveBeenCalled());
        expect(screen.queryByRole("button", { name: "Kirim Ulang" })).toBeNull();
    });

    it("offers `Ajukan Pembatalan` for an approved time off with future days, and never `Batalkan Permohonan` (BR17)", () => {
        renderActions(request({ status: "APPROVED", cancellable_days: [{ work_date: "2027-01-14", day_part: "FULL", active: true }] }));
        expect(screen.getByRole("button", { name: "Ajukan Pembatalan" })).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Batalkan Permohonan" })).toBeNull();
    });

    it("never offers `Ajukan Pembatalan` for an attendance fix, even with days (BR17)", () => {
        renderActions(
            request({ kind: "ATTENDANCE", status: "APPROVED", cancellable_days: [{ work_date: "2027-01-14", day_part: "FULL", active: true }] }),
        );
        expect(screen.queryByRole("button", { name: "Ajukan Pembatalan" })).toBeNull();
    });

    it("offers `Ajukan Ulang` for a request that the server marks as resubmittable, with the id in the link (AC8, BR9)", () => {
        renderActions(request({ status: "REJECTED", can_resubmit: true }));
        const link = screen.getByText("Ajukan Ulang").closest("a");
        expect(link?.getAttribute("href")).toBe("/me/permohonan/baru");
        expect(link?.getAttribute("data-ulang")).toBe(ID);
    });

    it("hides `Ajukan Ulang` for a rejected request when the server says `can_resubmit` is false (BR9, tofe-r1-s53-F1)", () => {
        renderActions(request({ status: "REJECTED", can_resubmit: false }));
        expect(screen.queryByRole("link", { name: "Ajukan Ulang" })).toBeNull();
    });

    it("shows `Kirim Ulang` after a lost answer of the cancel", () => {
        mocks.cancel.uncertain = true;
        renderActions(request({ can_cancel: true }));
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
    });
});
