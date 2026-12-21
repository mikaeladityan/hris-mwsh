import { describe, expect, it } from "vitest";
import { readServerEnv } from "@/lib/app-env";

const base = {
  API_URL: "http://127.0.0.1:8080",
  BFF_SECRET: "x".repeat(32),
  REDIS_URL: "redis://127.0.0.1:6379/0",
  APP_ORIGIN: "https://hris.example.com",
};

describe("readServerEnv (server-only values, FS05)", () => {
  it("reads the API URL, the BFF secret, the Redis URL, and the app origin", () => {
    expect(readServerEnv(base)).toEqual({
      apiUrl: "http://127.0.0.1:8080",
      bffSecret: "x".repeat(32),
      redisUrl: "redis://127.0.0.1:6379/0",
      appOrigin: "https://hris.example.com",
      trustedProxy: false,
    });
  });

  it("reads TRUSTED_PROXY=true as a flag and strips a trailing slash from the origins", () => {
    const env = readServerEnv({ ...base, TRUSTED_PROXY: "true", APP_ORIGIN: "https://hris.example.com/", API_URL: "http://127.0.0.1:8080/" });
    expect(env.trustedProxy).toBe(true);
    expect(env.appOrigin).toBe("https://hris.example.com");
    expect(env.apiUrl).toBe("http://127.0.0.1:8080");
  });

  it("stores APP_ORIGIN and API_URL as URL.origin: lowercase host, no default port (T21 finding 9, BR3, BR5)", () => {
    const env = readServerEnv({ ...base, APP_ORIGIN: "HTTPS://HRIS.Example.com:443", API_URL: "http://LocalHost:80" });
    expect(env.appOrigin).toBe("https://hris.example.com");
    expect(env.apiUrl).toBe("http://localhost");
  });

  it("refuses an origin with a path, a query, or a fragment, naming the variable", () => {
    expect(() => readServerEnv({ ...base, APP_ORIGIN: "https://hris.example.com/app" })).toThrow("APP_ORIGIN");
    expect(() => readServerEnv({ ...base, API_URL: "http://127.0.0.1:8080/api" })).toThrow("API_URL");
    expect(() => readServerEnv({ ...base, APP_ORIGIN: "https://hris.example.com?x=1" })).toThrow("APP_ORIGIN");
    expect(() => readServerEnv({ ...base, APP_ORIGIN: "https://hris.example.com#top" })).toThrow("APP_ORIGIN");
  });

  it.each(["API_URL", "BFF_SECRET", "REDIS_URL", "APP_ORIGIN"])("throws when %s is missing, naming it but not any value", (name) => {
    const env: Record<string, string | undefined> = { ...base, [name]: undefined };
    expect(() => readServerEnv(env)).toThrow(name);
  });

  it("refuses a BFF secret shorter than 32 characters", () => {
    expect(() => readServerEnv({ ...base, BFF_SECRET: "short" })).toThrow("BFF_SECRET");
  });

  it("refuses an origin that is not an absolute http(s) URL", () => {
    expect(() => readServerEnv({ ...base, APP_ORIGIN: "hris.example.com" })).toThrow("APP_ORIGIN");
    expect(() => readServerEnv({ ...base, API_URL: "/relative" })).toThrow("API_URL");
  });
});
