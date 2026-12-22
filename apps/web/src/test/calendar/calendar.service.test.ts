import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/calendar/calendar.functions", () => ({
    calendarListFn: vi.fn(),
    calendarCreateFn: vi.fn(),
    calendarDetailFn: vi.fn(),
    calendarUpdateFn: vi.fn(),
    calendarEntriesFn: vi.fn(),
    calendarAssignmentsFn: vi.fn(),
    calendarLinkLocationFn: vi.fn(),
    calendarChangeListFn: vi.fn(),
    calendarChangeSubmitFn: vi.fn(),
    calendarChangeDetailFn: vi.fn(),
    calendarChangeApproveFn: vi.fn(),
    calendarChangeRejectFn: vi.fn(),
    calendarChangeCancelFn: vi.fn(),
    calendarSourceStatusFn: vi.fn(),
    calendarSourceRunListFn: vi.fn(),
    calendarSourceRunStartFn: vi.fn(),
    calendarSourceDayListFn: vi.fn(),
}));

import * as fns from "@/features/calendar/calendar.functions";
import * as calendarService from "@/features/calendar/calendar.service";
import { ApiClientError } from "@/lib/api-error";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const fail = (status: number, message: string, code: string) => ({ ok: false, status, message, body: { success: false, code, message } }) as never;
afterEach(() => vi.clearAllMocks());

const ID = "11111111-1111-4111-8111-111111111111";
const COMPANY = "22222222-2222-4222-8222-222222222222";
const LOCATION = "33333333-3333-4333-8333-333333333333";
const KEY = "44444444-4444-4444-8444-444444444444";

