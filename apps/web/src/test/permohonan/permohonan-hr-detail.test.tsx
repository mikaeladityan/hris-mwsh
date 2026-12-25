/** @vitest-environment jsdom */
// AC20, AC37 (permohonan ui.md → HR detail): the real read-only detail; fakes only for the data hook, the router, and the page
// title. The page has no action: no decision pair and no own-request action, whatever the flags of the server say. The
// moments of another employee show in the zone of the DTO.
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponsePermohonanRequestDTO } from "@/lib/contract-types";

const mocks = vi.hoisted(() => ({
    request: { data: undefined as unknown, error: null as unknown, isLoading: false, refetch: vi.fn() },
    attachmentScope: [] as string[],
    attachmentRequestIds: [] as string[],
    openUrl: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/permohonan/use.permohonan", () => ({
    usePermohonanRequest: () => mocks.request,
    useActionPermohonanAttachmentUrl: (id: string, scope: string) => {
        mocks.attachmentRequestIds.push(id);
        mocks.attachmentScope.push(scope);
        return { mutate: mocks.openUrl, isPending: false, isError: false };
    },
}));

import { PermohonanHrDetail } from "@/features/permohonan/components/permohonan-hr-detail";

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
        current_step_order: 1,
        steps: [{ step_order: 1, status: "WAITING", approver_name: "Atasan A", decided_at: null, note: null }],
        attachments: [{ id: "33333333-3333-4333-8333-333333333333", name: "surat-dokter.pdf" }],
        time_off: { leave_type_id: "44444444-4444-4444-8444-444444444444", type_name: "Cuti Sakit", deducts: "NONE", start_date: "2027-01-11", end_date: "2027-01-12", day_part: "FULL", units: 4 },
        day_change: null,
        attendance: null,
        cancellation: null,
        balance: { balance_units: 36, available_units: 30 },
        can_decide: true,
        can_cancel: true,
        can_resubmit: true,
        cancellable_days: [],
        ...over,
    }) as unknown as ResponsePermohonanRequestDTO;

beforeEach(() => {
    mocks.request.data = REQUEST();
    mocks.request.error = null;
    mocks.request.isLoading = false;
    mocks.request.refetch.mockReset();
    mocks.attachmentScope.length = 0;
    mocks.attachmentRequestIds.length = 0;
    mocks.openUrl.mockReset();
});
afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
});

describe("HrDetailReadOnly", () => {
    it("shows the reference, the employee, the key facts, the reason, the steps, and the attachment", () => {
        render(<PermohonanHrDetail id={ID} />);
        expect(screen.getByRole("heading", { name: "Cuti dan Izin" })).toBeTruthy();
        expect(screen.getByText("PMH-0001")).toBeTruthy();
        expect(screen.getByText("Reffy Pratama (EMP-001)")).toBeTruthy();
        expect(screen.getByText("Cuti Sakit")).toBeTruthy();
        expect(screen.getByText("Keperluan keluarga")).toBeTruthy();
        expect(screen.getByText("Atasan A")).toBeTruthy();
        expect(screen.getByRole("button", { name: /surat-dokter\.pdf/ })).toBeTruthy();
    });

    it("has no action, even when the server flags say the caller could decide or cancel", () => {
        render(<PermohonanHrDetail id={ID} />);
        for (const name of ["Setujui", "Tolak", "Batalkan Permohonan", "Ajukan Pembatalan", "Ajukan Ulang", "Kirim Ulang"]) {
            expect(screen.queryByRole("button", { name })).toBeNull();
        }
    });

    it("opens the attachment through the approver route (the route of `permohonan:read`)", () => {
        render(<PermohonanHrDetail id={ID} />);
        expect(mocks.attachmentScope).toContain("approver");
        expect(mocks.attachmentScope).not.toContain("me");
    });

    it("asks for one attachment on the click: the request id and the approver scope go to the hook, the attachment id and the popup to the mutation (tofe-r1-s55-F1)", () => {
        const popup = { location: { href: "" }, close: vi.fn() };
        vi.spyOn(window, "open").mockReturnValue(popup as unknown as Window);
        render(<PermohonanHrDetail id={ID} />);
        expect(mocks.openUrl).not.toHaveBeenCalled();
        fireEvent.click(screen.getByRole("button", { name: /surat-dokter\.pdf/ }));
        expect(mocks.attachmentRequestIds.at(-1)).toBe(ID);
        expect(mocks.attachmentScope.at(-1)).toBe("approver");
        expect(mocks.openUrl.mock.calls).toEqual([[{ attachmentId: "33333333-3333-4333-8333-333333333333", popup }]]);
    });

    it("shows the proposed punches of the employee in `attendance.time_zone`, not the browser zone", () => {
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
        render(<PermohonanHrDetail id={ID} />);
        expect(screen.getByText("5 Jan 2027, 11.30 WIT")).toBeTruthy();
        expect(screen.getByText("5 Jan 2027, 18.30 WIT")).toBeTruthy();
    });

    it("links back to the HR list", () => {
        render(<PermohonanHrDetail id={ID} />);
        expect(screen.getByRole("link", { name: /Daftar Permohonan/ }).getAttribute("href")).toBe("/permohonan");
    });

    it("shows the skeleton while loading", () => {
        mocks.request.isLoading = true;
        mocks.request.data = undefined;
        render(<PermohonanHrDetail id={ID} />);
        expect(screen.getByTestId("hr-detail-skeleton")).toBeTruthy();
    });

    it("shows `Halaman tidak ditemukan.` for a 404 (an unknown id and a request out of scope answer the same)", () => {
        mocks.request.data = undefined;
        mocks.request.error = new ApiClientError(404, "not found");
        render(<PermohonanHrDetail id={ID} />);
        expect(screen.getByText("Halaman tidak ditemukan.")).toBeTruthy();
        expect(screen.getByRole("link", { name: "Kembali ke Daftar Permohonan" }).getAttribute("href")).toBe("/permohonan");
    });

    it("shows `Muat Ulang` for another load error", () => {
        mocks.request.data = undefined;
        mocks.request.error = new ApiClientError(500, "boom");
        render(<PermohonanHrDetail id={ID} />);
        expect(screen.getByText("Permohonan tidak dapat dimuat. Coba lagi.")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Muat Ulang" })).toBeTruthy();
    });
});
