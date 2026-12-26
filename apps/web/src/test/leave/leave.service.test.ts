import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/leave/leave.functions", () => ({
    leaveMyBalancesFn: vi.fn(),
    leaveMyLedgerFn: vi.fn(),
    leaveBalanceListFn: vi.fn(),
    leaveBalanceDetailFn: vi.fn(),
    leaveBalanceLedgerFn: vi.fn(),
    leaveAdjustFn: vi.fn(),
    leaveEmployeeLookupFn: vi.fn(),
    leaveImportExecuteFn: vi.fn(),
    leaveImportStatusFn: vi.fn(),
    leaveImportListFn: vi.fn(),
    leaveTypeListFn: vi.fn(),
    leaveTypeDetailFn: vi.fn(),
    leaveTypeCreateFn: vi.fn(),
    leaveTypeUpdateFn: vi.fn(),
    leaveTypeDeactivateFn: vi.fn(),
    leaveTypeActivateFn: vi.fn(),
}));

import * as fns from "@/features/leave/leave.functions";
import * as leaveService from "@/features/leave/leave.service";
import { ApiClientError } from "@/lib/api-error";
import type { RequestLeaveTypeCreateDTO } from "@/lib/contract-types";

const ID = "11111111-1111-4111-8111-111111111111";
const KEY = "22222222-2222-4222-8222-222222222222";
const ok = <T,>(data: T) => ({ ok: true as const, data });

afterEach(() => vi.resetAllMocks());

