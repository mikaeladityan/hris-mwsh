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
vi.mock("@/features/employee/employee.service", () => ({
  list: vi.fn(),
  detail: vi.fn(),
  issueAccountLink: vi.fn(),
  voidAccountLink: vi.fn(),
  bulkAccountLinks: vi.fn(),
  previewAccountLinks: vi.fn(),
  selection: vi.fn(),
}));

import * as employeeService from "@/features/employee/employee.service";
import { EMPLOYEE_KEY, EMPLOYEE_LIST_STALE_TIME, employeeQueries } from "@/features/employee/employee.queries";
import {
  EMPLOYEE_LIST_TAKE,
  useAccountLinkStateLoader,
  useActionAccountLinkBulk,
  useActionAccountLinkIssue,
  useActionAccountLinkPreview,
  useActionAccountLinkSelection,
  useActionAccountLinkVoid,
} from "@/features/employee/use.employee";

const ID = "11111111-1111-4111-8111-111111111111";
const LINK_ID = "22222222-2222-4222-8222-222222222222";
const TOKEN = "E".repeat(43);
const TOKEN_LINK = `https://hris.example/aktivasi#t=${TOKEN}`;
const ISSUED = { link: TOKEN_LINK, purpose: "ACTIVATE" as const, expires_at: "2026-12-31T03:00:00Z", whatsapp_number: null };

function setup() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>;
  return { qc, wrapper };
}

afterEach(() => vi.resetAllMocks());

describe("useAccountLinkStateLoader (AA-AC36)", () => {
  const detail = (account: Record<string, unknown> | null) => ({ id: ID, account }) as unknown as Awaited<ReturnType<typeof employeeService.detail>>;

  it("reads the detail again even when a fresh copy is cached, and returns only the link facts", async () => {
    vi.mocked(employeeService.detail).mockResolvedValue(
      detail({ id: "a", link_state: "LIVE", link_id: LINK_ID, link_expires_at: "2026-12-31T03:00:00Z", activated_at: null }),
    );
    const { qc, wrapper } = setup();
    qc.setQueryData(employeeQueries.detail("", ID).queryKey, detail({ id: "a", link_state: "NONE" }));
    const { result } = renderHook(() => useAccountLinkStateLoader(ID), { wrapper });
    const state = await result.current();
    expect(state).toEqual({ link_state: "LIVE", link_id: LINK_ID, link_expires_at: "2026-12-31T03:00:00Z" });
    expect(vi.mocked(employeeService.detail).mock.calls).toEqual([[ID]]);
  });

  it("reads NONE and no ids for an employee with no account", async () => {
    vi.mocked(employeeService.detail).mockResolvedValue(detail(null));
    const { wrapper } = setup();
    const { result } = renderHook(() => useAccountLinkStateLoader(ID), { wrapper });
    expect(await result.current()).toEqual({ link_state: "NONE", link_id: null, link_expires_at: null });
  });
});

describe("useActionAccountLinkIssue (AA-BR13)", () => {
  it("sends no replace id for a first link and replace_link_id for a confirmed state", async () => {
    vi.mocked(employeeService.issueAccountLink).mockResolvedValue(ISSUED);
    const { wrapper } = setup();
    const { result } = renderHook(() => useActionAccountLinkIssue(ID), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({});
    });
    await act(async () => {
      await result.current.mutateAsync({ replace_link_id: LINK_ID });
    });
    expect(vi.mocked(employeeService.issueAccountLink).mock.calls).toEqual([[ID, {}], [ID, { replace_link_id: LINK_ID }]]);
  });

  it("keeps no link in the query cache and drops the mutation when the dialog unmounts (gcTime 0)", async () => {
    vi.mocked(employeeService.issueAccountLink).mockResolvedValue(ISSUED);
    const { qc, wrapper } = setup();
    const { result, unmount } = renderHook(() => useActionAccountLinkIssue(ID), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({});
    });
    expect(JSON.stringify(qc.getQueryCache().getAll().map((q) => q.state.data))).not.toContain("#t=");
    unmount();
    await waitFor(() => expect(qc.getMutationCache().getAll()).toHaveLength(0));
  });

  it("returns the link to the caller, and the mutation cache holds no link while the dialog is open (AA-BR13)", async () => {
    vi.mocked(employeeService.issueAccountLink).mockResolvedValue(ISSUED);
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
    expect(held).not.toContain("#t=");
    expect(held).toContain("ACTIVATE");
  });

  it("gives the link while onSuccess still waits for the refresh, and the cache holds no link then (AA-BR13)", async () => {
    vi.mocked(employeeService.issueAccountLink).mockResolvedValue(ISSUED);
    const { qc, wrapper } = setup();
    // The refresh never ends in this test: the mutation stays in onSuccess.
    vi.spyOn(qc, "invalidateQueries").mockReturnValue(new Promise(() => undefined));
    const { result } = renderHook(() => useActionAccountLinkIssue(ID), { wrapper });
    let issued: Awaited<ReturnType<typeof result.current.mutateAsync>> | undefined;
    await act(async () => {
      issued = await result.current.mutateAsync({});
    });
    expect(issued).toEqual(ISSUED);
    const held = JSON.stringify(qc.getMutationCache().getAll().map((m) => ({ status: m.state.status, data: m.state.data, variables: m.state.variables })));
    expect(held).toContain("pending");
    expect(held).not.toContain(TOKEN);
  });

  it("refreshes the employee reads after a link is made, because the account state changed", async () => {
    vi.mocked(employeeService.issueAccountLink).mockResolvedValue(ISSUED);
    const { qc, wrapper } = setup();
    const invalidate = vi.spyOn(qc, "invalidateQueries");
    const { result } = renderHook(() => useActionAccountLinkIssue(ID), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({});
    });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: EMPLOYEE_KEY });
  });

  it("does not refresh the reads after a failed call", async () => {
    vi.mocked(employeeService.issueAccountLink).mockRejectedValue(new TypeError("Failed to fetch"));
    const { qc, wrapper } = setup();
    const invalidate = vi.spyOn(qc, "invalidateQueries");
    const { result } = renderHook(() => useActionAccountLinkIssue(ID), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({}).catch(() => undefined);
    });
    expect(invalidate).not.toHaveBeenCalled();
  });
});

