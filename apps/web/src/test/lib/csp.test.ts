import { describe, expect, it } from "vitest";
import { applySecurityHeaders, buildCsp, newCspNonce, securityHeaders, stampSecurityHeaders, withSecurityHeaders } from "@/lib/csp";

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

  it("keeps the global referrer policy and sets no Cache-Control for other paths", () => {
    expect(securityHeaders({ nonce: "N", production: true, pathname: "/employee" })["Referrer-Policy"]).toBe(
      "strict-origin-when-cross-origin",
    );
    expect(securityHeaders({ nonce: "N", production: true, pathname: "/employee" })["Cache-Control"]).toBeUndefined();
    expect(securityHeaders({ nonce: "N", production: true, pathname: "/aktivasi-lain" })["Referrer-Policy"]).toBe(
      "strict-origin-when-cross-origin",
    );
  });

  it("lists exactly three headers", () => {
    expect(Object.keys(securityHeaders({ nonce: "N", production: true })).sort()).toEqual([
      "Content-Security-Policy",
      "Referrer-Policy",
      "X-Content-Type-Options",
    ]);
  });
});

describe("request middleware body: the final answer (AA-AC26, AA-BR9)", () => {
  const run = (url: string, answer: Response) => {
    const set = new Map<string, string>();
    return withSecurityHeaders({
      request: new Request(url),
      setHeader: (name, value) => set.set(name, value),
      remember: () => undefined,
      production: true,
      next: async () => ({ response: answer }),
    });
  };

  it("GET /aktivasi ends with Referrer-Policy no-referrer and Cache-Control no-store, over a weaker header of the answer", async () => {
    const answer = new Response("<html></html>", {
      headers: { "Referrer-Policy": "strict-origin-when-cross-origin", "Cache-Control": "public, max-age=600" },
    });
    const { response } = await run("https://hris.example/aktivasi", answer);
    expect(response.headers.get("Referrer-Policy")).toBe("no-referrer");
    expect(response.headers.get("Cache-Control")).toBe("no-store");
    expect(response.headers.get("Content-Security-Policy")).toContain("frame-ancestors 'none'");
  });

  it("ignores the fragment and the query, and keeps the global policy on another page", async () => {
    const link = await run("https://hris.example/aktivasi?x=1#t=abc", new Response("ok"));
    expect(link.response.headers.get("Referrer-Policy")).toBe("no-referrer");
    const other = await run("https://hris.example/login", new Response("ok", { headers: { "Cache-Control": "max-age=60" } }));
    expect(other.response.headers.get("Referrer-Policy")).toBe("strict-origin-when-cross-origin");
    expect(other.response.headers.get("Cache-Control")).toBe("max-age=60");
  });

  it("gives the nonce of the request to `remember` and sets the first headers before next", async () => {
    const calls: string[] = [];
    const headers: Record<string, string> = {};
    let remembered = "";
    await withSecurityHeaders({
      request: new Request("https://hris.example/aktivasi"),
      setHeader: (name, value) => {
        calls.push(`set:${name}`);
        headers[name] = String(value);
      },
      remember: (_request, nonce) => {
        calls.push("remember");
        remembered = String(nonce);
      },
      production: true,
      next: async () => {
        calls.push("next");
        return { response: new Response("ok") };
      },
    });
    const referrer = calls.indexOf("set:Referrer-Policy");
    const next = calls.indexOf("next");
    expect(calls[0]).toBe("remember");
    expect(referrer).not.toBe(-1);
    expect(next).not.toBe(-1);
    expect(referrer).toBeLessThan(next);
    expect(remembered).not.toBe("");
    expect(headers["Content-Security-Policy"]).toContain(`'nonce-${remembered}'`);
  });
});
