/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi, type Mock } from "vitest";

vi.mock("@/features/leave/leave.service", () => ({
  myBalances: vi.fn(),
  myLedger: vi.fn(),
  listBalances: vi.fn(),
  balanceDetail: vi.fn(),
  balanceLedger: vi.fn(),
  adjust: vi.fn(),
  lookupEmployees: vi.fn(),
  executeImport: vi.fn(),
  importStatus: vi.fn(),
  listImports: vi.fn(),
  listTypes: vi.fn(),
  typeDetail: vi.fn(),
  createType: vi.fn(),
  updateType: vi.fn(),
  deactivateType: vi.fn(),
  activateType: vi.fn(),
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { LEAVE_KEY } from "@/features/leave/leave.queries";
import * as leaveService from "@/features/leave/leave.service";
import { notificationAtom } from "@/shared/store";
import {
  type LeaveTypeCreateCommand,
  useActionLeaveImportExecute,
  useActionLeaveTypeToggle,
  useFormLeaveAdjustment,
  useFormLeaveTypeCreate,
  useFormLeaveTypeUpdate,
  useLeaveAdjustmentSlot,
  useLeaveBalanceList,
  useLeaveImportStatus,
  useLeaveTypeCreateSlot,
  useLeaveTypeList,
  useLeaveTypeToggleSlot,
  useLeaveTypeUpdateSlot,
  useMyLeaveBalances,
  useMyLeaveLedger,
} from "@/features/leave/use.leave";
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
  return { qc, wrapper, store };
}

afterEach(() => vi.resetAllMocks());

describe("own reads (no permission key, AC24)", () => {
  it("reads the own balances for a signed-in account", async () => {
    const { wrapper } = setup();
    vi.mocked(leaveService.myBalances).mockResolvedValue({ buckets: [] } as never);
    const { result } = renderHook(() => useMyLeaveBalances(), { wrapper });
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(vi.mocked(leaveService.myBalances)).toHaveBeenCalledTimes(1);
  });

  it("sends no request before the account is known", () => {
    const { wrapper } = setup(null);
    renderHook(() => useMyLeaveBalances(), { wrapper });
    renderHook(() => useMyLeaveLedger(), { wrapper });
    expect(vi.mocked(leaveService.myBalances)).not.toHaveBeenCalled();
    expect(vi.mocked(leaveService.myLedger)).not.toHaveBeenCalled();
  });

  it("pages the ledger by cursor", async () => {
    const { wrapper } = setup();
    vi.mocked(leaveService.myLedger)
      .mockResolvedValueOnce({ items: [{ id: "e1" }], next_cursor: "c1" } as never)
      .mockResolvedValueOnce({ items: [{ id: "e2" }], next_cursor: null } as never);
    const { result } = renderHook(() => useMyLeaveLedger(), { wrapper });
    await waitFor(() => expect(result.current.hasNextPage).toBe(true));
    await act(async () => {
      await result.current.fetchNextPage();
    });
    await waitFor(() => expect(result.current.hasNextPage).toBe(false));
    expect(vi.mocked(leaveService.myLedger).mock.calls).toEqual([[{ limit: 25 }], [{ cursor: "c1", limit: 25 }]]);
  });
});

describe("permission-gated reads (skipToken, FD10)", () => {
  it("does not call the balance list without leave:balance:read", () => {
    const { wrapper } = setup(user(["schedule:read"]));
    renderHook(() => useLeaveBalanceList({ page: 1 }), { wrapper });
    expect(vi.mocked(leaveService.listBalances)).not.toHaveBeenCalled();
  });

  it("calls the balance list with leave:balance:read", async () => {
    const { wrapper } = setup(user(["leave:balance:read"]));
    vi.mocked(leaveService.listBalances).mockResolvedValue({ items: [] } as never);
    const { result } = renderHook(() => useLeaveBalanceList({ page: 1 }), { wrapper });
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(vi.mocked(leaveService.listBalances).mock.calls).toEqual([[{ page: 1 }]]);
  });

  it("gates the types on master-data:manage and the import status on leave:balance:adjust", async () => {
    const denied = setup(user(["leave:balance:read"]));
    renderHook(() => useLeaveTypeList({}), { wrapper: denied.wrapper });
    renderHook(() => useLeaveImportStatus(ID), { wrapper: denied.wrapper });
    expect(vi.mocked(leaveService.listTypes)).not.toHaveBeenCalled();
    expect(vi.mocked(leaveService.importStatus)).not.toHaveBeenCalled();

    const allowed = setup(user(["master-data:manage", "leave:balance:adjust"]));
    vi.mocked(leaveService.listTypes).mockResolvedValue({ items: [] } as never);
    vi.mocked(leaveService.importStatus).mockResolvedValue({ import_id: ID, state: "completed" } as never);
    renderHook(() => useLeaveTypeList({}), { wrapper: allowed.wrapper });
    renderHook(() => useLeaveImportStatus(ID), { wrapper: allowed.wrapper });
    await waitFor(() => expect(vi.mocked(leaveService.listTypes)).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(vi.mocked(leaveService.importStatus).mock.calls).toEqual([[ID]]));
  });
});

describe("adjustment write (idempotency, S11)", () => {
  const body = { bucket: "ANNUAL", days: 1, reason: "Koreksi saldo awal tahun" } as const;

  const useAdjust = () => {
    const slot = useLeaveAdjustmentSlot();
    return useFormLeaveAdjustment(slot);
  };

  it("sends a UUID key, marks the leave root stale without a fetch, and takes a new key after success", async () => {
    const { qc, wrapper } = setup();
    const spy = vi.spyOn(qc, "invalidateQueries");
    vi.mocked(leaveService.adjust).mockResolvedValue({ id: "adj" } as never);
    const { result } = renderHook(() => useAdjust(), { wrapper });
    await act(async () => {
      expect((await result.current.submit({ employeeId: ID, body })).sent).toBe(true);
    });
    await act(async () => {
      await result.current.submit({ employeeId: ID, body });
    });
    const calls = vi.mocked(leaveService.adjust).mock.calls;
    expect(calls[0][0]).toBe(ID);
    expect(calls[0][1]).toMatchObject({ ...body, idempotency_key: expect.stringMatching(UUID) });
    expect(calls[1][1].idempotency_key).not.toBe(calls[0][1].idempotency_key);
    expect(spy).toHaveBeenCalledWith({ queryKey: [...LEAVE_KEY], type: "all", refetchType: "none" });
  });

  it("keeps the uncertain attempt after a lost answer and resends the same key and payload", async () => {
    const { wrapper } = setup();
    vi.mocked(leaveService.adjust).mockRejectedValueOnce(new Error("network")).mockResolvedValue({ id: "adj" } as never);
    const { result } = renderHook(() => useAdjust(), { wrapper });
    await act(async () => {
      await result.current.submit({ employeeId: ID, body }).catch(() => undefined);
    });
    await waitFor(() => expect(result.current.uncertain).toBe(true));
    await act(async () => {
      await result.current.resend();
    });
    const calls = vi.mocked(leaveService.adjust).mock.calls;
    expect(calls).toHaveLength(2);
    expect(calls[1][1]).toEqual(calls[0][1]);
  });

  it("does not turn a confirmed 422 into an uncertain state", async () => {
    const { wrapper } = setup();
    vi.mocked(leaveService.adjust).mockRejectedValueOnce(
      new ApiClientError(422, "Saldo tidak cukup", { success: false, code: "INSUFFICIENT_BALANCE", message: "Saldo tidak cukup" }),
    );
    const { result } = renderHook(() => useAdjust(), { wrapper });
    await act(async () => {
      await result.current.submit({ employeeId: ID, body }).catch(() => undefined);
    });
    expect(result.current.uncertain).toBe(false);
  });
});

describe("type writes", () => {
  it("creates a type with a key", async () => {
    const { wrapper } = setup();
    vi.mocked(leaveService.createType).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useFormLeaveTypeCreate(useLeaveTypeCreateSlot()), { wrapper });
    await act(async () => {
      await result.current.submit({ code: "CUTI_X" } as never);
    });
    expect(vi.mocked(leaveService.createType).mock.calls[0][0]).toMatchObject({ code: "CUTI_X", idempotency_key: expect.stringMatching(UUID) });
  });

  it("updates a type by id with a key", async () => {
    const { wrapper } = setup();
    vi.mocked(leaveService.updateType).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useFormLeaveTypeUpdate(useLeaveTypeUpdateSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, body: { name: "Baru" } as never });
    });
    expect(vi.mocked(leaveService.updateType).mock.calls[0][0]).toBe(ID);
    expect(vi.mocked(leaveService.updateType).mock.calls[0][1]).toMatchObject({ name: "Baru", idempotency_key: expect.stringMatching(UUID) });
  });

  it("marks the request form options stale after a type change (tofe-r1-s11-F1)", async () => {
    const { qc, wrapper } = setup();
    const spy = vi.spyOn(qc, "invalidateQueries");
    vi.mocked(leaveService.deactivateType).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useActionLeaveTypeToggle(useLeaveTypeToggleSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, active: false, name: "Cuti Tahunan" });
    });
    expect(spy).toHaveBeenCalledWith({ queryKey: ["permohonan"], type: "all", refetchType: "none" });
  });

  it("deactivates and activates a type with a key body", async () => {
    const { wrapper } = setup();
    vi.mocked(leaveService.activateType).mockResolvedValue({ id: ID } as never);
    vi.mocked(leaveService.deactivateType).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useActionLeaveTypeToggle(useLeaveTypeToggleSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, active: false, name: "Cuti Tahunan" });
    });
    await act(async () => {
      await result.current.submit({ id: ID, active: true, name: "Cuti Tahunan" });
    });
    expect(vi.mocked(leaveService.deactivateType).mock.calls).toEqual([[ID, { idempotency_key: expect.stringMatching(UUID) }]]);
    expect(vi.mocked(leaveService.activateType).mock.calls).toEqual([[ID, { idempotency_key: expect.stringMatching(UUID) }]]);
  });
});

