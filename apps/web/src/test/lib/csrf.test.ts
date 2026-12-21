import { describe, expect, it } from "vitest";
import { isCsrfAllowed } from "@/lib/csrf";

const ORIGIN = "https://hris.example.com";

const request = (method: string, headers: Record<string, string> = {}) =>
  new Request(`${ORIGIN}/_serverFn/abc`, { method, headers });

describe("isCsrfAllowed (ADR 0033 §4, BR5)", () => {
  it("refuses a cross-site POST that carries the victim cookie (AC6, X1)", () => {
    const req = request("POST", { "Sec-Fetch-Site": "cross-site", Origin: "https://evil.example", Cookie: "__Host-hris_session=x" });
    expect(isCsrfAllowed(req, ORIGIN)).toBe(false);
  });

  it("refuses a same-site POST from a sibling subdomain", () => {
    expect(isCsrfAllowed(request("POST", { "Sec-Fetch-Site": "same-site" }), ORIGIN)).toBe(false);
  });

  it("allows a same-origin POST", () => {
    expect(isCsrfAllowed(request("POST", { "Sec-Fetch-Site": "same-origin" }), ORIGIN)).toBe(true);
  });

  it("reads Sec-Fetch-Site first: a matching Origin cannot override a cross-site value", () => {
    const req = request("POST", { "Sec-Fetch-Site": "cross-site", Origin: ORIGIN });
    expect(isCsrfAllowed(req, ORIGIN)).toBe(false);
  });

  it("without Sec-Fetch-Site, allows only an exact Origin match", () => {
    expect(isCsrfAllowed(request("POST", { Origin: ORIGIN }), ORIGIN)).toBe(true);
    expect(isCsrfAllowed(request("POST", { Origin: `${ORIGIN}.evil.example` }), ORIGIN)).toBe(false);
    expect(isCsrfAllowed(request("POST", { Origin: "http://hris.example.com" }), ORIGIN)).toBe(false);
  });

  it("refuses a state-changing request with neither header, and ignores Referer", () => {
    expect(isCsrfAllowed(request("POST"), ORIGIN)).toBe(false);
    expect(isCsrfAllowed(request("POST", { Referer: `${ORIGIN}/page` }), ORIGIN)).toBe(false);
  });

  it("refuses the opaque Origin 'null'", () => {
    expect(isCsrfAllowed(request("DELETE", { Origin: "null" }), ORIGIN)).toBe(false);
  });

  it("lets a safe method pass, so a link from mail or chat opens a page signed in", () => {
    expect(isCsrfAllowed(request("GET", { "Sec-Fetch-Site": "cross-site" }), ORIGIN)).toBe(true);
    expect(isCsrfAllowed(request("HEAD", { "Sec-Fetch-Site": "cross-site" }), ORIGIN)).toBe(true);
  });

  it("checks PUT, PATCH, and DELETE like POST", () => {
    for (const method of ["PUT", "PATCH", "DELETE"]) {
      expect(isCsrfAllowed(request(method, { "Sec-Fetch-Site": "cross-site" }), ORIGIN)).toBe(false);
    }
  });
});
