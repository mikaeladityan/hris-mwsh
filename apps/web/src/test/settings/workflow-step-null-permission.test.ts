import { describe, expect, it, vi } from "vitest";
import type { ResponseSettingsWorkflowVersionDetailDTO } from "@/lib/contract-types";

// The real server function `workflowVersionDetailFn` runs here: its input validator and its production handler. Without
// the Start compiler, a call runs the handler through the client chain, so the session middleware is replaced by a
// middleware that hands the handler a session context. The rest is real: `bffCall` forwards to the real session call
// and the real API client, and only the HTTP `fetch` is a fake. A change that makes the handler refuse an ATASAN step
// with a null `approver_permission` fails this test (T10, N5). `requireSessionMiddleware` has its own tests.
const { NOW } = vi.hoisted(() => ({ NOW: 1_000_000 }));
const VERSION_ID = "11111111-1111-4111-8111-111111111111";

const steps: ResponseSettingsWorkflowVersionDetailDTO["steps"] = [
  { order: 1, approver_permission: null, approver_kind: "ATASAN", condition: null, time_limit_hours: 72, escalation_permission: "company:access:all" },
  { order: 2, approver_permission: "permohonan:hr-step:approve", approver_kind: "PERMISSION", condition: null, time_limit_hours: 24, escalation_permission: "company:access:all" },
];

const fetchFake = vi.hoisted(() => vi.fn());
const handlerReturns = vi.hoisted((): unknown[] => []);

async function buildSessionContext() {
  const { createSessionStore } = await import("@/lib/session.server");
  const { createFakeRedis } = await import("../lib/session.fixtures");
  const session = {
    accountId: "22222222-2222-4222-8222-222222222222",
    accessToken: "own-access-token",
    refreshToken: "refresh-token",
    accessExpiresAt: NOW + 600_000,
    refreshExpiresAt: NOW + 3_600_000,
  };
  const store = createSessionStore(createFakeRedis(() => NOW), { now: () => NOW });
  const sessionId = await store.create(session);
  return { store, context: { sessionId, session, clientIp: "203.0.113.7" } };
}

vi.mock("@/lib/session.middleware", async () => {
  const { createMiddleware } = await import("@tanstack/react-start");
  const { context } = await buildSessionContext();
  return {
    // Without the Start compiler the client chain does not return the handler value, but the context that `next()`
    // gives back is the handler's return value merged in. It is read here, after the handler has returned.
    requireSessionMiddleware: createMiddleware({ type: "function" }).client(async ({ next }) => {
      const afterHandler = await next({ sendContext: context });
      handlerReturns.push(afterHandler);
      return afterHandler;
    }),
  };
});

// The production `bffCall` is `callAsSession` with the deps of the request. Only the deps are built for the test.
vi.mock("@/lib/session-context.server", async () => {
  const { createApiClient } = await import("@/lib/api.server");
  const { callAsSession } = await import("@/lib/session-call.server");
  const { store } = await buildSessionContext();
  const deps = {
    api: createApiClient({ apiUrl: "http://api.test", bffSecret: "secret", fetch: fetchFake }),
    store,
    cookies: { write: vi.fn(), clear: vi.fn() },
    now: () => NOW,
  };
  return {
    bffCall: (ctx: never, path: never, method: never, options?: never) => callAsSession(deps as never, ctx, path, method, options),
  };
});

import { workflowVersionDetailFn } from "@/features/settings/workflow/workflow.functions";

// A server function reads the Start context of the request from AsyncLocalStorage. TanStack Start keeps that storage
// under a global symbol, so the test opens the same context that the server runtime opens for a function call.
const startStorage = (globalThis as unknown as Record<symbol, { run: <T>(context: object, fn: () => T) => T }>)[
  Symbol.for("tanstack-start:start-storage-context")
];
const runInServerRuntime = <T>(fn: () => T): T =>
  startStorage.run(
    {
      getRouter: async () => ({}),
      request: new Request("http://web.test/_serverFn"),
      startOptions: {},
      contextAfterGlobalMiddlewares: {},
      executedRequestMiddlewares: new Set(),
      handlerType: "serverFn",
    },
    fn,
  );

describe("workflowVersionDetailFn with a null approver_permission", () => {
  it("returns the ATASAN step with a null approver_permission and keeps the key of the PERMISSION step", async () => {
    fetchFake.mockResolvedValueOnce(new Response(JSON.stringify({ data: { steps } }), { status: 200, headers: { "content-type": "application/json" } }));

    // A handler that refuses the step throws here or never reaches the API.
    await runInServerRuntime(() => workflowVersionDetailFn({ data: { params: { key: "permohonan.time_off", versionId: VERSION_ID } } }));

    // The value checked is what the handler returned, so a handler that drops the ATASAN step fails below.
    expect(fetchFake).toHaveBeenCalledTimes(1);
    expect(handlerReturns).toHaveLength(1);
    expect(handlerReturns[0]).toMatchObject({ ok: true });
    const detail = (handlerReturns[0] as unknown as { data: Pick<ResponseSettingsWorkflowVersionDetailDTO, "steps"> }).data;
    expect(detail.steps.map((step) => step.approver_permission)).toEqual([null, "permohonan:hr-step:approve"]);
    expect(detail.steps.map((step) => step.approver_kind)).toEqual(["ATASAN", "PERMISSION"]);
  });
});
