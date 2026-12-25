/** @vitest-environment jsdom */
// AC5 (overtime ui.md → Approval of an order): the real detail, dialog, hooks, and service; fakes only for the BFF server
// functions, the router, and the page title. The detail reads and decides through the inbox routes of the queue, never through
// `/requests/{id}/decisions` (top2-s2-F6).
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({ navigate: vi.fn() }));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
    useNavigate: () => mocks.navigate,
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/permohonan/permohonan.functions", () => ({
    permohonanMeFormOptionsFn: vi.fn(),
    permohonanMePreviewFn: vi.fn(),
    permohonanMeCreateFn: vi.fn(),
    permohonanMeListFn: vi.fn(),
    permohonanMeGetFn: vi.fn(),
    permohonanMeCancelFn: vi.fn(),
    permohonanMeCancellationFn: vi.fn(),
    permohonanMeAttachmentUrlFn: vi.fn(),
    permohonanInboxListFn: vi.fn(),
    permohonanInboxOvertimeOrderGetFn: vi.fn(),
    permohonanInboxOvertimeOrderDecideFn: vi.fn(),
    permohonanListFn: vi.fn(),
    permohonanGetFn: vi.fn(),
    permohonanAttachmentUrlFn: vi.fn(),
    permohonanDecideFn: vi.fn(),
    permohonanFormOptionsFn: vi.fn(),
    permohonanPreviewFn: vi.fn(),
    permohonanCreateFn: vi.fn(),
    permohonanLookupEmployeesFn: vi.fn(),
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { OvertimeApprovalDetail } from "@/features/overtime/components/overtime-approval-detail";
import * as fns from "@/features/permohonan/permohonan.functions";
import { permohonanQueries } from "@/features/permohonan/permohonan.queries";
import type { ResponsePermohonanInboxDTO, ResponsePermohonanInboxOvertimeOrderDTO } from "@/lib/contract-types";
import { errorAtom } from "@/shared/store";

const ID = "11111111-1111-4111-8111-111111111111";
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
const ACCOUNT = "u1";
const ok = <T,>(data: T) => ({ ok: true as const, data });

const user = (permissions: string[]): AuthUser => ({
    id: ACCOUNT,
    email: "a@b.com",
    status: "ACTIVE",
    role: "STAFF",
    permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
});

// 02:00Z to 04:00Z is 11.00 to 13.00 in Jayapura (WIT), 10.00 to 12.00 in Makassar (WITA), and 09.00 to 11.00 in Jakarta (WIB).
// The browser zone equals at most one of them, so the text proves that the zone of the DTO is used.
const ORDER = (over: Partial<ResponsePermohonanInboxOvertimeOrderDTO> = {}): ResponsePermohonanInboxOvertimeOrderDTO =>
    ({
        id: ID,
        reference: "LBR-0001",
        employee_id: "22222222-2222-4222-8222-222222222222",
        employee_name: "Reffy Pratama",
        created_by_name: "Atasan A",
        status: "PENDING",
        day_type: "WORKDAY",
        compensation: "PAY",
        time_zone: "Asia/Jayapura",
        window_start: "2027-03-08T02:00:00.000Z",
        window_end: "2027-03-08T04:00:00.000Z",
        reason: "Penutupan pembukuan bulanan",
        current_step_order: 2,
        steps: [
            { step_order: 1, approver_kind: "ATASAN", approver_name: "Atasan A", status: "APPROVED", decided_at: "2027-03-05T03:00:00.000Z", note: null, due_at: null },
            { step_order: 2, approver_kind: "PERMISSION", approver_name: null, status: "PENDING", decided_at: null, note: null, due_at: "2027-03-07T03:00:00.000Z" },
        ],
        can_decide: true,
        ...over,
    }) as unknown as ResponsePermohonanInboxOvertimeOrderDTO;

function setup(permissions: string[] = ["overtime:order:approve"]) {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const store = createStore();
    store.set(currentUserAtom, user(permissions));
    const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>{children}</JotaiProvider>
        </QueryClientProvider>
    );
    return { qc, store, wrapper };
}

