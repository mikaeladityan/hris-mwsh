import { describe, expect, it, vi } from "vitest";
import type { FileRouteDeps } from "@/features/me/file-route.server";
import {
  ASSIGNMENT_IMPORT_DOWNLOAD_RULE,
  ASSIGNMENT_IMPORT_TEMPLATE_PATH,
  ASSIGNMENT_IMPORT_UPLOAD_PATH,
  ASSIGNMENT_IMPORT_UPLOAD_RULE,
} from "@/features/schedule/import/import.rules";
import { handleCsvDownload, handleCsvUpload } from "@/lib/import-file-route.server";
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
  return new Request(`${ORIGIN}${ASSIGNMENT_IMPORT_UPLOAD_PATH}`, {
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

const csv = (name = "penetapan.csv") =>
  new File(["COMPANY_CODE,PATTERN_NAME\r\nMDL,Shift Pagi\r\n"], name, { type: "text/csv" });
const bodyOf = async (response: Response) => (await response.json()) as Record<string, unknown>;

describe("assignment import file routes (AC93, AB12)", () => {
  it("the rules point at the contract operations of the assignment import", () => {
    expect(ASSIGNMENT_IMPORT_UPLOAD_RULE.apiPath).toBe("/api/app/schedule/assignments/import/preview");
    expect(ASSIGNMENT_IMPORT_DOWNLOAD_RULE.apiPath).toBe("/api/app/schedule/assignments/import/template");
    expect(ASSIGNMENT_IMPORT_UPLOAD_PATH).toBe("/api/files/schedule-assignment-import");
    expect(ASSIGNMENT_IMPORT_TEMPLATE_PATH).toBe("/api/files/schedule-assignment-import-template");
  });

  it("the rule declares no text field: the preview body holds the file only", () => {
    expect(ASSIGNMENT_IMPORT_UPLOAD_RULE.fields ?? []).toEqual([]);
    expect(ASSIGNMENT_IMPORT_UPLOAD_RULE.bodyLimitBytes).toBeGreaterThan(ASSIGNMENT_IMPORT_UPLOAD_RULE.maxFileBytes);
  });

  it("forwards the file only to the preview operation with the session token", async () => {
    const { deps, call } = setup();
    call.mockResolvedValue({ import_id: "i1" });
    const response = await handleCsvUpload(deps, await uploadRequest([["file", csv()]]), ASSIGNMENT_IMPORT_UPLOAD_RULE);
    expect(response.status).toBe(200);
    const [path, method, options] = call.mock.calls[0] as [string, string, { formData: FormData; accessToken: string }];
    expect(path).toBe("/api/app/schedule/assignments/import/preview");
    expect(method).toBe("post");
    expect(options.accessToken).toBe("own-token");
    expect([...options.formData.keys()]).toEqual(["file"]);
  });

  it("refuses a cross-site request, a missing session, any extra field, and a non-CSV file before any API call", async () => {
    const cross = setup();
    expect(
      (await handleCsvUpload(cross.deps, await uploadRequest([["file", csv()]], { "sec-fetch-site": "cross-site" }), ASSIGNMENT_IMPORT_UPLOAD_RULE))
        .status,
    ).toBe(403);

    const anonymous = setup({ session: false });
    expect((await handleCsvUpload(anonymous.deps, await uploadRequest([["file", csv()]]), ASSIGNMENT_IMPORT_UPLOAD_RULE)).status).toBe(401);

    const extra = setup();
    expect(
      (await handleCsvUpload(extra.deps, await uploadRequest([["file", csv()], ["company_id", "x"]]), ASSIGNMENT_IMPORT_UPLOAD_RULE)).status,
    ).toBe(400);

    const sheet = setup();
    const xlsx = new File(["x"], "penetapan.xlsx", { type: "application/octet-stream" });
    expect((await handleCsvUpload(sheet.deps, await uploadRequest([["file", xlsx]]), ASSIGNMENT_IMPORT_UPLOAD_RULE)).status).toBe(400);

    for (const probe of [cross, anonymous, extra, sheet]) expect(probe.call).not.toHaveBeenCalled();
  });

  it("answers 413 for a declared length over the body limit and for a file over the size limit", async () => {
    const declared = setup();
    const request = await uploadRequest([["file", csv()]], { "content-length": String(ASSIGNMENT_IMPORT_UPLOAD_RULE.bodyLimitBytes + 1) });
    const response = await handleCsvUpload(declared.deps, request, ASSIGNMENT_IMPORT_UPLOAD_RULE);
    expect(response.status).toBe(413);
    expect(await bodyOf(response)).toMatchObject({ ok: false, status: 413 });

    const big = setup();
    const huge = new File([new Uint8Array(ASSIGNMENT_IMPORT_UPLOAD_RULE.maxFileBytes + 1)], "besar.csv", { type: "text/csv" });
    expect((await handleCsvUpload(big.deps, await uploadRequest([["file", huge]]), ASSIGNMENT_IMPORT_UPLOAD_RULE)).status).toBe(413);

    expect(declared.call).not.toHaveBeenCalled();
    expect(big.call).not.toHaveBeenCalled();
  });

  it("the template route streams the API file with its headers and BOM", async () => {
    const { deps, callRaw } = setup();
    callRaw.mockResolvedValue(
      new Response("\uFEFFCOMPANY_CODE\r\n", {
        headers: { "Content-Type": "text/csv; charset=utf-8", "Content-Disposition": 'attachment; filename="template.csv"' },
      }),
    );
    const response = await handleCsvDownload(deps, new Request(`${ORIGIN}/api/files/t`), ASSIGNMENT_IMPORT_DOWNLOAD_RULE);
    expect(response.status).toBe(200);
    expect(response.headers.get("Content-Disposition")).toBe('attachment; filename="template.csv"');
    expect(new Uint8Array(await response.arrayBuffer())).toEqual(new TextEncoder().encode("\uFEFFCOMPANY_CODE\r\n"));
    expect(callRaw.mock.calls[0]?.[0]).toBe("/api/app/schedule/assignments/import/template");
  });

  it("the template route answers 401 without a session", async () => {
    const { deps, callRaw } = setup({ session: false });
    const response = await handleCsvDownload(deps, new Request(`${ORIGIN}/api/files/t`), ASSIGNMENT_IMPORT_DOWNLOAD_RULE);
    expect(response.status).toBe(401);
    expect(callRaw).not.toHaveBeenCalled();
  });
});
