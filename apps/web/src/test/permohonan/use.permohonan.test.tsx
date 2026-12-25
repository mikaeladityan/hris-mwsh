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
  meCreateWithFiles: vi.fn(),
  mePreview: vi.fn(),
  meAttachmentUrl: vi.fn(),
  attachmentUrl: vi.fn(),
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
  createOnBehalfWithFiles: vi.fn(),
  lookupEmployees: vi.fn(),
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { PERMOHONAN_KEY } from "@/features/permohonan/permohonan.queries";
import * as permohonanService from "@/features/permohonan/permohonan.service";
import {
  useActionPermohonanCancel,
  useFormPermohonanCreate,
  useFormPermohonanCreateOnBehalf,
  usePermohonanCreateOnBehalfSlot,
  usePermohonanCreateSlot,
  useFormPermohonanDecision,
  useFormPermohonanOvertimeDecision,
  useActionPermohonanAttachmentUrl,
  useMyPermohonanFormOptions,
  useMyPermohonanPreview,
  useMyPermohonanRequests,
  usePermohonanEmployeeLookup,
  usePermohonanFormOptions,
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
  return { qc, wrapper, store };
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

  it("runs the employee lookup for `permohonan:create:onbehalf` only, never for a reader (FS01, tofe-r3-r3-s3-F2)", async () => {
    const reader = setup(user(["permohonan:read"]));
    renderHook(() => usePermohonanEmployeeLookup({ take: 20 }), { wrapper: reader.wrapper });
    expect(vi.mocked(permohonanService.lookupEmployees)).not.toHaveBeenCalled();

    vi.mocked(permohonanService.lookupEmployees).mockResolvedValue({ items: [] } as never);
    const holder = setup(user(["permohonan:create:onbehalf"]));
    renderHook(() => usePermohonanEmployeeLookup({ take: 20 }), { wrapper: holder.wrapper });
    await waitFor(() => expect(vi.mocked(permohonanService.lookupEmployees).mock.calls).toEqual([[{ take: 20 }]]));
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
    const stale = new ApiClientError(409, "Langkah berubah", { success: false, code: "STALE_STEP", message: "Langkah berubah" });
    vi.mocked(permohonanService.decide).mockRejectedValueOnce(stale);
    const { result } = renderHook(() => useFormPermohonanDecision(usePermohonanDecisionSlot(), ID), { wrapper });
    // The hook rejects with the server error itself: a hook that treated it as a success would resolve (tofe-r1-s61-F1).
    await act(async () => {
      await expect(result.current.submit({ id: ID, body })).rejects.toBe(stale);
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
    const { result } = renderHook(() => useActionPermohonanCancel(usePermohonanCancelSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID });
    });
    expect(vi.mocked(permohonanService.meCancel).mock.calls).toEqual([[ID, { idempotency_key: expect.stringMatching(UUID) }]]);
  });
});

describe("own create write (AC13, AC30)", () => {
  const command = { kind: "TIME_OFF", leave_type_id: ID, start_date: "2027-01-11" } as const;

  it("sends JSON when the form holds no file", async () => {
    const { wrapper } = setup();
    vi.mocked(permohonanService.meCreate).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useFormPermohonanCreate(usePermohonanCreateSlot()), { wrapper });
    await act(async () => {
      await result.current.submit({ ...command, files: [] });
    });
    expect(vi.mocked(permohonanService.meCreate).mock.calls).toEqual([[{ ...command, idempotency_key: expect.stringMatching(UUID) }]]);
    expect(vi.mocked(permohonanService.meCreateWithFiles)).not.toHaveBeenCalled();
  });

  it("sends the files through the file route, and the body holds no `files` key", async () => {
    const { wrapper } = setup();
    vi.mocked(permohonanService.meCreateWithFiles).mockResolvedValue({ id: ID } as never);
    const file = new File([new Uint8Array(4)], "surat.pdf", { type: "application/pdf" });
    const { result } = renderHook(() => useFormPermohonanCreate(usePermohonanCreateSlot()), { wrapper });
    await act(async () => {
      await result.current.submit({ ...command, files: [file] });
    });
    expect(vi.mocked(permohonanService.meCreateWithFiles).mock.calls).toEqual([[{ ...command, idempotency_key: expect.stringMatching(UUID) }, [file]]]);
    expect(vi.mocked(permohonanService.meCreate)).not.toHaveBeenCalled();
  });
});

