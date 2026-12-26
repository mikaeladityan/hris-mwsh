/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/overtime/overtime.service", () => ({
  myOrders: vi.fn(),
  myOrder: vi.fn(),
  acceptOrder: vi.fn(),
  declineOrder: vi.fn(),
  listOrders: vi.fn(),
  orderDetail: vi.fn(),
  createOrder: vi.fn(),
  cancelOrder: vi.fn(),
  lookupEmployees: vi.fn(),
  previewOrder: vi.fn(),
  listRealizations: vi.fn(),
  realizationDetail: vi.fn(),
  verifyRealization: vi.fn(),
  listHolidayWork: vi.fn(),
  decideHolidayWork: vi.fn(),
}));

import type { AuthUser } from "@/features/auth/auth.schema";
import { currentUserAtom } from "@/features/auth/auth.store";
import { OVERTIME_KEY } from "@/features/overtime/overtime.queries";
import * as overtimeService from "@/features/overtime/overtime.service";
import {
  useFormOvertimeAccept,
  useFormOvertimeHolidayDecision,
  useFormOvertimeVerification,
  useMyOvertimeOrders,
  useOvertimeAcceptSlot,
  useOvertimeEmployeeLookup,
  useOvertimeHolidayDecisionSlot,
  useOvertimeHolidayWork,
  useOvertimeOrderList,
  useOvertimeOrderPreview,
  useOvertimeRealizationList,
  useOvertimeVerificationSlot,
} from "@/features/overtime/use.overtime";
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
    renderHook(() => useMyOvertimeOrders({ chip: "all" }), { wrapper });
    expect(vi.mocked(overtimeService.myOrders)).not.toHaveBeenCalled();
  });

  it("pages by cursor until the last page", async () => {
    const { wrapper } = setup();
    vi.mocked(overtimeService.myOrders)
      .mockResolvedValueOnce({ items: [{ id: "o1" }], next_cursor: "cur-1" } as never)
      .mockResolvedValueOnce({ items: [{ id: "o2" }], next_cursor: null } as never);
    const { result } = renderHook(() => useMyOvertimeOrders({ chip: "active" }), { wrapper });
    await waitFor(() => expect(result.current.hasNextPage).toBe(true));
    await act(async () => {
      await result.current.fetchNextPage();
    });
    await waitFor(() => expect(result.current.hasNextPage).toBe(false));
    expect(vi.mocked(overtimeService.myOrders).mock.calls).toEqual([
      [{ chip: "active", limit: 25 }],
      [{ chip: "active", cursor: "cur-1", limit: 25 }],
    ]);
  });
});