describe("leave.service forwards each call to its server function (FQ01, FQ07)", () => {
    it("reads the own balances and the own ledger with the keyset query", async () => {
        vi.mocked(fns.leaveMyBalancesFn).mockResolvedValue(ok({ buckets: [] }) as never);
        vi.mocked(fns.leaveMyLedgerFn).mockResolvedValue(ok({ items: [], next_cursor: null }) as never);
        await expect(leaveService.myBalances()).resolves.toEqual({ buckets: [] });
        await expect(leaveService.myLedger({ cursor: "abc", limit: 25 })).resolves.toEqual({ items: [], next_cursor: null });
        expect(vi.mocked(fns.leaveMyBalancesFn).mock.calls).toEqual([[{ data: {} }]]);
        expect(vi.mocked(fns.leaveMyLedgerFn).mock.calls).toEqual([[{ data: { query: { cursor: "abc", limit: 25 } } }]]);
    });

    it("reads the HR balance list, one employee, and its ledger", async () => {
        vi.mocked(fns.leaveBalanceListFn).mockResolvedValue(ok({ items: [] }) as never);
        vi.mocked(fns.leaveBalanceDetailFn).mockResolvedValue(ok({ employee_id: ID }) as never);
        vi.mocked(fns.leaveBalanceLedgerFn).mockResolvedValue(ok({ items: [] }) as never);
        await leaveService.listBalances({ page: 2, take: 25, search: "ad", sortBy: "annual_units", sortOrder: "desc" });
        await leaveService.balanceDetail(ID);
        await leaveService.balanceLedger(ID, { page: 1, take: 25 });
        expect(vi.mocked(fns.leaveBalanceListFn).mock.calls).toEqual([
            [{ data: { query: { page: 2, take: 25, search: "ad", sortBy: "annual_units", sortOrder: "desc" } } }],
        ]);
        expect(vi.mocked(fns.leaveBalanceDetailFn).mock.calls).toEqual([[{ data: { params: { employee_id: ID } } }]]);
        expect(vi.mocked(fns.leaveBalanceLedgerFn).mock.calls).toEqual([
            [{ data: { params: { employee_id: ID }, query: { page: 1, take: 25 } } }],
        ]);
    });

    it("posts one adjustment with the body of the form (days, never units)", async () => {
        vi.mocked(fns.leaveAdjustFn).mockResolvedValue(ok({ id: ID }) as never);
        const body = { idempotency_key: KEY, bucket: "ANNUAL", days: -0.5, reason: "Koreksi saldo awal tahun" } as const;
        await leaveService.adjust(ID, body);
        expect(vi.mocked(fns.leaveAdjustFn).mock.calls).toEqual([[{ data: { params: { employee_id: ID }, body } }]]);
    });

    it("searches employees inside the scope", async () => {
        vi.mocked(fns.leaveEmployeeLookupFn).mockResolvedValue(ok({ items: [] }) as never);
        await leaveService.lookupEmployees({ search: "ad", take: 20 });
        expect(vi.mocked(fns.leaveEmployeeLookupFn).mock.calls).toEqual([[{ data: { query: { search: "ad", take: 20 } } }]]);
    });

    it("executes a previewed import with the import_id only, then reads its status and the history", async () => {
        vi.mocked(fns.leaveImportExecuteFn).mockResolvedValue(ok({ import_id: ID }) as never);
        vi.mocked(fns.leaveImportStatusFn).mockResolvedValue(ok({ import_id: ID, state: "queued" }) as never);
        vi.mocked(fns.leaveImportListFn).mockResolvedValue(ok({ items: [] }) as never);
        await leaveService.executeImport(ID);
        await leaveService.importStatus(ID);
        await leaveService.listImports({ page: 1, take: 25 });
        expect(vi.mocked(fns.leaveImportExecuteFn).mock.calls).toEqual([[{ data: { body: { import_id: ID } } }]]);
        expect(vi.mocked(fns.leaveImportStatusFn).mock.calls).toEqual([[{ data: { params: { import_id: ID } } }]]);
        expect(vi.mocked(fns.leaveImportListFn).mock.calls).toEqual([[{ data: { query: { page: 1, take: 25 } } }]]);
    });

    it("lists, reads, creates, and updates leave types", async () => {
        vi.mocked(fns.leaveTypeListFn).mockResolvedValue(ok({ items: [] }) as never);
        vi.mocked(fns.leaveTypeDetailFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.leaveTypeCreateFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.leaveTypeUpdateFn).mockResolvedValue(ok({ id: ID }) as never);
        await leaveService.listTypes({ page: 1, take: 25, active: true });
        await leaveService.typeDetail(ID);
        const created: RequestLeaveTypeCreateDTO = {
            idempotency_key: KEY,
            code: "CT",
            name: "Cuti Tahunan",
            sort_order: 10,
            deducts: "ANNUAL",
            paid: true,
            document_rule: "NEVER",
            count_basis: "WORK_DAYS",
            allows_half_day: true,
            excuses_attendance: true,
        };
        await leaveService.createType(created);
        await leaveService.updateType(ID, { idempotency_key: KEY, name: "Cuti Tahunan" } as never);
        expect(vi.mocked(fns.leaveTypeListFn).mock.calls).toEqual([[{ data: { query: { page: 1, take: 25, active: true } } }]]);
        expect(vi.mocked(fns.leaveTypeDetailFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
        expect(vi.mocked(fns.leaveTypeCreateFn).mock.calls).toEqual([[{ data: { body: created } }]]);
        expect(vi.mocked(fns.leaveTypeUpdateFn).mock.calls).toEqual([
            [{ data: { params: { id: ID }, body: { idempotency_key: KEY, name: "Cuti Tahunan" } } }],
        ]);
    });

    it("deactivates and activates a type with the key body", async () => {
        vi.mocked(fns.leaveTypeDeactivateFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.leaveTypeActivateFn).mockResolvedValue(ok({ id: ID }) as never);
        await leaveService.deactivateType(ID, { idempotency_key: KEY });
        await leaveService.activateType(ID, { idempotency_key: KEY });
        expect(vi.mocked(fns.leaveTypeDeactivateFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { idempotency_key: KEY } } }]]);
        expect(vi.mocked(fns.leaveTypeActivateFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { idempotency_key: KEY } } }]]);
    });

    it("throws ApiClientError with the status for a failed result", async () => {
        vi.mocked(fns.leaveAdjustFn).mockResolvedValue({
            ok: false,
            status: 422,
            message: "Saldo tidak cukup",
            body: { code: "INSUFFICIENT_BALANCE" },
        } as never);
        const error = await leaveService
            .adjust(ID, { idempotency_key: KEY, bucket: "ANNUAL", days: -5, reason: "Koreksi saldo awal tahun" })
            .catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiClientError);
        expect((error as ApiClientError).status).toBe(422);
    });
});