describe("HR create write with files (BR11, BR13, tofe-r1-s31-F1)", () => {
  const command = { employee_id: ID, on_behalf_reason: "Karyawan sakit dan tidak bisa mengajukan", kind: "TIME_OFF", leave_type_id: ID, start_date: "2027-01-11" } as const;

  it("sends JSON when the form holds no file", async () => {
    const { wrapper } = setup();
    vi.mocked(permohonanService.createOnBehalf).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useFormPermohonanCreateOnBehalf(usePermohonanCreateOnBehalfSlot()), { wrapper });
    await act(async () => {
      await result.current.submit({ ...command, files: [] });
    });
    expect(vi.mocked(permohonanService.createOnBehalf).mock.calls).toEqual([[{ ...command, idempotency_key: expect.stringMatching(UUID) }]]);
    expect(vi.mocked(permohonanService.createOnBehalfWithFiles)).not.toHaveBeenCalled();
  });

  it("sends the files through the HR file route, and the body holds no `files` key", async () => {
    const { wrapper } = setup();
    vi.mocked(permohonanService.createOnBehalfWithFiles).mockResolvedValue({ id: ID } as never);
    const file = new File([new Uint8Array(4)], "surat.pdf", { type: "application/pdf" });
    const { result } = renderHook(() => useFormPermohonanCreateOnBehalf(usePermohonanCreateOnBehalfSlot()), { wrapper });
    await act(async () => {
      await result.current.submit({ ...command, files: [file] });
    });
    expect(vi.mocked(permohonanService.createOnBehalfWithFiles).mock.calls).toEqual([[{ ...command, idempotency_key: expect.stringMatching(UUID) }, [file]]]);
    expect(vi.mocked(permohonanService.createOnBehalf)).not.toHaveBeenCalled();
  });
});