// The outcome layer of every leave write (FS12, FQ08): a lost answer keeps the attempt, the resend sends the same call, and the
// refresh runs after the commit without changing the outcome (tofe-r1-s42-F1).
interface Mounted {
  submit: () => Promise<unknown>;
  resend: () => Promise<{ sent: boolean }>;
  uncertain: () => boolean;
  service: Mock;
}
const WRITES: Array<[string, (wrapper: (props: { children: ReactNode }) => ReactNode) => Mounted]> = [
  [
    "adjustment",
    (wrapper) => {
      const { result } = renderHook(() => useFormLeaveAdjustment(useLeaveAdjustmentSlot()), { wrapper });
      const payload = { employeeId: ID, body: { bucket: "ANNUAL", days: 1, reason: "Koreksi saldo awal tahun" } } as const;
      // reason: `vi.mocked` types a service by its own signature; the shared table needs one loose mock type.
      return { submit: () => result.current.submit(payload), resend: () => result.current.resend(), uncertain: () => result.current.uncertain, service: vi.mocked(leaveService.adjust) as unknown as Mock };
    },
  ],
  [
    "type create",
    (wrapper) => {
      const { result } = renderHook(() => useFormLeaveTypeCreate(useLeaveTypeCreateSlot()), { wrapper });
      const command: LeaveTypeCreateCommand = {
        code: "CUTI_X",
        name: "Cuti X",
        deducts: "ANNUAL",
        paid: true,
        document_rule: "NEVER",
        count_basis: "WORK_DAYS",
        allows_half_day: false,
        excuses_attendance: true,
      };
      // reason: see the first row.
      return { submit: () => result.current.submit(command), resend: () => result.current.resend(), uncertain: () => result.current.uncertain, service: vi.mocked(leaveService.createType) as unknown as Mock };
    },
  ],
  [
    "type update",
    (wrapper) => {
      const { result } = renderHook(() => useFormLeaveTypeUpdate(useLeaveTypeUpdateSlot(), ID), { wrapper });
      // reason: see the first row.
      return { submit: () => result.current.submit({ id: ID, body: { name: "Baru" } }), resend: () => result.current.resend(), uncertain: () => result.current.uncertain, service: vi.mocked(leaveService.updateType) as unknown as Mock };
    },
  ],
  [
    "type toggle",
    (wrapper) => {
      const { result } = renderHook(() => useActionLeaveTypeToggle(useLeaveTypeToggleSlot(), ID), { wrapper });
      // reason: see the first row.
      return { submit: () => result.current.submit({ id: ID, active: false, name: "Cuti Tahunan" }), resend: () => result.current.resend(), uncertain: () => result.current.uncertain, service: vi.mocked(leaveService.deactivateType) as unknown as Mock };
    },
  ],
];

