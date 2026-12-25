/** @vitest-environment jsdom */
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider, onlineManager, type QueryKey } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import { useCommandOutcome, type CommandOutcomeResult } from "@/hooks/use-command-outcome";
import { useCommandAttemptSlot, type CommandAttemptSlot, type CommandSlotAttempt } from "@/hooks/use-command-attempt-slot";

type Payload = { value: number };
type Result = { id: number };
type Identity = "account-a" | "account-b";
type Execute = (payload: Payload, key: string, isCurrent: () => boolean) => Promise<Result>;

function makeClient(): QueryClient {
  return new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
}

function makeWrapper(client: QueryClient) {
  return ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
}

type Target = { slug: string };
type Slot = CommandAttemptSlot<Payload, Identity, Target>;
type Attempt = CommandSlotAttempt<Payload, Identity, Target>;
const POST_REPLAY = ["STALE_VERSION", "PO_NOT_EDITABLE", "REASON_REQUIRED"];

function useOutcomeHarness(args: {
  execute: Execute;
  identity: { current: Identity };
  refreshQueryKeys?: readonly QueryKey[] | (() => readonly QueryKey[]);
  checkQueryKeys?: readonly QueryKey[];
  onRefreshResult?: (fresh: boolean) => void;
  onCommit?: () => void;
  /** Every attempt state the page slot goes through after the first render (null = cleared). */
  onAttempt?: (attempt: Attempt | null) => void;
  /** The page slot of another hook in the same render tree. */
  slot?: Slot;
}) {
  const ownSlot = useCommandAttemptSlot<Payload, Identity, Target>();
  const slot = args.slot ?? ownSlot;
  const seen = useRef<Attempt | null>(slot.attempt);
  useEffect(() => {
    if (seen.current === slot.attempt) return;
    seen.current = slot.attempt;
    args.onAttempt?.(slot.attempt);
  });
  const outcome = useCommandOutcome<Payload, Result, Identity, Target>({
    execute: args.execute,
    readIdentity: () => args.identity.current,
    slot,
    target: { slug: "ship-a" },
    postReplayCodes: POST_REPLAY,
    refreshQueryKeys: args.refreshQueryKeys ?? [],
    checkQueryKeys: args.checkQueryKeys,
    onRefreshResult: args.onRefreshResult,
    onCommit: args.onCommit,
  });
  return { ...outcome, pendingAttempt: slot.attempt, slot };
}

function useStableIdentityHarness(args: { execute: Execute; identity: { current: Identity } }) {
  const slot = useCommandAttemptSlot<Payload, Identity, Target>();
  const readIdentity = useCallback(() => args.identity.current, []);
  const outcome = useCommandOutcome<Payload, Result, Identity, Target>({ execute: args.execute, readIdentity, slot, target: { slug: "ship-a" } });
  return { ...outcome, pendingAttempt: slot.attempt };
}

function useStateIdentityHarness(execute: Execute) {
  const [identity, setIdentity] = useState<Identity>("account-a");
  const slot = useCommandAttemptSlot<Payload, Identity, Target>();
  const outcome = useCommandOutcome<Payload, Result, Identity, Target>({ execute, readIdentity: () => identity, slot, target: { slug: "ship-a" } });
  return { ...outcome, pendingAttempt: slot.attempt, setIdentity };
}

/** Two hook instances (two sheets) on one page slot. */
function useTwoOnOneSlot(args: { first: Execute; second: Execute; identity: { current: Identity } }) {
  const slot = useCommandAttemptSlot<Payload, Identity, Target>();
  const options = { readIdentity: () => args.identity.current, slot, target: { slug: "ship-a" }, postReplayCodes: POST_REPLAY };
  const a = useCommandOutcome<Payload, Result, Identity, Target>({ ...options, execute: args.first });
  const b = useCommandOutcome<Payload, Result, Identity, Target>({ ...options, execute: args.second });
  return { a, b, slot };
}

afterEach(() => {
  onlineManager.setOnline(true);
});

