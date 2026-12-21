import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/me/me.functions", () => ({
    meProfileFn: vi.fn(),
    meUpdateProfileFn: vi.fn(),
    meChangePasswordFn: vi.fn(),
    mePhotoDeleteFn: vi.fn(),
}));
vi.mock("@/features/me/file-upload", () => ({ postFile: vi.fn() }));

import * as fns from "@/features/me/me.functions";
import { postFile } from "@/features/me/file-upload";
import * as meService from "@/features/me/me.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.clearAllMocks());

describe("meService", () => {
    it("getProfile calls meProfileFn without input", async () => {
        vi.mocked(fns.meProfileFn).mockResolvedValueOnce(ok({ id: "a" }));
        await expect(meService.getProfile()).resolves.toEqual({ id: "a" });
        expect(fns.meProfileFn).toHaveBeenCalledWith({ data: {} });
    });

    it("updateProfile calls meUpdateProfileFn with the body", async () => {
        vi.mocked(fns.meUpdateProfileFn).mockResolvedValueOnce(ok({ id: "a" }));
        await meService.updateProfile({ first_name: "Sari" });
        expect(fns.meUpdateProfileFn).toHaveBeenCalledWith({ data: { body: { first_name: "Sari" } } });
    });

    it("changePassword calls meChangePasswordFn with the body", async () => {
        vi.mocked(fns.meChangePasswordFn).mockResolvedValueOnce(ok(null));
        const body = { current_password: "old", new_password: "new-Pass1!", confirm_password: "new-Pass1!" };
        await meService.changePassword(body as never);
        expect(fns.meChangePasswordFn).toHaveBeenCalledWith({ data: { body } });
    });

    it("uploadPhoto posts the file to the avatar file route", async () => {
        vi.mocked(postFile).mockResolvedValueOnce({ photo: "https://cdn.example.test/p.webp" });
        const file = new File(["x"], "me.png", { type: "image/png" });
        await expect(meService.uploadPhoto(file)).resolves.toEqual({ photo: "https://cdn.example.test/p.webp" });
        expect(postFile).toHaveBeenCalledWith("/api/files/avatar", file);
    });

    it("deletePhoto calls mePhotoDeleteFn", async () => {
        vi.mocked(fns.mePhotoDeleteFn).mockResolvedValueOnce(ok(null));
        await meService.deletePhoto();
        expect(fns.mePhotoDeleteFn).toHaveBeenCalledWith({ data: {} });
    });

    it("throws ApiClientError for a refused call", async () => {
        vi.mocked(fns.meChangePasswordFn).mockResolvedValueOnce({ ok: false, status: 422, message: "Password salah" } as never);
        await expect(meService.changePassword({} as never)).rejects.toMatchObject({ status: 422, message: "Password salah" });
    });
});
