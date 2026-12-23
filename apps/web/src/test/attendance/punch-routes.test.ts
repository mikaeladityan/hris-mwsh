// Source checks of the BFF punch routes (FS01, BR5, BR35): each route is a thin wire to `handlePunchUpload`, so the
// session, the CSRF check, and the own-token rule live in one place that has its tests (punch-route.server.test.ts).
import { describe, expect, it } from "vitest";

const sources = import.meta.glob<string>("/src/app/api/attendance/*.ts", { query: "?raw", import: "default", eager: true });
const entries = Object.entries(sources);
const start = Object.values(import.meta.glob<string>("/src/start.ts", { query: "?raw", import: "default", eager: true }))[0] ?? "";

describe("the attendance BFF punch routes", () => {
  it("finds the two route files", () => {
    expect(entries.map(([path]) => path.split("/").pop()).sort()).toEqual(["clock-in.ts", "clock-out.ts"]);
  });

  it("each route handles POST only, through handlePunchUpload with the session deps of the file routes", () => {
    for (const [path, source] of entries) {
      const kind = path.endsWith("clock-in.ts") ? "clock-in" : "clock-out";
      expect(source).toContain(`handlePunchUpload(fileRouteDeps(), request, "${kind}")`);
      expect(source).toMatch(/handlers:\s*\{\s*POST:/);
      expect(source).not.toMatch(/\bGET:|\bPUT:|\bPATCH:|\bDELETE:/);
    }
  });

  it("no route file reads the employee, the account, a header, or the environment itself (BR35)", () => {
    for (const [, source] of entries) {
      expect(source).not.toMatch(/employee|account|headers|process\.env|formData|callAsSession|bffCall/i);
    }
  });

  it("the global middleware of start.ts runs the CSRF check on every request, so these routes are covered too (ADR 0033 §4)", () => {
    expect(start).toContain("requestMiddleware: [securityHeaders, csrf]");
    expect(start).toContain("createCsrfMiddleware(csrfMiddlewareOptions(");
  });
});
