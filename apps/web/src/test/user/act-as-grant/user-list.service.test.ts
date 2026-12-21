import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/user/user.functions", () => ({ userListFn: vi.fn() }));

import * as fns from "@/features/user/user.functions";
import * as userService from "@/features/user/user.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.clearAllMocks());

describe("user list service (act-as flags)", () => {
    it("keeps can_act_as and has_act_as_grant on each row", async () => {
        vi.mocked(fns.userListFn).mockResolvedValueOnce(
            ok({ items: [userRow({ can_act_as: true, has_act_as_grant: false })], total: 1, page: 1, take: 20, query: {} }),
        );

        const result = await userService.list({ page: 1, take: 20 });

        expect(result.items[0]?.can_act_as).toBe(true);
        expect(result.items[0]?.has_act_as_grant).toBe(false);
    });

    it("sends the filter state as the generated query", async () => {
        vi.mocked(fns.userListFn).mockResolvedValueOnce(ok({ items: [], total: 0, page: 2, take: 20, query: {} }));

        await userService.list({ search: "sari", status: "ACTIVE", page: 2, take: 20 });

        expect(vi.mocked(fns.userListFn).mock.calls).toEqual([
            [{ data: { query: { search: "sari", role_id: undefined, status: "ACTIVE", page: 2, take: 20 } } }],
        ]);
    });
});

function userRow(flags: Record<string, unknown>): Record<string, unknown> {
    return {
        id: "7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11",
        email: "sari@example.test",
        status: "ACTIVE",
        is_restricted: false,
        role: { id: "1c1f6d6a-9d62-4d09-8f43-2a8f5f0f3d22", slug: "staff", name: "Staff", is_system: false },
        profile: { first_name: "Sari", last_name: "Dewi", photo: null, phone: null, whatsapp: null },
        created_at: "2026-11-17T09:00:00.000Z",
        updated_at: "2026-11-17T09:00:00.000Z",
        ...flags,
    };
}