describe("useActionAccountLinkVoid (AA-AC8)", () => {
  it("sends the link_id of the shown link and refreshes the reads", async () => {
    vi.mocked(employeeService.voidAccountLink).mockResolvedValue({ success: true } as never);
    const { qc, wrapper } = setup();
    const invalidate = vi.spyOn(qc, "invalidateQueries");
    const { result } = renderHook(() => useActionAccountLinkVoid(ID), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ link_id: LINK_ID });
    });
    expect(vi.mocked(employeeService.voidAccountLink).mock.calls).toEqual([[ID, LINK_ID]]);
    expect(invalidate).toHaveBeenCalledWith({ queryKey: EMPLOYEE_KEY });
  });
});

describe("useActionAccountLinkBulk, Preview, Selection", () => {
  const COUNTS = { selected: 1, created: 1, skipped: 0, failed: 0 };

  it("bulk keeps no result in a query and drops the mutation after unmount (AA-AC22)", async () => {
    const created = {
      employee_id: ID,
      employee_number: "MDL1",
      full_name: "Budi Santoso",
      division_name: null,
      phone: null,
      result: "CREATED" as const,
      skip_reason: null,
      purpose: "ACTIVATE" as const,
      expires_at: "2026-12-31T03:00:00Z",
      whatsapp_number: null,
      link: TOKEN_LINK,
    };
    vi.mocked(employeeService.bulkAccountLinks).mockResolvedValue({ items: [created], counts: COUNTS });
    const { qc, wrapper } = setup();
    const { result, unmount } = renderHook(() => useActionAccountLinkBulk(), { wrapper });
    let run: Awaited<ReturnType<typeof result.current.mutateAsync>> | undefined;
    await act(async () => {
      run = await result.current.mutateAsync([ID]);
    });
    expect(run?.items[0]?.link).toBe(TOKEN_LINK);
    expect(vi.mocked(employeeService.bulkAccountLinks).mock.calls).toEqual([[[ID]]]);
    expect(qc.getQueryCache().getAll().filter((q) => q.queryKey[0] !== undefined)).toHaveLength(0);
    unmount();
    await waitFor(() => expect(qc.getMutationCache().getAll()).toHaveLength(0));
  });

  it("preview and selection are mutations too: one request per click, nothing cached", async () => {
    vi.mocked(employeeService.previewAccountLinks).mockResolvedValue({ eligible: 1, items: [{ employee_id: ID, skip_reason: null }] });
    vi.mocked(employeeService.selection).mockResolvedValue({ ids: [ID], total: 1, capped: false });
    const { qc, wrapper } = setup();
    const preview = renderHook(() => useActionAccountLinkPreview(), { wrapper });
    const selection = renderHook(() => useActionAccountLinkSelection(), { wrapper });
    await act(async () => {
      await preview.result.current.mutateAsync([ID]);
      await selection.result.current.mutateAsync({ status: "ACTIVE" });
    });
    expect(vi.mocked(employeeService.previewAccountLinks).mock.calls).toEqual([[[ID]]]);
    expect(vi.mocked(employeeService.selection).mock.calls).toEqual([[{ status: "ACTIVE" }]]);
    expect(qc.getQueryCache().getAll()).toHaveLength(0);
    // gcTime 0: each mutation leaves the cache when its hook unmounts (T22).
    preview.unmount();
    selection.unmount();
    await waitFor(() => expect(qc.getMutationCache().getAll()).toHaveLength(0));
  });
});

describe("employee list mode stays paged (ui.md list modes, Q13)", () => {
  it("keeps page size 25 and staleTime 30 s, and has no bulk query", () => {
    expect(EMPLOYEE_LIST_TAKE).toBe(25);
    expect(EMPLOYEE_LIST_STALE_TIME).toBe(30_000);
    expect(employeeQueries.list("actor", { page: 1, take: 25 }).staleTime).toBe(30_000);
    expect(Object.keys(employeeQueries).filter((key) => /bulk|link|preview|selection/i.test(key))).toEqual([]);
  });
});