describe("permission-gated reads (skipToken)", () => {
  it("opens the order list for create, approve, or read and for no other key", async () => {
    const denied = setup(user(["overtime:verify"]));
    renderHook(() => useOvertimeOrderList({ page: 1 }), { wrapper: denied.wrapper });
    expect(vi.mocked(overtimeService.listOrders)).not.toHaveBeenCalled();

    for (const key of ["overtime:order:create", "overtime:order:approve", "overtime:read"]) {
      vi.mocked(overtimeService.listOrders).mockClear();
      vi.mocked(overtimeService.listOrders).mockResolvedValue({ items: [] } as never);
      const allowed = setup(user([key]));
      renderHook(() => useOvertimeOrderList({ page: 1 }), { wrapper: allowed.wrapper });
      await waitFor(() => expect(vi.mocked(overtimeService.listOrders).mock.calls).toEqual([[{ page: 1 }]]));
    }
  });

  it("runs the order preview and the employee lookup for the creator key only, and waits for a body or a date", async () => {
    const body = { employee_id: ID, window_start: "2027-03-08T11:00:00.000Z", window_end: "2027-03-08T13:00:00.000Z" };
    const denied = setup(user(["overtime:read"]));
    renderHook(() => useOvertimeOrderPreview(body), { wrapper: denied.wrapper });
    renderHook(() => useOvertimeEmployeeLookup({ work_date: "2027-03-08" }), { wrapper: denied.wrapper });
    expect(vi.mocked(overtimeService.previewOrder)).not.toHaveBeenCalled();
    expect(vi.mocked(overtimeService.lookupEmployees)).not.toHaveBeenCalled();

    const allowed = setup(user(["overtime:order:create"]));
    renderHook(() => useOvertimeOrderPreview(null), { wrapper: allowed.wrapper });
    renderHook(() => useOvertimeEmployeeLookup(undefined), { wrapper: allowed.wrapper });
    expect(vi.mocked(overtimeService.previewOrder)).not.toHaveBeenCalled();
    expect(vi.mocked(overtimeService.lookupEmployees)).not.toHaveBeenCalled();

    vi.mocked(overtimeService.previewOrder).mockResolvedValue({ day_type: "WORKDAY" } as never);
    vi.mocked(overtimeService.lookupEmployees).mockResolvedValue({ items: [] } as never);
    renderHook(() => useOvertimeOrderPreview(body), { wrapper: allowed.wrapper });
    renderHook(() => useOvertimeEmployeeLookup({ work_date: "2027-03-08" }), { wrapper: allowed.wrapper });
    await waitFor(() => expect(vi.mocked(overtimeService.previewOrder).mock.calls).toEqual([[body]]));
    await waitFor(() => expect(vi.mocked(overtimeService.lookupEmployees).mock.calls).toEqual([[{ work_date: "2027-03-08" }]]));
  });

  it("opens the realization list for verify or read only", async () => {
    const denied = setup(user(["overtime:order:create"]));
    renderHook(() => useOvertimeRealizationList({ tab: "pending" }), { wrapper: denied.wrapper });
    expect(vi.mocked(overtimeService.listRealizations)).not.toHaveBeenCalled();

    vi.mocked(overtimeService.listRealizations).mockResolvedValue({ items: [] } as never);
    const allowed = setup(user(["overtime:verify"]));
    renderHook(() => useOvertimeRealizationList({ tab: "pending" }), { wrapper: allowed.wrapper });
    await waitFor(() => expect(vi.mocked(overtimeService.listRealizations).mock.calls).toEqual([[{ tab: "pending" }]]));

    // A holder of `overtime:read` alone opens the list too (tofe-r1-s50-F4).
    vi.mocked(overtimeService.listRealizations).mockClear();
    const reader = setup(user(["overtime:read"]));
    renderHook(() => useOvertimeRealizationList({ tab: "done" }), { wrapper: reader.wrapper });
    await waitFor(() => expect(vi.mocked(overtimeService.listRealizations).mock.calls).toEqual([[{ tab: "done" }]]));
  });

  it("opens the holiday work list for holiday-work:validate or read only", async () => {
    const denied = setup(user(["overtime:verify"]));
    renderHook(() => useOvertimeHolidayWork({ tab: "pending" }), { wrapper: denied.wrapper });
    expect(vi.mocked(overtimeService.listHolidayWork)).not.toHaveBeenCalled();

    vi.mocked(overtimeService.listHolidayWork).mockResolvedValue({ items: [] } as never);
    const allowed = setup(user(["overtime:holiday-work:validate"]));
    renderHook(() => useOvertimeHolidayWork({ tab: "pending" }), { wrapper: allowed.wrapper });
    await waitFor(() => expect(vi.mocked(overtimeService.listHolidayWork).mock.calls).toEqual([[{ tab: "pending" }]]));

    // A holder of `overtime:read` alone opens the list too (tofe-r1-s50-F4).
    vi.mocked(overtimeService.listHolidayWork).mockClear();
    const reader = setup(user(["overtime:read"]));
    renderHook(() => useOvertimeHolidayWork({ tab: "done" }), { wrapper: reader.wrapper });
    await waitFor(() => expect(vi.mocked(overtimeService.listHolidayWork).mock.calls).toEqual([[{ tab: "done" }]]));
  });
});

describe("accept write (idempotency, S11)", () => {
  const body = { expected_version: 3 };

  it("sends a UUID key with the id and marks the root stale without a fetch", async () => {
    const { qc, wrapper } = setup();
    const spy = vi.spyOn(qc, "invalidateQueries");
    vi.mocked(overtimeService.acceptOrder).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useFormOvertimeAccept(useOvertimeAcceptSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, body });
    });
    const calls = vi.mocked(overtimeService.acceptOrder).mock.calls;
    expect(calls[0][0]).toBe(ID);
    expect(calls[0][1]).toMatchObject({ ...body, idempotency_key: expect.stringMatching(UUID) });
    expect(spy).toHaveBeenCalledWith({ queryKey: [...OVERTIME_KEY], type: "all", refetchType: "none" });
  });

  it("keeps the uncertain attempt after a lost answer and resends the same key and payload", async () => {
    const { wrapper } = setup();
    vi.mocked(overtimeService.acceptOrder).mockRejectedValueOnce(new Error("network")).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useFormOvertimeAccept(useOvertimeAcceptSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, body }).catch(() => undefined);
    });
    await waitFor(() => expect(result.current.uncertain).toBe(true));
    await act(async () => {
      await result.current.resend();
    });
    const calls = vi.mocked(overtimeService.acceptOrder).mock.calls;
    expect(calls).toHaveLength(2);
    expect(calls[1]).toEqual(calls[0]);
  });

  it("does not turn a confirmed 409 ORDER_STARTED into an uncertain state", async () => {
    const { wrapper } = setup();
    vi.mocked(overtimeService.acceptOrder).mockRejectedValueOnce(
      new ApiClientError(409, "Perintah sudah dimulai", { success: false, code: "ORDER_STARTED", message: "Perintah sudah dimulai" }),
    );
    const { result } = renderHook(() => useFormOvertimeAccept(useOvertimeAcceptSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, body }).catch(() => undefined);
    });
    expect(result.current.uncertain).toBe(false);
  });
});

