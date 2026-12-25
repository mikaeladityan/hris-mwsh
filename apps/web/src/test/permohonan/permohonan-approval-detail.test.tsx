/** @vitest-environment jsdom */
// AC2, AC3, AC25, AC37 (permohonan ui.md → Decision): the real detail and dialog; fakes only for the data and write hooks, the
// router, and the page title. The buttons follow `can_decide` of the server. The attachment opens through the approver route.
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ResponsePermohonanRequestDTO } from "@/lib/contract-types";

const mocks = vi.hoisted(() => ({
    request: { data: undefined as unknown, error: null as unknown, isLoading: false, refetch: vi.fn() },
    decide: { submit: vi.fn(), resend: vi.fn(), settle: vi.fn(), uncertain: false, lockedByOther: false, isSaving: false },
    navigate: vi.fn(),
    openUrl: vi.fn(),
    attachmentScope: [] as string[],
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
    useNavigate: () => mocks.navigate,
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/permohonan/use.permohonan", () => ({
    usePermohonanRequest: () => mocks.request,
    usePermohonanDecisionSlot: () => ({}),
    useFormPermohonanDecision: () => mocks.decide,
    useActionPermohonanAttachmentUrl: (_id: string, scope: string) => {
        mocks.attachmentScope.push(scope);
        return { mutate: mocks.openUrl, isPending: false, isError: false };
    },
}));

import { PermohonanApprovalDetail } from "@/features/permohonan/components/permohonan-approval-detail";

const ID = "11111111-1111-4111-8111-111111111111";
const REQUEST = (over: Partial<ResponsePermohonanRequestDTO> = {}): ResponsePermohonanRequestDTO =>
    ({
        id: ID,
        reference: "PMH-0001",
        kind: "TIME_OFF",
        status: "PENDING",
        employee_id: "22222222-2222-4222-8222-222222222222",
        employee_name: "Reffy Pratama",
        employee_number: "EMP-001",
        submitted_at: "2027-01-05T02:00:00.000Z",
        reason: "Keperluan keluarga",
        current_step_order: 2,
        steps: [
            { step_order: 1, status: "APPROVED", approver_name: "Atasan A", decided_at: "2027-01-05T03:00:00.000Z", note: null },
            { step_order: 2, status: "WAITING", approver_name: "HR B", decided_at: null, note: null },
        ],
        attachments: [{ id: "33333333-3333-4333-8333-333333333333", name: "surat-dokter.pdf" }],
        time_off: { leave_type_id: "44444444-4444-4444-8444-444444444444", type_name: "Cuti Sakit", deducts: "NONE", start_date: "2027-01-11", end_date: "2027-01-12", day_part: "FULL", units: 4 },
        day_change: null,
        attendance: null,
        cancellation: null,
        balance: { balance_units: 36, available_units: 30 },
        can_decide: true,
        can_cancel: false,
        can_resubmit: false,
        cancellable_days: [],
        ...over,
    }) as unknown as ResponsePermohonanRequestDTO;

