import { describe, expect, it, vi } from "vitest";
import type { FileRouteDeps } from "@/features/me/file-route.server";
import { handleRbacImportTemplate, handleRbacImportUpload } from "@/features/rbac/import/import-file-route.server";
import { RBAC_IMPORT_TARGETS } from "@/features/rbac/import/import.rules";
import { CSV_IMPORT_BODY_LIMIT_BYTES, CSV_IMPORT_MAX_FILE_BYTES } from "@/lib/import-limits";
import type { SessionData } from "@/lib/session.server";
import type { SessionCallContext } from "@/lib/session-call.server";

const ORIGIN = "https://hris.example.test";
const BASE = `${ORIGIN}/api/files/rbac-import`;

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
  const resolveContext = vi.fn(async () => context);
  const deps: FileRouteDeps = {
    allowedOrigin: ORIGIN,
    resolveContext,
    callDeps: { api: { call, callRaw } as never, store: {} as never, cookies: { write: vi.fn(), clear: vi.fn() }, now: () => Date.now() },
  };
  return { deps, call, callRaw, resolveContext };
}

async function uploadRequest(query: string, file = new File(["A,B\r\n1,2\r\n"], "data.csv", { type: "text/csv" }), declared?: number) {
  const form = new FormData();
  form.append("file", file);
  const response = new Response(form);
  const blob = await response.blob();
  return new Request(`${BASE}${query}`, {
    method: "POST",
    body: blob,
    headers: {
      "content-type": response.headers.get("content-type") ?? "",
      "content-length": String(declared ?? blob.size),
      "sec-fetch-site": "same-origin",
    },
  });
}

describe("rbac import file route: the target map", () => {
  it("knows divisions and positions only", () => {
    expect([...RBAC_IMPORT_TARGETS]).toEqual(["divisions", "positions"]);
  });

  it.each(["roles", "accounts", "..", "", "Divisions", "divisions,positions"])(
    "answers 404 for the target '%s' and calls no API",
    async (target) => {
      const { deps, call, callRaw, resolveContext } = setup();
      const query = `?target=${encodeURIComponent(target)}`;
      expect((await handleRbacImportUpload(deps, await uploadRequest(query))).status).toBe(404);
      expect((await handleRbacImportTemplate(deps, new Request(`${BASE}${query}`))).status).toBe(404);
      expect(call).not.toHaveBeenCalled();
      expect(callRaw).not.toHaveBeenCalled();
      expect(resolveContext).not.toHaveBeenCalled();
    },
  );

  it("answers 404 for a missing target", async () => {
    const { deps, call } = setup();
    expect((await handleRbacImportUpload(deps, await uploadRequest(""))).status).toBe(404);
    expect(call).not.toHaveBeenCalled();
  });
});

describe("rbac import file route: what it forwards", () => {
  it.each([
    ["divisions", "/api/app/rbac/divisions/import/preview"],
    ["positions", "/api/app/rbac/positions/import/preview"],
  ])("posts the file of %s to its own preview path", async (target, apiPath) => {
    const { deps, call } = setup();
    call.mockResolvedValue({ import_id: "i1" });
    const response = await handleRbacImportUpload(deps, await uploadRequest(`?target=${target}`));
    expect(response.status).toBe(200);
    const [path, method] = call.mock.calls[0] as [string, string];
    expect(path).toBe(apiPath);
    expect(method).toBe("post");
  });

  it.each([
    ["divisions", "/api/app/rbac/divisions/import/template"],
    ["positions", "/api/app/rbac/positions/import/template"],
  ])("downloads the template of %s from its own path", async (target, apiPath) => {
    const { deps, callRaw } = setup();
    callRaw.mockResolvedValue(new Response(new Uint8Array([65])));
    const response = await handleRbacImportTemplate(deps, new Request(`${BASE}?target=${target}`));
    expect(response.status).toBe(200);
    expect(callRaw.mock.calls[0]?.[0]).toBe(apiPath);
  });

  it("refuses a file over the limit and a declared length over the body limit", async () => {
    const { deps, call } = setup();
    const big = new File([new Uint8Array(CSV_IMPORT_MAX_FILE_BYTES + 1)], "big.csv", { type: "text/csv" });
    expect((await handleRbacImportUpload(deps, await uploadRequest("?target=divisions", big))).status).toBe(413);
    const tooLong = await uploadRequest("?target=divisions", undefined, CSV_IMPORT_BODY_LIMIT_BYTES + 1);
    expect((await handleRbacImportUpload(deps, tooLong)).status).toBe(413);
    expect(call).not.toHaveBeenCalled();
  });
});
