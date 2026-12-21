import { describe, expect, it } from "vitest";
import { commandSlotReducer, type CommandSlotAttempt, type CommandSlotState } from "@/hooks/use-command-attempt-slot";

type Attempt = CommandSlotAttempt<{ value: number }, string, { slug?: string }>;
type State = CommandSlotState<{ value: number }, string, { slug?: string }>;

const attempt = (key: string, overrides: Partial<Attempt> = {}): Attempt => ({
  key,
  payload: { value: 1 },
  identity: "account-a",
  target: { slug: "ship-a" },
  postReplayCodes: ["STALE_VERSION"],
  phase: "sending",
  replay: false,
  result: null,
  ...overrides,
});
const EMPTY: State = { attempt: null, committedKey: null };
const holding = (key: string, overrides: Partial<Attempt> = {}): State => ({ attempt: attempt(key, overrides), committedKey: null });
const ERROR = new Error("lost");

describe("commandSlotReducer: transitions with the held key", () => {
  it("claim takes an empty slot as a sending attempt", () => {
    const next = commandSlotReducer(EMPTY, { type: "claim", attempt: attempt("K1", { phase: "uncertain", replay: true }) });
    expect(next.attempt).toMatchObject({ key: "K1", phase: "sending", replay: false, result: null });
  });

  it("markUncertain turns a sending attempt into an uncertain one with its error", () => {
    const next = commandSlotReducer(holding("K1"), { type: "uncertain", key: "K1", error: ERROR });
    expect(next.attempt).toMatchObject({ phase: "uncertain", replay: true, result: { kind: "uncertain", error: ERROR } });
  });

  it("markSending starts a resend of an uncertain attempt and clears its last result", () => {
    const state = holding("K1", { phase: "uncertain", replay: true, result: { kind: "uncertain", error: ERROR } });
    const next = commandSlotReducer(state, { type: "sending", key: "K1" });
    expect(next.attempt).toMatchObject({ phase: "sending", replay: true, result: null });
  });

  it("recordResendRejection keeps the attempt uncertain and stores the rejection", () => {
    const next = commandSlotReducer(holding("K1", { replay: true }), { type: "rejection", key: "K1", error: ERROR });
    expect(next.attempt).toMatchObject({ phase: "uncertain", result: { kind: "rejected", error: ERROR } });
  });

  it("block stores the reason and stops every resend", () => {
    const blocked = commandSlotReducer(holding("K1", { replay: true }), { type: "block", key: "K1", reason: "access", error: ERROR });
    expect(blocked.attempt).toMatchObject({ phase: "uncertain", result: { kind: "blocked", reason: "access", error: ERROR } });
    expect(commandSlotReducer(blocked, { type: "sending", key: "K1" })).toBe(blocked);
  });

  it("release empties the slot; a confirmed success records the key", () => {
    expect(commandSlotReducer(holding("K1"), { type: "release", key: "K1", committed: false })).toEqual({ attempt: null, committedKey: null });
    expect(commandSlotReducer(holding("K1"), { type: "release", key: "K1", committed: true })).toEqual({ attempt: null, committedKey: "K1" });
  });
});

describe("commandSlotReducer: the same transitions with another key change nothing", () => {
  const stale = (state: State) => ([
    { type: "uncertain", key: "OLD", error: ERROR },
    { type: "sending", key: "OLD" },
    { type: "rejection", key: "OLD", error: ERROR },
    { type: "block", key: "OLD", reason: "identity", error: ERROR },
    { type: "release", key: "OLD", committed: true },
  ] as const).map((action) => [action.type, commandSlotReducer(state, action), state] as const);

  it.each(stale(holding("NEW", { phase: "uncertain", replay: true })))("%s with a stale key returns the same state", (_type, next, state) => {
    expect(next).toBe(state);
  });

  it("a stale key cannot change an empty slot either", () => {
    for (const [, next, state] of stale(EMPTY)) expect(next).toBe(state);
  });

  it("claim fails while another attempt holds the slot, also for the same key", () => {
    const state = holding("K1");
    expect(commandSlotReducer(state, { type: "claim", attempt: attempt("K2") })).toBe(state);
    expect(commandSlotReducer(state, { type: "claim", attempt: attempt("K1", { payload: { value: 9 } }) })).toBe(state);
  });

  it("transitions that need a phase leave the state alone when the phase does not fit", () => {
    const sending = holding("K1");
    expect(commandSlotReducer(sending, { type: "sending", key: "K1" })).toBe(sending);
    const uncertain = holding("K1", { phase: "uncertain", replay: true });
    expect(commandSlotReducer(uncertain, { type: "uncertain", key: "K1", error: ERROR })).toBe(uncertain);
    expect(commandSlotReducer(uncertain, { type: "rejection", key: "K1", error: ERROR })).toBe(uncertain);
  });
});