beforeEach(() => {
    mocks.request.data = REQUEST();
    mocks.request.error = null;
    mocks.request.isLoading = false;
    Object.assign(mocks.decide, { uncertain: false, lockedByOther: false, isSaving: false });
    mocks.decide.submit.mockResolvedValue({ sent: true, response: REQUEST() });
    mocks.attachmentScope.length = 0;
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("PermohonanApprovalDetail", () => {
    it("ProposedTimesInDtoZone: the proposed punches of the employee show in `attendance.time_zone`, not the browser zone", () => {
        // 02:30Z is 11.30 in Jayapura (WIT) and 10.30 in Makassar (WITA). The browser zone can match at most one of them.
        mocks.request.data = REQUEST({
            kind: "ATTENDANCE",
            time_off: null,
            attendance: {
                work_date: "2027-01-05",
                time_zone: "Asia/Jayapura",
                occurrence_no: 1,
                attendance_kind: "FORGOT_CLOCK_IN",
                proposed_in: "2027-01-05T02:30:00Z",
                proposed_out: "2027-01-05T09:30:00Z",
            },
        } as unknown as Partial<ResponsePermohonanRequestDTO>);
        render(<PermohonanApprovalDetail id={ID} />);
        expect(screen.getByText("5 Jan 2027, 11.30 WIT")).toBeTruthy();
        expect(screen.getByText("5 Jan 2027, 18.30 WIT")).toBeTruthy();
    });

    it("DecisionDialog: `Setujui` opens a dialog with an optional note and sends the step the approver saw (AC2)", async () => {
        render(<PermohonanApprovalDetail id={ID} />);
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));
        fireEvent.change(await screen.findByLabelText("Catatan (opsional)"), { target: { value: "  Setuju  " } });
        fireEvent.click(screen.getAllByRole("button", { name: "Setujui" }).at(-1)!);
        await waitFor(() => expect(mocks.decide.submit).toHaveBeenCalledTimes(1));
        expect(mocks.decide.submit).toHaveBeenCalledWith({ id: ID, body: { decision: "APPROVE", step_order: 2, note: "Setuju" } });
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalled());
    });

    it("DecisionDialog: `Tolak` sends REJECT with no note key when the note is empty (AC3)", async () => {
        render(<PermohonanApprovalDetail id={ID} />);
        fireEvent.click(screen.getByRole("button", { name: "Tolak" }));
        await screen.findByText("Tolak permohonan?");
        fireEvent.click(screen.getAllByRole("button", { name: "Tolak" }).at(-1)!);
        await waitFor(() => expect(mocks.decide.submit).toHaveBeenCalledTimes(1));
        expect(mocks.decide.submit.mock.calls[0][0].body).toEqual({ decision: "REJECT", step_order: 2 });
    });

    it("DecisionDialog: a note above 500 characters stays in the dialog with its message and sends nothing", async () => {
        render(<PermohonanApprovalDetail id={ID} />);
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));
        fireEvent.change(await screen.findByLabelText("Catatan (opsional)"), { target: { value: "x".repeat(501) } });
        fireEvent.click(screen.getAllByRole("button", { name: "Setujui" }).at(-1)!);
        expect(await screen.findByText("Catatan maksimal 500 karakter")).toBeTruthy();
        expect(mocks.decide.submit).not.toHaveBeenCalled();
    });

    it("hides the decision pair and names who the step waits for when `can_decide` is false (AC25)", () => {
        mocks.request.data = REQUEST({ can_decide: false });
        render(<PermohonanApprovalDetail id={ID} />);
        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Tolak" })).toBeNull();
        expect(screen.getByText("Menunggu persetujuan HR B")).toBeTruthy();
    });

    it("offers `Kirim Ulang` after a lost answer, not the pair (DS-M07)", () => {
        mocks.decide.uncertain = true;
        render(<PermohonanApprovalDetail id={ID} />);
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
    });

    it("DecisionAttachmentOpen_AC37: opens the attachment through the approver route", () => {
        const popup = { location: { href: "" }, close: vi.fn() };
        vi.spyOn(window, "open").mockReturnValue(popup as unknown as Window);
        render(<PermohonanApprovalDetail id={ID} />);
        expect(mocks.attachmentScope.every((scope) => scope === "approver")).toBe(true);
        fireEvent.click(screen.getByRole("button", { name: /surat-dokter\.pdf/ }));
        expect(mocks.openUrl).toHaveBeenCalledWith("33333333-3333-4333-8333-333333333333", expect.anything());
    });

    it("shows the not found page for a request out of scope (AC37)", async () => {
        const { ApiClientError } = await import("@/lib/api-error");
        Object.assign(mocks.request, { data: undefined, error: new ApiClientError(404, "tidak ditemukan", {}) });
        render(<PermohonanApprovalDetail id={ID} />);
        expect(screen.getByText("Halaman tidak ditemukan.")).toBeTruthy();
    });
});
