/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/auth/auth.service", () => ({ redeemLink: vi.fn(), login: vi.fn(), logout: vi.fn(), me: vi.fn(), meOfActAs: vi.fn() }));

import * as authService from "@/features/auth/auth.service";
import { useFormAuthLinkRedeem } from "@/features/auth/use.auth";

const REQUEST = { token: "C".repeat(43), password: "Abcdef1!" };

function setup() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>;
  return { qc, wrapper };
}

afterEach(() => vi.resetAllMocks());

describe("useFormAuthLinkRedeem (AA-BR7)", () => {
  it("sends the request once and returns the answer", async () => {
    vi.mocked(authService.redeemLink).mockResolvedValue({ purpose: "ACTIVATE", account_active: false });
    const { wrapper } = setup();
    const { result } = renderHook(() => useFormAuthLinkRedeem(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync(REQUEST);
    });
    expect(vi.mocked(authService.redeemLink).mock.calls).toEqual([[REQUEST]]);
    await waitFor(() => expect(result.current.data).toEqual({ purpose: "ACTIVATE", account_active: false }));
  });

  it("does not retry a failed send", async () => {
    vi.mocked(authService.redeemLink).mockRejectedValue(new TypeError("Failed to fetch"));
    const { wrapper } = setup();
    const { result } = renderHook(() => useFormAuthLinkRedeem(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync(REQUEST).catch(() => undefined);
    });
    expect(authService.redeemLink).toHaveBeenCalledTimes(1);
  });

  it("keeps no token or password in the mutation cache once the page stops observing it (gcTime 0)", async () => {
    vi.mocked(authService.redeemLink).mockResolvedValue({ purpose: "ACTIVATE", account_active: true });
    const { qc, wrapper } = setup();
    const { result, unmount } = renderHook(() => useFormAuthLinkRedeem(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync(REQUEST);
    });
    unmount();
    await waitFor(() => expect(qc.getMutationCache().getAll()).toHaveLength(0));
    expect(qc.getQueryCache().getAll()).toHaveLength(0);
  });
});
