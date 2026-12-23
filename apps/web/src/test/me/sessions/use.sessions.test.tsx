/** @vitest-environment jsdom */
// T11 (session persistence): hooks of the device list. Names follow ui.md → Forms: useFormMeReauth, useActionMeSessionEnd, useActionMeSessionEndOthers.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/me/sessions/sessions.service", () => ({
  list: vi.fn(),
  end: vi.fn(),
  endOthers: vi.fn(),
  reauth: vi.fn(),
}));

import * as sessionsService from "@/features/me/sessions/sessions.service";
import { SESSIONS_KEY, sessionsQueries } from "@/features/me/sessions/sessions.queries";
import { useActionMeSessionEnd, useActionMeSessionEndOthers, useFormMeReauth, useMeSessions } from "@/features/me/sessions/use.sessions";

const ID = "7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11";

function makeWrapper() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const invalidate = vi.spyOn(qc, "invalidateQueries");
  const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>;
  return { qc, invalidate, wrapper };
}

afterEach(() => vi.clearAllMocks());

describe("sessionsQueries", () => {
  it("has a stable key under the me.sessions root", () => {
    expect(sessionsQueries.list().queryKey).toEqual([SESSIONS_KEY, "list"]);
  });
});

describe("useMeSessions", () => {
  it("reads the list", async () => {
    const { wrapper } = makeWrapper();
    vi.mocked(sessionsService.list).mockResolvedValueOnce({ items: [], step_up_valid_until: null });
    const { result } = renderHook(() => useMeSessions(), { wrapper });
    await waitFor(() => expect(result.current.data?.step_up_valid_until).toBeNull());
    expect(sessionsService.list).toHaveBeenCalledTimes(1);
  });

  it("does not read the list when disabled (under act-as the card is hidden)", () => {
    const { wrapper } = makeWrapper();
    renderHook(() => useMeSessions(false), { wrapper });
    expect(sessionsService.list).not.toHaveBeenCalled();
  });
});

describe("step-up and end actions", () => {
  it("useFormMeReauth calls reauth and refreshes the list (the window end changes)", async () => {
    const { wrapper, invalidate } = makeWrapper();
    vi.mocked(sessionsService.reauth).mockResolvedValueOnce({ valid_until: "2026-12-23T10:05:00.000Z" });
    const { result } = renderHook(() => useFormMeReauth(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ password: "pw" });
    });
    expect(sessionsService.reauth).toHaveBeenCalledWith({ password: "pw" });
    expect(invalidate).toHaveBeenCalledWith(expect.objectContaining({ queryKey: [SESSIONS_KEY] }));
  });

  it("useActionMeSessionEnd calls end with the ID and refreshes the list", async () => {
    const { wrapper, invalidate } = makeWrapper();
    vi.mocked(sessionsService.end).mockResolvedValueOnce({ ok: true } as never);
    const { result } = renderHook(() => useActionMeSessionEnd(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync(ID);
    });
    expect(sessionsService.end).toHaveBeenCalledWith(ID);
    expect(invalidate).toHaveBeenCalledWith(expect.objectContaining({ queryKey: [SESSIONS_KEY] }));
  });

  it("useActionMeSessionEndOthers calls endOthers and refreshes the list", async () => {
    const { wrapper, invalidate } = makeWrapper();
    vi.mocked(sessionsService.endOthers).mockResolvedValueOnce({ ended: 2 });
    const { result } = renderHook(() => useActionMeSessionEndOthers(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync();
    });
    expect(sessionsService.endOthers).toHaveBeenCalledTimes(1);
    expect(invalidate).toHaveBeenCalledWith(expect.objectContaining({ queryKey: [SESSIONS_KEY] }));
  });

  it("refreshes the list also when the end answers 404 (the session ended already)", async () => {
    const { wrapper, invalidate } = makeWrapper();
    vi.mocked(sessionsService.end).mockRejectedValueOnce(Object.assign(new Error("Not found"), { status: 404 }));
    const { result } = renderHook(() => useActionMeSessionEnd(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync(ID).catch(() => undefined);
    });
    expect(invalidate).toHaveBeenCalledWith(expect.objectContaining({ queryKey: [SESSIONS_KEY] }));
  });
});
