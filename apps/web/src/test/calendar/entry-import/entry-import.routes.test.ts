import { describe, expect, it, vi } from "vitest";
import type { FileRouteDeps } from "@/features/me/file-route.server";
import {
  ENTRY_IMPORT_DOWNLOAD_RULE,
  ENTRY_IMPORT_UPLOAD_PATH,
  ENTRY_IMPORT_UPLOAD_RULE,
  ENTRY_IMPORT_TEMPLATE_PATH,
  SOURCE_IMPORT_DOWNLOAD_RULE,
  SOURCE_IMPORT_TEMPLATE_PATH,
} from "@/features/calendar/entry-import.rules";
import { handleCsvDownload, handleCsvUpload } from "@/lib/import-file-route.server";
import type { SessionData } from "@/lib/session.server";
import { SessionError } from "@/lib/session.server";
import type { SessionCallContext } from "@/lib/session-call.server";

const ORIGIN = "https://hris.example.test";
const KIB = 1024;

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
  const callRaw = vi.fn();
  const deps: FileRouteDeps = {
    allowedOrigin: ORIGIN,
    resolveContext: vi.fn(async () => {
      if (options.session === false) throw new SessionError(401);
      return context;
    }),
    callDeps: { api: { call, callRaw } as never, store: {} as never, cookies: { write: vi.fn(), clear: vi.fn() }, now: () => Date.now() },
  };
  return { deps, call, callRaw };
}

type Part = [name: string, value: string | File];

async function uploadRequest(parts: Part[], headers: Record<string, string> = {}): Promise<Request> {
  const form = new FormData();
  for (const [name, value] of parts) form.append(name, value);
  const response = new Response(form);
  const blob = await response.blob();
  return new Request(`${ORIGIN}${ENTRY_IMPORT_UPLOAD_PATH}`, {
    method: "POST",
    body: blob,
    headers: {
      "content-type": response.headers.get("content-type") ?? "",
      "content-length": String(blob.size),
      "sec-fetch-site": "same-origin",
      ...headers,
    },
  });
}

const csv = (name = "hari.csv") => new File(["COMPANY_CODE,DATE\r\nMDL,2027-01-01\r\n"], name, { type: "text/csv" });
const bodyOf = async (response: Response) => (await response.json()) as Record<string, unknown>;