beforeEach(() => {
    vi.mocked(fns.permohonanInboxOvertimeOrderGetFn).mockResolvedValue(ok(ORDER()) as never);
    vi.mocked(fns.permohonanInboxOvertimeOrderDecideFn).mockResolvedValue(ok(ORDER({ status: "APPROVED", can_decide: false })) as never);
});
afterEach(() => {
    cleanup();
    vi.resetAllMocks();
});

describe("OvertimeApprovalDetail", () => {
    it("OvertimeApprovalDetailLoads_AC5: shows the order facts, the reason, the steps, and the two actions", async () => {
        const { wrapper } = setup();
        render(<OvertimeApprovalDetail id={ID} />, { wrapper });
        expect(await screen.findByText("LBR-0001")).toBeTruthy();
        expect(screen.getByText("Perintah Lembur")).toBeTruthy();
        expect(screen.getByText("Reffy Pratama")).toBeTruthy();
        expect(screen.getByText("Hari Kerja")).toBeTruthy();
        expect(screen.getByText("Uang Lembur")).toBeTruthy();
        expect(screen.getByText("Penutupan pembukuan bulanan")).toBeTruthy();
        expect(screen.getByRole("heading", { name: "Persetujuan" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Setujui" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Tolak" })).toBeTruthy();
    });

    it("OvertimeOrderTimesInDtoZone: the window shows in `time_zone` of the order, not the browser zone", async () => {
        const { wrapper } = setup();
        render(<OvertimeApprovalDetail id={ID} />, { wrapper });
        expect(await screen.findByText("8 Mar 2027, 11.00 WIT")).toBeTruthy();
        expect(screen.getByText("8 Mar 2027, 13.00 WIT")).toBeTruthy();
        cleanup();
        vi.mocked(fns.permohonanInboxOvertimeOrderGetFn).mockResolvedValue(ok(ORDER({ time_zone: "Asia/Jakarta" })) as never);
        render(<OvertimeApprovalDetail id={ID} />, { wrapper: setup().wrapper });
        expect(await screen.findByText("8 Mar 2027, 09.00 WIB")).toBeTruthy();
        expect(screen.getByText("8 Mar 2027, 11.00 WIB")).toBeTruthy();
    });

    it("OvertimeApprovalDetailReadsInboxRoute_AC5: reads the inbox route and never the request route", async () => {
        const { wrapper } = setup();
        render(<OvertimeApprovalDetail id={ID} />, { wrapper });
        await screen.findByText("LBR-0001");
        expect(vi.mocked(fns.permohonanInboxOvertimeOrderGetFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
        expect(vi.mocked(fns.permohonanGetFn)).not.toHaveBeenCalled();
    });

    it("OvertimeDecisionPostsToInboxRoute_AC5: `Setujui` sends APPROVE with the step and a key to the inbox decision route", async () => {
        const { wrapper } = setup();
        render(<OvertimeApprovalDetail id={ID} />, { wrapper });
        fireEvent.click(await screen.findByRole("button", { name: "Setujui" }));
        fireEvent.change(await screen.findByLabelText("Catatan (opsional)"), { target: { value: " Setuju " } });
        fireEvent.click(screen.getAllByRole("button", { name: "Setujui" }).at(-1)!);
        const decide = vi.mocked(fns.permohonanInboxOvertimeOrderDecideFn);
        await waitFor(() => expect(decide).toHaveBeenCalledTimes(1));
        const { params, body } = decide.mock.calls[0][0].data as { params: { id: string }; body: Record<string, unknown> };
        expect(params).toEqual({ id: ID });
        expect(body).toMatchObject({ decision: "APPROVE", step_order: 2, note: "Setuju" });
        expect(body.idempotency_key).toMatch(UUID);
        expect(vi.mocked(fns.permohonanDecideFn)).not.toHaveBeenCalled();
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalled());
    });

    it("OvertimeDecisionPostsToInboxRoute_AC5: `Tolak` sends REJECT to the same route and never to the request route", async () => {
        const { wrapper } = setup();
        render(<OvertimeApprovalDetail id={ID} />, { wrapper });
        fireEvent.click(await screen.findByRole("button", { name: "Tolak" }));
        await screen.findByText("Tolak perintah lembur?");
        fireEvent.click(screen.getAllByRole("button", { name: "Tolak" }).at(-1)!);
        const decide = vi.mocked(fns.permohonanInboxOvertimeOrderDecideFn);
        await waitFor(() => expect(decide).toHaveBeenCalledTimes(1));
        const { body } = decide.mock.calls[0][0].data as { body: Record<string, unknown> };
        expect(body).toMatchObject({ decision: "REJECT", step_order: 2 });
        expect("note" in body).toBe(false);
        expect(vi.mocked(fns.permohonanDecideFn)).not.toHaveBeenCalled();
    });

    it("OvertimeDecisionRefreshesQueue_AC5: a decision marks the queue query stale", async () => {
        const { qc, wrapper } = setup();
        const inboxKey = permohonanQueries.inbox(ACCOUNT, { tab: "waiting", page: 1 }).queryKey;
        qc.setQueryData(inboxKey, { items: [] } as unknown as ResponsePermohonanInboxDTO); // reason: only the cache entry matters, not its rows
        render(<OvertimeApprovalDetail id={ID} />, { wrapper });
        fireEvent.click(await screen.findByRole("button", { name: "Setujui" }));
        await screen.findByText("Setujui perintah lembur?");
        fireEvent.click(screen.getAllByRole("button", { name: "Setujui" }).at(-1)!);
        await waitFor(() => expect(vi.mocked(fns.permohonanInboxOvertimeOrderDecideFn)).toHaveBeenCalledTimes(1));
        await waitFor(() => expect(qc.getQueryState(inboxKey)?.isInvalidated).toBe(true));
    });

    it("OvertimeDecisionError409Message: a stale answer shows the message and reloads the order", async () => {
        const { store, wrapper } = setup();
        vi.mocked(fns.permohonanInboxOvertimeOrderDecideFn).mockResolvedValue({ ok: false, status: 409, message: "stale", body: { code: "STALE_STEP" } } as never);
        render(<OvertimeApprovalDetail id={ID} />, { wrapper });
        fireEvent.click(await screen.findByRole("button", { name: "Setujui" }));
        await screen.findByText("Setujui perintah lembur?");
        fireEvent.click(screen.getAllByRole("button", { name: "Setujui" }).at(-1)!);
        await waitFor(() => expect(store.get(errorAtom).message).toBe("Perintah lembur sudah berubah. Muat ulang halaman ini lalu putuskan lagi."));
        await waitFor(() => expect(vi.mocked(fns.permohonanInboxOvertimeOrderGetFn).mock.calls.length).toBeGreaterThanOrEqual(2));
        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("sends the step that the dialog opened with, even when a reload moves the order to the next step (tofe-r1-s12-F1)", async () => {
        const { qc, wrapper } = setup();
        render(<OvertimeApprovalDetail id={ID} />, { wrapper });
        fireEvent.click(await screen.findByRole("button", { name: "Setujui" }));
        await screen.findByText("Setujui perintah lembur?");
        // The new answer carries its own marker. The click waits until the page shows it, so the page has rendered step 3
        // before the confirm (tofe-r2-r2-s15-F1).
        vi.mocked(fns.permohonanInboxOvertimeOrderGetFn).mockResolvedValue(ok(ORDER({ current_step_order: 3, reference: "LBR-0002" })) as never);
        await qc.invalidateQueries();
        await screen.findByText("LBR-0002");
        fireEvent.click(screen.getAllByRole("button", { name: "Setujui" }).at(-1)!);
        const decide = vi.mocked(fns.permohonanInboxOvertimeOrderDecideFn);
        await waitFor(() => expect(decide).toHaveBeenCalledTimes(1));
        expect((decide.mock.calls[0][0].data as { body: Record<string, unknown> }).body).toMatchObject({ step_order: 2 });
    });

    it("keeps `Kirim Ulang` when the page read fails after a lost answer (tofe-r1-s12-F2)", async () => {
        const { qc, wrapper } = setup();
        vi.mocked(fns.permohonanInboxOvertimeOrderDecideFn).mockRejectedValue(new Error("network"));
        render(<OvertimeApprovalDetail id={ID} />, { wrapper });
        fireEvent.click(await screen.findByRole("button", { name: "Setujui" }));
        await screen.findByText("Setujui perintah lembur?");
        fireEvent.click(screen.getAllByRole("button", { name: "Setujui" }).at(-1)!);
        await screen.findByRole("button", { name: "Kirim Ulang" });
        vi.mocked(fns.permohonanInboxOvertimeOrderGetFn).mockRejectedValue(new Error("network"));
        await qc.invalidateQueries();
        await screen.findByText("Perintah lembur tidak dapat dimuat. Coba lagi.");
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
    });

    it("hides the actions and names who the step waits for when the server says `can_decide` is false", async () => {
        const { wrapper } = setup();
        vi.mocked(fns.permohonanInboxOvertimeOrderGetFn).mockResolvedValue(ok(ORDER({ can_decide: false })) as never);
        render(<OvertimeApprovalDetail id={ID} />, { wrapper });
        await screen.findByText("LBR-0001");
        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Tolak" })).toBeNull();
    });

    it("names the approver that the active step waits for (tofe-r1-s45-F3)", async () => {
        const { wrapper } = setup();
        const waiting = ORDER({
            can_decide: false,
            steps: [
                { step_order: 1, approver_kind: "ATASAN", approver_name: "Atasan A", status: "APPROVED", decided_at: "2027-03-05T03:00:00.000Z", note: null, due_at: null },
                { step_order: 2, approver_kind: "PERMISSION", approver_name: "Sari Wulandari", status: "PENDING", decided_at: null, note: null, due_at: "2027-03-07T03:00:00.000Z" },
            ],
        });
        vi.mocked(fns.permohonanInboxOvertimeOrderGetFn).mockResolvedValue(ok(waiting) as never);
        render(<OvertimeApprovalDetail id={ID} />, { wrapper });
        await screen.findByText("LBR-0001");
        const steps = screen.getByRole("heading", { name: "Persetujuan" }).closest("section") as HTMLElement;
        // Each name sits in its own step row: Sari in the waiting step, Atasan A in the finished step (tofe-r2-r2-s15-F2).
        const rows = within(steps).getAllByRole("listitem");
        expect(rows).toHaveLength(2);
        expect(within(rows[0]!).getByText("Atasan A")).toBeTruthy();
        expect(within(rows[0]!).getByText("Disetujui")).toBeTruthy();
        expect(within(rows[1]!).getByText("Sari Wulandari")).toBeTruthy();
        expect(within(rows[1]!).getByText("Menunggu Keputusan")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
    });

    it("OvertimeHrStepOnly_FQ04: a holder of `overtime:hr-step:approve` alone opens the detail and decides an active HR step", async () => {
        const { wrapper } = setup(["overtime:hr-step:approve"]);
        render(<OvertimeApprovalDetail id={ID} />, { wrapper });
        expect(await screen.findByText("LBR-0001")).toBeTruthy();
        expect(vi.mocked(fns.permohonanInboxOvertimeOrderGetFn)).toHaveBeenCalledTimes(1);
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));
        await screen.findByText("Setujui perintah lembur?");
        fireEvent.click(screen.getAllByRole("button", { name: "Setujui" }).at(-1)!);
        await waitFor(() => expect(vi.mocked(fns.permohonanInboxOvertimeOrderDecideFn)).toHaveBeenCalledTimes(1));
    });

    it("shows the not found page for a 404 (an order out of scope and an unknown id answer the same)", async () => {
        const { wrapper } = setup();
        vi.mocked(fns.permohonanInboxOvertimeOrderGetFn).mockResolvedValue({ ok: false, status: 404, message: "not found" } as never);
        render(<OvertimeApprovalDetail id={ID} />, { wrapper });
        expect(await screen.findByText("Halaman tidak ditemukan.")).toBeTruthy();
    });

    it("sends no request without an overtime approval key", () => {
        const { wrapper } = setup([]);
        render(<OvertimeApprovalDetail id={ID} />, { wrapper });
        expect(vi.mocked(fns.permohonanInboxOvertimeOrderGetFn)).not.toHaveBeenCalled();
    });
});
