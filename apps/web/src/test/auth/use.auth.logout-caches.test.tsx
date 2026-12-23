/** @vitest-environment jsdom */
// BR49, AC72: the logout clears every Cache Storage entry of the origin, also when the server step fails.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

const navigateMock = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => navigateMock,
}));
vi.mock("@/features/me/notification/push-browser", () => ({ dropPushSubscription: vi.fn(async () => undefined) }));
vi.mock("@/lib/clear-origin-caches", () => ({ clearOriginCaches: vi.fn(async () => undefined) }));

import * as authService from "@/features/auth/auth.service";
import { useActionAuth } from "@/features/auth/use.auth";
import { ApiClientError } from "@/lib/api-error";
import { clearOriginCaches } from "@/lib/clear-origin-caches";

function setup() {
  const store = createStore();
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={qc}>
      <JotaiProvider store={store}>{children}</JotaiProvider>
    </QueryClientProvider>
  );
  return { wrapper };
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe("logout and Cache Storage (BR49, AC72)", () => {
  it("clears the caches of the origin after a successful logout", async () => {
    vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });
    const { wrapper } = setup();
    const { result } = renderHook(() => useActionAuth(), { wrapper });
    result.current.logout.mutate();
    await waitFor(() => expect(result.current.logout.isSuccess).toBe(true));
    expect(clearOriginCaches).toHaveBeenCalledTimes(1);
  });

  it("clears them also when the server step fails: the tab ends its own state in every case", async () => {
    vi.spyOn(authService, "logout").mockRejectedValue(new ApiClientError(500, "boom"));
    const { wrapper } = setup();
    const { result } = renderHook(() => useActionAuth(), { wrapper });
    result.current.logout.mutate();
    await waitFor(() => expect(result.current.logout.isError).toBe(true));
    expect(clearOriginCaches).toHaveBeenCalledTimes(1);
  });
});
