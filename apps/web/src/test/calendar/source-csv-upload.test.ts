import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { csvLineErrors } from "@/features/calendar/source-csv-upload";
import { postSourceCsv, SOURCE_CSV_ROUTE } from "@/features/calendar/source-csv.service";

const answer = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

afterEach(() => vi.unstubAllGlobals());

describe("postSourceCsv (C-AC49, C-AC64)", () => {
    it("C-AC64 posts the text as text/csv to the server route and returns the data", async () => {
        const data = { run_id: "r1", status: "SUCCEEDED", rows_fetched: 3, requests_created: 2, skipped_overrides: 0, skipped_past: 0 };
        const fetchSpy = vi.fn(async () => answer({ ok: true, data }));
        vi.stubGlobal("fetch", fetchSpy);
        await expect(postSourceCsv("a,b\n")).resolves.toEqual(data);
        expect(fetchSpy.mock.calls).toEqual([[SOURCE_CSV_ROUTE, { method: "POST", body: "a,b\n", headers: { "Content-Type": "text/csv" }, credentials: "same-origin" }]]);
    });

    it("C-AC49 throws the ApiClientError of a refused answer with its status and body", async () => {
        const body = { code: "VALIDATION_ERROR", details: { errors: [{ line: 3, code: "INVALID_DATE" }] } };
        vi.stubGlobal("fetch", vi.fn(async () => answer({ ok: false, status: 422, message: "Validasi gagal", body }, 422)));
        const error = await postSourceCsv("x").catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiClientError);
        expect((error as ApiClientError).status).toBe(422);
        expect(csvLineErrors(error)).toEqual([{ line: 3, code: "INVALID_DATE" }]);
    });

    it("C-AC49 maps a non-BFF 413 (a proxy answer) to the size message", async () => {
        vi.stubGlobal("fetch", vi.fn(async () => new Response("too big", { status: 413 })));
        const error = await postSourceCsv("x").catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiClientError);
        expect((error as ApiClientError).message).toBe("Ukuran file terlalu besar");
    });
});

describe("csvLineErrors", () => {
    it("returns the lines of a 422 and nothing for another status or shape", () => {
        expect(csvLineErrors(new ApiClientError(422, "x", { details: { errors: [{ line: 2, code: "A" }, { nope: true }] } }))).toEqual([{ line: 2, code: "A" }]);
        expect(csvLineErrors(new ApiClientError(409, "x", { details: { errors: [{ line: 2, code: "A" }] } }))).toEqual([]);
        expect(csvLineErrors(new ApiClientError(422, "x", { details: [{ path: "a", message: "b" }] }))).toEqual([]);
        expect(csvLineErrors(new ApiClientError(422, "x"))).toEqual([]);
        expect(csvLineErrors(new Error("x"))).toEqual([]);
    });
});
