import { describe, expect, it } from "vitest";
import { isServer } from "@/lib/ssr";

// Vitest runs under the node environment → typeof window === "undefined" → isServer === true.
describe("ssr helpers (server branch)", () => {
  it("isServer is true under the node test environment", () => {
    expect(isServer).toBe(true);
  });
});
