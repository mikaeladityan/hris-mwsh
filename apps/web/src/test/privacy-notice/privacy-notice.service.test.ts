import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/privacy-notice/privacy-notice.functions", () => ({
    privacyNoticeListFn: vi.fn(),
    privacyNoticeCreateFn: vi.fn(),
    privacyNoticeDetailFn: vi.fn(),
    privacyNoticeUpdateFn: vi.fn(),
    privacyNoticeDeleteFn: vi.fn(),
    privacyNoticeSubmitFn: vi.fn(),
    privacyNoticeApproveFn: vi.fn(),
    privacyNoticeRejectFn: vi.fn(),
    mePrivacyNoticeFn: vi.fn(),
    mePrivacyNoticeAcknowledgeFn: vi.fn(),
}));

import * as fns from "@/features/privacy-notice/privacy-notice.functions";
import * as service from "@/features/privacy-notice/privacy-notice.service";
import { ApiClientError } from "@/lib/api-error";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const fail = (status: number, message: string, code: string) => ({ ok: false, status, message, body: { success: false, code, message } }) as never;
afterEach(() => vi.clearAllMocks());

const ID = "11111111-1111-4111-8111-111111111111";
const COMPANY = "22222222-2222-4222-8222-222222222222";
const KEY = "44444444-4444-4444-8444-444444444444";
const HASH = "a".repeat(64);

describe("privacy notice service (endpoints 1 to 10 of privacy-notice/api.md)", () => {
    it("list sends the filters of endpoint 1 (P-AC1, P-AC11)", async () => {
        vi.mocked(fns.privacyNoticeListFn).mockResolvedValueOnce(ok({ items: [], counts: { waiting_me: 1 }, total: 0, page: 1, take: 20, query: {} }));
        const result = await service.list({ scope: "waiting_me", search: "privasi", status: "IN_REVIEW", company_id: COMPANY, page: 2, take: 20 });
        expect(vi.mocked(fns.privacyNoticeListFn).mock.calls).toEqual([
            [{ data: { query: { scope: "waiting_me", search: "privasi", status: "IN_REVIEW", company_id: COMPANY, page: 2, take: 20 } } }],
        ]);
        expect(result.counts.waiting_me).toBe(1);
    });

    it("create posts the body of endpoint 2 (P-AC1)", async () => {
        vi.mocked(fns.privacyNoticeCreateFn).mockResolvedValueOnce(ok({ id: ID }));
        const body = { title: "Kebijakan Privasi 2027", body: "Isi", company_ids: [COMPANY], employee_type_ids: [], category_ids: [ID] };
        await service.create(body);
        expect(vi.mocked(fns.privacyNoticeCreateFn).mock.calls).toEqual([[{ data: { body } }]]);
    });

    it("detail and update send the id in params (P-AC1, P-AC6)", async () => {
        vi.mocked(fns.privacyNoticeDetailFn).mockResolvedValueOnce(ok({ id: ID }));
        vi.mocked(fns.privacyNoticeUpdateFn).mockResolvedValueOnce(ok({ id: ID }));
        await service.detail(ID);
        await service.update(ID, { title: "Baru" });
        expect(vi.mocked(fns.privacyNoticeDetailFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
        expect(vi.mocked(fns.privacyNoticeUpdateFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { title: "Baru" } } }]]);
    });

    it("remove calls the delete function with the id and returns null for the 204 (P-AC1)", async () => {
        vi.mocked(fns.privacyNoticeDeleteFn).mockResolvedValueOnce(ok(null));
        await expect(service.remove(ID)).resolves.toBeNull();
        expect(vi.mocked(fns.privacyNoticeDeleteFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });

    it("submit posts the idempotency_key and nothing else (P-AC34)", async () => {
        vi.mocked(fns.privacyNoticeSubmitFn).mockResolvedValueOnce(ok({ id: ID }));
        await service.submit(ID, { idempotency_key: KEY });
        expect(vi.mocked(fns.privacyNoticeSubmitFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { idempotency_key: KEY } } }]]);
    });

    it("approve has no body and reject sends the reason (P-AC4, P-AC3)", async () => {
        vi.mocked(fns.privacyNoticeApproveFn).mockResolvedValueOnce(ok({ id: ID }));
        vi.mocked(fns.privacyNoticeRejectFn).mockResolvedValueOnce(ok({ id: ID }));
        await service.approve(ID);
        await service.reject(ID, { reason: "Perlu revisi" });
        expect(vi.mocked(fns.privacyNoticeApproveFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
        expect(vi.mocked(fns.privacyNoticeRejectFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { reason: "Perlu revisi" } } }]]);
    });

    it("mine reads the status of the employee and acknowledge posts only version_id and content_hash (P-AC12, P-AC18)", async () => {
        vi.mocked(fns.mePrivacyNoticeFn).mockResolvedValueOnce(ok({ applicable: true, required: true, compliant: false }));
        vi.mocked(fns.mePrivacyNoticeAcknowledgeFn).mockResolvedValueOnce(ok({ version_id: ID }));
        await service.mine();
        await service.acknowledge({ version_id: ID, content_hash: HASH });
        expect(vi.mocked(fns.mePrivacyNoticeFn).mock.calls).toEqual([[{ data: {} }]]);
        expect(vi.mocked(fns.mePrivacyNoticeAcknowledgeFn).mock.calls).toEqual([[{ data: { body: { version_id: ID, content_hash: HASH } } }]]);
    });

    it("a failed answer throws ApiClientError with its status and code (P-AC21)", async () => {
        vi.mocked(fns.mePrivacyNoticeAcknowledgeFn).mockResolvedValueOnce(fail(409, "Versi sudah berganti", "VERSION_NOT_CURRENT"));
        const error = await service.acknowledge({ version_id: ID, content_hash: HASH }).catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiClientError);
        expect((error as ApiClientError).status).toBe(409);
    });
});
