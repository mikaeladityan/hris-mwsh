import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { QueryClient } from "@tanstack/react-query";
import { createStore } from "jotai";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseAuthMeDTO } from "@/features/auth/auth.schema";
import * as authService from "@/features/auth/auth.service";
import {
  isInactiveSessionError,
  refreshMeFeatures,
  resolveShell,
  shellRedirect,
  USER_DATA_CACHE_CONTROL,
  userDataHeaders,
} from "@/features/auth/auth.shell";
import { actAsGenerationAtom, clearSessionAtom, currentUserAtom, setSessionAtom } from "@/features/auth/auth.store";
import type { jotaiStore } from "@/lib/store";

type Store = typeof jotaiStore;

const account = (id: string, features?: Record<string, boolean>): ResponseAuthMeDTO["account"] => ({
  id,
  email: `${id}@example.com`,
  status: "ACTIVE",
  role: "staff",
  permissions: ["user:read"],
  profile: { first_name: "Mika", last_name: null, photo: null },
  created_at: "2026-01-01T00:00:00.000Z",
  ...(features ? { features } : {}),
});

const answer = (id: string, features?: Record<string, boolean>): ResponseAuthMeDTO => ({ account: account(id, features) });

let store: Store;
let queryClient: QueryClient;

beforeEach(() => {
  store = createStore();
  queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
});

afterEach(() => vi.restoreAllMocks());

describe("resolveShell: the SSR guard (BR4, BR16, AC18)", () => {
  it("answers login for a request with no session and loads no user", async () => {
    const me = vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(401, "Unauthorized"));
    expect(await resolveShell(store, queryClient)).toBe("login");
    expect(me).toHaveBeenCalledTimes(1);
    expect(store.get(currentUserAtom)).toBeNull();
  });

  it("answers ready and puts the user into the store when a session exists", async () => {
    vi.spyOn(authService, "me").mockResolvedValue(answer("acc-1"));
    expect(await resolveShell(store, queryClient)).toBe("ready");
    expect(store.get(currentUserAtom)?.id).toBe("acc-1");
  });

  it("reads /me once for the next navigations (static cache), so a click does not call the server again", async () => {
    const me = vi.spyOn(authService, "me").mockResolvedValue(answer("acc-1"));
    await resolveShell(store, queryClient);
    await resolveShell(store, queryClient);
    expect(me).toHaveBeenCalledTimes(1);
  });

  it("answers inactive and clears the user when the account is no longer active", async () => {
    vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(401, "Invalid credentials"));
    store.set(currentUserAtom, account("acc-1") as never);
    expect(await resolveShell(store, queryClient)).toBe("inactive");
    expect(store.get(currentUserAtom)).toBeNull();
  });

  it("rethrows a server error, so the route error page shows instead of a silent logout", async () => {
    vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(503, "down"));
    await expect(resolveShell(store, queryClient)).rejects.toMatchObject({ status: 503 });
  });

  it("does not keep a failed answer: a login that follows reads /me again", async () => {
    const me = vi.spyOn(authService, "me").mockRejectedValueOnce(new ApiClientError(401, "Unauthorized"));
    expect(await resolveShell(store, queryClient)).toBe("login");
    me.mockResolvedValue(answer("acc-1"));
    expect(await resolveShell(store, queryClient)).toBe("ready");
  });
});

describe("resolveShell: a 401 applies only for the session that asked (A2)", () => {
  it("keeps the newer session when a late 401 of an older request arrives", async () => {
    let fail: (error: ApiClientError) => void = () => undefined;
    vi.spyOn(authService, "me").mockReturnValueOnce(new Promise<ResponseAuthMeDTO>((_resolve, reject) => (fail = reject)));
    const pending = resolveShell(store, queryClient);
    // The user signs in as B while the request of session A is still open.
    store.set(setSessionAtom, { user: account("acc-b") as never });
    fail(new ApiClientError(401, "Unauthorized"));
    await pending;
    expect(store.get(currentUserAtom)?.id).toBe("acc-b");
  });

  it("clears the session when the 401 belongs to the current request", async () => {
    vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(401, "Unauthorized"));
    store.set(setSessionAtom, { user: account("acc-a") as never });
    expect(await resolveShell(store, queryClient)).toBe("login");
    expect(store.get(currentUserAtom)).toBeNull();
  });
});

describe("shellRedirect", () => {
  it("sends a signed-out visitor to /login with the page to return to", () => {
    expect(shellRedirect("login", "/user?page=2")).toEqual({ to: "/login", search: { next: "/user?page=2" } });
  });

  it("sends an inactive account to /login with the notice and no next", () => {
    expect(shellRedirect("inactive", "/user")).toEqual({ to: "/login", search: { notice: "inactive" } });
  });
});

describe("isInactiveSessionError", () => {
  it("matches the two inactive answers of the API only", () => {
    expect(isInactiveSessionError(new ApiClientError(401, "Invalid credentials"))).toBe(true);
    expect(isInactiveSessionError(new ApiClientError(403, "Account is not active"))).toBe(true);
    expect(isInactiveSessionError(new ApiClientError(401, "Unauthorized"))).toBe(false);
    expect(isInactiveSessionError(new Error("x"))).toBe(false);
  });
});

describe("Cache-Control of user data (BR16, AC19)", () => {
  it("is private and no-store", () => {
    expect(USER_DATA_CACHE_CONTROL).toBe("private, no-store");
    expect(userDataHeaders()).toEqual({ "Cache-Control": "private, no-store" });
  });

  const routeSource = (file: string) => readFileSync(resolve(__dirname, "../../app", file), "utf8");

  it("is set on the document of the (application) shell and of the sign-in page, and both render on the server", () => {
    for (const file of ["(application)/route.tsx", "(auth)/login.tsx"]) {
      const source = routeSource(file);
      expect(source, file).toContain("headers: userDataHeaders");
      expect(source, file).not.toMatch(/ssr:\s*false/);
    }
  });
});

describe("refreshMeFeatures", () => {
  it("applies the features of a new /me answer and keeps the rest of the user", async () => {
    vi.spyOn(authService, "me").mockResolvedValueOnce(answer("acc-1")).mockResolvedValueOnce(answer("acc-1", { beta: true }));
    await resolveShell(store, queryClient);
    await refreshMeFeatures(store, queryClient);
    expect(store.get(currentUserAtom)?.features).toEqual({ beta: true });
  });

  it("drops an answer of a session that was replaced while the request ran", async () => {
    let release: (value: ResponseAuthMeDTO) => void = () => undefined;
    vi.spyOn(authService, "me")
      .mockResolvedValueOnce(answer("acc-1"))
      .mockReturnValueOnce(new Promise<ResponseAuthMeDTO>((resolveMe) => (release = resolveMe)));
    await resolveShell(store, queryClient);
    const pending = refreshMeFeatures(store, queryClient);
    store.set(clearSessionAtom);
    release(answer("acc-1", { beta: true }));
    await pending;
    expect(store.get(currentUserAtom)).toBeNull();
    expect(store.get(actAsGenerationAtom)).toBeGreaterThan(0);
  });
});
