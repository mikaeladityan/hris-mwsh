import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/overtime/overtime.functions", () => ({
    overtimeMeOrderListFn: vi.fn(),
    overtimeMeOrderGetFn: vi.fn(),
    overtimeMeOrderAcceptFn: vi.fn(),
    overtimeMeOrderDeclineFn: vi.fn(),
    overtimeOrderListFn: vi.fn(),
    overtimeOrderGetFn: vi.fn(),
    overtimeOrderPreviewFn: vi.fn(),
    overtimeOrderCreateFn: vi.fn(),
    overtimeOrderCancelFn: vi.fn(),
    overtimeLookupEmployeesFn: vi.fn(),
    overtimeRealizationListFn: vi.fn(),
    overtimeRealizationGetFn: vi.fn(),
    overtimeRealizationVerifyFn: vi.fn(),
    overtimeHolidayWorkListFn: vi.fn(),
    overtimeHolidayWorkDecideFn: vi.fn(),
}));

import * as fns from "@/features/overtime/overtime.functions";
import * as overtimeService from "@/features/overtime/overtime.service";
import { ApiClientError } from "@/lib/api-error";
import type { OvertimeHolidayWorkRowDTO } from "@/lib/contract-types";

const ID = "11111111-1111-4111-8111-111111111111";
const EID = "33333333-3333-4333-8333-333333333333";
const KEY = "22222222-2222-4222-8222-222222222222";
const ok = <T,>(data: T) => ({ ok: true as const, data });

afterEach(() => vi.resetAllMocks());

describe("overtime.service own rows (/me/, no permission key)", () => {
    it("lists the own orders by chip with a keyset cursor and a limit", async () => {
        vi.mocked(fns.overtimeMeOrderListFn).mockResolvedValue(ok({ items: [], next_cursor: null }) as never);
        await overtimeService.myOrders({ chip: "to_accept", cursor: "cur-1", limit: 25 });
        await overtimeService.myOrders();
        expect(vi.mocked(fns.overtimeMeOrderListFn).mock.calls).toEqual([
            [{ data: { query: { chip: "to_accept", cursor: "cur-1", limit: 25 } } }],
            [{ data: { query: {} } }],
        ]);
    });

    it("reads one own order by id", async () => {
        vi.mocked(fns.overtimeMeOrderGetFn).mockResolvedValue(ok({ id: ID, row_version: 3 }) as never);
        await expect(overtimeService.myOrder(ID)).resolves.toEqual({ id: ID, row_version: 3 });
        expect(vi.mocked(fns.overtimeMeOrderGetFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });

    it("accepts and declines with expected_version and the key in the body", async () => {
        vi.mocked(fns.overtimeMeOrderAcceptFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.overtimeMeOrderDeclineFn).mockResolvedValue(ok({ id: ID }) as never);
        const accept = { idempotency_key: KEY, expected_version: 3 };
        const decline = { idempotency_key: KEY, expected_version: 3, note: "Ada acara keluarga" };
        await overtimeService.acceptOrder(ID, accept);
        await overtimeService.declineOrder(ID, decline);
        expect(vi.mocked(fns.overtimeMeOrderAcceptFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: accept } }]]);
        expect(vi.mocked(fns.overtimeMeOrderDeclineFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: decline } }]]);
    });
});

