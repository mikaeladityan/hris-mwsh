import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/user/user.functions", () => ({
    userListFn: vi.fn(),
    userDetailFn: vi.fn(),
    userCreateFn: vi.fn(),
    userUpdateProfileFn: vi.fn(),
    userChangeRoleFn: vi.fn(),
    userChangeStatusFn: vi.fn(),
    userResetPasswordFn: vi.fn(),
    userHardDeleteFn: vi.fn(),
    userRoleOptionsFn: vi.fn(),
    userSetUsernameFn: vi.fn(),
}));

import * as fns from "@/features/user/user.functions";
import * as userService from "@/features/user/user.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const VALID_USER = {
    id: "00000000-0000-4000-8000-000000000001",
    email: "a@b.com",
    status: "ACTIVE",
    is_restricted: false,
    role: { id: "00000000-0000-4000-8000-000000000002", name: "Produksi · Staff", slug: "produksi-staff", is_system: false },
    profile: { first_name: "A", last_name: null, photo: null, phone: null, whatsapp: null },
    created_at: "2026-01-01T00:00:00.000Z",
    updated_at: "2026-01-01T00:00:00.000Z",
};

afterEach(() => vi.clearAllMocks());

describe("userService.list", () => {
    it("calls userListFn with the normalised query", async () => {
        vi.mocked(fns.userListFn).mockResolvedValueOnce(ok({ items: [], total: 0, page: 1, take: 20 }));
        await userService.list({ page: 1, take: 20, status: "ACTIVE" });
        expect(fns.userListFn).toHaveBeenCalledWith({
            data: { query: { search: undefined, role_id: undefined, status: "ACTIVE", page: 1, take: 20 } },
        });
    });
});

describe("userService.detail", () => {
    it("calls userDetailFn with the id", async () => {
        vi.mocked(fns.userDetailFn).mockResolvedValueOnce(ok(VALID_USER));
        await userService.detail("u1");
        expect(fns.userDetailFn).toHaveBeenCalledWith({ data: { params: { id: "u1" } } });
    });
});

describe("userService.create", () => {
    it("calls userCreateFn with the body", async () => {
        const body = { email: "a@b.com", password: "Passw0rd!", role_id: "p1", first_name: "A" };
        vi.mocked(fns.userCreateFn).mockResolvedValueOnce(ok(VALID_USER));
        await userService.create(body as never);
        expect(fns.userCreateFn).toHaveBeenCalledWith({ data: { body } });
    });
});

describe("userService.updateProfile", () => {
    it("calls userUpdateProfileFn with the id and the fields", async () => {
        vi.mocked(fns.userUpdateProfileFn).mockResolvedValueOnce(ok(VALID_USER));
        await userService.updateProfile("u1", { first_name: "B" });
        expect(fns.userUpdateProfileFn).toHaveBeenCalledWith({ data: { params: { id: "u1" }, body: { first_name: "B" } } });
    });
});

describe("userService.changeRole", () => {
    it("calls userChangeRoleFn with the id and role_id", async () => {
        vi.mocked(fns.userChangeRoleFn).mockResolvedValueOnce(ok(VALID_USER));
        await userService.changeRole("u1", { role_id: "r2" });
        expect(fns.userChangeRoleFn).toHaveBeenCalledWith({ data: { params: { id: "u1" }, body: { role_id: "r2" } } });
    });
});

describe("userService.changeStatus", () => {
    it("calls userChangeStatusFn with the id and status", async () => {
        vi.mocked(fns.userChangeStatusFn).mockResolvedValueOnce(ok(VALID_USER));
        await userService.changeStatus("u1", { status: "SUSPENDED" });
        expect(fns.userChangeStatusFn).toHaveBeenCalledWith({ data: { params: { id: "u1" }, body: { status: "SUSPENDED" } } });
    });
});

describe("userService.resetPassword", () => {
    it("calls userResetPasswordFn with the generated password", async () => {
        vi.mocked(fns.userResetPasswordFn).mockResolvedValueOnce(ok({ success: true }));
        await userService.resetPassword("u1", "Tmp1!abcdef");
        expect(fns.userResetPasswordFn).toHaveBeenCalledWith({
            data: { params: { id: "u1" }, body: { password: "Tmp1!abcdef" } },
        });
    });
});

describe("userService.hardDelete", () => {
    it("calls userHardDeleteFn with the id (permanent)", async () => {
        vi.mocked(fns.userHardDeleteFn).mockResolvedValueOnce(ok({}));
        await userService.hardDelete("u1");
        expect(fns.userHardDeleteFn).toHaveBeenCalledWith({ data: { params: { id: "u1" } } });
    });
});

describe("userService.setUsername (T48)", () => {
    it("sends the id and the body", async () => {
        vi.mocked(fns.userSetUsernameFn).mockResolvedValueOnce(ok({ success: true }));
        await expect(userService.setUsername("u1", { username: "budi01" })).resolves.toEqual({ success: true });
        expect(vi.mocked(fns.userSetUsernameFn).mock.calls).toEqual([[{ data: { params: { id: "u1" }, body: { username: "budi01" } } }]]);
    });

    it("throws ApiClientError with the status of a 409", async () => {
        vi.mocked(fns.userSetUsernameFn).mockResolvedValueOnce({ ok: false, status: 409, message: "Taken" } as never);
        await expect(userService.setUsername("u1", { username: "budi01" })).rejects.toMatchObject({ status: 409 });
    });
});

describe("userService.listRoleOptions", () => {
    it("calls userRoleOptionsFn without input", async () => {
        vi.mocked(fns.userRoleOptionsFn).mockResolvedValueOnce(ok([]));
        await userService.listRoleOptions();
        expect(fns.userRoleOptionsFn).toHaveBeenCalledWith({ data: {} });
    });
});
