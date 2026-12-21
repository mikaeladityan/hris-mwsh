import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api")>()),
  apiFetch: vi.fn(),
}));

import { apiFetch } from "@/lib/api";
import * as authService from "@/features/auth/auth.service";

const apiFetchMock = vi.mocked(apiFetch);
afterEach(() => vi.clearAllMocks());

describe("auth.service endActAsSession", () => {
  it("sends DELETE /me/act-as/session with the token as the explicit Authorization header", async () => {
    apiFetchMock.mockResolvedValueOnce({ ended: true });

    const result = await authService.endActAsSession("ACT-TOKEN-A");

    expect(result).toEqual({ ended: true });
    expect(apiFetchMock.mock.calls).toEqual([
      ["/me/act-as/session", { method: "DELETE", headers: { Authorization: "Bearer ACT-TOKEN-A" } }],
    ]);
  });
});