describe("own preview and attachment URL (BR13, BR16)", () => {
  it("waits while the body is null and previews once the form is valid", async () => {
    const { wrapper } = setup();
    const { rerender } = renderHook(({ body }) => useMyPermohonanPreview(body), {
      wrapper,
      initialProps: { body: null as { kind: "TIME_OFF" } | null },
    });
    expect(vi.mocked(permohonanService.mePreview)).not.toHaveBeenCalled();
    vi.mocked(permohonanService.mePreview).mockResolvedValue({ units: 2 } as never);
    rerender({ body: { kind: "TIME_OFF" } });
    await waitFor(() => expect(vi.mocked(permohonanService.mePreview).mock.calls).toEqual([[{ kind: "TIME_OFF" }]]));
  });

  it("opens the URL of one attachment in the popup and keeps no URL in the mutation cache (BR13, tofe-r1-s32-F1)", async () => {
    const { qc, wrapper } = setup();
    vi.mocked(permohonanService.meAttachmentUrl).mockResolvedValue({ url: "https://files.example.test/a", expires_at: "2027-01-05T02:00:00Z" });
    const popup = { location: { href: "" }, close: vi.fn() };
    const { result } = renderHook(() => useActionPermohonanAttachmentUrl(ID), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ attachmentId: "aid-1", popup });
    });
    expect(vi.mocked(permohonanService.meAttachmentUrl).mock.calls).toEqual([[ID, "aid-1"]]);
    expect(popup.location.href).toBe("https://files.example.test/a");
    expect(result.current.data).toBeUndefined();
    expect(JSON.stringify(qc.getMutationCache().getAll().map((mutation) => mutation.state.data ?? null))).not.toContain("files.example.test");
    // The window that holds the URL is not a variable of the mutation either: the cache keeps the attachment id and a call number only (tofe-r2-r2-s22-F1, tofe-r4-s0-F1).
    const cached = qc.getMutationCache().getAll();
    expect(cached).toHaveLength(1);
    expect(cached[0]?.state.variables).toEqual({ attachmentId: "aid-1", call: expect.any(Number) });
    expect(Object.values((cached[0]?.state.variables ?? {}) as Record<string, unknown>)).not.toContain(popup);
  });

  it("keeps the window out of the cache when the call fails, and still closes it (tofe-r2-r2-s22-F1)", async () => {
    const { qc, wrapper } = setup();
    vi.mocked(permohonanService.meAttachmentUrl).mockRejectedValue(new ApiClientError(500, "gagal"));
    const popup = { location: { href: "" }, close: vi.fn() };
    const { result } = renderHook(() => useActionPermohonanAttachmentUrl(ID), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ attachmentId: "aid-3", popup }).catch(() => undefined);
    });
    expect(popup.close).toHaveBeenCalledTimes(1);
    expect(qc.getMutationCache().getAll()[0]?.state.variables).toEqual({ attachmentId: "aid-3", call: expect.any(Number) });
  });

  it("keeps each window with its own call when two calls overlap (tofe-r3-r3-s1-F1)", async () => {
    const { wrapper } = setup();
    const resolvers: Array<(value: { url: string; expires_at: string }) => void> = [];
    vi.mocked(permohonanService.meAttachmentUrl).mockImplementation(
      () => new Promise((resolve) => resolvers.push(resolve)),
    );
    const popupA = { location: { href: "" }, close: vi.fn() };
    const popupB = { location: { href: "" }, close: vi.fn() };
    const { result } = renderHook(() => useActionPermohonanAttachmentUrl(ID), { wrapper });
    // B starts before the first call has read its window.
    act(() => {
      result.current.mutate({ attachmentId: "aid-a", popup: popupA });
      result.current.mutate({ attachmentId: "aid-b", popup: popupB });
    });
    await waitFor(() => expect(resolvers).toHaveLength(2));
    await act(async () => {
      resolvers[0]?.({ url: "https://files.example.test/a", expires_at: "2027-01-05T02:00:00Z" });
      resolvers[1]?.({ url: "https://files.example.test/b", expires_at: "2027-01-05T02:00:00Z" });
    });
    expect(vi.mocked(permohonanService.meAttachmentUrl).mock.calls).toEqual([[ID, "aid-a"], [ID, "aid-b"]]);
    expect(popupA.location.href).toBe("https://files.example.test/a");
    expect(popupB.location.href).toBe("https://files.example.test/b");
  });

  it("sends the page to the URL when a blocker gave no window (tofe-r3-r3-s4-F1)", async () => {
    const { wrapper } = setup();
    vi.mocked(permohonanService.meAttachmentUrl).mockResolvedValue({ url: "https://files.example.test/c", expires_at: "2027-01-05T02:00:00Z" });
    const assign = vi.fn();
    vi.stubGlobal("location", { assign });
    try {
      const { result } = renderHook(() => useActionPermohonanAttachmentUrl(ID), { wrapper });
      act(() => result.current.mutate({ attachmentId: "aid-5", popup: null }));
      await waitFor(() => expect(assign.mock.calls).toEqual([["https://files.example.test/c"]]));
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("assigns the URL to the window of a `mutate` call", async () => {
    const { wrapper } = setup();
    vi.mocked(permohonanService.meAttachmentUrl).mockResolvedValue({ url: "https://files.example.test/b", expires_at: "2027-01-05T02:00:00Z" });
    const popup = { location: { href: "" }, close: vi.fn() };
    const { result } = renderHook(() => useActionPermohonanAttachmentUrl(ID), { wrapper });
    act(() => result.current.mutate({ attachmentId: "aid-4", popup }));
    await waitFor(() => expect(popup.location.href).toBe("https://files.example.test/b"));
  });

  it("uses the approver route for the approver scope and closes the popup on a failure", async () => {
    const { wrapper } = setup();
    vi.mocked(permohonanService.attachmentUrl).mockRejectedValue(new ApiClientError(404, "Tidak ditemukan"));
    const popup = { location: { href: "" }, close: vi.fn() };
    const { result } = renderHook(() => useActionPermohonanAttachmentUrl(ID, "approver"), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ attachmentId: "aid-2", popup }).catch(() => undefined);
    });
    expect(vi.mocked(permohonanService.attachmentUrl).mock.calls).toEqual([[ID, "aid-2"]]);
    expect(popup.close).toHaveBeenCalledTimes(1);
    expect(popup.location.href).toBe("");
  });
});

