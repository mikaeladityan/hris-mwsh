import { afterEach, describe, expect, it, vi } from "vitest";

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

import * as fns from "@/features/permohonan/permohonan.functions";
import * as permohonanService from "@/features/permohonan/permohonan.service";
import { ApiClientError } from "@/lib/api-error";
import type { ResponsePermohonanPreviewDTO } from "@/lib/contract-types";

const ID = "11111111-1111-4111-8111-111111111111";
const AID = "33333333-3333-4333-8333-333333333333";
const KEY = "22222222-2222-4222-8222-222222222222";
const ok = <T,>(data: T) => ({ ok: true as const, data });

afterEach(() => vi.resetAllMocks());

describe("permohonan.service own rows (/me/, FQ01, FQ07)", () => {
    it("reads the form options and previews with the body of the form", async () => {
        vi.mocked(fns.permohonanMeFormOptionsFn).mockResolvedValue(ok({ types: [] }) as never);
        const preview: ResponsePermohonanPreviewDTO = { units: 2, available_units: 36, hold_ok: true, attachment_required: false, attachment_allowed: false };
        vi.mocked(fns.permohonanMePreviewFn).mockResolvedValue(ok(preview));
        const body = { kind: "TIME_OFF", leave_type_id: ID, start_date: "2026-12-30" } as never;
        await expect(permohonanService.meFormOptions({})).resolves.toEqual({ types: [] });
        await permohonanService.meFormOptions({ work_date: "2027-01-05" });
        // The service returns the answer of the server: the `units` of ui.md (tofe-r1-s60-F2).
        await expect(permohonanService.mePreview(body)).resolves.toEqual(preview);
        expect(vi.mocked(fns.permohonanMeFormOptionsFn).mock.calls).toEqual([[{ data: { query: {} } }], [{ data: { query: { work_date: "2027-01-05" } } }]]);
        expect(vi.mocked(fns.permohonanMePreviewFn).mock.calls).toEqual([[{ data: { body } }]]);
    });

    it("creates one request as JSON (the file create is a file route)", async () => {
        vi.mocked(fns.permohonanMeCreateFn).mockResolvedValue(ok({ id: ID }) as never);
        const body = { idempotency_key: KEY, kind: "TIME_OFF" } as never;
        await expect(permohonanService.meCreate(body)).resolves.toEqual({ id: ID });
        expect(vi.mocked(fns.permohonanMeCreateFn).mock.calls).toEqual([[{ data: { body } }]]);
    });

    it("lists the own requests by page and reads one by id", async () => {
        vi.mocked(fns.permohonanMeListFn).mockResolvedValue(ok({ items: [] }) as never);
        vi.mocked(fns.permohonanMeGetFn).mockResolvedValue(ok({ id: ID }) as never);
        await permohonanService.meList({ status: "PENDING", page: 2, take: 25 });
        await permohonanService.meDetail(ID);
        expect(vi.mocked(fns.permohonanMeListFn).mock.calls).toEqual([[{ data: { query: { status: "PENDING", page: 2, take: 25 } } }]]);
        expect(vi.mocked(fns.permohonanMeGetFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });

    it("cancels a request and opens a cancellation with the key in the body", async () => {
        vi.mocked(fns.permohonanMeCancelFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.permohonanMeCancellationFn).mockResolvedValue(ok({ id: AID }) as never);
        const claims = { idempotency_key: KEY, days: [{ work_date: "2026-12-30", day_part: "FULL" }] } as never;
        await permohonanService.meCancel(ID, { idempotency_key: KEY });
        await permohonanService.meCancellation(ID, claims);
        expect(vi.mocked(fns.permohonanMeCancelFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { idempotency_key: KEY } } }]]);
        expect(vi.mocked(fns.permohonanMeCancellationFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: claims } }]]);
    });

    it("reads the short attachment URL of an own request", async () => {
        vi.mocked(fns.permohonanMeAttachmentUrlFn).mockResolvedValue(ok({ url: "https://s3/x" }) as never);
        await permohonanService.meAttachmentUrl(ID, AID);
        expect(vi.mocked(fns.permohonanMeAttachmentUrlFn).mock.calls).toEqual([[{ data: { params: { id: ID, aid: AID } } }]]);
    });
});

