// T12 (session persistence): the shell guard carries the reason of an ended session to the login page (SP-BR17, SP-AC19; FS04).
import { QueryClient } from "@tanstack/react-query";
import { createStore } from "jotai";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import * as authService from "@/features/auth/auth.service";
import { resolveShell, shellRedirect } from "@/features/auth/auth.shell";

const run = () => resolveShell(createStore(), new QueryClient({ defaultOptions: { queries: { retry: false } } }));

afterEach(() => vi.restoreAllMocks());

describe("resolveShell with a reason notice", () => {
  it.each(["idle", "expired", "ended", "password_changed", "security"])("a 401 with notice %s answers session-ended:%s", async (notice) => {
    vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(401, "Unauthorized", { notice }));
    expect(await run()).toBe(`session-ended:${notice}`);
  });

  it("a 401 without a notice still answers login", async () => {
    vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(401, "Unauthorized"));
    expect(await run()).toBe("login");
  });

  it("ignores a notice that is not one of the five fixed values (no server text in the URL)", async () => {
    vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(401, "Unauthorized", { notice: "https://evil.example" }));
    expect(await run()).toBe("login");
    vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(401, "Unauthorized", { notice: "inactive" }));
    expect(await run()).toBe("login");
  });

  it("the inactive account keeps its own outcome", async () => {
    vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(401, "Invalid credentials", { notice: "idle" }));
    expect(await run()).toBe("inactive");
  });
});

describe("shellRedirect for a session-ended outcome", () => {
  it("goes to /login with the notice enum and the relative target", () => {
    expect(shellRedirect("session-ended:idle", "/user?page=2")).toEqual({ to: "/login", search: { notice: "idle", next: "/user?page=2" } });
    expect(shellRedirect("session-ended:security", "/")).toEqual({ to: "/login", search: { notice: "security", next: "/" } });
  });

  it("keeps the redirect of login and inactive", () => {
    expect(shellRedirect("login", "/user")).toEqual({ to: "/login", search: { next: "/user" } });
    expect(shellRedirect("inactive", "/user")).toEqual({ to: "/login", search: { notice: "inactive" } });
  });
});