describe("dependents of a write (FD05, tofe-r1-s32-F3)", () => {
  const spyKeys = (qc: QueryClient) => vi.spyOn(qc, "invalidateQueries");
  const root = (key: readonly string[]) => ({ queryKey: [...key], type: "all", refetchType: "none" });

  it("a time-off decision marks the leave screens stale", async () => {
    const { qc, wrapper } = setup();
    const spy = spyKeys(qc);
    vi.mocked(permohonanService.decide).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useFormPermohonanDecision(usePermohonanDecisionSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, body: { decision: "APPROVE", step_order: 1 } });
    });
    expect(spy).toHaveBeenCalledWith(root(["leave"]));
  });

  it("an overtime decision marks the overtime screens stale", async () => {
    const { qc, wrapper } = setup();
    const spy = spyKeys(qc);
    vi.mocked(permohonanService.decideOvertimeOrder).mockResolvedValue({ id: ID } as never);
    const { result } = renderHook(() => useFormPermohonanOvertimeDecision(usePermohonanOvertimeDecisionSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ id: ID, body: { decision: "APPROVE", step_order: 1 } });
    });
    expect(spy).toHaveBeenCalledWith(root(["overtime"]));
    expect(spy).toHaveBeenCalledWith(root([...PERMOHONAN_KEY]));
  });

  it("a create and a cancel mark the leave balance and its holds stale", async () => {
    const { qc, wrapper } = setup();
    const spy = spyKeys(qc);
    vi.mocked(permohonanService.meCreate).mockResolvedValue({ id: ID } as never);
    vi.mocked(permohonanService.meCancel).mockResolvedValue({ id: ID } as never);
    const create = renderHook(() => useFormPermohonanCreate(usePermohonanCreateSlot()), { wrapper });
    await act(async () => {
      await create.result.current.submit({ kind: "TIME_OFF", leave_type_id: ID, start_date: "2027-01-11" });
    });
    expect(spy).toHaveBeenCalledWith(root(["leave"]));
    spy.mockClear();
    const cancel = renderHook(() => useActionPermohonanCancel(usePermohonanCancelSlot(), ID), { wrapper });
    await act(async () => {
      await cancel.result.current.submit({ id: ID });
    });
    expect(spy).toHaveBeenCalledWith(root(["leave"]));
  });
});

describe("placeholder options follow the account (S05, tofe-r1-s32-F2)", () => {
  it("never shows the options of account A to account B on the same observer", async () => {
    const { wrapper, store } = setup(user(["permohonan:read"]));
    const params = { work_date: "2027-01-11" };
    vi.mocked(permohonanService.meFormOptions).mockResolvedValueOnce({ time_zone: "Asia/Jakarta", marker: "A" } as never);
    const { result } = renderHook(() => useMyPermohonanFormOptions(params), { wrapper });
    await waitFor(() => expect(result.current.data).toMatchObject({ marker: "A" }));

    vi.mocked(permohonanService.meFormOptions).mockReturnValueOnce(new Promise(() => undefined));
    act(() => store.set(currentUserAtom, { ...user([]), id: "u2" }));

    await waitFor(() => expect(result.current.isFetching).toBe(true));
    expect(result.current.data).toBeUndefined();
    expect(result.current.isPlaceholderData).toBe(false);
  });

  it("keeps the last answer when only the date changes for the same account", async () => {
    const { wrapper } = setup();
    vi.mocked(permohonanService.meFormOptions).mockResolvedValueOnce({ time_zone: "Asia/Jakarta", marker: "A" } as never);
    const { result, rerender } = renderHook(({ date }) => useMyPermohonanFormOptions({ work_date: date }), { wrapper, initialProps: { date: "2027-01-11" } });
    await waitFor(() => expect(result.current.data).toMatchObject({ marker: "A" }));

    vi.mocked(permohonanService.meFormOptions).mockReturnValueOnce(new Promise(() => undefined));
    rerender({ date: "2027-01-12" });

    await waitFor(() => expect(result.current.isPlaceholderData).toBe(true));
    expect(result.current.data).toMatchObject({ marker: "A" });
  });

  it("never shows the options of employee X to the same employee under another account", async () => {
    const { wrapper, store } = setup(user(["permohonan:create:onbehalf"]));
    vi.mocked(permohonanService.formOptions).mockResolvedValueOnce({ marker: "A" } as never);
    const params = { employee_id: ID, work_date: "2027-01-11" };
    const { result } = renderHook(() => usePermohonanFormOptions(params), { wrapper });
    await waitFor(() => expect(result.current.data).toMatchObject({ marker: "A" }));

    vi.mocked(permohonanService.formOptions).mockReturnValueOnce(new Promise(() => undefined));
    act(() => store.set(currentUserAtom, { ...user(["permohonan:create:onbehalf"]), id: "u2" }));

    await waitFor(() => expect(result.current.isFetching).toBe(true));
    expect(result.current.data).toBeUndefined();
  });
});
