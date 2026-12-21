import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/api", () => ({
    apiFetch: vi.fn(),
}));

import { apiFetch } from "@/lib/api";
import * as userService from "@/features/user/user.service";

const apiFetchMock = vi.mocked(apiFetch);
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

afterEach(() => apiFetchMock.mockReset());

describe("userService.list", () => {
    it("GETs /users with normalised searchParams", async () => {
        apiFetchMock.mockResolvedValueOnce({ items: [], total: 0, page: 1, take: 20 } as never);
        await userService.list({ page: 1, take: 20, status: "ACTIVE" });
        expect(apiFetchMock).toHaveBeenCalledWith("/users", {
            searchParams: {
                search: undefined,
                role_id: undefined,
                status: "ACTIVE",
                page: 1,
                take: 20,
            },
        });
    });
});

describe("userService.detail", () => {
    it("GETs /users/:id", async () => {
        apiFetchMock.mockResolvedValueOnce(VALID_USER as never);
        await userService.detail("u1");
        expect(apiFetchMock).toHaveBeenCalledWith("/users/u1");
    });
});

describe("userService.create", () => {
    it("POSTs /users with the body", async () => {
        const body = {
            email: "a@b.com",
            password: "Passw0rd!",
            role_id: "p1",
            first_name: "A",
        };
        apiFetchMock.mockResolvedValueOnce(VALID_USER as never);
        await userService.create(body as never);
        expect(apiFetchMock).toHaveBeenCalledWith("/users", { method: "POST", json: body });
    });
});

describe("userService.updateProfile", () => {
    it("PATCHes /users/:id/profile", async () => {
        apiFetchMock.mockResolvedValueOnce(VALID_USER as never);
        await userService.updateProfile("u1", { first_name: "B" });
        expect(apiFetchMock).toHaveBeenCalledWith("/users/u1/profile", {
            method: "PATCH",
            json: { first_name: "B" },
        });
    });
});

describe("userService.changeRole", () => {
    it("PATCHes /users/:id/role", async () => {
        apiFetchMock.mockResolvedValueOnce(VALID_USER as never);
        await userService.changeRole("u1", { role_id: "r2" });
        expect(apiFetchMock).toHaveBeenCalledWith("/users/u1/role", {
            method: "PATCH",
            json: { role_id: "r2" },
        });
    });
});

describe("userService.changeStatus", () => {
    it("PATCHes /users/:id/status", async () => {
        apiFetchMock.mockResolvedValueOnce(VALID_USER as never);
        await userService.changeStatus("u1", { status: "SUSPENDED" });
        expect(apiFetchMock).toHaveBeenCalledWith("/users/u1/status", {
            method: "PATCH",
            json: { status: "SUSPENDED" },
        });
    });
});

describe("userService.resetPassword", () => {
    it("POSTs /users/:id/reset-password with the generated password", async () => {
        apiFetchMock.mockResolvedValueOnce({ success: true } as never);
        await userService.resetPassword("u1", "Tmp1!abcdef");
        expect(apiFetchMock).toHaveBeenCalledWith("/users/u1/reset-password", {
            method: "POST",
            json: { password: "Tmp1!abcdef" },
        });
    });
});

describe("userService.hardDelete", () => {
    it("DELETEs /users/:id/hard (permanent)", async () => {
        apiFetchMock.mockResolvedValueOnce({} as never);
        await userService.hardDelete("u1");
        expect(apiFetchMock).toHaveBeenCalledWith("/users/u1/hard", { method: "DELETE" });
    });
});
