import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/me/act-as/act-as.functions", () => ({
    actAsStatusFn: vi.fn(),
    actAsTargetsFn: vi.fn(),
    actAsStartFn: vi.fn(),
    actAsResumeFn: vi.fn(),
    actAsEndFn: vi.fn(),
}));

import * as fns from "@/features/me/act-as/act-as.functions";
import * as actAsService from "@/features/me/act-as/act-as.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.clearAllMocks());

const TARGET = { id: "7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11", email: "sari@example.test", name: "Sari" };
const STARTED_AT = "2026-11-17T09:00:00.000Z";
const EXPIRES_AT = "2026-11-17T10:00:00.000Z";
const OPENED = { started_at: STARTED_AT, expires_at: EXPIRES_AT, target: TARGET };

describe("act-as service transport", () => {
    it("calls each server function with the exact arguments", async () => {
        vi.mocked(fns.actAsStatusFn).mockResolvedValueOnce(ok({ can_start: true, session: null }));
        vi.mocked(fns.actAsTargetsFn).mockResolvedValueOnce(ok({ items: [], total: 0, page: 1, take: 20, query: {} }));
        vi.mocked(fns.actAsStartFn).mockResolvedValueOnce(ok(OPENED));
        vi.mocked(fns.actAsResumeFn).mockResolvedValueOnce(ok(OPENED));
        vi.mocked(fns.actAsEndFn).mockResolvedValueOnce(ok({ ended: true }));

        await actAsService.status();
        await actAsService.listTargets({ search: "sari", page: 2, take: 20 });
        await actAsService.startSession({ target_account_id: TARGET.id });
        await actAsService.resumeSession();
        await actAsService.endSession();

        expect(vi.mocked(fns.actAsStatusFn).mock.calls).toEqual([[{ data: {} }]]);
        expect(vi.mocked(fns.actAsTargetsFn).mock.calls).toEqual([[{ data: { query: { search: "sari", page: 2, take: 20 } } }]]);
        expect(vi.mocked(fns.actAsStartFn).mock.calls).toEqual([[{ data: { targetAccountId: TARGET.id } }]]);
        expect(vi.mocked(fns.actAsResumeFn).mock.calls).toEqual([[]]);
        expect(vi.mocked(fns.actAsEndFn).mock.calls).toEqual([[]]);
    });

    it("returns the session dates as Date objects", async () => {
        vi.mocked(fns.actAsStatusFn).mockResolvedValueOnce(
            ok({ can_start: true, session: { target: TARGET, started_at: STARTED_AT, expires_at: EXPIRES_AT } }),
        );
        const result = await actAsService.status();
        expect(result.session?.expires_at).toEqual(new Date(EXPIRES_AT));
    });

    it("returns the opened session without any token field (AC3)", async () => {
        vi.mocked(fns.actAsStartFn).mockResolvedValueOnce(ok({ ...OPENED, tokens: { accessToken: "leaked" } }));
        const result = await actAsService.startSession({ target_account_id: TARGET.id });
        expect(result.expires_at).toEqual(new Date(EXPIRES_AT));
        expect(JSON.stringify(result)).not.toContain("leaked");
        expect(result).not.toHaveProperty("tokens");
    });

    it("rejects an opened session without a target", async () => {
        vi.mocked(fns.actAsStartFn).mockResolvedValueOnce(ok({ started_at: STARTED_AT, expires_at: EXPIRES_AT }));
        await expect(actAsService.startSession({ target_account_id: TARGET.id })).rejects.toThrow();
    });
});