describe("overtime.service orders", () => {
    it("lists the orders by page with search, filters, and sort in the query", async () => {
        vi.mocked(fns.overtimeOrderListFn).mockResolvedValue(ok({ items: [] }) as never);
        const query = { page: 2, take: 25, search: "Budi", status: "PENDING", day_type: "WORKDAY", sortBy: "work_date", sortOrder: "desc" } as const;
        await overtimeService.listOrders(query);
        expect(vi.mocked(fns.overtimeOrderListFn).mock.calls).toEqual([[{ data: { query } }]]);
    });

    it("reads one order by id", async () => {
        vi.mocked(fns.overtimeOrderGetFn).mockResolvedValue(ok({ id: ID }) as never);
        await overtimeService.orderDetail(ID);
        expect(vi.mocked(fns.overtimeOrderGetFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });

    it("previews a window without a key and creates with the key in the body", async () => {
        vi.mocked(fns.overtimeOrderPreviewFn).mockResolvedValue(ok({ day_type: "WORKDAY" }) as never);
        vi.mocked(fns.overtimeOrderCreateFn).mockResolvedValue(ok({ id: ID }) as never);
        const window = { employee_id: EID, window_start: "2027-03-08T11:00:00Z", window_end: "2027-03-08T13:00:00Z" };
        const create = { ...window, idempotency_key: KEY, reason: "Tutup buku", compensation: "PAY" } as never;
        await overtimeService.previewOrder(window);
        await overtimeService.createOrder(create);
        expect(vi.mocked(fns.overtimeOrderPreviewFn).mock.calls).toEqual([[{ data: { body: window } }]]);
        expect(vi.mocked(fns.overtimeOrderCreateFn).mock.calls).toEqual([[{ data: { body: create } }]]);
    });

    it("cancels with expected_version and looks up the direct reports of a work date", async () => {
        vi.mocked(fns.overtimeOrderCancelFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.overtimeLookupEmployeesFn).mockResolvedValue(ok({ items: [] }) as never);
        await overtimeService.cancelOrder(ID, { idempotency_key: KEY, expected_version: 2 });
        await overtimeService.lookupEmployees({ work_date: "2027-03-08", search: "bu" });
        expect(vi.mocked(fns.overtimeOrderCancelFn).mock.calls).toEqual([
            [{ data: { params: { id: ID }, body: { idempotency_key: KEY, expected_version: 2 } } }],
        ]);
        expect(vi.mocked(fns.overtimeLookupEmployeesFn).mock.calls).toEqual([[{ data: { query: { work_date: "2027-03-08", search: "bu" } } }]]);
    });
});

describe("overtime.service realizations", () => {
    it("lists by tab and page and reads one realization", async () => {
        vi.mocked(fns.overtimeRealizationListFn).mockResolvedValue(ok({ items: [] }) as never);
        vi.mocked(fns.overtimeRealizationGetFn).mockResolvedValue(ok({ id: ID, revision_no: 0 }) as never);
        await overtimeService.listRealizations({ tab: "pending", page: 1, take: 25 });
        await overtimeService.realizationDetail(ID);
        expect(vi.mocked(fns.overtimeRealizationListFn).mock.calls).toEqual([[{ data: { query: { tab: "pending", page: 1, take: 25 } } }]]);
        expect(vi.mocked(fns.overtimeRealizationGetFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });

    it("verifies with expected_revision and the key in the body", async () => {
        vi.mocked(fns.overtimeRealizationVerifyFn).mockResolvedValue(ok({ id: ID }) as never);
        const body = { idempotency_key: KEY, verified_minutes: 90, expected_revision: 0, reason: "Istirahat" };
        await overtimeService.verifyRealization(ID, body);
        expect(vi.mocked(fns.overtimeRealizationVerifyFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body } }]]);
    });
});

describe("overtime.service holiday work", () => {
    const row: OvertimeHolidayWorkRowDTO = {
        id: ID,
        employee_id: EID,
        employee_number: "E-001",
        employee_name: "Budi",
        work_date: "2027-03-08",
        source: "ROSTER",
        reference_minutes: 480,
        worked_minutes: 480,
        proposed_units: 2,
        status: "PROPOSED",
        proposal_revision: 4,
        ready: true,
        decision_note: null,
        decided_at: null,
    };

    it("returns the list rows with proposal_revision and ready, which the dialog needs (no detail route)", async () => {
        vi.mocked(fns.overtimeHolidayWorkListFn).mockResolvedValue(ok({ items: [row] }) as never);
        const page = await overtimeService.listHolidayWork({ tab: "pending", page: 1, take: 25 });
        expect(page.items[0].proposal_revision).toBe(4);
        expect(page.items[0].ready).toBe(true);
        expect(vi.mocked(fns.overtimeHolidayWorkListFn).mock.calls).toEqual([[{ data: { query: { tab: "pending", page: 1, take: 25 } } }]]);
    });

    it("decides with expected_proposal_revision and gets the decided row back", async () => {
        const decided = { ...row, status: "APPROVED" as const, decision_note: "Sesuai", decided_at: "2027-03-09T01:00:00Z" };
        vi.mocked(fns.overtimeHolidayWorkDecideFn).mockResolvedValue(ok(decided) as never);
        const body = { idempotency_key: KEY, decision: "APPROVE", expected_proposal_revision: 4, note: "Sesuai" } as const;
        await expect(overtimeService.decideHolidayWork(ID, body)).resolves.toEqual(decided);
        expect(vi.mocked(fns.overtimeHolidayWorkDecideFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body } }]]);
    });

    it("throws the 409 STALE_PROPOSAL answer as an ApiClientError with its code", async () => {
        vi.mocked(fns.overtimeHolidayWorkDecideFn).mockResolvedValue({
            ok: false,
            status: 409,
            message: "Usulan berubah",
            body: { success: false, code: "STALE_PROPOSAL", message: "Usulan berubah" },
        } as never);
        const body = { idempotency_key: KEY, decision: "APPROVE", expected_proposal_revision: 3 } as const;
        await expect(overtimeService.decideHolidayWork(ID, body)).rejects.toMatchObject({
            name: "ApiClientError",
            status: 409,
            body: { code: "STALE_PROPOSAL" },
        });
        await expect(overtimeService.decideHolidayWork(ID, body)).rejects.toBeInstanceOf(ApiClientError);
    });
});
