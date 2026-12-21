import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/api", () => ({ apiFetch: vi.fn() }));

import { apiFetch } from "@/lib/api";
import * as actAsService from "@/features/me/act-as/act-as.service";

const apiFetchMock = vi.mocked(apiFetch);
afterEach(() => vi.clearAllMocks());

const TARGET = { id: "7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11", email: "sari@example.test", name: "Sari" };
const STARTED_AT = "2026-11-17T09:00:00.000Z";
const EXPIRES_AT = "2026-11-17T10:00:00.000Z";

describe("act-as service transport", () => {
    it("uses the expected paths, methods, and bodies", async () => {
        apiFetchMock
            .mockResolvedValueOnce({ can_start: true, session: null })
            .mockResolvedValueOnce({ items: [], total: 0, page: 1, take: 20, query: {} })
            .mockResolvedValueOnce({
                tokens: { accessToken: "act-token", accessTokenExpiresIn: 3600 },
                started_at: STARTED_AT,
                expires_at: EXPIRES_AT,
                target: TARGET,
            })
            .mockResolvedValueOnce({
                tokens: { accessToken: "act-token-2", accessTokenExpiresIn: 1800 },
                started_at: STARTED_AT,
                expires_at: EXPIRES_AT,
                target: TARGET,
            })
            .mockResolvedValueOnce({ ended: true });

        await actAsService.status();
        await actAsService.listTargets({ search: "sari", page: 2, take: 20 });
        await actAsService.startSession({ target_account_id: TARGET.id });
        await actAsService.resumeSession();
        await actAsService.endSession();

        expect(apiFetchMock.mock.calls).toEqual([
            ["/me/act-as"],
            ["/me/act-as/targets", { searchParams: { search: "sari", page: 2, take: 20 } }],
            ["/me/act-as/session", { method: "POST", json: { target_account_id: TARGET.id } }],
            ["/me/act-as/session/resume", { method: "POST" }],
            ["/me/act-as/session", { method: "DELETE" }],
        ]);
    });

    it("returns the session dates as Date objects", async () => {
        apiFetchMock.mockResolvedValueOnce({
            can_start: true,
            session: { target: TARGET, started_at: STARTED_AT, expires_at: EXPIRES_AT },
        });

        const result = await actAsService.status();

        expect(result.session?.expires_at).toEqual(new Date(EXPIRES_AT));
    });

    it("rejects a session response without tokens", async () => {
        apiFetchMock.mockResolvedValueOnce({ started_at: STARTED_AT, expires_at: EXPIRES_AT, target: TARGET });

        await expect(actAsService.startSession({ target_account_id: TARGET.id })).rejects.toThrow();
    });
});
