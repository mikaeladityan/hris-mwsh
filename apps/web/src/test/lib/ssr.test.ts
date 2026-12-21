import { afterEach, describe, expect, it } from "vitest";
import { backendOrigin, forwardedCookieHeader, isServer } from "@/lib/ssr";

// Vitest runs under the node environment → typeof window === "undefined" → isServer === true.
// These tests therefore exercise the SERVER branch of each helper.
describe("ssr helpers (server branch)", () => {
  afterEach(() => {
    delete process.env.API_URL;
  });

  it("isServer is true under the node test environment", () => {
    expect(isServer).toBe(true);
  });

  it("backendOrigin falls back to localhost:3000 when API_URL is unset", () => {
    delete process.env.API_URL;
    expect(backendOrigin()).toBe("http://localhost:3000");
  });

  it("backendOrigin returns API_URL when set (absolute origin for SSR)", () => {
    process.env.API_URL = "https://api.internal";
    expect(backendOrigin()).toBe("https://api.internal");
  });

  it("forwardedCookieHeader returns null outside a request context", () => {
    expect(forwardedCookieHeader()).toBeNull();
  });
});
