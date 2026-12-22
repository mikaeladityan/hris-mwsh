import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/settings/approval/approval.functions", () => ({
    approvalListFn: vi.fn(),
    approvalDetailFn: vi.fn(),
    approvalApproveFn: vi.fn(),
    approvalRejectFn: vi.fn(),
}));

import * as fns from "@/features/settings/approval/approval.functions";
import * as approvalService from "@/features/settings/approval/approval.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const fail = (status: number, message: string) => ({ ok: false, status, message }) as never;
afterEach(() => vi.resetAllMocks());

const CHANGE_ID = "11111111-1111-4111-8111-111111111111";
const REQUEST_KEY = "22222222-2222-4222-8222-222222222222";

describe("approvalService", () => {
    it("list sends the status, the assignee filters, page and take", async () => {
        vi.mocked(fns.approvalListFn).mockResolvedValueOnce(ok({ items: [], total: 0, page: 1, take: 50, query: {} }));
        await approvalService.list({ status: "pending", assigned_to_me: true, page: 1, take: 50 });
        expect(vi.mocked(fns.approvalListFn).mock.calls).toEqual([
            [{ data: { query: { status: "pending", assigned_to_me: true, page: 1, take: 50 } } }],
        ]);
    });

    it("detail sends the change id as a path param", async () => {
        vi.mocked(fns.approvalDetailFn).mockResolvedValueOnce(ok({ id: CHANGE_ID }));
        await approvalService.detail(CHANGE_ID);
        expect(vi.mocked(fns.approvalDetailFn).mock.calls).toEqual([[{ data: { params: { changeId: CHANGE_ID } } }]]);
    });

    it("approve sends the password, the note and the idempotency_key", async () => {
        vi.mocked(fns.approvalApproveFn).mockResolvedValueOnce(ok({ id: CHANGE_ID }));
        const body = { password: "secret-pass", note: "OK", idempotency_key: REQUEST_KEY };
        await approvalService.approve(CHANGE_ID, body);
        expect(vi.mocked(fns.approvalApproveFn).mock.calls).toEqual([
            [{ data: { params: { changeId: CHANGE_ID }, body } }],
        ]);
    });

    it("reject sends an optional note and the idempotency_key", async () => {
        vi.mocked(fns.approvalRejectFn).mockResolvedValueOnce(ok({ id: CHANGE_ID }));
        await approvalService.reject(CHANGE_ID, { idempotency_key: REQUEST_KEY });
        expect(vi.mocked(fns.approvalRejectFn).mock.calls).toEqual([
            [{ data: { params: { changeId: CHANGE_ID }, body: { idempotency_key: REQUEST_KEY } } }],
        ]);
    });

    it("approve throws ApiClientError 401 for a wrong password", async () => {
        vi.mocked(fns.approvalApproveFn).mockResolvedValueOnce({ ok: false, status: 401, message: "Password salah", sessionKept: true } as never);
        await expect(approvalService.approve(CHANGE_ID, { password: "x", idempotency_key: REQUEST_KEY })).rejects.toMatchObject({ status: 401 });
    });

    it("reject throws ApiClientError 409 for a second decision", async () => {
        vi.mocked(fns.approvalRejectFn).mockResolvedValueOnce(fail(409, "Sudah diputuskan"));
        await expect(approvalService.reject(CHANGE_ID, { idempotency_key: REQUEST_KEY })).rejects.toMatchObject({ status: 409 });
    });
});
