import { Glob } from "bun";
import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import type { z } from "zod";
import { LIST_WINDOW_MESSAGE, MAX_LIST_WINDOW, hasListWindow } from "./boundary.js";

/**
 * Gate (ADR 0013, BR3, AC7): every exported object schema with a `page` and a `take` field
 * carries the list window check, whatever its name. A new list query without
 * `withListWindow` fails here. Two exceptions stay explicit: a `*FieldsSchema` (the unrefined
 * object for `.pick`, `.omit`, and `.partial` callers, N1) and a response schema (`page` and
 * `take` echo the request).
 */

type QuerySchema = z.ZodObject<z.ZodRawShape>;
type QueryEntry = { file: string; name: string; schema: QuerySchema };

const SRC_ROOT = join(import.meta.dir, "..");
const SKIPPED = /\.test\.ts$|(^|\/)index\.ts$|frozen/;

async function collectQuerySchemas(): Promise<QueryEntry[]> {
  const entries: QueryEntry[] = [];
  const files = [...new Glob("**/*.ts").scanSync(SRC_ROOT)].filter((file) => !SKIPPED.test(file)).sort();
  for (const file of files) {
    const loaded: Record<string, unknown> = await import(join(SRC_ROOT, file));
    for (const [name, value] of Object.entries(loaded)) {
      const shape = (value as { shape?: Record<string, unknown> } | null)?.shape;
      if (!shape || !("page" in shape) || !("take" in shape)) continue;
      if (/^Response/.test(name)) continue;
      entries.push({ file, name, schema: value as QuerySchema });
    }
  }
  return entries;
}

const entries = await collectQuerySchemas();
// A fields schema is the unrefined object for `.pick`, `.omit`, and `.partial` callers (N1).
const listSchemas = entries.filter((entry) => !entry.name.endsWith("FieldsSchema"));

describe("list window gate", () => {
  test("finds the list query schemas", () => {
    // The activity log and user list filters. A wire list query leaves with the wire schemas (ADR 0032 §5).
    expect(listSchemas.length).toBeGreaterThanOrEqual(2);
  });

  test("every schema with page and take uses withListWindow", () => {
    const missing = listSchemas.filter((entry) => !hasListWindow(entry.schema)).map((entry) => `${entry.file}: ${entry.name}`);
    expect(missing).toEqual([]);
  });

  test("a schema with an optional take and no default rejects a deep page (the service take is at least 20)", () => {
    const weak: string[] = [];
    for (const { file, name, schema } of listSchemas) {
      const bare = schema.safeParse({});
      // A schema whose `take` has a default already counts that default in its window.
      if (!bare.success || (bare.data as { take?: number }).take !== undefined) continue;
      if (schema.safeParse({ page: MAX_LIST_WINDOW / 20 + 1 }).success) weak.push(`${file}: ${name}`);
    }
    expect(weak).toEqual([]);
  });

  test("a fields schema keeps `.pick`, `.omit`, and `.partial` working", () => {
    // No `*FieldsSchema` is left today; the check runs for one that a later filter adds.
    const fields = entries.filter((entry) => entry.name.endsWith("FieldsSchema"));
    for (const { name, schema } of fields) {
      expect(hasListWindow(schema), name).toBe(false);
      expect(() => schema.partial(), name).not.toThrow();
    }
  });

  test("a huge, exponent, or unsafe page fails on page (AB2)", () => {
    for (const { name, schema } of listSchemas) {
      if (!schema.safeParse({ page: 1, take: 1 }).success) continue;
      // "1e9" fails the zQueryNumber format; the digit strings fail the window or `.finite()`.
      for (const page of ["1e9", "9007199254740993", "9".repeat(400)]) {
        const result = schema.safeParse({ page, take: 1 });
        expect(result.success, `${name} page=${page.slice(0, 20)}`).toBe(false);
        if (!result.success) expect(result.error.issues.some((issue) => issue.path[0] === "page"), name).toBe(true);
      }
    }
  });

  test("a window above the bound fails on page with the shared message (AB3)", () => {
    for (const { name, schema } of listSchemas) {
      // A schema with a required field cannot parse a bare page; the other tests cover it.
      if (!schema.safeParse({ page: 1, take: 1 }).success) continue;
      const result = schema.safeParse({ page: MAX_LIST_WINDOW + 1, take: 1 });
      expect(result.success, name).toBe(false);
      if (result.success) continue;
      const pageIssue = result.error.issues.find((issue) => issue.path[0] === "page" && issue.message === LIST_WINDOW_MESSAGE);
      expect(pageIssue, name).toBeDefined();
    }
  });
});
