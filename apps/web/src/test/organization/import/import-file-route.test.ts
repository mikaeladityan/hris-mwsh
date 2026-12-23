import { describe, expect, it, vi } from "vitest";
import type { FileRouteDeps } from "@/features/me/file-route.server";
import {
  handleContractTypeImportTemplate,
  handleContractTypeImportUpload,
} from "@/features/organization/contract-type-import/import-file-route.server";
import { CSV_IMPORT_BODY_LIMIT_BYTES, CSV_IMPORT_MAX_FILE_BYTES } from "@/lib/import-limits";
import type { SessionData } from "@/lib/session.server";
import type { SessionCallContext } from "@/lib/session-call.server";

const ORIGIN = "https://hris.example.test";
const URL_BASE = `${ORIGIN}/api/files/organization-contract-type-import`;

const session: SessionData = {
  accountId: "22222222-2222-4222-8222-222222222222",
  accessToken: "own-token",
  refreshToken: "refresh-token",
  accessExpiresAt: Date.now() + 600_000,
  refreshExpiresAt: Date.now() + 3_600_000,
};
const context: SessionCallContext = { sessionId: "a".repeat(64), session, clientIp: "203.0.113.7" };

function setup() {
  const call = vi.fn();
  const callRaw = vi.fn();
  const deps: FileRouteDeps = {
    allowedOrigin: ORIGIN,
    resolveContext: vi.fn(async () => context),
    callDeps: { api: { call, callRaw } as never, store: {} as never, cookies: { write: vi.fn(), clear: vi.fn() }, now: () => Date.now() },
  };
  return { deps, call, callRaw };
}

async function uploadRequest(file = new File(["A,B\r\n1,2\r\n"], "data.csv", { type: "text/csv" }), declared?: number): Promise<Request> {
  const form = new FormData();
  form.append("file", file);
  const response = new Response(form);
  const blob = await response.blob();
  return new Request(URL_BASE, {
    method: "POST",
    body: blob,
    headers: {
      "content-type": response.headers.get("content-type") ?? "",
      "content-length": String(declared ?? blob.size),
      "sec-fetch-site": "same-origin",
    },
  });
}

describe("contract type import file route", () => {
  it("posts the file to the fixed preview path", async () => {
    const { deps, call } = setup();
    call.mockResolvedValue({ import_id: "i1" });
    const response = await handleContractTypeImportUpload(deps, await uploadRequest());
    expect(response.status).toBe(200);
    const [path, method] = call.mock.calls[0] as [string, string];
    expect(path).toBe("/api/app/organization/contract-types/import/preview");
    expect(method).toBe("post");
  });

  it("refuses a file over the limit and calls no API", async () => {
    const { deps, call } = setup();
    const big = new File([new Uint8Array(CSV_IMPORT_MAX_FILE_BYTES + 1)], "big.csv", { type: "text/csv" });
    expect((await handleContractTypeImportUpload(deps, await uploadRequest(big))).status).toBe(413);
    expect(call).not.toHaveBeenCalled();
  });

  it("refuses a declared length over the body limit and calls no API", async () => {
    const { deps, call } = setup();
    const response = await handleContractTypeImportUpload(deps, await uploadRequest(undefined, CSV_IMPORT_BODY_LIMIT_BYTES + 1));
    expect(response.status).toBe(413);
    expect(call).not.toHaveBeenCalled();
  });

  it("downloads the template of the fixed path", async () => {
    const { deps, callRaw } = setup();
    callRaw.mockResolvedValue(new Response(new Uint8Array([65])));
    const response = await handleContractTypeImportTemplate(deps, new Request(URL_BASE));
    expect(response.status).toBe(200);
    const [path, method] = callRaw.mock.calls[0] as [string, string];
    expect(path).toBe("/api/app/organization/contract-types/import/template");
    expect(method).toBe("get");
  });
});
