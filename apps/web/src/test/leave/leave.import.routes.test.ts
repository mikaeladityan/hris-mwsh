// The adjustment upload file route (leave api.md → adjustment-imports, BR16): the file and the one text field `reason` reach
// the preview operation; any other field, a non-CSV file, or a missing session never reaches the API.
import { describe, expect, it, vi } from "vitest";
import type { FileRouteDeps } from "@/features/me/file-route.server";
import { LEAVE_IMPORT_UPLOAD_PATH, LEAVE_IMPORT_UPLOAD_RULE } from "@/features/leave/leave.import.rules";
import { handleCsvUpload } from "@/lib/import-file-route.server";
import type { SessionData } from "@/lib/session.server";
import { SessionError } from "@/lib/session.server";
import type { SessionCallContext } from "@/lib/session-call.server";

const ORIGIN = "https://hris.example.test";

const session: SessionData = {
  accountId: "22222222-2222-4222-8222-222222222222",
  accessToken: "own-token",
  refreshToken: "refresh-token",
  accessExpiresAt: Date.now() + 600_000,
  refreshExpiresAt: Date.now() + 3_600_000,
};
const context: SessionCallContext = { sessionId: "a".repeat(64), session, clientIp: "203.0.113.7" };

function setup(options: { session?: boolean } = {}) {
  const call = vi.fn();
  const deps: FileRouteDeps = {
    allowedOrigin: ORIGIN,
    resolveContext: vi.fn(async () => {
      if (options.session === false) throw new SessionError(401);
      return context;
    }),
    callDeps: { api: { call, callRaw: vi.fn() } as never, store: {} as never, cookies: { write: vi.fn(), clear: vi.fn() }, now: () => Date.now() },
  };
  return { deps, call };
}

type Part = [name: string, value: string | File];

async function uploadRequest(parts: Part[]): Promise<Request> {
  const form = new FormData();
  for (const [name, value] of parts) form.append(name, value);
  const response = new Response(form);
  const blob = await response.blob();
  return new Request(`${ORIGIN}${LEAVE_IMPORT_UPLOAD_PATH}`, {
    method: "POST",
    body: blob,
    headers: { "content-type": response.headers.get("content-type") ?? "", "content-length": String(blob.size), "sec-fetch-site": "same-origin" },
  });
}

const csv = () => new File(["nomor,hari\r\nE-01,1\r\n"], "penyesuaian.csv", { type: "text/csv" });
const REASON = "Saldo awal tahun 2027";

describe("leave adjustment import file route", () => {
  it("forwards the file and the reason to the preview operation with the session token", async () => {
    const { deps, call } = setup();
    call.mockResolvedValue({ import_id: "i1" });
    const response = await handleCsvUpload(deps, await uploadRequest([["file", csv()], ["reason", REASON]]), LEAVE_IMPORT_UPLOAD_RULE);
    expect(response.status).toBe(200);
    const [path, method, options] = call.mock.calls[0] as [string, string, { formData: FormData; accessToken: string }];
    expect(path).toBe("/api/app/leave/adjustment-imports/preview");
    expect(method).toBe("post");
    expect(options.accessToken).toBe("own-token");
    expect(options.formData.get("reason")).toBe(REASON);
    expect([...options.formData.keys()].sort()).toEqual(["file", "reason"]);
    // The bytes of the forwarded file are the bytes of the CSV that came in (tofe-r1-s35-F1).
    const forwarded = options.formData.get("file");
    expect(forwarded).toBeInstanceOf(File);
    expect(new Uint8Array(await (forwarded as File).arrayBuffer())).toEqual(new Uint8Array(await csv().arrayBuffer()));
  });

  it("refuses an undeclared field, a repeated reason, a non-CSV file, and a missing session before any API call", async () => {
    const extra = setup();
    expect((await handleCsvUpload(extra.deps, await uploadRequest([["file", csv()], ["reason", REASON], ["employee_id", "x"]]), LEAVE_IMPORT_UPLOAD_RULE)).status).toBe(400);

    const twice = setup();
    expect((await handleCsvUpload(twice.deps, await uploadRequest([["file", csv()], ["reason", REASON], ["reason", REASON]]), LEAVE_IMPORT_UPLOAD_RULE)).status).toBe(400);

    const sheet = setup();
    const xlsx = new File(["x"], "penyesuaian.xlsx", { type: "application/octet-stream" });
    expect((await handleCsvUpload(sheet.deps, await uploadRequest([["file", xlsx], ["reason", REASON]]), LEAVE_IMPORT_UPLOAD_RULE)).status).toBe(400);

    const anonymous = setup({ session: false });
    expect((await handleCsvUpload(anonymous.deps, await uploadRequest([["file", csv()], ["reason", REASON]]), LEAVE_IMPORT_UPLOAD_RULE)).status).toBe(401);

    for (const probe of [extra, twice, sheet, anonymous]) expect(probe.call).not.toHaveBeenCalled();
  });

  it("answers 413 for a file over 5 MiB", async () => {
    const big = setup();
    const huge = new File([new Uint8Array(LEAVE_IMPORT_UPLOAD_RULE.maxFileBytes + 1)], "besar.csv", { type: "text/csv" });
    expect((await handleCsvUpload(big.deps, await uploadRequest([["file", huge], ["reason", REASON]]), LEAVE_IMPORT_UPLOAD_RULE)).status).toBe(413);
    expect(big.call).not.toHaveBeenCalled();
  });
});
