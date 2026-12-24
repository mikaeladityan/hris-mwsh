import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

// `start.ts` and the server functions run only inside the Start runtime, so the logic suite checks their wiring in the
// source. The decisions behind them (`csrf.test.ts`, `session.server.test.ts`) have their own tests.
const source = (file: string) => readFileSync(resolve(__dirname, "../..", file), "utf8");

describe("start.ts (ADR 0033 §4, BR5, AC6)", () => {
  const start = source("start.ts");

  it("registers the CSRF middleware as a request middleware, so it covers every server function URL and server route", () => {
    expect(start).toContain("createCsrfMiddleware(csrfMiddlewareOptions(");
    expect(start).toMatch(/requestMiddleware:\s*\[securityHeaders,\s*csrf\]/);
  });

  it("registers the security header middleware first, so every answer carries the CSP (T21 finding 2, X6)", () => {
    expect(start).toMatch(/requestMiddleware:\s*\[securityHeaders,\s*csrf\]/);
    expect(start).toContain("withSecurityHeaders(");
    expect(start).toContain("setHeader: setResponseHeader");
    expect(start).toContain("remember: rememberCspNonce");
    expect(start).toContain("request: getRequest()");
  });

  it("gives the nonce to the router on the server; HeadContent writes the csp-nonce meta tag for the browser", () => {
    expect(source("router.tsx")).toContain("nonce: requestCspNonce()");
    expect(source("app/__root.tsx")).toContain("<HeadContent />");
  });

  it("takes the allowed origin from the server env, not from the request", () => {
    expect(start).toContain("readServerEnv(process.env).appOrigin");
  });
});

describe("dev config (T21 finding 6, X2, BR6)", () => {
  it("has no /api proxy to the Go API in Vite or Nitro: the browser calls only the BFF", () => {
    const vite = source("../vite.config.ts");
    expect(vite).not.toMatch(/proxy/i);
    expect(vite).not.toContain("devProxy");
    expect(vite).not.toContain("localhost:3000");
  });

  it("keeps VITE_API_URL and VITE_API_PREFIX out of .env.example, the env types, and the source", () => {
    expect(source("../.env.example")).not.toMatch(/VITE_API_(URL|PREFIX)=/);
    expect(source("types/env.d.ts")).not.toMatch(/VITE_API_(URL|PREFIX)/);
  });
});

describe("data server functions (ADR 0033 §9, BR16, AC19; T21 finding 5)", () => {
  it("send Cache-Control private, no-store through requireSessionMiddleware, also on success", () => {
    const middleware = source("lib/session.middleware.ts");
    expect(middleware).toContain("guardSession(");
    expect(middleware).toContain("setResponseHeader(\"Cache-Control\", USER_DATA_CACHE_CONTROL)");
    // meProfileFn answers user data: it must run behind that middleware.
    expect(source("features/me/me.functions.ts")).toMatch(/meProfileFn = createServerFn[^;]*\.middleware\(\[requireSessionMiddleware\]\)/s);
  });
});

describe("auth server functions (ADR 0033 §9, BR16, AC19)", () => {
  const functions = source("features/auth/auth.functions.ts");

  it("send Cache-Control private, no-store on every answer", () => {
    expect(functions).toContain("setResponseHeader(\"Cache-Control\", USER_DATA_CACHE_CONTROL)");
    // loginFn, logoutFn, shellSessionFn, and the public linkRedeemFn (AA-BR9).
    expect(functions.match(/\.middleware\(\[noStore\]\)/g)).toHaveLength(4);
  });

  it("use POST for the state-changing functions, so the CSRF check applies (ADR 0033 §4)", () => {
    expect(functions).toMatch(/loginFn = createServerFn\(\{ method: "POST" \}\)/);
    expect(functions).toMatch(/logoutFn = createServerFn\(\{ method: "POST" \}\)/);
    expect(functions).toMatch(/linkRedeemFn = createServerFn\(\{ method: "POST" \}\)/);
  });

  it("keeps the public linkRedeemFn out of requireSessionMiddleware (AA-BR8)", () => {
    const redeem = functions.slice(functions.indexOf("export const linkRedeemFn"), functions.indexOf("export const logoutFn"));
    expect(redeem).not.toContain("requireSessionMiddleware");
    expect(redeem).toContain("redeemAccountLink(");
  });
});