describe("calendarService (endpoints 1 to 18 of calendar/api.md; the CSV upload is endpoint 18 and has no server function here)", () => {
    it("list sends only the filters of endpoint 1 (C-AC1)", async () => {
        vi.mocked(fns.calendarListFn).mockResolvedValueOnce(ok({ items: [], total: 0, page: 1, take: 20, query: {} }));
        await calendarService.list({ page: 2, take: 20, search: "pusat", company_id: COMPANY, active: true });
        expect(vi.mocked(fns.calendarListFn).mock.calls).toEqual([[
            { data: { query: { page: 2, take: 20, search: "pusat", company_id: COMPANY, active: true } } },
        ]]);
    });

    it("create posts the body and a NAME_TAKEN answer throws ApiClientError (C-AC1)", async () => {
        vi.mocked(fns.calendarCreateFn).mockResolvedValueOnce(fail(409, "Nama kalender sudah dipakai", "NAME_TAKEN"));
        const error = await calendarService
            .create({ company_id: COMPANY, name: "Kalender Pusat", is_default: true })
            .catch((caught: unknown) => caught);
        expect(error).toBeInstanceOf(ApiClientError);
        expect((error as ApiClientError).status).toBe(409);
        expect(vi.mocked(fns.calendarCreateFn).mock.calls).toEqual([[
            { data: { body: { company_id: COMPANY, name: "Kalender Pusat", is_default: true } } },
        ]]);
    });

    it("update patches by id and a DEFAULT_EXISTS answer throws ApiClientError (C-AC2)", async () => {
        vi.mocked(fns.calendarUpdateFn).mockResolvedValueOnce(fail(409, "Perusahaan sudah punya kalender utama", "DEFAULT_EXISTS"));
        await expect(calendarService.update(ID, { active: false })).rejects.toBeInstanceOf(ApiClientError);
        expect(vi.mocked(fns.calendarUpdateFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { active: false } } }]]);
    });

    it("detail reads one calendar with its approval flow (C-AC8)", async () => {
        const calendar = { id: ID, approval_flow: { workflow_version_id: null, steps: [], warnings: [] } };
        vi.mocked(fns.calendarDetailFn).mockResolvedValueOnce(ok(calendar));
        const result = await calendarService.detail(ID);
        expect(vi.mocked(fns.calendarDetailFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
        expect(result).toEqual(calendar);
    });

    it("entries sends the range and include_cancelled (C-AC16)", async () => {
        vi.mocked(fns.calendarEntriesFn).mockResolvedValueOnce(ok({ items: [] }));
        await calendarService.entries(ID, { from: "2027-01-01", to: "2027-12-31", include_cancelled: true });
        expect(vi.mocked(fns.calendarEntriesFn).mock.calls).toEqual([[
            { data: { params: { id: ID }, query: { from: "2027-01-01", to: "2027-12-31", include_cancelled: true } } },
        ]]);
    });

    it("assignments reads the locations of a calendar (C-AC19)", async () => {
        vi.mocked(fns.calendarAssignmentsFn).mockResolvedValueOnce(ok({ items: [] }));
        await calendarService.assignments(ID);
        expect(vi.mocked(fns.calendarAssignmentsFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });

    it("linkLocation posts the assignment and an ASSIGNMENT_OVERLAP answer throws (C-AC19)", async () => {
        vi.mocked(fns.calendarLinkLocationFn).mockResolvedValueOnce(fail(409, "Lokasi sudah punya kalender di periode ini", "ASSIGNMENT_OVERLAP"));
        await expect(
            calendarService.linkLocation({ calendar_id: ID, location_id: LOCATION, start_date: "2027-02-01" }),
        ).rejects.toBeInstanceOf(ApiClientError);
        expect(vi.mocked(fns.calendarLinkLocationFn).mock.calls).toEqual([[
            { data: { body: { calendar_id: ID, location_id: LOCATION, start_date: "2027-02-01" } } },
        ]]);
    });

    it("changes sends scope, page, and take (C-AC28, C-AC37)", async () => {
        vi.mocked(fns.calendarChangeListFn).mockResolvedValueOnce(
            ok({ items: [], total: 0, page: 1, take: 25, counts: { waiting_me: 2, mine: 0, decided: 0 }, query: {} }),
        );
        const result = await calendarService.changes({ scope: "waiting_me", page: 1, take: 25 });
        expect(vi.mocked(fns.calendarChangeListFn).mock.calls).toEqual([[{ data: { query: { scope: "waiting_me", page: 1, take: 25 } } }]]);
        expect(result.counts.waiting_me).toBe(2);
    });

    it("submitChange posts the body with its idempotency_key (C-AC30)", async () => {
        vi.mocked(fns.calendarChangeSubmitFn).mockResolvedValueOnce(ok({ id: ID }));
        const body = {
            calendar_id: ID, reason: "Libur Natal", idempotency_key: KEY,
            items: [{ action: "ADD" as const, entry_date: "2027-12-25", effect: "OFF" as const, day_type_id: ID, name: "Natal" }],
        };
        await calendarService.submitChange(body);
        expect(vi.mocked(fns.calendarChangeSubmitFn).mock.calls).toEqual([[{ data: { body } }]]);
    });

    it("changeDetail reads one request (C-AC37)", async () => {
        vi.mocked(fns.calendarChangeDetailFn).mockResolvedValueOnce(ok({ id: ID }));
        await calendarService.changeDetail(ID);
        expect(vi.mocked(fns.calendarChangeDetailFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });

    it("approve posts without a body and a CHANGE_EXPIRED answer throws ApiClientError (C-AC14)", async () => {
        vi.mocked(fns.calendarChangeApproveFn).mockResolvedValueOnce(fail(409, "Permintaan sudah kedaluwarsa", "CHANGE_EXPIRED"));
        const error = await calendarService.approve(ID).catch((caught: unknown) => caught);
        expect(error).toBeInstanceOf(ApiClientError);
        expect((error as ApiClientError).status).toBe(409);
        expect(vi.mocked(fns.calendarChangeApproveFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });

    it("reject posts the reason (C-AC12)", async () => {
        vi.mocked(fns.calendarChangeRejectFn).mockResolvedValueOnce(ok({ id: ID }));
        await calendarService.reject(ID, { reason: "Tanggal salah" });
        expect(vi.mocked(fns.calendarChangeRejectFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { reason: "Tanggal salah" } } }]]);
    });

    it("cancel posts without a body and NOT_CANCELLABLE throws for a SYNC request (C-AC60)", async () => {
        vi.mocked(fns.calendarChangeCancelFn).mockResolvedValueOnce(fail(409, "Permintaan sistem tidak bisa dibatalkan", "NOT_CANCELLABLE"));
        await expect(calendarService.cancel(ID)).rejects.toBeInstanceOf(ApiClientError);
        expect(vi.mocked(fns.calendarChangeCancelFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });

    it("sourceStatus and sourceRuns read without arguments (C-AC45, C-AC52)", async () => {
        vi.mocked(fns.calendarSourceStatusFn).mockResolvedValueOnce(ok({ enabled: false }));
        vi.mocked(fns.calendarSourceRunListFn).mockResolvedValueOnce(ok({ items: [] }));
        await calendarService.sourceStatus();
        await calendarService.sourceRuns();
        expect(vi.mocked(fns.calendarSourceStatusFn).mock.calls).toEqual([[{ data: {} }]]);
        expect(vi.mocked(fns.calendarSourceRunListFn).mock.calls).toEqual([[{ data: {} }]]);
    });

    it("startSourceRun posts without a body and SYNC_RUNNING throws (C-AC51)", async () => {
        vi.mocked(fns.calendarSourceRunStartFn).mockResolvedValueOnce(fail(409, "Sinkronisasi sedang berjalan", "SYNC_RUNNING"));
        await expect(calendarService.startSourceRun()).rejects.toBeInstanceOf(ApiClientError);
        expect(vi.mocked(fns.calendarSourceRunStartFn).mock.calls).toEqual([[{ data: {} }]]);
    });

    it("sourceDays sends the year (C-AC34)", async () => {
        vi.mocked(fns.calendarSourceDayListFn).mockResolvedValueOnce(ok({ items: [] }));
        await calendarService.sourceDays(2027);
        expect(vi.mocked(fns.calendarSourceDayListFn).mock.calls).toEqual([[{ data: { query: { year: 2027 } } }]]);
    });
});
