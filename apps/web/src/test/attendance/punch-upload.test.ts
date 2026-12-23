import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { postPunch, type PunchInput } from "@/features/attendance/punch-upload";

afterEach(() => vi.unstubAllGlobals());

const KEY = "33333333-3333-4333-8333-333333333333";
const input = (): PunchInput => ({
  photo: new File([new Uint8Array(10)], "selfie.jpg", { type: "image/jpeg" }),
  challenge: "c".repeat(32),
  latitude: -6.2,
  longitude: 106.8,
  accuracy_m: 12.5,
  position_at: "2027-01-05T02:00:00Z",
  device_id: "d".repeat(32),
  idempotency_key: KEY,
});

const stubFetch = (response: Response | Error) => {
  const fetchMock = vi.fn(async () => {
    if (response instanceof Error) throw response;
    return response;
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
};

describe("postPunch (browser side of the punch route)", () => {
  it("posts multipart to the route of the kind with the photo and the text fields, no manual Content-Type", async () => {
    const fetchMock = stubFetch(new Response(JSON.stringify({ ok: true, data: { punch_id: "p1" } }), { status: 200 }));
    const data = await postPunch("clock-in", { ...input(), note: "Macet" });
    expect(data).toEqual({ punch_id: "p1" });
    const [path, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(path).toBe("/api/attendance/clock-in");
    expect(init.method).toBe("POST");
    expect(init.credentials).toBe("same-origin");
    expect(init.headers).toBeUndefined();
    const form = init.body as FormData;
    expect(form.get("photo")).toBeInstanceOf(File);
    expect(form.get("latitude")).toBe("-6.2");
    expect(form.get("accuracy_m")).toBe("12.5");
    expect(form.get("idempotency_key")).toBe(KEY);
    expect(form.get("note")).toBe("Macet");
  });

  it("sends clock-out to its own route and omits an absent note", async () => {
    const fetchMock = stubFetch(new Response(JSON.stringify({ ok: true, data: {} }), { status: 200 }));
    await postPunch("clock-out", input());
    const [path, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(path).toBe("/api/attendance/clock-out");
    expect((init.body as FormData).has("note")).toBe(false);
  });

  it("sends no time, zone result, employee id, or period number (BR2, BR35)", async () => {
    const fetchMock = stubFetch(new Response(JSON.stringify({ ok: true, data: {} }), { status: 200 }));
    await postPunch("clock-in", input());
    const form = (fetchMock.mock.calls[0] as unknown as [string, RequestInit])[1].body as FormData;
    expect([...form.keys()].sort()).toEqual(
      ["accuracy_m", "challenge", "device_id", "idempotency_key", "latitude", "longitude", "photo", "position_at"].sort(),
    );
  });

  it("a BFF refusal throws ApiClientError with the status and the body (NOTE_REQUIRED)", async () => {
    stubFetch(new Response(JSON.stringify({ ok: false, status: 422, message: "Catatan wajib", body: { code: "NOTE_REQUIRED" } }), { status: 422 }));
    const error = await postPunch("clock-in", input()).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).status).toBe(422);
    expect((error as ApiClientError).body).toMatchObject({ code: "NOTE_REQUIRED" });
  });

  it("a non-JSON answer gives an ApiClientError without a body, and 413 gets the size message", async () => {
    stubFetch(new Response("<html>bad gateway</html>", { status: 502 }));
    const proxy = await postPunch("clock-in", input()).catch((e: unknown) => e);
    expect(proxy).toBeInstanceOf(ApiClientError);
    expect((proxy as ApiClientError).status).toBe(502);
    expect((proxy as ApiClientError).body).toBeUndefined();
    stubFetch(new Response("too large", { status: 413 }));
    const large = await postPunch("clock-in", input()).catch((e: unknown) => e);
    expect((large as ApiClientError).message).toMatch(/terlalu besar/i);
  });

  it("a network failure is not an ApiClientError: the outcome is unknown, the caller offers Kirim Ulang (AC42)", async () => {
    stubFetch(new TypeError("Failed to fetch"));
    const error = await postPunch("clock-in", input()).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(TypeError);
    expect(error).not.toBeInstanceOf(ApiClientError);
  });
});
