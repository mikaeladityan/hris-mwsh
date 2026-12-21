import { afterEach, describe, expect, it, vi } from "vitest";

// ADR 0033 §9: the shell renders on the server, so the store must not be shared between requests.
// Under SSR the singleton would carry the user of one request into the render of the next.

const current = vi.hoisted(() => ({ request: null as Request | null }));

vi.mock("@tanstack/react-start/server", () => ({
  getRequest: () => {
    if (!current.request) throw new Error("No request context");
    return current.request;
  },
  getRequestHeader: () => undefined,
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { jotaiStore } from "@/lib/store";

const userOf = (id: string): AuthUser => ({
  id,
  email: `${id}@example.com`,
  status: "ACTIVE",
  role: "staff",
  permissions: [],
  profile: { first_name: id, last_name: null, photo: null },
});

afterEach(() => {
  current.request = null;
});

describe("jotaiStore on the server", () => {
  it("gives each request its own state", () => {
    const requestA = new Request("https://hris.example.com/a");
    const requestB = new Request("https://hris.example.com/b");

    current.request = requestA;
    jotaiStore.set(currentUserAtom, userOf("a"));

    current.request = requestB;
    expect(jotaiStore.get(currentUserAtom)).toBeNull();
    jotaiStore.set(currentUserAtom, userOf("b"));

    current.request = requestA;
    expect(jotaiStore.get(currentUserAtom)?.id).toBe("a");
    current.request = requestB;
    expect(jotaiStore.get(currentUserAtom)?.id).toBe("b");
  });

  it("throws outside a request and never returns a shared store (T21 finding 4, BR16)", () => {
    current.request = new Request("https://hris.example.com/a");
    jotaiStore.set(currentUserAtom, userOf("a"));
    current.request = null;
    expect(() => jotaiStore.get(currentUserAtom)).toThrow(/request/i);
    expect(() => jotaiStore.set(currentUserAtom, userOf("x"))).toThrow(/request/i);
  });
});
