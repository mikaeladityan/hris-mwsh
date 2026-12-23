// Source checks of the server functions (FS01, BR35): the shape is fixed by the contract path, so a grep proves the rules.
import { describe, expect, it } from "vitest";

const sources = import.meta.glob<string>("/src/features/attendance/attendance.functions.ts", { query: "?raw", import: "default", eager: true });
const source = Object.values(sources)[0] ?? "";
const blocks = source.split(/\n(?=export const )/).filter((block) => block.startsWith("export const "));

describe("attendance server functions", () => {
  it("finds the file and one block for each endpoint that travels as JSON (22)", () => {
    expect(source).not.toBe("");
    expect(blocks).toHaveLength(22);
  });

  it("every function checks the session", () => {
    for (const block of blocks) expect(block).toContain(".middleware([requireSessionMiddleware])");
  });

  it("every POST function uses method POST (CSRF) and every GET function uses GET", () => {
    for (const block of blocks) {
      const isPost = /, "post"[,>]/.test(block);
      expect(block).toContain(isPost ? 'createServerFn({ method: "POST" })' : 'createServerFn({ method: "GET" })');
    }
  });

  it("every /me/ call uses the own token, never the act-as token (BR35)", () => {
    const mine = blocks.filter((block) => block.includes("/api/app/attendance/me/"));
    expect(mine).toHaveLength(6);
    for (const block of mine) expect(block).toContain('tokenKind: "own"');
  });

  it("carries no multipart punch: the photo goes through the BFF punch route (file-upload)", () => {
    expect(source).not.toContain("/me/clock-in");
    expect(source).not.toContain("/me/clock-out");
  });
});
