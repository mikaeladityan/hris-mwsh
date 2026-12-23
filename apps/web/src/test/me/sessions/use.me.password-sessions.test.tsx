/** @vitest-environment jsdom */
// T12 (session persistence): after a password change the other sessions ended, so the cached device list is stale (SP-BR10).
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook } from "@testing-library/react";
import { Provider, createStore } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/me/me.service", () => ({
  getProfile: vi.fn(),
  updateProfile: vi.fn(),
  changePassword: vi.fn(),
  uploadPhoto: vi.fn(),
  deletePhoto: vi.fn(),
}));

import { SESSIONS_KEY } from "@/features/me/sessions/sessions.queries";
import * as meService from "@/features/me/me.service";
import { useFormChangePassword } from "@/features/me/change-password/use.change-password";
import { useFormMe } from "@/features/me/use.me";

function wrapper() {
  const qc = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
  const invalidate = vi.spyOn(qc, "invalidateQueries");
  const component = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={qc}>
      <Provider store={createStore()}>{children}</Provider>
    </QueryClientProvider>
  );
  return { invalidate, component };
}

afterEach(() => vi.clearAllMocks());

describe("password change refreshes the device list", () => {
  it("useFormMe.changePassword invalidates the sessions root key", async () => {
    vi.mocked(meService.changePassword).mockResolvedValue(undefined);
    const { invalidate, component } = wrapper();
    const { result } = renderHook(() => useFormMe(), { wrapper: component });
    await act(async () => {
      await result.current.changePassword.mutateAsync({ current_password: "a", new_password: "b" });
    });
    expect(invalidate).toHaveBeenCalledWith(expect.objectContaining({ queryKey: [SESSIONS_KEY] }));
  });

  it("useFormChangePassword invalidates the sessions root key too", async () => {
    vi.mocked(meService.changePassword).mockResolvedValue(undefined);
    const { invalidate, component } = wrapper();
    const { result } = renderHook(() => useFormChangePassword(), { wrapper: component });
    await act(async () => {
      await result.current.changePassword.mutateAsync({ current_password: "a", new_password: "b" });
    });
    expect(invalidate).toHaveBeenCalledWith(expect.objectContaining({ queryKey: [SESSIONS_KEY] }));
  });
});
