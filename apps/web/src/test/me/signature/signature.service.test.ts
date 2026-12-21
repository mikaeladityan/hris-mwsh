import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/me/signature/signature.functions", () => ({
    signatureGetFn: vi.fn(),
    signatureDeleteFn: vi.fn(),
}));
vi.mock("@/features/me/file-upload", () => ({ postFile: vi.fn() }));

import * as fns from "@/features/me/signature/signature.functions";
import { postFile } from "@/features/me/file-upload";
import * as signatureService from "@/features/me/signature/signature.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const wire = {
    id: "7f1c2a9e-4b7d-4f6a-9a51-0c3e2d1b8f00",
    url: "https://cdn.example.com/signatures/acc/uuid.webp",
    created_at: "2026-10-13T08:00:00.000Z",
};

afterEach(() => vi.clearAllMocks());

describe("signatureService", () => {
    it("getSignature calls signatureGetFn and parses dates", async () => {
        vi.mocked(fns.signatureGetFn).mockResolvedValueOnce(ok(wire));
        const result = await signatureService.getSignature();
        expect(fns.signatureGetFn).toHaveBeenCalledWith({ data: {} });
        expect(result?.created_at).toBeInstanceOf(Date);
        expect(result?.id).toBe(wire.id);
    });

    it("getSignature returns null when there is no active signature", async () => {
        vi.mocked(fns.signatureGetFn).mockResolvedValueOnce(ok(null));
        await expect(signatureService.getSignature()).resolves.toBeNull();
    });

    it("getSignature rejects a malformed response", async () => {
        vi.mocked(fns.signatureGetFn).mockResolvedValueOnce(ok({ ...wire, id: "abc" }));
        await expect(signatureService.getSignature()).rejects.toThrow();
    });

    it("uploadSignature posts the file to the signature file route and parses the answer", async () => {
        vi.mocked(postFile).mockResolvedValueOnce(wire);
        const file = new File(["x"], "ttd.png", { type: "image/png" });
        const result = await signatureService.uploadSignature(file);
        expect(postFile).toHaveBeenCalledWith("/api/files/signature", file);
        expect(result.created_at).toBeInstanceOf(Date);
    });

    it("deleteSignature calls signatureDeleteFn", async () => {
        vi.mocked(fns.signatureDeleteFn).mockResolvedValueOnce(ok({ ok: true }));
        await signatureService.deleteSignature();
        expect(fns.signatureDeleteFn).toHaveBeenCalledWith({ data: {} });
    });
});
