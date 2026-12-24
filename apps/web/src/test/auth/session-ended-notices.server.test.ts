import type { QueryClient } from "@tanstack/react-query";
import { createStore } from "jotai";
import { describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { createSessionStore, sessionEndedError } from "@/lib/session.server";
import { noticeForSessionCode } from "@/lib/session-notice";
import { resolveShell } from "@/features/auth/auth.shell";
import { actAsGenerationAtom } from "@/features/auth/auth.store";
import { createFakeRedis } from "../lib/session.fixtures";

// Retro s20-F1 and s16-F2 (SP-BR17, N6).

describe("a session that ended with no known reason (retro s20-F1)", () => {
  it("answers SESSION_ENDED, which maps to the `expired` notice of flow.md", async () => {
    const store = createSessionStore(createFakeRedis());

    const error = await sessionEndedError(store, "a".repeat(64));

    expect(error).toMatchObject({ status: 401, code: "SESSION_ENDED" });
    expect(noticeForSessionCode(error.code)).toBe("expired");
  });
});

describe("a late 401 of an older session (retro s16-F2, N6)", () => {
  it("does not send a newer sign-in to the login page with the notice of the old session", async () => {
    const store = createStore();
    // The request of session A gets its 401 after session B signed in (the generation of the session state moved on).
    const queryClient = {
      query: vi.fn(async () => {
        store.set(actAsGenerationAtom, store.get(actAsGenerationAtom) + 1);
        throw new ApiClientError(401, "Sesi berakhir", { code: "SESSION_IDLE_EXPIRED", notice: "idle" });
      }),
    } as unknown as QueryClient;

    const outcome = await resolveShell(store, queryClient);

    expect(outcome).toBe("ready");
  });

  it("still ends the session for the current request", async () => {
    const store = createStore();
    const queryClient = {
      query: vi.fn(async () => {
        throw new ApiClientError(401, "Sesi berakhir", { code: "SESSION_IDLE_EXPIRED", notice: "idle" });
      }),
    } as unknown as QueryClient;

    expect(await resolveShell(store, queryClient)).toBe("session-ended:idle");
  });
});
