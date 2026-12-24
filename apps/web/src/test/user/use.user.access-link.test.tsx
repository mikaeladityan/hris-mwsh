/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => vi.fn(),
  useSearch: () => ({}),
}));
vi.mock("@/features/user/user.service", () => ({ issueAccessLink: vi.fn(), voidAccessLink: vi.fn(), detail: vi.fn() }));

import * as userService from "@/features/user/user.service";
import { USER_DETAIL_KEY } from "@/features/user/user.queries";
import { useAccountLinkStateLoader, useActionAccountLinkIssue, useActionAccountLinkVoid } from "@/features/user/use.user";
import { userQueries } from "@/features/user/user.queries";
import { USER_LIST_KEY } from "@/features/rbac/rbac-keys";

const ID = "33333333-3333-4333-8333-333333333333";
const LINK_ID = "44444444-4444-4444-8444-444444444444";
const TOKEN = "G".repeat(43);
const ISSUED = { link: `https://hris.example/aktivasi#t=${TOKEN}`, purpose: "ACTIVATE" as const, expires_at: "2026-12-31T03:00:00Z", whatsapp_number: null };

function setup() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>;
  return { qc, wrapper };
}

afterEach(() => vi.resetAllMocks());

describe("useAccountLinkStateLoader (UA-AC8)", () => {
  const detail = (extra: Record<string, unknown>) => ({ id: ID, ...extra }) as unknown as Awaited<ReturnType<typeof userService.detail>>;

  it("reads the detail again even when a fresh copy is cached, and returns only the link facts", async () => {
    vi.mocked(userService.detail).mockResolvedValue(
      detail({ link_state: "LIVE", link_id: LINK_ID, link_expires_at: "2026-12-31T03:00:00Z", activated_at: null }),
    );
    const { qc, wrapper } = setup();
    qc.setQueryData(userQueries.detail(ID).queryKey, detail({ link_state: "NONE" }));
    const { result } = renderHook(() => useAccountLinkStateLoader(ID), { wrapper });
    expect(await result.current()).toEqual({ link_state: "LIVE", link_id: LINK_ID, link_expires_at: "2026-12-31T03:00:00Z" });
    expect(vi.mocked(userService.detail).mock.calls).toEqual([[ID]]);
  });

  it("reads NONE and no ids from an older reply that omits the link fields", async () => {
    vi.mocked(userService.detail).mockResolvedValue(detail({}));
    const { wrapper } = setup();
    const { result } = renderHook(() => useAccountLinkStateLoader(ID), { wrapper });
    expect(await result.current()).toEqual({ link_state: "NONE", link_id: null, link_expires_at: null });
  });
});

describe("useActionAccountLinkIssue (user)", () => {
  it("sends the confirmed replace id and refreshes the list and the detail", async () => {
    vi.mocked(userService.issueAccessLink).mockResolvedValue(ISSUED);
    const { qc, wrapper } = setup();
    const invalidate = vi.spyOn(qc, "invalidateQueries");
    const { result } = renderHook(() => useActionAccountLinkIssue(ID), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ replace_link_id: LINK_ID });
    });
    expect(vi.mocked(userService.issueAccessLink).mock.calls).toEqual([[ID, { replace_link_id: LINK_ID }]]);
    expect(invalidate).toHaveBeenCalledWith({ queryKey: USER_LIST_KEY });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: [USER_DETAIL_KEY, ID] });
  });

  it("keeps no link in a query and drops the mutation on unmount (gcTime 0)", async () => {
    vi.mocked(userService.issueAccessLink).mockResolvedValue(ISSUED);
    const { qc, wrapper } = setup();
    const { result, unmount } = renderHook(() => useActionAccountLinkIssue(ID), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({});
    });
    const queries = JSON.stringify(qc.getQueryCache().getAll().map((q) => q.state.data));
    expect(queries).not.toContain(TOKEN);
    expect(queries).not.toContain(ISSUED.link);
    unmount();
    await waitFor(() => expect(qc.getMutationCache().getAll()).toHaveLength(0));
  });
});

describe("useActionAccountLinkIssue (user): mutation cache (AA-BR13)", () => {
  it("returns the link to the caller, and the mutation cache holds no token while the dialog is open", async () => {
    vi.mocked(userService.issueAccessLink).mockResolvedValue(ISSUED);
    const { qc, wrapper } = setup();
    const { result } = renderHook(() => useActionAccountLinkIssue(ID), { wrapper });
    let issued: Awaited<ReturnType<typeof result.current.mutateAsync>> | undefined;
    await act(async () => {
      issued = await result.current.mutateAsync({});
    });
    expect(issued).toEqual(ISSUED);
    const held = JSON.stringify(qc.getMutationCache().getAll().map((m) => ({ data: m.state.data, variables: m.state.variables })));
    expect(qc.getMutationCache().getAll()).toHaveLength(1);
    expect(held).not.toContain(TOKEN);
    expect(held).not.toContain(ISSUED.link);
  });
});

describe("useActionAccountLinkVoid (user)", () => {
  it("sends the link_id of the shown link", async () => {
    vi.mocked(userService.voidAccessLink).mockResolvedValue({ success: true } as never);
    const { wrapper } = setup();
    const { result } = renderHook(() => useActionAccountLinkVoid(ID), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ link_id: LINK_ID });
    });
    expect(vi.mocked(userService.voidAccessLink).mock.calls).toEqual([[ID, LINK_ID]]);
  });
});
