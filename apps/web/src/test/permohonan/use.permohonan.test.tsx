/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/permohonan/permohonan.service", () => ({
  meFormOptions: vi.fn(),
  meCreate: vi.fn(),
  meList: vi.fn(),
  meDetail: vi.fn(),
  meCancel: vi.fn(),
  meCancellation: vi.fn(),
  inbox: vi.fn(),
  overtimeOrderDetail: vi.fn(),
  decideOvertimeOrder: vi.fn(),
  listRequests: vi.fn(),
  detail: vi.fn(),
  decide: vi.fn(),
  formOptions: vi.fn(),
  createOnBehalf: vi.fn(),
  lookupEmployees: vi.fn(),
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { PERMOHONAN_KEY } from "@/features/permohonan/permohonan.queries";
import * as permohonanService from "@/features/permohonan/permohonan.service";
import {
  useFormPermohonanCancel,
  useFormPermohonanDecision,
  useFormPermohonanOvertimeDecision,
  useMyPermohonanRequests,
  usePermohonanCancelSlot,
  usePermohonanDecisionSlot,
  usePermohonanInbox,
  usePermohonanList,
  usePermohonanOvertimeDecisionSlot,
} from "@/features/permohonan/use.permohonan";
import { ApiClientError } from "@/lib/api-error";

const ID = "11111111-1111-4111-8111-111111111111";
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

const user = (permissions: string[]): AuthUser => ({
  id: "u1",
  email: "a@b.com",
  status: "ACTIVE",
  role: "STAFF",
  permissions,
  profile: { first_name: "Mika", last_name: null, photo: null },
});

function setup(account: AuthUser | null = user([])) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const store = createStore();
  if (account) store.set(currentUserAtom, account);
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={qc}>
      <JotaiProvider store={store}>{children}</JotaiProvider>
    </QueryClientProvider>
  );
  return { qc, wrapper };
}

afterEach(() => vi.resetAllMocks());

describe("own list (no permission key)", () => {
  it("sends no request before the account is known", () => {
    const { wrapper } = setup(null);
    renderHook(() => useMyPermohonanRequests({}), { wrapper });
    expect(vi.mocked(permohonanService.meList)).not.toHaveBeenCalled();
  });

  it("pages by page number until the total is reached", async () => {
    const { wrapper } = setup();
    vi.mocked(permohonanService.meList)
      .mockResolvedValueOnce({ items: [{ id: "r1" }], page: 1, take: 25, total: 26 } as never)
      .mockResolvedValueOnce({ items: [{ id: "r2" }], page: 2, take: 25, total: 26 } as never);
    const { result } = renderHook(() => useMyPermohonanRequests({ status: "PENDING" }), { wrapper });
    await waitFor(() => expect(result.current.hasNextPage).toBe(true));
    await act(async () => {
      await result.current.fetchNextPage();
    });
    await waitFor(() => expect(result.current.hasNextPage).toBe(false));
    expect(vi.mocked(permohonanService.meList).mock.calls).toEqual([
      [{ status: "PENDING", page: 1, take: 25 }],
      [{ status: "PENDING", page: 2, take: 25 }],
    ]);
  });
});