describe("useCommandOutcome", () => {
  it("does not report an uncertain Periksa Data failure as a saved refresh failure", async () => {
    const client = makeClient();
    const refreshKey = ["target", "uncertain-check"] as const;
    let shouldFail = false;
    await client.query({ queryKey: refreshKey, queryFn: async () => { if (shouldFail) throw new Error("read failed"); return "old"; } });
    const identity = { current: "account-a" as Identity };
    const onRefreshResult = vi.fn();
    const execute = vi.fn<Execute>().mockRejectedValue(new ApiOutcomeUnknownError("network", new TypeError("offline")));
    const { result } = renderHook(
      () => useOutcomeHarness({ execute, identity, refreshQueryKeys: [refreshKey], onRefreshResult }),
      { wrapper: makeWrapper(client) },
    );

    await act(async () => { await result.current.submit({ value: 1 }).catch(() => undefined); });
    expect(result.current.status).toBe("uncertain");
    shouldFail = true;
    await act(async () => { expect(await result.current.checkData()).toBe(false); });
    expect(result.current.reloadError).toMatchObject({ message: "Data terbaru gagal dimuat. Coba lagi." });
    expect(onRefreshResult).not.toHaveBeenCalled();
    expect(result.current.status).toBe("uncertain");
  });

  it("a successful Periksa Data keeps the uncertain attempt and its key", async () => {
    const client = makeClient();
    const refreshKey = ["target", "uncertain-check-ok"] as const;
    await client.query({ queryKey: refreshKey, queryFn: async () => "old" });
    const identity = { current: "account-a" as Identity };
    const onRefreshResult = vi.fn();
    const execute = vi.fn<Execute>().mockRejectedValue(new ApiOutcomeUnknownError("network", new TypeError("offline")));
    const { result } = renderHook(
      () => useOutcomeHarness({ execute, identity, refreshQueryKeys: [refreshKey], onRefreshResult }),
      { wrapper: makeWrapper(client) },
    );
    await act(async () => { await result.current.submit({ value: 1 }).catch(() => undefined); });
    const attempt = result.current.pendingAttempt;

    await act(async () => { expect(await result.current.checkData()).toBe(true); });

    expect(result.current.status).toBe("uncertain");
    expect(result.current.pendingAttempt).toEqual(attempt);
    expect(result.current.canResend).toBe(true);
    expect(result.current.reloadError).toBeNull();
    expect(onRefreshResult).not.toHaveBeenCalled();
  });

  it("treats a target key missing from the cache as a failed refresh", async () => {
    const client = makeClient();
    const cachedKey = ["target", "cached"] as const;
    const missingKey = ["target", "missing"] as const;
    await client.query({ queryKey: cachedKey, queryFn: async () => "old" });
    const identity = { current: "account-a" as Identity };
    const execute = vi.fn<Execute>().mockResolvedValue({ id: 7 });
    const { result } = renderHook(
      () => useOutcomeHarness({ execute, identity, refreshQueryKeys: [cachedKey, missingKey] }),
      { wrapper: makeWrapper(client) },
    );

    await act(async () => { await result.current.submit({ value: 1 }); });
    await waitFor(() => expect(result.current.status).toBe("refresh-failed"));
    expect(result.current.pendingAttempt).toBeNull();
  });

  it("reacts to a changed identity when the reader and attempt setter are stable", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const execute = vi.fn<Execute>().mockRejectedValue(new ApiOutcomeUnknownError("network", new TypeError("offline")));
    const { result, rerender } = renderHook(() => useStableIdentityHarness({ execute, identity }), { wrapper: makeWrapper(client) });
    await act(async () => { await result.current.submit({ value: 1 }).catch(() => undefined); });

    identity.current = "account-b";
    rerender();
    await waitFor(() => expect(result.current.pendingAttempt).toBeNull());
    expect(result.current.error).toBeInstanceOf(ApiOutcomeUnknownError);
    expect(result.current.error).toMatchObject({ reason: "identity" });
    expect(result.current.canResend).toBe(false);
  });

  it("clears a command whose send result is rejected by a post-send identity check", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const execute = vi.fn<Execute>().mockRejectedValue(new ApiOutcomeUnknownError("identity", new Error("session changed")));
    const { result } = renderHook(() => useOutcomeHarness({ execute, identity }), { wrapper: makeWrapper(client) });
    await act(async () => { await result.current.submit({ value: 1 }).catch(() => undefined); });

    expect(result.current.status).toBe("uncertain");
    expect(result.current.pendingAttempt).toBeNull();
    expect(result.current.canResend).toBe(false);
    await act(async () => { expect(await result.current.submit({ value: 2 })).toMatchObject({ sent: false }); });
    expect(execute).toHaveBeenCalledTimes(1);
  });

  it("an offline resend sends nothing, and a later identity change after the network returns still sends nothing", async () => {
    const client = makeClient();
    const execute = vi.fn<Execute>().mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new TypeError("offline")));
    const { result } = renderHook(() => useStateIdentityHarness(execute), { wrapper: makeWrapper(client) });
    await act(async () => { await result.current.submit({ value: 1 }).catch(() => undefined); });
    onlineManager.setOnline(false);
    await act(async () => { await result.current.resend().catch(() => undefined); });
    expect(result.current.pendingAttempt).not.toBeNull();
    act(() => result.current.setIdentity("account-b"));
    onlineManager.setOnline(true);
    await act(async () => { await new Promise((resolve) => setTimeout(resolve, 20)); });

    expect(execute).toHaveBeenCalledTimes(1);
    expect(result.current.pendingAttempt).toBeNull();
  });

  it("clears an attempt on discard and blocks discard while a send is in flight", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    let rejectSend: (error: unknown) => void = () => undefined;
    const execute = vi.fn<Execute>()
      .mockImplementationOnce(() => new Promise<Result>((_resolve, reject) => { rejectSend = reject; }))
      .mockRejectedValueOnce(new ApiClientError(400, "Invalid", { code: "INVALID" }));
    const { result } = renderHook(() => useOutcomeHarness({ execute, identity }), { wrapper: makeWrapper(client) });
    let first: Promise<unknown> | undefined;
    await act(async () => {
      first = result.current.submit({ value: 1 });
      await Promise.resolve();
      result.current.discard();
    });
    expect(result.current.status).toBe("saving");
    await act(async () => { rejectSend(new ApiOutcomeUnknownError("network", new TypeError("offline"))); await first?.catch(() => undefined); });
    expect(result.current.pendingAttempt).not.toBeNull();
    act(() => result.current.discard());
    expect(result.current.pendingAttempt).toBeNull();
    expect(result.current.status).toBe("idle");

    await act(async () => { await result.current.submit({ value: 1 }).catch(() => undefined); });
    expect(execute).toHaveBeenCalledTimes(2);
    // The same payload after a discard is a new command: it gets a new key.
    expect(execute.mock.calls[1]?.[1]).not.toBe(execute.mock.calls[0]?.[1]);
    expect(result.current.status).toBe("failure");
    // The confirmed rejection waits in the slot until a sheet shows it.
    expect(result.current.pendingAttempt).toMatchObject({ phase: "failed", result: { kind: "failed" } });
    act(() => { result.current.acknowledge(result.current.firstSendFailure?.key ?? "none"); });
    expect(result.current.pendingAttempt).toBeNull();
  });

  it("clears a refresh-failed status after a successful Periksa Data check", async () => {
    const client = makeClient();
    const refreshKey = ["target", "recover-refresh"] as const;
    let shouldFail = false;
    await client.query({ queryKey: refreshKey, queryFn: async () => { if (shouldFail) throw new Error("read failed"); return "fresh"; } });
    shouldFail = true;
    const identity = { current: "account-a" as Identity };
    const execute = vi.fn<Execute>().mockResolvedValue({ id: 7 });
    const onRefreshResult = vi.fn();
    const { result } = renderHook(
      () => useOutcomeHarness({ execute, identity, refreshQueryKeys: [refreshKey], onRefreshResult }),
      { wrapper: makeWrapper(client) },
    );

    await act(async () => { await result.current.submit({ value: 1 }); });
    await waitFor(() => expect(result.current.status).toBe("refresh-failed"));
    expect(onRefreshResult).toHaveBeenCalledWith(false);
    shouldFail = false;
    await act(async () => { expect(await result.current.checkData()).toBe(true); });
    expect(result.current.status).toBe("success");
    expect(result.current.reloadError).toBeNull();
    expect(onRefreshResult).toHaveBeenCalledTimes(1);
  });
  it("keeps the attempt uncertain when result mapping throws after the send", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const send = vi.fn<() => Promise<Result>>().mockResolvedValue({ id: 7 });
    const execute = vi.fn<Execute>().mockImplementation(async () => {
      await send();
      throw new TypeError("response mapping failed");
    });
    const { result } = renderHook(() => useOutcomeHarness({ execute, identity }), { wrapper: makeWrapper(client) });

    await act(async () => {
      await expect(result.current.submit({ value: 7 })).rejects.toThrow(TypeError);
    });
    await waitFor(() => expect(result.current.status).toBe("uncertain"));

    const attempt = result.current.pendingAttempt;
    expect(send).toHaveBeenCalledTimes(1);
    expect(attempt).toMatchObject({ payload: { value: 7 }, key: expect.any(String), identity: "account-a" });

    await act(async () => {
      await result.current.submit({ value: 8 });
    });

    expect(execute).toHaveBeenCalledTimes(1);
    expect(send).toHaveBeenCalledTimes(1);
    expect(result.current.pendingAttempt).toEqual(attempt);
  });

  it("resends the same payload and key, refuses changed input, and serializes fast resends", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    let resolveReplay: (value: Result) => void = () => undefined;
    const execute = vi
      .fn<Execute>()
      .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new TypeError("Failed to fetch")))
      .mockImplementationOnce(() => new Promise<Result>((resolve) => { resolveReplay = resolve; }));
    const { result } = renderHook(() => useOutcomeHarness({ execute, identity }), { wrapper: makeWrapper(client) });

    await act(async () => {
      await result.current.submit({ value: 1 }).catch(() => undefined);
    });
    const attempt = result.current.pendingAttempt;
    expect(result.current.status).toBe("uncertain");
    expect(attempt).toMatchObject({ payload: { value: 1 }, identity: "account-a" });

    await act(async () => {
      await result.current.submit({ value: 2 });
    });
    expect(execute).toHaveBeenCalledTimes(1);

    let firstResend: Promise<CommandOutcomeResult<Result>> | undefined;
    let secondResend: Promise<CommandOutcomeResult<Result>> | undefined;
    await act(async () => {
      firstResend = result.current.resend();
      secondResend = result.current.resend();
      await Promise.resolve();
    });
    expect(execute).toHaveBeenCalledTimes(2);

    await act(async () => {
      resolveReplay({ id: 7 });
      await Promise.all([firstResend, secondResend]);
    });
    expect(execute.mock.calls.map(([payload, key]) => [payload, key])).toEqual([
      [{ value: 1 }, attempt?.key],
      [{ value: 1 }, attempt?.key],
    ]);
    expect(result.current.pendingAttempt).toBeNull();
    expect(result.current.status).toBe("success");
  });

  it.each([
    [401, "Unauthorized", { code: "UNAUTHORIZED", message: "Unauthorized" }],
    [403, "Akses ditolak", { code: "FORBIDDEN", message: "Akses ditolak" }],
    [404, "Parameter tidak ditemukan", { code: "NOT_FOUND", message: "Parameter tidak ditemukan" }],
    [409, "Kunci sudah digunakan", { code: "IDEMPOTENCY_CONFLICT", message: "Kunci sudah digunakan" }],
    [422, "Input tidak valid", { code: "VALIDATION_ERROR", message: "Input tidak valid", details: [] }],
    [429, "Terlalu banyak permintaan", { code: "TOO_MANY_REQUESTS", message: "Terlalu banyak permintaan" }],
    [500, "Server error", { code: "INTERNAL_SERVER_ERROR", message: "Server error" }],
  ])("keeps a resend response %i uncertain", async (status, message, body) => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const execute = vi
      .fn<Execute>()
      .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new TypeError("Failed to fetch")))
      .mockRejectedValueOnce(new ApiClientError(status, message, body));
    const { result } = renderHook(() => useOutcomeHarness({ execute, identity }), { wrapper: makeWrapper(client) });

    await act(async () => {
      await result.current.submit({ value: 1 }).catch(() => undefined);
    });
    await act(async () => {
      await result.current.resend().catch(() => undefined);
    });

    expect(result.current.status).toBe("uncertain");
    expect(result.current.pendingAttempt).not.toBeNull();
    expect(result.current.canResend).toBe(![401, 403, 404].includes(status));
    await act(async () => {
      await result.current.submit({ value: 2 });
    });
    expect(execute).toHaveBeenCalledTimes(2);
  });

  it("an identity change before the first send is a failure that sent nothing", async () => {
    const client = makeClient();
    const execute = vi.fn<Execute>().mockResolvedValue({ id: 1 });
    const { result } = renderHook(() => useStateIdentityHarness(execute), { wrapper: makeWrapper(client) });
    let submitted: Promise<unknown> | undefined;
    act(() => {
      submitted = result.current.submit({ value: 1 }).catch(() => undefined);
      result.current.setIdentity("account-b");
    });
    await act(async () => {
      await submitted;
    });

    expect(execute).not.toHaveBeenCalled();
    expect(result.current.status).toBe("failure");
    expect(result.current.pendingAttempt).toBeNull();
    expect(result.current.canResend).toBe(false);
  });

  it("H2: a submit reference captured before an uncertain result sends nothing afterwards", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const execute = vi.fn<Execute>().mockRejectedValue(new ApiOutcomeUnknownError("network", new TypeError("offline")));
    const { result } = renderHook(() => useOutcomeHarness({ execute, identity }), { wrapper: makeWrapper(client) });
    const staleSubmit = result.current.submit;

    await act(async () => { await staleSubmit({ value: 1 }).catch(() => undefined); });
    expect(execute).toHaveBeenCalledTimes(1);
    await act(async () => { expect(await staleSubmit({ value: 2 })).toEqual({ sent: false, reason: "blocked" }); });

    expect(execute).toHaveBeenCalledTimes(1);
  });

  it("H2: a stale submit reference called in the same turn as the uncertain result is blocked", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    let rejectSend: (error: unknown) => void = () => undefined;
    const execute = vi.fn<Execute>().mockImplementationOnce(() => new Promise<Result>((_resolve, reject) => { rejectSend = reject; }));
    const { result } = renderHook(() => useOutcomeHarness({ execute, identity }), { wrapper: makeWrapper(client) });
    const staleSubmit = result.current.submit;
    let late: Promise<unknown> | undefined;

    await act(async () => {
      const first = staleSubmit({ value: 1 }).catch(() => undefined);
      await Promise.resolve();
      rejectSend(new ApiOutcomeUnknownError("network", new TypeError("offline")));
      await first;
      late = staleSubmit({ value: 2 });
    });
    await late;

    expect(execute).toHaveBeenCalledTimes(1);
  });

  it("H3: the owner holds the attempt from the send start and sees each phase", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const seen: Array<string> = [];
    let rejectSend: (error: unknown) => void = () => undefined;
    let resolveReplay: (value: Result) => void = () => undefined;
    const execute = vi.fn<Execute>()
      .mockImplementationOnce(() => new Promise<Result>((_resolve, reject) => { rejectSend = reject; }))
      .mockImplementationOnce(() => new Promise<Result>((resolve) => { resolveReplay = resolve; }));
    const onAttempt = vi.fn((attempt: Attempt | null) => { seen.push(attempt === null ? "null" : `${attempt.phase}:${attempt.replay}`); });
    const { result } = renderHook(() => useOutcomeHarness({ execute, identity, onAttempt }), { wrapper: makeWrapper(client) });

    let first: Promise<unknown> | undefined;
    await act(async () => { first = result.current.submit({ value: 1 }).catch(() => undefined); await Promise.resolve(); });
    expect(seen).toEqual(["sending:false"]);
    expect(result.current.pendingAttempt?.phase).toBe("sending");
    expect(result.current.status).toBe("saving");
    expect(result.current.canResend).toBe(false);
    expect(result.current.resending).toBe(false);

    await act(async () => { rejectSend(new ApiOutcomeUnknownError("network", new TypeError("offline"))); await first; });
    expect(seen).toEqual(["sending:false", "uncertain:true"]);
    expect(result.current.status).toBe("uncertain");
    expect(result.current.canResend).toBe(true);

    let second: Promise<unknown> | undefined;
    await act(async () => { second = result.current.resend(); await Promise.resolve(); });
    expect(seen).toEqual(["sending:false", "uncertain:true", "sending:true"]);
    expect(result.current.resending).toBe(true);
    expect(result.current.canResend).toBe(true);
    act(() => { expect(result.current.discard()).toBe(false); });
    expect(result.current.pendingAttempt?.phase).toBe("sending");

    await act(async () => { resolveReplay({ id: 3 }); await second; });
    expect(seen).toEqual(["sending:false", "uncertain:true", "sending:true", "null"]);
    expect(result.current.pendingAttempt).toBeNull();
    expect(result.current.status).toBe("success");
  });

  it("H3: a confirmed failure of the first attempt clears the owner's attempt", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const seen: Array<string> = [];
    let rejectSend: (error: unknown) => void = () => undefined;
    const execute = vi.fn<Execute>().mockImplementationOnce(() => new Promise<Result>((_resolve, reject) => { rejectSend = reject; }));
    const onAttempt = (attempt: Attempt | null) => { seen.push(attempt === null ? "null" : attempt.phase); };
    const { result } = renderHook(() => useOutcomeHarness({ execute, identity, onAttempt }), { wrapper: makeWrapper(client) });

    let first: Promise<unknown> | undefined;
    await act(async () => { first = result.current.submit({ value: 1 }).catch(() => undefined); await Promise.resolve(); });
    await act(async () => { rejectSend(new ApiClientError(422, "Tidak valid", { code: "VALIDATION_ERROR" })); await first; });

    // The failure stays in the slot with its key until a sheet has shown it, then the slot is released.
    expect(seen).toEqual(["sending", "failed"]);
    act(() => { result.current.acknowledge(result.current.firstSendFailure?.key ?? "none"); });
    expect(seen).toEqual(["sending", "failed", "null"]);
    expect(result.current.pendingAttempt).toBeNull();
  });

  it("H3: a second hook on the slot of a running send cannot send, resend, or discard it", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const first = vi.fn<Execute>().mockImplementation(() => new Promise<Result>(() => undefined));
    const second = vi.fn<Execute>();
    const { result } = renderHook(() => useTwoOnOneSlot({ first, second, identity }), { wrapper: makeWrapper(client) });
    await act(async () => { void result.current.a.submit({ value: 1 }); await Promise.resolve(); });
    expect(result.current.slot.attempt?.phase).toBe("sending");

    expect(result.current.b.status).toBe("saving");
    expect(result.current.b.isSaving).toBe(true);
    expect(result.current.b.canResend).toBe(false);
    await act(async () => {
      expect(await result.current.b.submit({ value: 2 })).toEqual({ sent: false, reason: "blocked" });
      expect(await result.current.b.resend()).toEqual({ sent: false, reason: "blocked" });
    });
    act(() => { expect(result.current.b.discard()).toBe(false); });
    expect(first).toHaveBeenCalledTimes(1);
    expect(second).not.toHaveBeenCalled();
  });

  it("R3-H2: an offline submit ends uncertain and keeps the claim, so a second hook on the slot sends nothing and nothing leaves when the network returns", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const first = vi.fn<Execute>().mockResolvedValue({ id: 1 });
    const second = vi.fn<Execute>().mockResolvedValue({ id: 2 });
    const { result } = renderHook(() => useTwoOnOneSlot({ first, second, identity }), { wrapper: makeWrapper(client) });
    onlineManager.setOnline(false);

    await act(async () => { await result.current.a.submit({ value: 1 }).catch(() => undefined); });
    // Nothing was sent, the mutation is not paused, and the slot holds the command with its key for Kirim Ulang.
    expect(first).not.toHaveBeenCalled();
    expect(client.getMutationCache().getAll().every((mutation) => !mutation.state.isPaused)).toBe(true);
    expect(result.current.slot.attempt).toMatchObject({ phase: "uncertain", payload: { value: 1 } });

    await act(async () => { expect(await result.current.b.submit({ value: 1 })).toEqual({ sent: false, reason: "blocked" }); });
    expect(client.getMutationCache().getAll()).toHaveLength(1);

    onlineManager.setOnline(true);
    await act(async () => { await new Promise((resolve) => setTimeout(resolve, 20)); });
    expect(first).not.toHaveBeenCalled();
    expect(second).not.toHaveBeenCalled();
    expect(result.current.slot.attempt).toMatchObject({ phase: "uncertain" });
  });

  it("R3-H1: a stale continuation of identity A cannot clear or change the attempt of identity B", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    let rejectA: (error: unknown) => void = () => undefined;
    let resolveB: (value: Result) => void = () => undefined;
    const first = vi.fn<Execute>().mockImplementation(() => new Promise<Result>((_resolve, reject) => { rejectA = reject; }));
    const second = vi.fn<Execute>().mockImplementation(() => new Promise<Result>((resolve) => { resolveB = resolve; }));
    const { result, rerender } = renderHook(() => useTwoOnOneSlot({ first, second, identity }), { wrapper: makeWrapper(client) });

    let sendA: Promise<unknown> | undefined;
    await act(async () => { sendA = result.current.a.submit({ value: 1 }).catch(() => undefined); await Promise.resolve(); });
    const keyA = result.current.slot.attempt?.key;
    // The session changes: attempt A is dropped, and the new session starts its own command B.
    identity.current = "account-b";
    rerender();
    await waitFor(() => expect(result.current.slot.attempt).toBeNull());
    // The sheet of the old session is gone: the new session starts from a clean hook (a sheet opened after the change).
    act(() => { result.current.b.discard(); });
    let sendB: Promise<unknown> | undefined;
    await act(async () => { sendB = result.current.b.submit({ value: 2 }); await Promise.resolve(); });
    const keyB = result.current.slot.attempt?.key;
    expect(keyB).toBeDefined();
    expect(keyB).not.toBe(keyA);

    // The answer of A arrives late with an identity error: it must not touch B.
    await act(async () => { rejectA(new ApiOutcomeUnknownError("identity", new Error("session changed"))); await sendA; });
    expect(result.current.slot.attempt).toMatchObject({ key: keyB, phase: "sending", identity: "account-b" });

    await act(async () => { resolveB({ id: 2 }); await sendB; });
    expect(result.current.slot.attempt).toBeNull();
    expect(result.current.slot.committedKey).toBe(keyB);
  });

  it("R3-M1: a resend rejection is written to the slot, so a hook that mounted later sees it", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const lost = new ApiOutcomeUnknownError("network", new TypeError("offline"));
    const sender = vi.fn<Execute>().mockRejectedValueOnce(lost);
    const later = vi.fn<Execute>();
    const { result } = renderHook(() => useTwoOnOneSlot({ first: sender, second: later, identity }), { wrapper: makeWrapper(client) });
    await act(async () => { await result.current.a.submit({ value: 1 }).catch(() => undefined); });

    // A 429 keeps the command uncertain with its message.
    sender.mockRejectedValueOnce(new ApiClientError(429, "Terlalu sering", { code: "TOO_MANY_REQUESTS" }));
    await act(async () => { await result.current.a.resend().catch(() => undefined); });
    expect(result.current.b.error).toMatchObject({ status: 429 });
    expect(result.current.b.canResend).toBe(true);

    // A 403 blocks every later resend, for the new hook too.
    sender.mockRejectedValueOnce(new ApiClientError(403, "Ditolak", { code: "FORBIDDEN" }));
    await act(async () => { await result.current.a.resend().catch(() => undefined); });
    expect(result.current.slot.attempt?.result).toMatchObject({ kind: "blocked", reason: "access" });
    expect(result.current.b.canResend).toBe(false);
    expect(result.current.b.error).toMatchObject({ status: 403 });
    await act(async () => { expect(await result.current.b.resend()).toEqual({ sent: false, reason: "blocked" }); });
    expect(later).not.toHaveBeenCalled();
  });

  it("R3-M1: a listed post-replay code reaches the hook that is mounted now; acknowledging it frees the slot", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const sender = vi.fn<Execute>()
      .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new TypeError("offline")))
      .mockRejectedValueOnce(new ApiClientError(422, "Catatan wajib", { code: "REASON_REQUIRED" }));
    const later = vi.fn<Execute>();
    const { result } = renderHook(() => useTwoOnOneSlot({ first: sender, second: later, identity }), { wrapper: makeWrapper(client) });
    await act(async () => { await result.current.a.submit({ value: 1 }).catch(() => undefined); });
    await act(async () => { await result.current.a.resend().catch(() => undefined); });

    expect(result.current.b.postReplayRejection?.error).toMatchObject({ status: 422 });
    expect(result.current.b.canResend).toBe(false);
    expect(result.current.slot.attempt).not.toBeNull();

    act(() => { result.current.b.acknowledge(result.current.b.postReplayRejection?.key ?? "none"); });

    expect(result.current.slot.attempt).toBeNull();
    expect(result.current.b.postReplayRejection).toBeNull();
    expect(result.current.b.status).toBe("failure");
    // The command is over: the same payload is a new command with a new key.
    later.mockResolvedValueOnce({ id: 5 });
    await act(async () => { await result.current.b.submit({ value: 1 }); });
    expect(later.mock.calls[0]?.[1]).not.toBe(sender.mock.calls[0]?.[1]);
  });

  it("R4-M1: acknowledge releases only the shown key, and only for a listed post-replay code", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const sender = vi.fn<Execute>()
      .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new TypeError("offline")))
      .mockRejectedValueOnce(new ApiClientError(429, "Terlalu sering", { code: "TOO_MANY_REQUESTS" }))
      .mockRejectedValueOnce(new ApiClientError(422, "Tidak valid", { code: "VALIDATION_ERROR" }))
      .mockRejectedValueOnce(new ApiClientError(422, "Catatan wajib", { code: "REASON_REQUIRED" }));
    const { result } = renderHook(() => useTwoOnOneSlot({ first: sender, second: vi.fn<Execute>(), identity }), { wrapper: makeWrapper(client) });
    await act(async () => { await result.current.a.submit({ value: 1 }).catch(() => undefined); });
    const key = result.current.slot.attempt?.key ?? "none";

    // A 429 and a generic validation error are stored as rejections but are not listed codes: the slot stays.
    for (let round = 0; round < 2; round += 1) {
      await act(async () => { await result.current.a.resend().catch(() => undefined); });
      expect(result.current.slot.attempt?.result).toMatchObject({ kind: "rejected" });
      act(() => { expect(result.current.b.acknowledge(key)).toBe(false); });
      expect(result.current.slot.attempt?.key).toBe(key);
    }

    // A listed code with a stale key does nothing; with the shown key it releases the slot.
    await act(async () => { await result.current.a.resend().catch(() => undefined); });
    expect(result.current.b.postReplayRejection?.key).toBe(key);
    act(() => { expect(result.current.b.acknowledge("an-old-key")).toBe(false); });
    expect(result.current.slot.attempt?.key).toBe(key);
    act(() => { expect(result.current.b.acknowledge(key)).toBe(true); });
    expect(result.current.slot.attempt).toBeNull();
  });

  it("R4-M2: a confirmed failure of the first send stays in the slot with its key and payload for a mounted hook", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const sender = vi.fn<Execute>().mockRejectedValueOnce(new ApiClientError(422, "Kuantitas tidak valid", { code: "VALIDATION_ERROR" }));
    const later = vi.fn<Execute>();
    const { result } = renderHook(() => useTwoOnOneSlot({ first: sender, second: later, identity }), { wrapper: makeWrapper(client) });

    await act(async () => { await result.current.a.submit({ value: 1 }).catch(() => undefined); });

    const failure = result.current.b.firstSendFailure;
    expect(failure?.error).toMatchObject({ status: 422 });
    expect(failure?.attempt).toMatchObject({ key: result.current.slot.attempt?.key, payload: { value: 1 }, phase: "failed" });
    expect(result.current.b.status).toBe("failure");
    expect(result.current.b.canResend).toBe(false);
    // The slot is taken until the failure is shown: nothing else can be sent meanwhile.
    await act(async () => { expect(await result.current.b.submit({ value: 1 })).toEqual({ sent: false, reason: "blocked" }); });
    act(() => { expect(result.current.b.acknowledge("an-old-key")).toBe(false); });
    act(() => { expect(result.current.b.acknowledge(failure?.key ?? "none")).toBe(true); });
    expect(result.current.slot.attempt).toBeNull();
    expect(later).not.toHaveBeenCalled();
  });

  it("R5-M2: the hook that shows a first-send failure keeps its key: an identical retry reuses it, a changed payload gets a new one", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const sender = vi.fn<Execute>().mockRejectedValueOnce(new ApiClientError(422, "Kuantitas tidak valid", { code: "VALIDATION_ERROR" }));
    const later = vi.fn<Execute>()
      .mockRejectedValueOnce(new ApiClientError(422, "Kuantitas tidak valid", { code: "VALIDATION_ERROR" }))
      .mockResolvedValue({ id: 2 });
    const { result } = renderHook(() => useTwoOnOneSlot({ first: sender, second: later, identity }), { wrapper: makeWrapper(client) });
    await act(async () => { await result.current.a.submit({ value: 1 }).catch(() => undefined); });
    const firstKey = result.current.slot.attempt?.key;
    expect(firstKey).toBeDefined();

    // The restored hook (b) shows the failure and acknowledges it. Its key layer has never seen this command.
    act(() => { expect(result.current.b.acknowledge(firstKey ?? "none")).toBe(true); });
    expect(result.current.slot.attempt).toBeNull();

    await act(async () => { await result.current.b.submit({ value: 1 }).catch(() => undefined); });
    expect(later).toHaveBeenCalledTimes(1);
    expect(later.mock.calls[0]?.[1]).toBe(firstKey);

    // Rejected again and shown again: still the first key. A changed payload is another command with a new key.
    act(() => { expect(result.current.b.acknowledge(firstKey ?? "none")).toBe(true); });
    await act(async () => { await result.current.b.submit({ value: 2 }); });
    expect(later).toHaveBeenCalledTimes(2);
    expect(later.mock.calls[1]?.[1]).not.toBe(firstKey);
  });

  it("R5-M2: a first send answered with a release code is not adopted: the retry gets a new key", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const sender = vi.fn<Execute>().mockRejectedValueOnce(new ApiClientError(409, "Kunci dipakai", { code: "IDEMPOTENCY_CONFLICT" }));
    const later = vi.fn<Execute>().mockResolvedValue({ id: 2 });
    const { result } = renderHook(() => useTwoOnOneSlot({ first: sender, second: later, identity }), { wrapper: makeWrapper(client) });
    await act(async () => { await result.current.a.submit({ value: 1 }).catch(() => undefined); });
    const firstKey = result.current.slot.attempt?.key;

    act(() => { expect(result.current.b.acknowledge(firstKey ?? "none")).toBe(true); });
    await act(async () => { await result.current.b.submit({ value: 1 }); });

    expect(later.mock.calls[0]?.[1]).not.toBe(firstKey);
  });

  it("R4-M4: an identity A, B, A round trip after an offline attempt sends nothing under a key the slot does not hold", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const execute = vi.fn<Execute>().mockResolvedValue({ id: 1 });
    const { result, rerender } = renderHook(() => useOutcomeHarness({ execute, identity }), { wrapper: makeWrapper(client) });
    onlineManager.setOnline(false);

    await act(async () => { await result.current.submit({ value: 1 }).catch(() => undefined); });
    const claimed = result.current.pendingAttempt?.key;
    expect(claimed).toBeDefined();

    // The session goes A, B, A: the page drops the command (the slot is empty again).
    identity.current = "account-b";
    rerender();
    await waitFor(() => expect(result.current.pendingAttempt).toBeNull());
    identity.current = "account-a";
    rerender();
    onlineManager.setOnline(true);
    await act(async () => { await new Promise((resolve) => setTimeout(resolve, 20)); });

    // The identity matches again, but the slot no longer holds K1: nothing is sent, and certainly not a new key.
    expect(execute).not.toHaveBeenCalled();
    expect(result.current.pendingAttempt).toBeNull();
    expect(await act(async () => result.current.resend())).toEqual({ sent: false, reason: "blocked" });
  });

  it("M1: a failing commit hook after a confirmed save is a refresh failure, not a save failure", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const execute = vi.fn<Execute>().mockResolvedValue({ id: 7 });
    const onRefreshResult = vi.fn();
    const { result } = renderHook(
      () => useOutcomeHarness({ execute, identity, onRefreshResult, onCommit: () => { throw new TypeError("commit hook failed"); } }),
      { wrapper: makeWrapper(client) },
    );

    await act(async () => { expect(await result.current.submit({ value: 1 })).toEqual({ sent: true, response: { id: 7 } }); });

    await waitFor(() => expect(result.current.status).toBe("refresh-failed"));
    expect(result.current.pendingAttempt).toBeNull();
    expect(onRefreshResult).toHaveBeenCalledWith(false);
  });

  it("M1: a failing target selection after a confirmed resend is a refresh failure", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const execute = vi.fn<Execute>()
      .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new TypeError("offline")))
      .mockResolvedValueOnce({ id: 7 });
    const { result } = renderHook(
      () => useOutcomeHarness({ execute, identity, refreshQueryKeys: () => { throw new TypeError("no targets"); } }),
      { wrapper: makeWrapper(client) },
    );
    await act(async () => { await result.current.submit({ value: 1 }).catch(() => undefined); });

    await act(async () => { expect(await result.current.resend()).toMatchObject({ sent: true }); });

    await waitFor(() => expect(result.current.status).toBe("refresh-failed"));
    expect(result.current.pendingAttempt).toBeNull();
  });

  it("M3: Periksa Data reads its own targets, so a failing history read does not fail it", async () => {
    const client = makeClient();
    const checkKey = ["target", "check"] as const;
    const historyKey = ["target", "history"] as const;
    let historyFails = false;
    await client.query({ queryKey: checkKey, queryFn: async () => "old" });
    await client.query({ queryKey: historyKey, queryFn: async () => { if (historyFails) throw new Error("history failed"); return "old"; } });
    historyFails = true;
    const identity = { current: "account-a" as Identity };
    const execute = vi.fn<Execute>().mockRejectedValue(new ApiOutcomeUnknownError("network", new TypeError("offline")));
    const { result } = renderHook(
      () => useOutcomeHarness({ execute, identity, refreshQueryKeys: [checkKey, historyKey], checkQueryKeys: [checkKey] }),
      { wrapper: makeWrapper(client) },
    );
    await act(async () => { await result.current.submit({ value: 1 }).catch(() => undefined); });

    await act(async () => { expect(await result.current.checkData()).toBe(true); });
    expect(result.current.reloadError).toBeNull();
  });

  it("a confirmed 4xx on the first submit is held with its key until it is shown, then unlocks the command", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const execute = vi.fn<Execute>().mockRejectedValueOnce(new ApiClientError(422, "Tidak valid", { code: "VALIDATION_ERROR" }));
    const { result } = renderHook(() => useOutcomeHarness({ execute, identity }), { wrapper: makeWrapper(client) });

    await act(async () => {
      await result.current.submit({ value: 1 }).catch(() => undefined);
    });

    expect(result.current.status).toBe("failure");
    expect(result.current.canResend).toBe(false);
    expect(result.current.firstSendFailure?.error).toMatchObject({ status: 422 });
    expect(result.current.firstSendFailure?.attempt.payload).toEqual({ value: 1 });
    act(() => { result.current.acknowledge(result.current.firstSendFailure?.key ?? "none"); });
    expect(result.current.pendingAttempt).toBeNull();
  });

  it("says explicitly whether a send happened", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const execute = vi
      .fn<Execute>()
      .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new TypeError("Failed to fetch")))
      .mockResolvedValueOnce({ id: 9 });
    const { result } = renderHook(() => useOutcomeHarness({ execute, identity }), { wrapper: makeWrapper(client) });

    await act(async () => {
      await result.current.submit({ value: 1 }).catch(() => undefined);
    });
    await act(async () => {
      expect(await result.current.submit({ value: 2 })).toEqual({ sent: false, reason: 'blocked' });
    });
    identity.current = 'account-b'
    await act(async () => {
      expect(await result.current.resend()).toEqual({ sent: false, reason: 'identity-changed' });
    });
    expect(execute).toHaveBeenCalledTimes(1);

    identity.current = 'account-a'
    act(() => result.current.discard())
    await act(async () => {
      expect(await result.current.submit({ value: 3 })).toEqual({ sent: true, response: { id: 9 } });
    });
  });

  it("unlocks after a listed post-replay code", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const execute = vi
      .fn<Execute>()
      .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new TypeError("Failed to fetch")))
      .mockRejectedValueOnce(new ApiClientError(409, "Data sudah berubah", { code: "STALE_VERSION", message: "Data sudah berubah" }));
    const { result } = renderHook(() => useOutcomeHarness({ execute, identity }), { wrapper: makeWrapper(client) });

    await act(async () => {
      await result.current.submit({ value: 1 }).catch(() => undefined);
    });
    await act(async () => {
      await result.current.resend().catch(() => undefined);
    });

    // The rejection lives in the slot until the sheet that is mounted has shown it.
    expect(result.current.pendingAttempt?.result).toMatchObject({ kind: "rejected" });
    expect(result.current.postReplayRejection?.error).toMatchObject({ status: 409 });
    expect(result.current.canResend).toBe(false);
    act(() => { result.current.acknowledge(result.current.postReplayRejection?.key ?? "none"); });
    expect(result.current.status).toBe("failure");
    expect(result.current.pendingAttempt).toBeNull();
    expect(result.current.canResend).toBe(false);
  });

  it("does not resend after an identity change and drops the caller-owned attempt", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const execute = vi.fn<Execute>().mockRejectedValue(
      new ApiOutcomeUnknownError("network", new TypeError("Failed to fetch")),
    );
    const { result, rerender } = renderHook(() => useOutcomeHarness({ execute, identity }), { wrapper: makeWrapper(client) });

    await act(async () => {
      await result.current.submit({ value: 1 }).catch(() => undefined);
    });
    identity.current = "account-b";
    rerender();
    await waitFor(() => expect(result.current.pendingAttempt).toBeNull());
    await act(async () => {
      await result.current.resend();
    });

    expect(execute).toHaveBeenCalledTimes(1);
    expect(result.current.status).toBe("uncertain");
    expect(result.current.canResend).toBe(false);
  });

  it("an offline resend does not resume after the identity changed and the network returned", async () => {
    const client = makeClient();
    const identity = { current: "account-a" as Identity };
    const execute = vi
      .fn<Execute>()
      .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new TypeError("Failed to fetch")));
    const { result, rerender } = renderHook(() => useOutcomeHarness({ execute, identity }), { wrapper: makeWrapper(client) });

    await act(async () => {
      await result.current.submit({ value: 1 }).catch(() => undefined);
    });
    onlineManager.setOnline(false);
    await act(async () => {
      await result.current.resend().catch(() => undefined);
    });
    identity.current = "account-b";
    rerender();
    onlineManager.setOnline(true);
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 20));
    });

    expect(execute).toHaveBeenCalledTimes(1);
    expect(result.current.pendingAttempt).toBeNull();
  });

  it("keeps a confirmed commit successful when its target refresh fails", async () => {
    const client = makeClient();
    const refreshKey = ["target", "failed"] as const;
    let queryCalls = 0;
    await client.query({
      queryKey: refreshKey,
      queryFn: async () => {
        queryCalls += 1;
        if (queryCalls > 1) throw new Error("read failed");
        return "old";
      },
    });
    const identity = { current: "account-a" as Identity };
    const execute = vi.fn<Execute>().mockResolvedValue({ id: 7 });
    const { result } = renderHook(
      () => useOutcomeHarness({ execute, identity, refreshQueryKeys: [refreshKey] }),
      { wrapper: makeWrapper(client) },
    );

    await act(async () => {
      await result.current.submit({ value: 1 });
    });
    await waitFor(() => expect(result.current.status).toBe("refresh-failed"));

    expect(execute).toHaveBeenCalledTimes(1);
    expect(result.current.error).toBeNull();
    expect(result.current.pendingAttempt).toBeNull();
  });

  it("accepts a fresh target refresh and treats a paused refresh as failed", async () => {
    const client = makeClient();
    const freshKey = ["target", "fresh"] as const;
    let freshCalls = 0;
    await client.query({
      queryKey: freshKey,
      queryFn: async () => {
        freshCalls += 1;
        return freshCalls;
      },
    });
    const identity = { current: "account-a" as Identity };
    const freshExecute = vi.fn<Execute>().mockResolvedValue({ id: 7 });
    const freshHook = renderHook(
      () => useOutcomeHarness({ execute: freshExecute, identity, refreshQueryKeys: [freshKey] }),
      { wrapper: makeWrapper(client) },
    );

    await act(async () => {
      await freshHook.result.current.submit({ value: 1 });
    });
    await waitFor(() => expect(freshHook.result.current.status).toBe("success"));
    expect(client.getQueryState(freshKey)?.dataUpdatedAt).toBeGreaterThan(0);

    const pausedKey = ["target", "paused"] as const;
    await client.query({ queryKey: pausedKey, queryFn: async () => "old" });
    const pausedExecute = vi.fn<Execute>().mockImplementation(async () => {
      onlineManager.setOnline(false);
      return { id: 8 };
    });
    const pausedHook = renderHook(
      () => useOutcomeHarness({ execute: pausedExecute, identity, refreshQueryKeys: [pausedKey] }),
      { wrapper: makeWrapper(client) },
    );

    await act(async () => {
      await pausedHook.result.current.submit({ value: 2 });
    });
    await waitFor(() => expect(pausedHook.result.current.status).toBe("refresh-failed"));
    expect(client.getQueryState(pausedKey)?.fetchStatus).toBe("paused");
    onlineManager.setOnline(true);
  });

  // BR31, AC42, AC73: an attempt that is tapped offline is never sent later without the person. The browser event
  // drives the TanStack onlineManager, not `navigator.onLine`, so the tests fire the event itself.
  describe("offline attempt (BR31)", () => {
    const goOffline = () => act(() => { window.dispatchEvent(new Event("offline")); });
    const goOnline = () => act(() => { window.dispatchEvent(new Event("online")); });

    it("a submit tapped after the offline event ends uncertain at once, sends nothing, and sends nothing when the network returns", async () => {
      const client = makeClient();
      const identity = { current: "account-a" as Identity };
      const execute = vi.fn<Execute>().mockResolvedValue({ id: 1 });
      const { result } = renderHook(() => useOutcomeHarness({ execute, identity }), { wrapper: makeWrapper(client) });
      goOffline();
      expect(onlineManager.isOnline()).toBe(false);

      let outcome: unknown;
      await act(async () => { outcome = await result.current.submit({ value: 1 }).catch((error: unknown) => error); });

      expect(outcome).toBeInstanceOf(ApiOutcomeUnknownError);
      expect(result.current.status).toBe("uncertain");
      expect(result.current.canResend).toBe(true);
      expect(result.current.isSaving).toBe(false);
      expect(client.getMutationCache().getAll().every((mutation) => !mutation.state.isPaused)).toBe(true);
      const key = result.current.attempt?.key;
      expect(key).toBeDefined();

      goOnline();
      await act(async () => { await new Promise((resolve) => setTimeout(resolve, 20)); });
      expect(execute).not.toHaveBeenCalled();
      expect(result.current.attempt?.key).toBe(key);
      expect(result.current.status).toBe("uncertain");
    });

    it("only Kirim Ulang sends the attempt again, with the same key", async () => {
      const client = makeClient();
      const identity = { current: "account-a" as Identity };
      const execute = vi.fn<Execute>().mockResolvedValue({ id: 1 });
      const { result } = renderHook(() => useOutcomeHarness({ execute, identity }), { wrapper: makeWrapper(client) });
      goOffline();
      await act(async () => { await result.current.submit({ value: 1 }).catch(() => undefined); });
      const key = result.current.attempt?.key;

      // A resend that is tapped while the network is still off sends nothing and keeps the attempt.
      await act(async () => { await result.current.resend().catch(() => undefined); });
      expect(execute).not.toHaveBeenCalled();
      expect(result.current.status).toBe("uncertain");
      expect(result.current.attempt?.key).toBe(key);

      goOnline();
      await act(async () => { await result.current.resend(); });
      expect(execute).toHaveBeenCalledTimes(1);
      expect(execute.mock.calls[0]?.[1]).toBe(key);
      expect(execute.mock.calls[0]?.[0]).toEqual({ value: 1 });
      expect(result.current.attempt).toBeNull();
    });

    it("a resend tapped offline after a network failure stays uncertain when the connection returns", async () => {
      const client = makeClient();
      const identity = { current: "account-a" as Identity };
      const execute = vi.fn<Execute>().mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new TypeError("Failed to fetch")));
      const { result } = renderHook(() => useOutcomeHarness({ execute, identity }), { wrapper: makeWrapper(client) });
      await act(async () => { await result.current.submit({ value: 1 }).catch(() => undefined); });
      goOffline();
      await act(async () => { await result.current.resend().catch(() => undefined); });
      goOnline();
      await act(async () => { await new Promise((resolve) => setTimeout(resolve, 20)); });

      expect(execute).toHaveBeenCalledTimes(1);
      expect(result.current.status).toBe("uncertain");
    });
  });
});
