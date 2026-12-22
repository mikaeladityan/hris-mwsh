import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { uploadCsv } from "@/lib/import-upload";

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

afterEach(() => vi.unstubAllGlobals());

function stubFetch(response: Response) {
  const fetchMock = vi.fn(async (_input: string, _init?: RequestInit) => response);
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

const file = new File(["A,B\r\n1,2\r\n"], "data.csv", { type: "text/csv" });

describe("uploadCsv", () => {
  it("posts the file as the multipart field file and returns the data", async () => {
    const fetchMock = stubFetch(json({ ok: true, data: { import_id: "i1" } }));
    const data = await uploadCsv<{ import_id: string }>("/api/files/x-import", file);

    expect(data).toEqual({ import_id: "i1" });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [path, init] = fetchMock.mock.calls[0] ?? [];
    expect(path).toBe("/api/files/x-import");
    expect(init?.method).toBe("POST");
    expect(init?.credentials).toBe("same-origin");
    // No manual Content-Type: fetch sets the multipart boundary.
    expect(init?.headers).toBeUndefined();
    const form = init?.body as FormData;
    expect([...form.keys()]).toEqual(["file"]);
    expect(form.get("file")).toBeInstanceOf(File);
  });

  it("sends the fields next to the file (AC27)", async () => {
    const fetchMock = stubFetch(json({ ok: true, data: {} }));
    await uploadCsv("/api/files/x-import", file, { reason: "Libur nasional" });
    const form = fetchMock.mock.calls[0]?.[1]?.body as FormData;
    expect([...form.keys()].sort()).toEqual(["file", "reason"]);
    expect(form.get("reason")).toBe("Libur nasional");
  });

  it("throws ApiClientError with the status and body of a refusal", async () => {
    stubFetch(json({ ok: false, status: 400, message: "Header salah", body: { code: "IMPORT_HEADER_INVALID" } }, 400));
    const error = await uploadCsv("/api/files/x-import", file).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect(error).toMatchObject({ status: 400, message: "Header salah" });
  });

  it("maps a non-JSON 413 to a message about the berkas", async () => {
    stubFetch(new Response("<html>Too large</html>", { status: 413 }));
    const error = await uploadCsv("/api/files/x-import", file).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect(error).toMatchObject({ status: 413, message: "Berkas melebihi batas ukuran" });
  });

  it("maps another non-JSON answer to a generic upload message", async () => {
    stubFetch(new Response("oops", { status: 502 }));
    const error = await uploadCsv("/api/files/x-import", file).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect(error).toMatchObject({ status: 502, message: "Unggah gagal (502)" });
  });
});