describe("verification write", () => {
  it("sends expected_revision and a UUID key", async () => {
    const { wrapper } = setup();
    vi.mocked(overtimeService.verifyRealization).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useFormOvertimeVerification(useOvertimeVerificationSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, body: { verified_minutes: 90, expected_revision: 0, reason: "Istirahat" } });
    });
    const calls = vi.mocked(overtimeService.verifyRealization).mock.calls;
    expect(calls[0][0]).toBe(ID);
    expect(calls[0][1]).toMatchObject({
      verified_minutes: 90,
      expected_revision: 0,
      reason: "Istirahat",
      idempotency_key: expect.stringMatching(UUID),
    });
  });
});

describe("holiday work decision write", () => {
  it("sends expected_proposal_revision with the decision and a UUID key", async () => {
    const { wrapper } = setup();
    vi.mocked(overtimeService.decideHolidayWork).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useFormOvertimeHolidayDecision(useOvertimeHolidayDecisionSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, body: { decision: "APPROVE", expected_proposal_revision: 4 } });
    });
    const calls = vi.mocked(overtimeService.decideHolidayWork).mock.calls;
    expect(calls[0][0]).toBe(ID);
    expect(calls[0][1]).toMatchObject({ decision: "APPROVE", expected_proposal_revision: 4, idempotency_key: expect.stringMatching(UUID) });
  });

  it("reloads the leave balances after a decision, because an approval can add a comp credit (tofe-r1-s21-F3)", async () => {
    const { qc, wrapper } = setup();
    const spy = vi.spyOn(qc, "invalidateQueries");
    vi.mocked(overtimeService.decideHolidayWork).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useFormOvertimeHolidayDecision(useOvertimeHolidayDecisionSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, body: { decision: "APPROVE", expected_proposal_revision: 4 } });
    });
    const keys = spy.mock.calls.map((call) => call[0]?.queryKey);
    expect(keys).toContainEqual(["leave"]);
    expect(keys).toContainEqual([...OVERTIME_KEY]);
  });

  it("keeps the uncertain attempt through a 429 on the resend, then resends the first key and payload again (tofe-r1-s50-F3)", async () => {
    const { wrapper } = setup();
    vi.mocked(overtimeService.decideHolidayWork)
      .mockRejectedValueOnce(new Error("network"))
      .mockRejectedValueOnce(new ApiClientError(429, "Terlalu banyak permintaan", { success: false, code: "RATE_LIMITED", message: "Terlalu banyak permintaan" }))
      .mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useFormOvertimeHolidayDecision(useOvertimeHolidayDecisionSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, body: { decision: "APPROVE", expected_proposal_revision: 4 } }).catch(() => undefined);
    });
    await waitFor(() => expect(result.current.uncertain).toBe(true));
    await act(async () => {
      await result.current.resend().catch(() => undefined);
    });
    expect(result.current.uncertain).toBe(true);
    await act(async () => {
      await result.current.resend();
    });
    const calls = vi.mocked(overtimeService.decideHolidayWork).mock.calls;
    expect(calls).toHaveLength(3);
    expect(calls[1]).toEqual(calls[0]);
    expect(calls[2]).toEqual(calls[0]);
    await waitFor(() => expect(result.current.uncertain).toBe(false));
  });

  it("treats a confirmed 409 STALE_PROPOSAL as a failure, not as a lost answer", async () => {
    const { wrapper } = setup();
    vi.mocked(overtimeService.decideHolidayWork).mockRejectedValueOnce(
      new ApiClientError(409, "Usulan berubah", { success: false, code: "STALE_PROPOSAL", message: "Usulan berubah" }),
    );
    const { result } = renderHook(() => useFormOvertimeHolidayDecision(useOvertimeHolidayDecisionSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, body: { decision: "APPROVE", expected_proposal_revision: 3 } }).catch(() => undefined);
    });
    expect(result.current.uncertain).toBe(false);
  });
});
