import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/schedule/schedule.functions", () => ({
    schedulePatternListFn: vi.fn(),
    schedulePatternCreateFn: vi.fn(),
    schedulePatternDetailFn: vi.fn(),
    schedulePatternUpdateFn: vi.fn(),
    scheduleVersionCreateFn: vi.fn(),
    scheduleVersionUpdateFn: vi.fn(),
    scheduleVersionCancelFn: vi.fn(),
    scheduleAssignmentListFn: vi.fn(),
    scheduleAssignmentCreateFn: vi.fn(),
    scheduleAssignmentEndFn: vi.fn(),
    scheduleAssignmentCancelFn: vi.fn(),
    scheduleEmployeeLookupFn: vi.fn(),
    scheduleRosterListFn: vi.fn(),
    scheduleRosterCreateFn: vi.fn(),
    scheduleBulkFillFn: vi.fn(),
    scheduleRosterDetailFn: vi.fn(),
    scheduleEntriesSaveFn: vi.fn(),
    scheduleCopyPreviousFn: vi.fn(),
    scheduleRosterCandidatesFn: vi.fn(),
    scheduleRosterSubmitFn: vi.fn(),
    scheduleRosterReturnFn: vi.fn(),
    scheduleRosterApproveFn: vi.fn(),
    scheduleRosterLockFn: vi.fn(),
    scheduleRosterRevisionFn: vi.fn(),
    scheduleRosterCorrectionFn: vi.fn(),
    scheduleMineFn: vi.fn(),
}));

import { ApiClientError } from "@/lib/api-error";
import * as fns from "@/features/schedule/schedule.functions";
import * as scheduleService from "@/features/schedule/schedule.service";

const ID = "11111111-1111-4111-8111-111111111111";
const VERSION_ID = "22222222-2222-4222-8222-222222222222";
const ok = <T,>(data: T) => ({ ok: true as const, data });

afterEach(() => vi.resetAllMocks());

