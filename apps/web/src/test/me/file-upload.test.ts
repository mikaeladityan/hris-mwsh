import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { setBffHandlers } from "@/lib/bff-result";
import { postFile } from "@/features/me/file-upload";

const onSessionEnded = vi.fn();
const fetchMock = vi.fn<(input: string, init?: RequestInit) => Promise<Response>>();

beforeEach(() => {
    vi.stubGlobal("fetch", fetchMock);
    setBffHandlers({ onSessionEnded, onAccountInactive: vi.fn(), onActAsBlocked: vi.fn(), onActAsEnded: vi.fn() });
});
afterEach(() => {
    vi.unstubAllGlobals();
    vi.clearAllMocks();
});

const json = (body: unknown, status = 200) =>
    new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

describe("postFile", () => {
    it("posts the file as multipart field `file` to the file route, with the cookie of this site", async () => {
        fetchMock.mockResolvedValueOnce(json({ ok: true, data: { photo: "https://cdn.example.test/p.webp" } }));
        const file = new File(["x"], "me.png", { type: "image/png" });

        const data = await postFile("/api/files/avatar", file);

        expect(data).toEqual({ photo: "https://cdn.example.test/p.webp" });
        const [url, init] = fetchMock.mock.calls[0]!;
        expect(url).toBe("/api/files/avatar");
        expect(init?.method).toBe("POST");
        expect(init?.credentials).toBe("same-origin");
        expect((init?.body as FormData).get("file")).toBe(file);
        // `fetch` adds the multipart boundary; a manual Content-Type would break it.
        expect(new Headers(init?.headers).has("Content-Type")).toBe(false);
    });

    it("throws ApiClientError with the status, message, and body of a refused upload", async () => {
        fetchMock.mockResolvedValueOnce(
            json({ ok: false, status: 413, message: "Gambar terlalu besar", body: { code: "IMAGE_TOO_LARGE" } }, 413),
        );
        const error = await postFile("/api/files/signature", new File(["x"], "s.png")).catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiClientError);
        expect(error).toMatchObject({ status: 413, message: "Gambar terlalu besar", body: { code: "IMAGE_TOO_LARGE" } });
    });

    it("tells the app that the session ended on a 401", async () => {
        fetchMock.mockResolvedValueOnce(json({ ok: false, status: 401, message: "Sesi tidak valid" }, 401));
        await expect(postFile("/api/files/avatar", new File(["x"], "a.png"))).rejects.toMatchObject({ status: 401 });
        expect(onSessionEnded).toHaveBeenCalledTimes(1);
    });

    it("turns a non-JSON 413 of a proxy into a clear message", async () => {
        fetchMock.mockResolvedValueOnce(new Response("<html>Request Entity Too Large</html>", { status: 413 }));
        await expect(postFile("/api/files/avatar", new File(["x"], "a.png"))).rejects.toMatchObject({
            status: 413,
            message: "Ukuran file terlalu besar",
        });
    });

    it("turns a non-JSON refusal of the CSRF check into an ApiClientError", async () => {
        fetchMock.mockResolvedValueOnce(new Response("Forbidden", { status: 403 }));
        await expect(postFile("/api/files/avatar", new File(["x"], "a.png"))).rejects.toMatchObject({ status: 403 });
    });
});
