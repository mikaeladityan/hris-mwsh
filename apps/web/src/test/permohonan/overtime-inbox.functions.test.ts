import { beforeEach, describe, expect, it, vi } from "vitest";

// T91, AC5: the real server functions of the overtime order inbox run here with their validator and their production handler.
// Only the HTTP `fetch` is a fake, so the test records the request that leaves for the API. A change of the path or the method
// of the detail read or of the decision fails it. `requireSessionMiddleware` has its own tests; here it hands over a session.
const { NOW } = vi.hoisted(() => ({ NOW: 1_000_000 }));
const ORDER_ID = "11111111-1111-4111-8111-111111111111";
const KEY = "33333333-3333-4333-8333-333333333333";

const fetchFake = vi.hoisted(() => vi.fn());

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
    requireSessionMiddleware: createMiddleware({ type: "function" }).client(async ({ next }) => next({ sendContext: context })),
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
    // reason: the production signature is generic over the path; the test passes the arguments through unchanged.
    bffCall: (ctx: never, path: never, method: never, options?: never) => callAsSession(deps as never, ctx, path, method, options),
  };
});

import { permohonanInboxOvertimeOrderDecideFn, permohonanInboxOvertimeOrderGetFn } from "@/features/permohonan/permohonan.functions";

// A server function reads the Start context of the request from AsyncLocalStorage. TanStack Start keeps that storage under a
// global symbol, so the test opens the same context that the server runtime opens for a function call.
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

const answer = () => new Response(JSON.stringify({ data: { id: ORDER_ID } }), { status: 200, headers: { "content-type": "application/json" } });

beforeEach(() => {
  fetchFake.mockReset();
  fetchFake.mockImplementation(async () => answer());
});

describe("overtime order inbox server functions (T91)", () => {
  it("reads the detail with GET on the inbox path and never on the request path", async () => {
    await runInServerRuntime(() => permohonanInboxOvertimeOrderGetFn({ data: { params: { id: ORDER_ID } } }));

    expect(fetchFake).toHaveBeenCalledTimes(1);
    const [url, init] = fetchFake.mock.calls[0] as [string, RequestInit];
    expect(url).toBe(`http://api.test/api/app/permohonan/inbox/overtime-orders/${ORDER_ID}`);
    expect(init.method?.toUpperCase()).toBe("GET");
  });

  it.each([
    ["APPROVE", { decision: "APPROVE", step_order: 2, note: "Setuju", idempotency_key: KEY }],
    ["REJECT", { decision: "REJECT", step_order: 2, idempotency_key: KEY }],
  ] as const)("posts %s to the inbox decision path with the body as given", async (_decision, body) => {
    await runInServerRuntime(() => permohonanInboxOvertimeOrderDecideFn({ data: { params: { id: ORDER_ID }, body } }));

    expect(fetchFake).toHaveBeenCalledTimes(1);
    const [url, init] = fetchFake.mock.calls[0] as [string, RequestInit];
    expect(url).toBe(`http://api.test/api/app/permohonan/inbox/overtime-orders/${ORDER_ID}/decisions`);
    expect(init.method?.toUpperCase()).toBe("POST");
    expect(JSON.parse(String(init.body))).toEqual(body);
  });
});