describe("permission-gated reads (skipToken)", () => {
  it("opens the queue for any one of the four keys and for no other key", async () => {
    const denied = setup(user(["permohonan:read"]));
    renderHook(() => usePermohonanInbox({}), { wrapper: denied.wrapper });
    expect(vi.mocked(permohonanService.inbox)).not.toHaveBeenCalled();

    for (const key of ["permohonan:approve", "permohonan:hr-step:approve", "overtime:order:approve", "overtime:hr-step:approve"]) {
      vi.mocked(permohonanService.inbox).mockClear();
      vi.mocked(permohonanService.inbox).mockResolvedValue({ items: [], partial: false } as never);
      const allowed = setup(user([key]));
      renderHook(() => usePermohonanInbox({ tab: "waiting" }), { wrapper: allowed.wrapper });
      await waitFor(() => expect(vi.mocked(permohonanService.inbox).mock.calls).toEqual([[{ tab: "waiting" }]]));
    }
  });

  it("opens the team tab for permohonan:approve only", async () => {
    const hrOnly = setup(user(["permohonan:hr-step:approve"]));
    renderHook(() => usePermohonanInbox({ tab: "team" }), { wrapper: hrOnly.wrapper });
    expect(vi.mocked(permohonanService.inbox)).not.toHaveBeenCalled();

    vi.mocked(permohonanService.inbox).mockResolvedValue({ items: [], partial: false } as never);
    const approver = setup(user(["permohonan:approve"]));
    renderHook(() => usePermohonanInbox({ tab: "team" }), { wrapper: approver.wrapper });
    await waitFor(() => expect(vi.mocked(permohonanService.inbox).mock.calls).toEqual([[{ tab: "team" }]]));
  });

  it("gates the HR list on permohonan:read", async () => {
    const denied = setup(user(["permohonan:approve"]));
    renderHook(() => usePermohonanList({ page: 1 }), { wrapper: denied.wrapper });
    expect(vi.mocked(permohonanService.listRequests)).not.toHaveBeenCalled();

    vi.mocked(permohonanService.listRequests).mockResolvedValue({ items: [] } as never);
    const allowed = setup(user(["permohonan:read"]));
    renderHook(() => usePermohonanList({ page: 1 }), { wrapper: allowed.wrapper });
    await waitFor(() => expect(vi.mocked(permohonanService.listRequests).mock.calls).toEqual([[{ page: 1 }]]));
  });
});

describe("decision write (idempotency, S11)", () => {
  const body = { decision: "APPROVE", step_order: 1 } as const;

  it("sends a UUID key with the id and marks the root stale without a fetch", async () => {
    const { qc, wrapper } = setup();
    const spy = vi.spyOn(qc, "invalidateQueries");
    vi.mocked(permohonanService.decide).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useFormPermohonanDecision(usePermohonanDecisionSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, body });
    });
    const calls = vi.mocked(permohonanService.decide).mock.calls;
    expect(calls[0][0]).toBe(ID);
    expect(calls[0][1]).toMatchObject({ ...body, idempotency_key: expect.stringMatching(UUID) });
    expect(spy).toHaveBeenCalledWith({ queryKey: [...PERMOHONAN_KEY], type: "all", refetchType: "none" });
  });

  it("keeps the uncertain attempt after a lost answer and resends the same key and payload", async () => {
    const { wrapper } = setup();
    vi.mocked(permohonanService.decide).mockRejectedValueOnce(new Error("network")).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useFormPermohonanDecision(usePermohonanDecisionSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, body }).catch(() => undefined);
    });
    await waitFor(() => expect(result.current.uncertain).toBe(true));
    await act(async () => {
      await result.current.resend();
    });
    const calls = vi.mocked(permohonanService.decide).mock.calls;
    expect(calls).toHaveLength(2);
    expect(calls[1]).toEqual(calls[0]);
  });

  it("does not turn a confirmed 409 STALE_STEP into an uncertain state", async () => {
    const { wrapper } = setup();
    vi.mocked(permohonanService.decide).mockRejectedValueOnce(
      new ApiClientError(409, "Langkah berubah", { success: false, code: "STALE_STEP", message: "Langkah berubah" }),
    );
    const { result } = renderHook(() => useFormPermohonanDecision(usePermohonanDecisionSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, body }).catch(() => undefined);
    });
    expect(result.current.uncertain).toBe(false);
  });

  it("decides an overtime order item through its own service function", async () => {
    const { wrapper } = setup();
    vi.mocked(permohonanService.decideOvertimeOrder).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useFormPermohonanOvertimeDecision(usePermohonanOvertimeDecisionSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, body });
    });
    expect(vi.mocked(permohonanService.decide)).not.toHaveBeenCalled();
    expect(vi.mocked(permohonanService.decideOvertimeOrder).mock.calls[0][0]).toBe(ID);
    expect(vi.mocked(permohonanService.decideOvertimeOrder).mock.calls[0][1]).toMatchObject({
      ...body,
      idempotency_key: expect.stringMatching(UUID),
    });
  });
});

describe("cancel write", () => {
  it("sends the key as the body", async () => {
    const { wrapper } = setup();
    vi.mocked(permohonanService.meCancel).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useFormPermohonanCancel(usePermohonanCancelSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID });
    });
    expect(vi.mocked(permohonanService.meCancel).mock.calls).toEqual([[ID, { idempotency_key: expect.stringMatching(UUID) }]]);
  });
});
