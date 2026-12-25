import { describe, expect, it, vi } from "vitest";
import { createApiClient } from "@/lib/api.server";
import { unwrapBff } from "@/lib/bff-result";
import { callAsSession, type SessionCallContext, type SessionCallDeps } from "@/lib/session-call.server";
import { createSessionStore, type SessionData } from "@/lib/session.server";
import type { ResponseSettingsWorkflowVersionDetailDTO } from "@/lib/contract-types";
import { createFakeRedis } from "../lib/session.fixtures";

const NOW = 1_000_000;
const VERSION_ID = "11111111-1111-4111-8111-111111111111";
const PATH = "/api/app/settings/workflows/{key}/versions/{versionId}" as const;

const session: SessionData = {
  accountId: "22222222-2222-4222-8222-222222222222",
  accessToken: "own-access-token",
  refreshToken: "refresh-token",
  accessExpiresAt: NOW + 600_000,
  refreshExpiresAt: NOW + 3_600_000,
};

// A version of the time off workflow: the first step goes to the Atasan and has no permission key (N5, T10).
const steps: ResponseSettingsWorkflowVersionDetailDTO["steps"] = [
  { order: 1, approver_permission: null, approver_kind: "ATASAN", condition: null, time_limit_hours: 72, escalation_permission: "company:access:all" },
  { order: 2, approver_permission: "permohonan:hr-step:approve", approver_kind: "PERMISSION", condition: null, time_limit_hours: 24, escalation_permission: "company:access:all" },
];

// StepEditorNullApproverPermission (T10, N5). The test runs the real API client of the BFF and the real session call
// over a fake `fetch` that answers with the wire envelope. A reader that refuses `null` would throw or return a failure here.
describe("the BFF reader of a workflow version with a null approver_permission", () => {
  it("returns the ATASAN step with a null approver_permission and keeps the key of the PERMISSION step", async () => {
    const fetchFake = vi.fn(async () => new Response(JSON.stringify({ data: { steps } }), { status: 200, headers: { "content-type": "application/json" } }));
    const store = createSessionStore(createFakeRedis(() => NOW), { now: () => NOW });
    const sessionId = await store.create(session);
    const deps: SessionCallDeps = {
      api: createApiClient({ apiUrl: "http://api.test", bffSecret: "secret", fetch: fetchFake }),
      store,
      cookies: { write: vi.fn(), clear: vi.fn() },
      now: () => NOW,
    };
    const ctx: SessionCallContext = { sessionId, session, clientIp: "203.0.113.7" };

    const result = await callAsSession(deps, ctx, PATH, "get", { params: { key: "permohonan.time_off", versionId: VERSION_ID } });
    const detail = unwrapBff(result as never) as Pick<ResponseSettingsWorkflowVersionDetailDTO, "steps">;

    expect(fetchFake).toHaveBeenCalledTimes(1);
    expect(detail.steps.map((step) => step.approver_permission)).toEqual([null, "permohonan:hr-step:approve"]);
    expect(detail.steps.map((step) => step.approver_kind)).toEqual(["ATASAN", "PERMISSION"]);
  });
});