describe("schedule.service forwards each call to its server function (FQ01, FQ07)", () => {
    it("lists patterns with the query and returns the data", async () => {
        vi.mocked(fns.schedulePatternListFn).mockResolvedValue(ok({ items: [], total: 0 }) as never);
        await expect(scheduleService.listPatterns({ page: 2, take: 25 })).resolves.toEqual({ items: [], total: 0 });
        expect(vi.mocked(fns.schedulePatternListFn).mock.calls).toEqual([[{ data: { query: { page: 2, take: 25 } } }]]);
    });

    it("reads and updates one pattern by id", async () => {
        vi.mocked(fns.schedulePatternDetailFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.schedulePatternUpdateFn).mockResolvedValue(ok({ id: ID }) as never);
        await scheduleService.patternDetail(ID);
        await scheduleService.updatePattern(ID, { name: "Toko" } as never);
        expect(vi.mocked(fns.schedulePatternDetailFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
        expect(vi.mocked(fns.schedulePatternUpdateFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { name: "Toko" } } }]]);
    });

    it("creates a pattern and a version", async () => {
        vi.mocked(fns.schedulePatternCreateFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.scheduleVersionCreateFn).mockResolvedValue(ok({ id: ID }) as never);
        await scheduleService.createPattern({ name: "A" } as never);
        await scheduleService.createVersion(ID, { valid_from: "2026-01-01" } as never);
        expect(vi.mocked(fns.schedulePatternCreateFn).mock.calls).toEqual([[{ data: { body: { name: "A" } } }]]);
        expect(vi.mocked(fns.scheduleVersionCreateFn).mock.calls).toEqual([
            [{ data: { params: { id: ID }, body: { valid_from: "2026-01-01" } } }],
        ]);
    });

    it("updates and cancels a version with both path params", async () => {
        vi.mocked(fns.scheduleVersionUpdateFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.scheduleVersionCancelFn).mockResolvedValue(ok({ id: ID }) as never);
        await scheduleService.updateVersion(ID, VERSION_ID, { row_version: 1 } as never);
        await scheduleService.cancelVersion(ID, VERSION_ID, { idempotency_key: "k" } as never);
        expect(vi.mocked(fns.scheduleVersionUpdateFn).mock.calls).toEqual([
            [{ data: { params: { id: ID, version_id: VERSION_ID }, body: { row_version: 1 } } }],
        ]);
        expect(vi.mocked(fns.scheduleVersionCancelFn).mock.calls).toEqual([
            [{ data: { params: { id: ID, version_id: VERSION_ID }, body: { idempotency_key: "k" } } }],
        ]);
    });

    it("lists, creates, ends, and cancels assignments, and looks up employees", async () => {
        vi.mocked(fns.scheduleAssignmentListFn).mockResolvedValue(ok({ items: [] }) as never);
        vi.mocked(fns.scheduleAssignmentCreateFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.scheduleAssignmentEndFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.scheduleAssignmentCancelFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.scheduleEmployeeLookupFn).mockResolvedValue(ok({ items: [] }) as never);
        await scheduleService.listAssignments({ page: 1 });
        await scheduleService.createAssignment({ pattern_id: ID } as never);
        await scheduleService.endAssignment(ID, { end_date: "2026-02-01" } as never);
        await scheduleService.cancelAssignment(ID, { idempotency_key: "k" } as never);
        await scheduleService.lookupEmployees({ search: "bu" } as never);
        expect(vi.mocked(fns.scheduleAssignmentListFn).mock.calls).toEqual([[{ data: { query: { page: 1 } } }]]);
        expect(vi.mocked(fns.scheduleAssignmentCreateFn).mock.calls).toEqual([[{ data: { body: { pattern_id: ID } } }]]);
        expect(vi.mocked(fns.scheduleAssignmentEndFn).mock.calls).toEqual([
            [{ data: { params: { id: ID }, body: { end_date: "2026-02-01" } } }],
        ]);
        expect(vi.mocked(fns.scheduleAssignmentCancelFn).mock.calls).toEqual([
            [{ data: { params: { id: ID }, body: { idempotency_key: "k" } } }],
        ]);
        expect(vi.mocked(fns.scheduleEmployeeLookupFn).mock.calls).toEqual([[{ data: { query: { search: "bu" } } }]]);
    });

    it("lists and creates rosters, reads one with its revision, and reads its candidates", async () => {
        vi.mocked(fns.scheduleRosterListFn).mockResolvedValue(ok({ items: [] }) as never);
        vi.mocked(fns.scheduleRosterCreateFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.scheduleRosterDetailFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.scheduleRosterCandidatesFn).mockResolvedValue(ok({ items: [] }) as never);
        await scheduleService.listRosters({ page: 1 });
        await scheduleService.createRoster({ location_id: ID } as never);
        await scheduleService.rosterDetail(ID, { revision: 2 } as never);
        await scheduleService.rosterCandidates(ID);
        expect(vi.mocked(fns.scheduleRosterListFn).mock.calls).toEqual([[{ data: { query: { page: 1 } } }]]);
        expect(vi.mocked(fns.scheduleRosterCreateFn).mock.calls).toEqual([[{ data: { body: { location_id: ID } } }]]);
        expect(vi.mocked(fns.scheduleRosterDetailFn).mock.calls).toEqual([[{ data: { params: { id: ID }, query: { revision: 2 } } }]]);
        expect(vi.mocked(fns.scheduleRosterCandidatesFn).mock.calls).toEqual([[{ data: { params: { id: ID }, query: {} } }]]);
    });

    it("saves entries, copies the previous period, and bulk-fills", async () => {
        vi.mocked(fns.scheduleEntriesSaveFn).mockResolvedValue(ok({ row_version: 2 }) as never);
        vi.mocked(fns.scheduleCopyPreviousFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.scheduleBulkFillFn).mockResolvedValue(ok({ filled: 3 }) as never);
        await scheduleService.saveEntries(ID, { row_version: 1, entries: [] } as never);
        await scheduleService.copyPrevious(ID, { idempotency_key: "k" } as never);
        await scheduleService.bulkFill({ dry_run: true } as never);
        expect(vi.mocked(fns.scheduleEntriesSaveFn).mock.calls).toEqual([
            [{ data: { params: { id: ID }, body: { row_version: 1, entries: [] } } }],
        ]);
        expect(vi.mocked(fns.scheduleCopyPreviousFn).mock.calls).toEqual([
            [{ data: { params: { id: ID }, body: { idempotency_key: "k" } } }],
        ]);
        expect(vi.mocked(fns.scheduleBulkFillFn).mock.calls).toEqual([[{ data: { body: { dry_run: true } } }]]);
    });

    it("moves a roster through its states; approve and lock send no body", async () => {
        for (const fn of [
            fns.scheduleRosterSubmitFn,
            fns.scheduleRosterReturnFn,
            fns.scheduleRosterApproveFn,
            fns.scheduleRosterLockFn,
            fns.scheduleRosterRevisionFn,
            fns.scheduleRosterCorrectionFn,
        ]) {
            vi.mocked(fn).mockResolvedValue(ok({ status: "SUBMITTED" }) as never);
        }
        await scheduleService.submitRoster(ID, { row_version: 1, warn_reasons: [] });
        await scheduleService.returnRoster(ID, { idempotency_key: "r" } as never);
        await scheduleService.approveRoster(ID);
        await scheduleService.lockRoster(ID);
        await scheduleService.createRevision(ID, { idempotency_key: "v" } as never);
        await scheduleService.correctEntry(ID, { idempotency_key: "c" } as never);
        expect(vi.mocked(fns.scheduleRosterSubmitFn).mock.calls).toEqual([
            [{ data: { params: { id: ID }, body: { row_version: 1, warn_reasons: [] } } }],
        ]);
        expect(vi.mocked(fns.scheduleRosterReturnFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { idempotency_key: "r" } } }]]);
        expect(vi.mocked(fns.scheduleRosterApproveFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
        expect(vi.mocked(fns.scheduleRosterLockFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
        expect(vi.mocked(fns.scheduleRosterRevisionFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { idempotency_key: "v" } } }]]);
        expect(vi.mocked(fns.scheduleRosterCorrectionFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { idempotency_key: "c" } } }]]);
    });

    it("reads Jadwal Saya with its optional start date (AC58)", async () => {
        vi.mocked(fns.scheduleMineFn).mockResolvedValue(ok({ from: "2026-01-01", days: [] }) as never);
        await expect(scheduleService.mySchedule({ from: "2026-01-01" })).resolves.toEqual({ from: "2026-01-01", days: [] });
        await scheduleService.mySchedule();
        expect(vi.mocked(fns.scheduleMineFn).mock.calls).toEqual([[{ data: { query: { from: "2026-01-01" } } }], [{ data: { query: {} } }]]);
    });

    it("throws ApiClientError with the status of a failed result", async () => {
        vi.mocked(fns.scheduleRosterLockFn).mockResolvedValue({ ok: false, status: 409, message: "Roster berubah", body: undefined } as never);
        const error = await scheduleService.lockRoster(ID).catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiClientError);
        expect(error).toMatchObject({ status: 409, message: "Roster berubah" });
    });
});
