import { describe, expect, it } from "vitest";
import { applySecurityHeaders, buildCsp, newCspNonce, securityHeaders, stampSecurityHeaders } from "@/lib/csp";

const directive = (csp: string, name: string): string | undefined =>
  csp
    .split("; ")
    .find((part) => part.startsWith(`${name} `))
    ?.slice(name.length + 1);

describe("Content-Security-Policy (T21 finding 2, X6, BR16)", () => {
  const csp = buildCsp({ nonce: "NONCE123", production: true });

  it("denies by default and locks base, form, frame, and object", () => {
    expect(directive(csp, "default-src")).toBe("'self'");
    expect(directive(csp, "base-uri")).toBe("'self'");
    expect(directive(csp, "form-action")).toBe("'self'");
    expect(directive(csp, "frame-ancestors")).toBe("'none'");
    expect(directive(csp, "object-src")).toBe("'none'");
  });

  it("allows scripts only from self and the nonce of the request in production", () => {
    expect(directive(csp, "script-src")).toBe("'self' 'nonce-NONCE123'");
    expect(csp).not.toContain("unsafe-eval");
    expect(directive(csp, "script-src")).not.toContain("unsafe-inline");
    expect(directive(csp, "connect-src")).toBe("'self'");
  });

  it("sets an explicit worker-src 'self' for the Web Push service worker, in production and in development (BR47, N8)", () => {
    expect(directive(csp, "worker-src")).toBe("'self'");
    expect(directive(buildCsp({ nonce: "N", production: false }), "worker-src")).toBe("'self'");
    // No blob: or wildcard: only the same-origin file `/sw.js` may run as a worker.
    expect(csp).not.toMatch(/worker-src[^;]*(blob:|\*|https?:)/);
  });

  it("keeps unsafe-inline for styles only (Radix inline styles)", () => {
    expect(directive(csp, "style-src")).toBe("'self' 'unsafe-inline'");
  });

  it("relaxes script-src and connect-src only outside production (Vite HMR)", () => {
    const dev = buildCsp({ nonce: "N", production: false });
    expect(directive(dev, "script-src")).toBe("'self' 'unsafe-inline' 'unsafe-eval'");
    expect(directive(dev, "connect-src")).toBe("'self' ws: wss:");
    expect(dev).not.toContain("nonce-");
    // The locks do not change in development.
    expect(directive(dev, "frame-ancestors")).toBe("'none'");
    expect(directive(dev, "object-src")).toBe("'none'");
  });

  it("makes a new nonce per call from 128 bits", () => {
    const a = newCspNonce();
    expect(a).not.toBe(newCspNonce());
    expect(Buffer.from(a, "base64")).toHaveLength(16);
  });
});

describe("security headers on an answer", () => {
  it("sets CSP, nosniff, and the referrer policy on the headers of a server answer", () => {
    const answer = new Response("<html></html>", { headers: { "Content-Type": "text/html" } });
    applySecurityHeaders((name, value) => answer.headers.set(name, value), { nonce: "N1", production: true });
    expect(answer.headers.get("Content-Security-Policy")).toContain("frame-ancestors 'none'");
    expect(answer.headers.get("Content-Security-Policy")).toContain("'nonce-N1'");
    expect(answer.headers.get("X-Content-Type-Options")).toBe("nosniff");
    expect(answer.headers.get("Referrer-Policy")).toBe("strict-origin-when-cross-origin");
  });

  it("stamps the headers on a 403 that a middleware built itself, and skips an answer with immutable headers", () => {
    const refused = new Response("Forbidden", { status: 403 });
    stampSecurityHeaders(refused, { nonce: "N2", production: true });
    expect(refused.headers.get("X-Content-Type-Options")).toBe("nosniff");
    expect(refused.headers.get("Content-Security-Policy")).toContain("'nonce-N2'");
    expect(() => stampSecurityHeaders(Response.error(), { nonce: "N3", production: true })).not.toThrow();
  });

  it("lists exactly three headers", () => {
    expect(Object.keys(securityHeaders({ nonce: "N", production: true })).sort()).toEqual([
      "Content-Security-Policy",
      "Referrer-Policy",
      "X-Content-Type-Options",
    ]);
  });
});