describe("entry import file routes (C-AC83, C-AC77)", () => {
  it("the routes point at the contract operations of the entry import", () => {
    expect(ENTRY_IMPORT_UPLOAD_RULE.apiPath).toBe("/api/app/calendar/import/entries/preview");
    expect(ENTRY_IMPORT_DOWNLOAD_RULE.apiPath).toBe("/api/app/calendar/import/entries/template");
    expect(SOURCE_IMPORT_DOWNLOAD_RULE.apiPath).toBe("/api/app/calendar/import/source/template");
    expect(ENTRY_IMPORT_UPLOAD_PATH).toBe("/api/files/calendar-import");
    expect(ENTRY_IMPORT_TEMPLATE_PATH).toBe("/api/files/calendar-import-template");
    expect(SOURCE_IMPORT_TEMPLATE_PATH).toBe("/api/files/calendar-source-template");
  });

  it("the rule declares the field reason and no other, and the body limit covers the largest file", () => {
    expect(ENTRY_IMPORT_UPLOAD_RULE.fields).toEqual(["reason"]);
    expect(ENTRY_IMPORT_UPLOAD_RULE.maxFileBytes).toBe(2048 * KIB);
    expect(ENTRY_IMPORT_UPLOAD_RULE.bodyLimitBytes).toBeGreaterThan(ENTRY_IMPORT_UPLOAD_RULE.maxFileBytes);
  });

  it("forwards the file and the reason to the preview operation with the session token", async () => {
    const { deps, call } = setup();
    call.mockResolvedValue({ import_id: "i1" });
    const response = await handleCsvUpload(deps, await uploadRequest([["file", csv()], ["reason", "Libur 2027"]]), ENTRY_IMPORT_UPLOAD_RULE);
    expect(response.status).toBe(200);
    const [path, method, options] = call.mock.calls[0] as [string, string, { formData: FormData; accessToken: string }];
    expect(path).toBe("/api/app/calendar/import/entries/preview");
    expect(method).toBe("post");
    expect(options.accessToken).toBe("own-token");
    expect([...options.formData.keys()].sort()).toEqual(["file", "reason"]);
    expect(options.formData.get("reason")).toBe("Libur 2027");
  });

  it("refuses a cross-site request, a missing session, a field outside the rule, and a non-CSV file before any API call", async () => {
    const cross = setup();
    expect((await handleCsvUpload(cross.deps, await uploadRequest([["file", csv()]], { "sec-fetch-site": "cross-site" }), ENTRY_IMPORT_UPLOAD_RULE)).status).toBe(403);

    const anonymous = setup({ session: false });
    expect((await handleCsvUpload(anonymous.deps, await uploadRequest([["file", csv()]]), ENTRY_IMPORT_UPLOAD_RULE)).status).toBe(401);

    const extra = setup();
    expect((await handleCsvUpload(extra.deps, await uploadRequest([["file", csv()], ["company_id", "x"]]), ENTRY_IMPORT_UPLOAD_RULE)).status).toBe(400);

    const sheet = setup();
    const xlsx = new File(["x"], "hari.xlsx", { type: "application/octet-stream" });
    expect((await handleCsvUpload(sheet.deps, await uploadRequest([["file", xlsx]]), ENTRY_IMPORT_UPLOAD_RULE)).status).toBe(400);

    for (const probe of [cross, anonymous, extra, sheet]) expect(probe.call).not.toHaveBeenCalled();
  });

  it("answers 413 for a declared length over the body limit", async () => {
    const { deps, call } = setup();
    const request = await uploadRequest([["file", csv()]], { "content-length": String(ENTRY_IMPORT_UPLOAD_RULE.bodyLimitBytes + 1) });
    const response = await handleCsvUpload(deps, request, ENTRY_IMPORT_UPLOAD_RULE);
    expect(response.status).toBe(413);
    expect(await bodyOf(response)).toMatchObject({ ok: false, status: 413 });
    expect(call).not.toHaveBeenCalled();
  });

  it.each([
    ["entries", ENTRY_IMPORT_DOWNLOAD_RULE, "/api/app/calendar/import/entries/template"],
    ["source", SOURCE_IMPORT_DOWNLOAD_RULE, "/api/app/calendar/import/source/template"],
  ])("the %s template route streams the API file with its headers and BOM", async (_label, rule, apiPath) => {
    const { deps, callRaw } = setup();
    callRaw.mockResolvedValue(
      new Response("\uFEFFCOMPANY_CODE\r\n", {
        headers: { "Content-Type": "text/csv; charset=utf-8", "Content-Disposition": 'attachment; filename="template.csv"' },
      }),
    );
    const response = await handleCsvDownload(deps, new Request(`${ORIGIN}/api/files/t`, { method: "GET" }), rule);
    expect(response.status).toBe(200);
    expect(response.headers.get("Content-Disposition")).toBe('attachment; filename="template.csv"');
    expect(new Uint8Array(await response.arrayBuffer())).toEqual(new TextEncoder().encode("\uFEFFCOMPANY_CODE\r\n"));
    expect(callRaw.mock.calls[0]?.[0]).toBe(apiPath);
  });

  it("the template route answers 401 without a session", async () => {
    const { deps, callRaw } = setup({ session: false });
    const response = await handleCsvDownload(deps, new Request(`${ORIGIN}/api/files/t`), ENTRY_IMPORT_DOWNLOAD_RULE);
    expect(response.status).toBe(401);
    expect(callRaw).not.toHaveBeenCalled();
  });
});