describe("permohonan.service approval queue", () => {
    it("reads the queue with a page inside the window", async () => {
        vi.mocked(fns.permohonanInboxListFn).mockResolvedValue(ok({ items: [], partial: false }) as never);
        await permohonanService.inbox({ tab: "waiting", page: 2, take: 25 });
        expect(vi.mocked(fns.permohonanInboxListFn).mock.calls).toEqual([[{ data: { query: { tab: "waiting", page: 2, take: 25 } } }]]);
    });

    it("reads the queue past the window with the cursor and no page", async () => {
        vi.mocked(fns.permohonanInboxListFn).mockResolvedValue(ok({ items: [], partial: false }) as never);
        await permohonanService.inbox({ tab: "waiting", cursor: "cur-1", take: 25 });
        expect(vi.mocked(fns.permohonanInboxListFn).mock.calls).toEqual([[{ data: { query: { tab: "waiting", cursor: "cur-1", take: 25 } } }]]);
    });

    it("returns a partial answer with null counts as a value, never as an error", async () => {
        const partial = {
            items: [],
            tab: "waiting",
            page: 1,
            take: 25,
            total: null,
            waiting_count: null,
            team_count: null,
            partial: true,
            failed_sources: ["overtime"],
            next_cursor: null,
            query: {},
        };
        vi.mocked(fns.permohonanInboxListFn).mockResolvedValue(ok(partial) as never);
        const response = await permohonanService.inbox({});
        expect(response.partial).toBe(true);
        expect(response.waiting_count).toBeNull();
        expect(response.team_count).toBeNull();
        expect(response.failed_sources).toEqual(["overtime"]);
    });

    it("reads and decides an overtime order item", async () => {
        vi.mocked(fns.permohonanInboxOvertimeOrderGetFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.permohonanInboxOvertimeOrderDecideFn).mockResolvedValue(ok({ id: ID }) as never);
        const body = { idempotency_key: KEY, decision: "APPROVE", step_order: 1 } as const;
        await permohonanService.overtimeOrderDetail(ID);
        await permohonanService.decideOvertimeOrder(ID, body);
        expect(vi.mocked(fns.permohonanInboxOvertimeOrderGetFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
        expect(vi.mocked(fns.permohonanInboxOvertimeOrderDecideFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body } }]]);
    });

    it("decides a request step with step_order as a precondition", async () => {
        vi.mocked(fns.permohonanDecideFn).mockResolvedValue(ok({ id: ID }) as never);
        const body = { idempotency_key: KEY, decision: "REJECT", step_order: 2, note: "Tidak sesuai" } as const;
        await permohonanService.decide(ID, body);
        expect(vi.mocked(fns.permohonanDecideFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body } }]]);
    });
});

describe("permohonan.service HR rows", () => {
    it("lists, reads, and reads the attachment URL inside the read scope", async () => {
        vi.mocked(fns.permohonanListFn).mockResolvedValue(ok({ items: [] }) as never);
        vi.mocked(fns.permohonanGetFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.permohonanAttachmentUrlFn).mockResolvedValue(ok({ url: "https://s3/x" }) as never);
        await permohonanService.listRequests({ kind: "TIME_OFF", from: "2026-12-01", to: "2026-12-31", sortBy: "start_date", sortOrder: "asc" });
        await permohonanService.detail(ID);
        await permohonanService.attachmentUrl(ID, AID);
        expect(vi.mocked(fns.permohonanListFn).mock.calls).toEqual([
            [{ data: { query: { kind: "TIME_OFF", from: "2026-12-01", to: "2026-12-31", sortBy: "start_date", sortOrder: "asc" } } }],
        ]);
        expect(vi.mocked(fns.permohonanGetFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
        expect(vi.mocked(fns.permohonanAttachmentUrlFn).mock.calls).toEqual([[{ data: { params: { id: ID, aid: AID } } }]]);
    });

    it("reads the form options of one employee and searches employees", async () => {
        vi.mocked(fns.permohonanFormOptionsFn).mockResolvedValue(ok({ types: [] }) as never);
        vi.mocked(fns.permohonanLookupEmployeesFn).mockResolvedValue(ok({ items: [] }) as never);
        await permohonanService.formOptions({ employee_id: ID });
        await permohonanService.lookupEmployees({ search: "ad" });
        expect(vi.mocked(fns.permohonanFormOptionsFn).mock.calls).toEqual([[{ data: { query: { employee_id: ID } } }]]);
        expect(vi.mocked(fns.permohonanLookupEmployeesFn).mock.calls).toEqual([[{ data: { query: { search: "ad" } } }]]);
    });

    it("previews and creates on behalf of an employee", async () => {
        vi.mocked(fns.permohonanPreviewFn).mockResolvedValue(ok({ days: 1 }) as never);
        vi.mocked(fns.permohonanCreateFn).mockResolvedValue(ok({ id: ID }) as never);
        const preview = { employee_id: ID, kind: "TIME_OFF" } as never;
        const create = { employee_id: ID, idempotency_key: KEY, on_behalf_reason: "KARYAWAN_TIDAK_DAPAT_AKSES" } as never;
        await permohonanService.previewOnBehalf(preview);
        await permohonanService.createOnBehalf(create);
        expect(vi.mocked(fns.permohonanPreviewFn).mock.calls).toEqual([[{ data: { body: preview } }]]);
        expect(vi.mocked(fns.permohonanCreateFn).mock.calls).toEqual([[{ data: { body: create } }]]);
    });
});

describe("permohonan.service failures (FD03)", () => {
    it("throws ApiClientError with the status and the code of a failed result", async () => {
        vi.mocked(fns.permohonanDecideFn).mockResolvedValue({
            ok: false,
            status: 409,
            message: "Langkah sudah berubah",
            body: { success: false, code: "STALE_STEP", message: "Langkah sudah berubah" },
        } as never);
        const error = await permohonanService
            .decide(ID, { idempotency_key: KEY, decision: "APPROVE", step_order: 1 })
            .catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiClientError);
        expect((error as ApiClientError).status).toBe(409);
        expect((error as ApiClientError).body).toMatchObject({ code: "STALE_STEP" });
    });

    it("throws a 403 of the team tab for a caller without permohonan:approve", async () => {
        vi.mocked(fns.permohonanInboxListFn).mockResolvedValue({ ok: false, status: 403, message: "Forbidden" } as never);
        await expect(permohonanService.inbox({ tab: "team" })).rejects.toMatchObject({ status: 403 });
    });
});
