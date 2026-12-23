// @vitest-environment jsdom
// T36: the flag `must_change_password` (employee BR23, E-AC36). The guard is UX only: the API answers 403
// PASSWORD_CHANGE_REQUIRED for every route except the allowlist, and that answer stays the authority.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { QueryClient } from "@tanstack/react-query";
import { createStore } from "jotai";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { registerAuthHandlers } from "@/features/auth/auth.handlers";
import type { AuthUser, ResponseAuthMeDTO } from "@/features/auth/auth.schema";
import { authQueries } from "@/features/auth/auth.queries";
import * as authService from "@/features/auth/auth.service";
import { markPasswordChanged, resolveShell, shellRedirect } from "@/features/auth/auth.shell";
import { beginActAsAtom, currentUserAtom, setSessionAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import { unwrapBff, type BffResult, type Json } from "@/lib/bff-result";
import { jotaiStore } from "@/lib/store";

const account = (flag: boolean | undefined, id = "acc-1"): ResponseAuthMeDTO["account"] => ({
  id,
  email: `${id}@example.com`,
  status: "ACTIVE",
  role: "staff",
  permissions: [],
  profile: { first_name: "Mika", last_name: null, photo: null },
  created_at: "2026-01-01T00:00:00.000Z",
  // An account with an employee: its password page is in the employee shell (BR26). The account without one is in shell.landing.test.ts.
  employee_id: "0198f0c2-7a1e-7c3b-9d1e-2f6a8b4c5d70",
  ...(flag === undefined ? {} : { must_change_password: flag }),
});
const answer = (flag: boolean | undefined, id?: string): ResponseAuthMeDTO => ({ account: account(flag, id) });

let store: ReturnType<typeof createStore>;
let queryClient: QueryClient;

beforeEach(() => {
  store = createStore();
  queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("resolveShell with the flag (E-AC36 UI side, BR23)", () => {
  it("sends a flagged session on another path to the change-password outcome", async () => {
    vi.spyOn(authService, "me").mockResolvedValue(answer(true));
    expect(await resolveShell(store, queryClient, "/employee")).toBe("change-password");
    expect(store.get(currentUserAtom)?.must_change_password).toBe(true);
  });

  it("keeps a flagged session on /me/change-password: no redirect loop", async () => {
    vi.spyOn(authService, "me").mockResolvedValue(answer(true));
    expect(await resolveShell(store, queryClient, "/me/change-password")).toBe("ready");
  });

  it("does not trap an unflagged session on /me/change-password or elsewhere", async () => {
    vi.spyOn(authService, "me").mockResolvedValue(answer(false));
    expect(await resolveShell(store, queryClient, "/me/change-password")).toBe("ready");
    expect(await resolveShell(store, queryClient, "/employee")).toBe("ready");
  });

  it("treats an answer without the field as unflagged (older API)", async () => {
    vi.spyOn(authService, "me").mockResolvedValue(answer(undefined));
    expect(await resolveShell(store, queryClient, "/employee")).toBe("ready");
  });

  it("treats a flagged session as flagged when the caller gives no path", async () => {
    vi.spyOn(authService, "me").mockResolvedValue(answer(true));
    expect(await resolveShell(store, queryClient)).toBe("change-password");
  });

  it("does not trap an admin during act-as when the target holds the flag", async () => {
    store.set(beginActAsAtom, {
      user: { ...(account(false, "own") as AuthUser), id: "t1" },
      session: {
        target: { id: "t1", email: "t@example.test", name: "T" },
        started_at: "2026-12-21T09:00:00.000Z",
        expires_at: "2026-12-21T10:00:00.000Z",
      },
    });
    vi.spyOn(authService, "meOfActAs").mockResolvedValue(answer(true, "t1"));
    expect(await resolveShell(store, queryClient, "/employee")).toBe("ready");
  });
});

describe("shellRedirect for the change-password outcome", () => {
  it("goes to the fixed path and never copies the current path into the target (FS04)", () => {
    expect(shellRedirect("change-password", "/employee?search=budi")).toEqual({ to: "/me/change-password" });
  });
});

const fail = (status: number, message: string, body?: Json): BffResult<Json> => ({ ok: false, status, message, body });
const USER: AuthUser = {
  id: "own",
  email: "own@example.test",
  status: "ACTIVE",
  role: "staff",
  permissions: [],
  profile: { first_name: "O", last_name: null, photo: null },
  employee_id: "0198f0c2-7a1e-7c3b-9d1e-2f6a8b4c5d70",
};

describe("the API answer PASSWORD_CHANGE_REQUIRED redirects to /me/change-password (E-AC36)", () => {
  beforeEach(() => {
    registerAuthHandlers();
    jotaiStore.set(setSessionAtom, { user: USER });
  });

  it("marks the user, keeps the session, loads /me/change-password, and still throws the API error", () => {
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, pathname: "/employee", assign });

    expect(() => unwrapBff(fail(403, "Ganti kata sandi", { code: "PASSWORD_CHANGE_REQUIRED" }))).toThrow(ApiClientError);

    expect(assign).toHaveBeenCalledWith("/me/change-password");
    expect(jotaiStore.get(currentUserAtom)).toMatchObject({ id: "own", must_change_password: true });
  });

  it("does not reload when the tab is on /me/change-password already", () => {
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, pathname: "/me/change-password", assign });
    expect(() => unwrapBff(fail(403, "x", { code: "PASSWORD_CHANGE_REQUIRED" }))).toThrow(ApiClientError);
    expect(assign).not.toHaveBeenCalled();
  });

  it("AC59: an account without an employee_id goes to /account/change-password", () => {
    jotaiStore.set(setSessionAtom, { user: { ...USER, employee_id: null } });
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, pathname: "/employee", assign });

    expect(() => unwrapBff(fail(403, "Ganti kata sandi", { code: "PASSWORD_CHANGE_REQUIRED" }))).toThrow(ApiClientError);

    expect(assign).toHaveBeenCalledWith("/account/change-password");
  });

  it("ignores a 403 with another code", () => {
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, pathname: "/employee", assign });
    expect(() => unwrapBff(fail(403, "Forbidden", { code: "FORBIDDEN" }))).toThrow(ApiClientError);
    expect(assign).not.toHaveBeenCalled();
    expect(jotaiStore.get(currentUserAtom)?.must_change_password).toBeUndefined();
  });
});

describe("markPasswordChanged (used after PATCH /me/password)", () => {
  it("clears the flag in the store and in the cached /me answer, so the guard does not send the user back", async () => {
    const me = vi.spyOn(authService, "me").mockResolvedValue(answer(true));
    await resolveShell(store, queryClient, "/me/change-password");

    markPasswordChanged(store, queryClient);

    expect(store.get(currentUserAtom)?.must_change_password).toBe(false);
    expect(queryClient.getQueryData(authQueries.me(null).queryKey)).toMatchObject({ account: { must_change_password: false } });
    expect(await resolveShell(store, queryClient, "/employee")).toBe("ready");
    expect(me).toHaveBeenCalledTimes(1);
  });
});

describe("the shell route passes the pathname to the guard", () => {
  it("route.tsx hands location.pathname to resolveShell", () => {
    const source = readFileSync(resolve(__dirname, "../../app/(application)/route.tsx"), "utf8");
    expect(source).toContain("resolveShell(context.store, context.queryClient, location.pathname)");
  });
});
