import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/api", () => ({ apiFetch: vi.fn() }));

import { apiFetch } from "@/lib/api";
import * as signatureService from "@/features/me/signature/signature.service";

const apiFetchMock = vi.mocked(apiFetch);
const wire = {
    id: "7f1c2a9e-4b7d-4f6a-9a51-0c3e2d1b8f00",
    url: "https://cdn.example.com/signatures/acc/uuid.webp",
    created_at: "2026-10-13T08:00:00.000Z",
};

afterEach(() => apiFetchMock.mockReset());

describe("signatureService", () => {
    it("getSignature reads /me/signature and parses dates", async () => {
        apiFetchMock.mockResolvedValueOnce(wire);
        const result = await signatureService.getSignature();
        expect(apiFetchMock).toHaveBeenCalledWith("/me/signature");
        expect(result?.created_at).toBeInstanceOf(Date);
        expect(result?.id).toBe(wire.id);
    });

    it("getSignature returns null when there is no active signature", async () => {
        apiFetchMock.mockResolvedValueOnce(null);
        await expect(signatureService.getSignature()).resolves.toBeNull();
    });

    it("getSignature rejects a malformed response", async () => {
        apiFetchMock.mockResolvedValueOnce({ ...wire, id: "abc" });
        await expect(signatureService.getSignature()).rejects.toThrow();
    });

    it("uploadSignature POSTs multipart with the file field", async () => {
        apiFetchMock.mockResolvedValueOnce(wire);
        const file = new File(["x"], "ttd.png", { type: "image/png" });
        const result = await signatureService.uploadSignature(file);

        const [path, options] = apiFetchMock.mock.calls[0]!;
        expect(path).toBe("/me/signature");
        expect(options?.method).toBe("POST");
        expect(options?.formData?.get("file")).toBe(file);
        expect(result.created_at).toBeInstanceOf(Date);
    });

    it("deleteSignature sends DELETE", async () => {
        apiFetchMock.mockResolvedValueOnce({ ok: true });
        await signatureService.deleteSignature();
        expect(apiFetchMock).toHaveBeenCalledWith("/me/signature", { method: "DELETE" });
    });
});
