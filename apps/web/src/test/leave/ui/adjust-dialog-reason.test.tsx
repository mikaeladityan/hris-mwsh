/** @vitest-environment jsdom */
// AC18, AC19, BR15: the adjust side panel `Sesuaikan Saldo` (leave ui.md → Balance detail). The real panel, form schema, and
// submit flow; fakes only for the write hook and the router blocker. The reason is the field under test: 10 to 1,000 characters.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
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

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useBlocker: () => ({ status: "idle" }),
}));
vi.mock("@/features/leave/use.leave", () => ({
    useLeaveAdjustmentSlot: () => ({}),
    useFormLeaveAdjustment: () => mocks.write,
}));

import { LeaveAdjustPanel } from "@/features/leave/components/leave-adjust-panel";

// The Radix radio measures its hidden form input. jsdom has no ResizeObserver.
globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

const EMPLOYEE = "11111111-1111-4111-8111-111111111111";
const REASON = "Koreksi saldo akhir tahun";

const onClose = vi.fn();
const renderPanel = () =>
    render(
        <JotaiProvider store={createStore()}>
            <LeaveAdjustPanel open employeeId={EMPLOYEE} onClose={onClose} />
        </JotaiProvider>,
    );
// The wrapper adds a required mark to the label text, so the label is matched by its start.
const field = (label: string) => screen.getByLabelText(new RegExp(`^${label}`));
const type = (label: string, value: string) => fireEvent.change(field(label), { target: { value } });
const submit = () => fireEvent.click(screen.getByRole("button", { name: "Simpan Penyesuaian" }));

beforeEach(() => {
    mocks.write.submit.mockResolvedValue({ sent: true, response: { employee_id: EMPLOYEE } });
    Object.assign(mocks.write, { uncertain: false, lockedByOther: false, isSaving: false });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("AdjustDialogReason: the fields", () => {
    it("shows the title, the bucket choice with Cuti Tahunan selected, the days, and the reason", () => {
        renderPanel();
        const panel = within(screen.getByRole("dialog"));
        expect(panel.getByText("Sesuaikan Saldo")).toBeTruthy();
        expect((panel.getByRole("radio", { name: "Cuti Tahunan" }) as HTMLButtonElement).getAttribute("aria-checked")).toBe("true");
        expect((panel.getByRole("radio", { name: "Cuti Pengganti" }) as HTMLButtonElement).getAttribute("aria-checked")).toBe("false");
        expect(panel.getByLabelText(/^Jumlah Hari/)).toBeTruthy();
        expect(panel.getByLabelText(/^Alasan/)).toBeTruthy();
    });
});

describe("AdjustDialogReason: the reason of 10 to 1,000 characters (BR15)", () => {
    it("refuses a short reason at the field and sends nothing", async () => {
        renderPanel();
        type("Jumlah Hari", "1");
        type("Alasan", "pendek");
        submit();
        expect(await screen.findByText("Alasan minimal 10 karakter")).toBeTruthy();
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });

    it("counts a reason of spaces as empty", async () => {
        renderPanel();
        type("Jumlah Hari", "1");
        type("Alasan", "               ");
        submit();
        expect(await screen.findByText("Alasan minimal 10 karakter")).toBeTruthy();
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });

    it("sends a reason of exactly 1,000 characters and refuses 1,001 before the send (tofe-r1-s36-F3)", async () => {
        renderPanel();
        type("Jumlah Hari", "1");
        type("Alasan", "x".repeat(1001));
        submit();
        expect(await screen.findByText("Alasan maksimal 1.000 karakter")).toBeTruthy();
        expect(mocks.write.submit).not.toHaveBeenCalled();

        const exact = "y".repeat(1000);
        type("Alasan", exact);
        submit();
        await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledTimes(1));
        expect(mocks.write.submit.mock.calls[0]![0].body.reason).toBe(exact);
    });

    it("refuses days of 0 and a step that is not 0,5", async () => {
        renderPanel();
        type("Alasan", REASON);
        type("Jumlah Hari", "0");
        submit();
        expect(await screen.findByText("Hari tidak boleh 0")).toBeTruthy();
        type("Jumlah Hari", "0,3");
        submit();
        expect(await screen.findByText("Hari harus kelipatan 0,5")).toBeTruthy();
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });
});

describe("AdjustDialogReason: the send (AC18)", () => {
    it("sends the employee and `days` as a number, never `units`, then closes the panel", async () => {
        renderPanel();
        fireEvent.click(screen.getByRole("radio", { name: "Cuti Pengganti" }));
        type("Jumlah Hari", "-1,5");
        type("Alasan", REASON);
        submit();
        await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledTimes(1));
        const payload = mocks.write.submit.mock.calls[0]![0];
        expect(payload).toEqual({ employeeId: EMPLOYEE, body: { bucket: "COMPENSATORY", days: -1.5, reason: REASON } });
        expect(JSON.stringify(payload)).not.toContain("units");
        await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    });
});

describe("AdjustDialogReason: the refusals of the API (AC19)", () => {
    it("shows 403 for the own balance in the form and keeps the panel open", async () => {
        mocks.write.submit.mockRejectedValue(new ApiClientError(403, "", { code: "FORBIDDEN" }));
        renderPanel();
        type("Jumlah Hari", "1");
        type("Alasan", REASON);
        submit();
        expect(await screen.findByText("Kamu tidak dapat menyesuaikan saldo sendiri.")).toBeTruthy();
        expect(onClose).not.toHaveBeenCalled();
    });

    it("shows 422 `INSUFFICIENT_BALANCE` of the single adjustment at the days field, not in the banner (T34, tofe-r1-s36-F1)", async () => {
        mocks.write.submit.mockRejectedValue(new ApiClientError(422, "Saldo tidak boleh kurang dari 0.", { code: "INSUFFICIENT_BALANCE" }));
        renderPanel();
        type("Jumlah Hari", "-50");
        type("Alasan", REASON);
        submit();
        const message = await screen.findByText("Saldo tidak boleh kurang dari 0.");
        const described = (field("Jumlah Hari").getAttribute("aria-describedby") ?? "").split(" ");
        expect(described).toContain(message.id);
        expect(field("Jumlah Hari").getAttribute("aria-invalid")).toBe("true");
        expect(screen.getAllByText("Saldo tidak boleh kurang dari 0.")).toHaveLength(1);
        expect(onClose).not.toHaveBeenCalled();
    });
});

describe("AdjustDialogReason: the uncertain outcome (DS-M07)", () => {
    it("shows `Kirim Ulang` and locks the fields after a lost answer", () => {
        mocks.write.uncertain = true;
        renderPanel();
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
        expect((field("Alasan") as HTMLTextAreaElement).closest("fieldset")?.disabled).toBe(true);
    });
});
