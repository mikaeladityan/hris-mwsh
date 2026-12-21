import { createStore } from "jotai";
import { describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api";
import { resolveAuthToken } from "@/features/auth/auth.guard";
import * as authService from "@/features/auth/auth.service";

describe("resolveAuthToken", () => {
  it("rethrows a 429 from refresh instead of collapsing it to null", async () => {
    vi.spyOn(authService, "refresh").mockRejectedValue(
      new ApiClientError(429, "Too many requests"),
    );

    const err = await resolveAuthToken(createStore()).catch((e) => e);

    expect(err).toBeInstanceOf(ApiClientError);
    expect((err as ApiClientError).status).toBe(429);
  });

  it("collapses a genuine refresh failure (e.g. invalid/expired session) to null", async () => {
    vi.spyOn(authService, "refresh").mockRejectedValue(
      new ApiClientError(401, "Invalid credentials"),
    );

    await expect(resolveAuthToken(createStore())).resolves.toBeNull();
  });
});
