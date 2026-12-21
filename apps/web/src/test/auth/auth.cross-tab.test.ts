/** @vitest-environment jsdom */
// FS02, FS04, #387: a logout or a login in one tab ends the session of the other tabs, through a BroadcastChannel.
// Two fake tabs are two jotai stores that share one in-memory channel. No message carries a token or personal data.
import { QueryClient } from "@tanstack/react-query";
import { createStore } from "jotai";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { postAuthSignal, registerAuthCrossTab } from "@/features/auth/auth.cross-tab";
import { ACCOUNT_CHANGED_PATH, hasAccountChanged } from "@/features/auth/auth.refresh-lock";
import {
  accessTokenAtom,
  currentUserAtom,
  setSessionAtom,
} from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";

type Listener = (event: { data: unknown }) => void;

/** In-memory BroadcastChannel: a message reaches every other instance of the same name, never the sender. */
class FakeChannel {
  static instances: FakeChannel[] = [];
  static posted: unknown[] = [];
  listeners: Listener[] = [];
  closed = false;
  constructor(public name: string) {
    FakeChannel.instances.push(this);
  }
  postMessage(data: unknown) {
    FakeChannel.posted.push(data);
    for (const other of FakeChannel.instances) {
      if (other === this || other.closed || other.name !== this.name) continue;
      for (const listener of other.listeners) listener({ data });
    }
  }
  addEventListener(_type: "message", listener: Listener) {
    this.listeners.push(listener);
  }
  removeEventListener(_type: "message", listener: Listener) {
    this.listeners = this.listeners.filter((l) => l !== listener);
  }
  close() {
    this.closed = true;
  }
}

const userOf = (id: string): AuthUser => ({
  id,
  email: `${id}@example.test`,
  status: "ACTIVE",
  role: "manager",
  permissions: ["x:y:z"],
  profile: { first_name: id, last_name: null, photo: null },
});

const signIn = (store: ReturnType<typeof createStore>, id: string) =>
  store.set(setSessionAtom, {
    user: userOf(id),
    tokens: { accessToken: `token-${id}`, refreshToken: "r", accessTokenExpiresIn: 60, refreshTokenExpiresIn: 600 },
  });

const makeTab = () => {
  const store = createStore();
  const qc = new QueryClient();
  registerAuthCrossTab(store, qc);
  return { store, qc };
};

let assign: ReturnType<typeof vi.fn>;

beforeEach(() => {
  FakeChannel.instances = [];
  FakeChannel.posted = [];
  assign = vi.fn();
  vi.stubGlobal("location", { ...window.location, assign });
  vi.stubGlobal("BroadcastChannel", FakeChannel);
});
afterEach(() => {
  vi.unstubAllGlobals();
});

describe("auth cross-tab signal", () => {
  it("a logout in tab 1 ends the session of tab 2 and loads /login", () => {
    const tab1 = makeTab();
    const tab2 = makeTab();
    signIn(tab1.store, "a");
    signIn(tab2.store, "a");
    tab2.qc.setQueryData(["me"], { x: 1 });

    postAuthSignal(tab1.store, { type: "logout" });

    expect(tab2.store.get(accessTokenAtom)).toBeNull();
    expect(tab2.store.get(currentUserAtom)).toBeNull();
    expect(tab2.qc.getQueryData(["me"])).toBeUndefined();
    expect(assign).toHaveBeenCalledTimes(1);
    expect(assign).toHaveBeenCalledWith("/login");
  });

  it("the receiver does not post a message back", () => {
    const tab1 = makeTab();
    const tab2 = makeTab();
    signIn(tab2.store, "a");
    postAuthSignal(tab1.store, { type: "logout" });
    expect(FakeChannel.posted).toEqual([{ type: "logout" }]);
  });

  it("a login of another account in tab 1 ends tab 2 and loads the account_changed path", () => {
    const tab1 = makeTab();
    const tab2 = makeTab();
    signIn(tab2.store, "a");

    postAuthSignal(tab1.store, { type: "login", accountId: "b" });

    expect(tab2.store.get(accessTokenAtom)).toBeNull();
    expect(hasAccountChanged(tab2.store)).toBe(true);
    expect(assign).toHaveBeenCalledTimes(1);
    expect(assign).toHaveBeenCalledWith(ACCOUNT_CHANGED_PATH);
    expect(FakeChannel.posted).toEqual([{ type: "login", accountId: "b" }]);
  });

  it("a login of the same account does nothing", () => {
    const tab1 = makeTab();
    const tab2 = makeTab();
    signIn(tab2.store, "a");
    postAuthSignal(tab1.store, { type: "login", accountId: "a" });
    expect(tab2.store.get(accessTokenAtom)).toBe("token-a");
    expect(assign).not.toHaveBeenCalled();
  });

  it("a tab without a session does nothing on logout or login", () => {
    const tab1 = makeTab();
    makeTab();
    postAuthSignal(tab1.store, { type: "logout" });
    postAuthSignal(tab1.store, { type: "login", accountId: "b" });
    expect(assign).not.toHaveBeenCalled();
  });

  it("a malformed message does nothing", () => {
    const tab1 = makeTab();
    const tab2 = makeTab();
    signIn(tab2.store, "a");
    for (const bad of [null, "logout", 42, {}, { type: "other" }, { type: "login" }, { type: "login", accountId: 7 }, { type: "login", accountId: "" }]) {
      // reason: feeds the raw channel with data outside the signal type
      (FakeChannel.instances[0] as FakeChannel).postMessage(bad);
    }
    expect(tab1.store.get(accessTokenAtom)).toBeNull();
    expect(tab2.store.get(accessTokenAtom)).toBe("token-a");
    expect(assign).not.toHaveBeenCalled();
  });

  it("registers one listener per store", () => {
    const store = createStore();
    const qc = new QueryClient();
    registerAuthCrossTab(store, qc);
    registerAuthCrossTab(store, qc);
    expect(FakeChannel.instances).toHaveLength(1);
  });

  it("no posted message carries a token or an email", () => {
    const tab1 = makeTab();
    signIn(tab1.store, "a");
    postAuthSignal(tab1.store, { type: "login", accountId: "a" });
    postAuthSignal(tab1.store, { type: "logout" });
    expect(FakeChannel.posted).toEqual([{ type: "login", accountId: "a" }, { type: "logout" }]);
    expect(JSON.stringify(FakeChannel.posted)).not.toMatch(/token|@example/);
  });

  it("works without BroadcastChannel", () => {
    vi.stubGlobal("BroadcastChannel", undefined);
    const store = createStore();
    expect(() => registerAuthCrossTab(store, new QueryClient())).not.toThrow();
    expect(() => postAuthSignal(store, { type: "logout" })).not.toThrow();
  });
});
