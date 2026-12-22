import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

// The service calls server functions (ADR 0033 §1). The browser never calls the API itself, so the fake is the
// server function and no `fetch` happens here.
const fns = vi.hoisted(() => ({ loginFn: vi.fn(), logoutFn: vi.fn(), shellSessionFn: vi.fn() }));
vi.mock("@/features/auth/auth.functions", () => fns);

import * as authService from "@/features/auth/auth.service";

const USER = { id: "u1", email: "a@b.com", status: "ACTIVE", role: "staff", permissions: [], profile: { first_name: "A", last_name: null, photo: null } };

afterEach(() => {
  vi.clearAllMocks();
  vi.restoreAllMocks();
});

describe("auth.service login", () => {
  it("calls the login server function with the form data and returns the user only", async () => {
    fns.loginFn.mockResolvedValue({ ok: true, user: USER });
    const result = await authService.login({ identifier: "a@b.com", password: "x" });
    expect(fns.loginFn).toHaveBeenCalledWith({ data: { identifier: "a@b.com", password: "x" } });
    expect(result).toEqual({ user: USER });
  });

  it("throws ApiClientError with the status and message of a refused login", async () => {
    fns.loginFn.mockResolvedValue({ ok: false, status: 401, message: "Invalid credentials" });
    const error = await authService.login({ identifier: "a@b.com", password: "x" }).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect(error).toMatchObject({ status: 401, message: "Invalid credentials" });
  });

  it("makes no browser fetch", async () => {
    const fetchSpy = vi.spyOn(globalThis, "fetch");
    fns.loginFn.mockResolvedValue({ ok: true, user: USER });
    await authService.login({ identifier: "a@b.com", password: "x" });
    expect(fetchSpy).not.toHaveBeenCalled();
  });
});

describe("auth.service me", () => {
  it("returns the /me answer of the session", async () => {
    const answer = { account: { id: "u1" } };
    fns.shellSessionFn.mockResolvedValue({ status: "user", me: answer });
    await expect(authService.me()).resolves.toBe(answer);
  });

  it("throws 401 Unauthorized when there is no session", async () => {
    fns.shellSessionFn.mockResolvedValue({ status: "anonymous" });
    await expect(authService.me()).rejects.toMatchObject({ status: 401, message: "Unauthorized" });
  });

  it("throws 401 Invalid credentials for an inactive account", async () => {
    fns.shellSessionFn.mockResolvedValue({ status: "inactive" });
    await expect(authService.me()).rejects.toMatchObject({ status: 401, message: "Invalid credentials" });
  });
});

describe("auth.service logout", () => {
  it("calls the logout server function once", async () => {
    fns.logoutFn.mockResolvedValue({ ok: true });
    await expect(authService.logout()).resolves.toEqual({ ok: true });
    expect(fns.logoutFn).toHaveBeenCalledTimes(1);
  });
});
