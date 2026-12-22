import { afterEach, describe, expect, it, vi } from "vitest";

const fns = vi.hoisted(() => ({ loginFn: vi.fn(), logoutFn: vi.fn(), shellSessionFn: vi.fn(), actAsMeFn: vi.fn() }));
vi.mock("@/features/auth/auth.functions", () => fns);

import * as authService from "@/features/auth/auth.service";

const HASH = "d395ac524dac9139c469d2b782e9933fe7574b117a28ba61bf44291640ce27ce";
afterEach(() => vi.resetAllMocks());

describe("auth.service logout with push_endpoint_hash (BR40, AC60)", () => {
  it("sends the hash as push_endpoint_hash to logoutFn", async () => {
    fns.logoutFn.mockResolvedValue({ ok: true });
    await expect(authService.logout(HASH)).resolves.toEqual({ ok: true });
    expect(fns.logoutFn.mock.calls).toEqual([[{ data: { push_endpoint_hash: HASH } }]]);
  });

  it("sends no data when the browser has no hash (AC76)", async () => {
    fns.logoutFn.mockResolvedValue({ ok: true });
    await authService.logout();
    expect(fns.logoutFn.mock.calls).toEqual([[]]);
  });
});
