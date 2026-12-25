/** @vitest-environment jsdom */
// AC14, BR12: the row action `Nonaktifkan` / `Aktifkan` of a leave type (leave ui.md → Leave types). The real component and
// confirm dialog; fakes only for the action hook. Deactivation asks first; activation does not (it is easy to undo).
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { LeaveTypeDTO } from "@/lib/contract-types";
import { ApiClientError } from "@/lib/api-error";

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

vi.mock("@/features/leave/use.leave", () => ({
    useLeaveTypeToggleSlot: () => ({}),
    useActionLeaveTypeToggle: () => mocks.write,
}));

import { LeaveTypeToggle } from "@/features/leave/components/leave-type-toggle";

const TYPE_ID = "11111111-1111-4111-8111-111111111111";
const type = (active: boolean): LeaveTypeDTO => ({
    id: TYPE_ID,
    code: "cuti_tahunan",
    name: "Cuti Tahunan",
    sort_order: 10,
    active,
    deducts: "ANNUAL",
    paid: true,
    document_rule: "NEVER",
    count_basis: "WORK_DAYS",
    allows_half_day: true,
    excuses_attendance: true,
    eligible_gender: null,
});

const renderToggle = (active: boolean) =>
    render(
        <JotaiProvider store={createStore()}>
            <LeaveTypeToggle type={type(active)} />
        </JotaiProvider>,
    );

beforeEach(() => {
    mocks.write.submit.mockResolvedValue({ sent: true, response: type(false) });
    mocks.write.resend.mockResolvedValue({ sent: true, response: type(false) });
    Object.assign(mocks.write, { uncertain: false, lockedByOther: false, isSaving: false });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("LeaveTypeActivateGuard", () => {
    it("asks before it deactivates and sends nothing on `Batal`", async () => {
        renderToggle(true);
        fireEvent.click(screen.getByRole("button", { name: "Nonaktifkan" }));
        expect(await screen.findByText(/Nonaktifkan jenis cuti/i)).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });

    it("sends `active: false` after the confirm", async () => {
        renderToggle(true);
        fireEvent.click(screen.getByRole("button", { name: "Nonaktifkan" }));
        fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Nonaktifkan" }));
        await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledWith({ id: TYPE_ID, active: false, name: "Cuti Tahunan" }));
    });

    it("activates at once, without a question", async () => {
        renderToggle(false);
        fireEvent.click(screen.getByRole("button", { name: "Aktifkan" }));
        await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledWith({ id: TYPE_ID, active: true, name: "Cuti Tahunan" }));
    });

    it("settles the attempt and shows no `Kirim Ulang` after a refusal", async () => {
        mocks.write.submit.mockRejectedValue(new ApiClientError(403, "Akses semua perusahaan diperlukan", { error: { code: "FORBIDDEN" } }));
        renderToggle(false);
        fireEvent.click(screen.getByRole("button", { name: "Aktifkan" }));
        await waitFor(() => expect(mocks.write.settle).toHaveBeenCalled());
        expect(screen.queryByRole("button", { name: "Kirim Ulang" })).toBeNull();
    });

    it("shows `Kirim Ulang` while the outcome is uncertain and resends the stored attempt", async () => {
        mocks.write.uncertain = true;
        renderToggle(true);
        expect(screen.queryByRole("button", { name: "Nonaktifkan" })).toBeNull();
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(mocks.write.resend).toHaveBeenCalledTimes(1));
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });
});
