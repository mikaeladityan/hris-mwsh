// @vitest-environment jsdom
// The guard hands the shell a token; the shell then reads the session identity. The two must belong together.
import { afterEach, describe, expect, it, vi } from "vitest";
import { QueryClient } from "@tanstack/react-query";
import { createStore } from "jotai";

type Store = ReturnType<typeof createStore>;
const guard = vi.hoisted(() => ({ resolve: vi.fn<(store: Store) => Promise<string | null>>() }));
vi.mock("@/features/auth/auth.guard", () => ({ resolveAuthToken: (store: Store) => guard.resolve(store) }));

import { bootstrapShell } from "@/features/auth/auth.shell";
import * as authService from "@/features/auth/auth.service";
import { accessTokenAtom, clearSessionAtom, currentUserAtom, setSessionAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api";
import type { AuthUser } from "@/features/auth/auth.schema";

const user = (id: string): AuthUser => ({
  id,
  email: `${id}@example.test`,
  status: "ACTIVE",
  role: "staff",
  permissions: [],
  profile: { first_name: id, last_name: null, photo: null },
});
const tokens = (accessToken: string) => ({ accessToken, refreshToken: "r", accessTokenExpiresIn: 60, refreshTokenExpiresIn: 600 });

afterEach(() => {
  vi.restoreAllMocks();
  guard.resolve.mockReset();
});

describe("token and session identity are bound in one step", () => {
  function signedInAs(id: string) {
    const store = createStore();
    store.set(setSessionAtom, { user: user(id), tokens: tokens(`TOKEN-OF-${id}`) });
    return store;
  }

  it("a token resolved for session A is not used for /me once the session is B: no request, no overwrite", async () => {
    const store = signedInAs("a");
    // The guard answers with A's token, and the session is replaced by B before the shell continues.
    guard.resolve.mockImplementation(async (s) => {
      s.set(clearSessionAtom);
      s.set(setSessionAtom, { user: user("b"), tokens: tokens("TOKEN-OF-b") });
      return "TOKEN-OF-a";
    });
    const me = vi.spyOn(authService, "me").mockResolvedValue({ account: user("a") } as never);

    expect(await bootstrapShell(store as never, new QueryClient())).toBe("ready");
    expect(me).not.toHaveBeenCalled();
    expect(store.get(currentUserAtom)?.id).toBe("b");
    expect(store.get(accessTokenAtom)).toBe("TOKEN-OF-b");
  });

  it("the same pairing check keeps an error of A from clearing B: A's token never reaches /me", async () => {
    const store = signedInAs("a");
    guard.resolve.mockImplementation(async (s) => {
      s.set(clearSessionAtom);
      s.set(setSessionAtom, { user: user("b"), tokens: tokens("TOKEN-OF-b") });
      return "TOKEN-OF-a";
    });
    const me = vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(401, "Invalid credentials"));
    const logout = vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });

    expect(await bootstrapShell(store as never, new QueryClient())).toBe("ready");
    expect(me).not.toHaveBeenCalled();
    expect(logout).not.toHaveBeenCalled();
    expect(store.get(currentUserAtom)?.id).toBe("b");
  });

  it("a token and a session that belong together are served normally", async () => {
    const store = signedInAs("a");
    guard.resolve.mockResolvedValue("TOKEN-OF-a");
    const me = vi.spyOn(authService, "me").mockResolvedValue({ account: user("a-from-me") } as never);
    expect(await bootstrapShell(store as never, new QueryClient())).toBe("ready");
    expect(me).toHaveBeenCalledWith("TOKEN-OF-a");
    expect(store.get(currentUserAtom)?.id).toBe("a-from-me");
  });
});
