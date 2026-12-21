import { describe, expect, it, vi } from "vitest";
import { dedupRefresh } from "@/features/auth/auth.refresh-lock";
import type { ResponseRefreshDTO } from "@/features/auth/auth.schema";

const tokens: ResponseRefreshDTO = {
  accountId: "a",
  accessToken: "a",
  refreshToken: "r",
  accessTokenExpiresIn: 60,
  refreshTokenExpiresIn: 600,
};

// Vitest = node env → isServer === true → dedup is bypassed so concurrent SSR
// requests never share one user's rotated tokens with another.
describe("dedupRefresh (server bypass)", () => {
  it("invokes run() for every call instead of sharing one in-flight promise", async () => {
    const run = vi.fn(async () => tokens);

    const session = { key: "0|", isCurrent: () => true };
    await Promise.all([dedupRefresh(run, session), dedupRefresh(run, session)]);

    expect(run).toHaveBeenCalledTimes(2);
  });
});