describe.each(WRITES)("outcome of the %s write (FS12, FQ08, tofe-r1-s42-F1)", (_name, mount) => {
  it("resends the whole call of the lost answer, then the form opens again", async () => {
    const { wrapper } = setup();
    const write = mount(wrapper);
    write.service.mockRejectedValueOnce(new Error("network")).mockResolvedValue({ id: ID });
    await act(async () => {
      await write.submit().catch(() => undefined);
    });
    await waitFor(() => expect(write.uncertain()).toBe(true));
    let resent: { sent: boolean } | undefined;
    await act(async () => {
      resent = await write.resend();
    });
    expect(write.service.mock.calls).toHaveLength(2);
    expect(write.service.mock.calls[1]).toEqual(write.service.mock.calls[0]);
    expect(resent?.sent).toBe(true);
    await waitFor(() => expect(write.uncertain()).toBe(false));
  });

  it("stays uncertain when the resend is lost again", async () => {
    const { wrapper } = setup();
    const write = mount(wrapper);
    write.service.mockRejectedValue(new Error("network"));
    await act(async () => {
      await write.submit().catch(() => undefined);
    });
    await waitFor(() => expect(write.uncertain()).toBe(true));
    await act(async () => {
      await write.resend().catch(() => undefined);
    });
    expect(write.service.mock.calls).toHaveLength(2);
    expect(write.uncertain()).toBe(true);
  });

  it("sends nothing on a resend after the account changed", async () => {
    const { wrapper, store } = setup();
    const write = mount(wrapper);
    write.service.mockRejectedValueOnce(new Error("network")).mockResolvedValue({ id: ID });
    await act(async () => {
      await write.submit().catch(() => undefined);
    });
    await waitFor(() => expect(write.uncertain()).toBe(true));
    act(() => store.set(currentUserAtom, { ...user([]), id: "u2" }));
    await act(async () => {
      await write.resend().catch(() => undefined);
    });
    expect(write.service.mock.calls).toHaveLength(1);
  });

  it("keeps the success and tells that the data is stale when the refresh after the commit fails", async () => {
    const { wrapper, store } = setup();
    vi.mocked(leaveService.myBalances).mockResolvedValueOnce({ balances: [], next_expiry: null } as never);
    const balances = renderHook(() => useMyLeaveBalances(), { wrapper });
    await waitFor(() => expect(balances.result.current.isSuccess).toBe(true));
    vi.mocked(leaveService.myBalances).mockRejectedValue(new Error("offline"));
    const write = mount(wrapper);
    write.service.mockResolvedValue({ id: ID });
    let sent: unknown;
    await act(async () => {
      sent = await write.submit();
    });
    expect(sent).toMatchObject({ sent: true });
    await waitFor(() => expect(store.get(notificationAtom)).toMatchObject({ title: "Data Belum Terbarui" }));
  });
});

describe("import execute", () => {
  it("sends the import_id only and exposes a 409 to the page", async () => {
    const { wrapper } = setup();
    vi.mocked(leaveService.executeImport).mockRejectedValueOnce(new ApiClientError(409, "Sudah dijalankan"));
    const { result } = renderHook(() => useActionLeaveImportExecute(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync(ID).catch(() => undefined);
    });
    expect(vi.mocked(leaveService.executeImport).mock.calls).toEqual([[ID]]);
    await waitFor(() => expect(result.current.error).toBeInstanceOf(ApiClientError));
    expect(result.current.error).toMatchObject({ status: 409 });
  });
});
