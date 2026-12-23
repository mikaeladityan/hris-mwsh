import { describe, expect, it, vi } from "vitest";
import type { FileRouteDeps } from "@/features/me/file-route.server";
import {
  handleSettingsImportTemplate,
  handleSettingsImportUpload,
} from "@/features/settings/master-data/import/import-file-route.server";
import { IMPORT_LISTS } from "@/features/settings/master-data/import/import.rules";
import { CSV_IMPORT_BODY_LIMIT_BYTES, CSV_IMPORT_MAX_FILE_BYTES } from "@/lib/import-limits";
import type { SessionData } from "@/lib/session.server";
import type { SessionCallContext } from "@/lib/session-call.server";

const ORIGIN = "https://hris.example.test";
const BASE = `${ORIGIN}/api/files/settings-master-data-import`;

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

async function uploadRequest(query: string, file = new File(["A,B\r\n1,2\r\n"], "data.csv", { type: "text/csv" })): Promise<Request> {
  const form = new FormData();
  form.append("file", file);
  const response = new Response(form);
  const blob = await response.blob();
  return new Request(`${BASE}${query}`, {
    method: "POST",
    body: blob,
    headers: {
      "content-type": response.headers.get("content-type") ?? "",
      "content-length": String(blob.size),
      "sec-fetch-site": "same-origin",
    },
  });
}

describe("settings import file route: the list map (N6, FA02)", () => {
  it("knows the seven importable lists", () => {
    expect([...IMPORT_LISTS]).toEqual([
      "companies",
      "locations",
      "location-types",
      "employee-types",
      "work-arrangements",
      "assignment-types",
      "status-change-reasons",
    ]);
  });

  it.each(["day-types", "privacy-change-categories", "contract-types", "..", "", "Locations"])(
    "answers 404 for the list '%s' on upload and calls no API",
    async (list) => {
      const { deps, call, resolveContext } = setup();
      const response = await handleSettingsImportUpload(deps, await uploadRequest(`?list=${encodeURIComponent(list)}`));
      expect(response.status).toBe(404);
      expect(call).not.toHaveBeenCalled();
      expect(resolveContext).not.toHaveBeenCalled();
    },
  );

  it("answers 404 for a missing list on upload and on the template", async () => {
    const { deps, call, callRaw } = setup();
    expect((await handleSettingsImportUpload(deps, await uploadRequest(""))).status).toBe(404);
    expect((await handleSettingsImportTemplate(deps, new Request(BASE))).status).toBe(404);
    expect(call).not.toHaveBeenCalled();
    expect(callRaw).not.toHaveBeenCalled();
  });

  it("answers 404 for an unknown list on the template and calls no API", async () => {
    const { deps, callRaw } = setup();
    const response = await handleSettingsImportTemplate(deps, new Request(`${BASE}?list=day-types`));
    expect(response.status).toBe(404);
    expect(callRaw).not.toHaveBeenCalled();
  });
});

describe("settings import file route: what it forwards", () => {
  it("posts the file to the preview path of the list with the list as a path param", async () => {
    const { deps, call } = setup();
    call.mockResolvedValue({ import_id: "i1" });
    const response = await handleSettingsImportUpload(deps, await uploadRequest("?list=locations"));
    expect(response.status).toBe(200);
    const [path, method, options] = call.mock.calls[0] as [string, string, { params: { list: string }; formData: FormData }];
    expect(path).toBe("/api/app/settings/master-data/import/{list}/preview");
    expect(method).toBe("post");
    expect(options.params).toEqual({ list: "locations" });
    expect([...options.formData.keys()]).toEqual(["file"]);
  });

  it("refuses a file over the limit before the API call", async () => {
    const { deps, call } = setup();
    const big = new File([new Uint8Array(CSV_IMPORT_MAX_FILE_BYTES + 1)], "big.csv", { type: "text/csv" });
    const response = await handleSettingsImportUpload(deps, await uploadRequest("?list=locations", big));
    expect(response.status).toBe(413);
    expect(call).not.toHaveBeenCalled();
  });

  it("refuses a declared length over the body limit", async () => {
    const { deps, call } = setup();
    const request = await uploadRequest("?list=locations");
    const tooLong = new Request(request, { headers: { ...Object.fromEntries(request.headers), "content-length": String(CSV_IMPORT_BODY_LIMIT_BYTES + 1) } });
    const response = await handleSettingsImportUpload(deps, tooLong);
    expect(response.status).toBe(413);
    expect(call).not.toHaveBeenCalled();
  });

  it("refuses a text field, because the rule declares none", async () => {
    const { deps, call } = setup();
    const form = new FormData();
    form.append("file", new File(["A\r\n"], "a.csv", { type: "text/csv" }));
    form.append("mode", "update");
    const response0 = new Response(form);
    const blob = await response0.blob();
    const request = new Request(`${BASE}?list=locations`, {
      method: "POST",
      body: blob,
      headers: { "content-type": response0.headers.get("content-type") ?? "", "content-length": String(blob.size), "sec-fetch-site": "same-origin" },
    });
    expect((await handleSettingsImportUpload(deps, request)).status).toBe(400);
    expect(call).not.toHaveBeenCalled();
  });

  it("downloads the template of the list through the raw call with the list as a path param", async () => {
    const { deps, callRaw } = setup();
    callRaw.mockResolvedValue(new Response(new Uint8Array([65])));
    const response = await handleSettingsImportTemplate(deps, new Request(`${BASE}?list=employee-types`));
    expect(response.status).toBe(200);
    const [path, method, options] = callRaw.mock.calls[0] as [string, string, { params: { list: string } }];
    expect(path).toBe("/api/app/settings/master-data/import/{list}/template");
    expect(method).toBe("get");
    expect(options.params).toEqual({ list: "employee-types" });
  });
});
