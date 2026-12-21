import { describe, expect, test } from "bun:test";
import type { z } from "zod";
import { QueryActAsTargetSchema } from "../me/act-as/act-as.schema.ts";
import { QueryUserSchema } from "../user/user.schema.ts";

// ADR 0026: every paged list takes 1-500 with default 25.
const lists: Array<[string, z.ZodType<{ take?: number }>]> = [
  ["act-as targets", QueryActAsTargetSchema],
  ["user", QueryUserSchema],
];

describe("paged list take (ADR 0026)", () => {
  for (const [name, schema] of lists) {
    test(`${name}: take 500 passes, 501 and 0 fail, default 25`, () => {
      expect(schema.parse({ take: "500" }).take).toBe(500);
      expect(schema.parse({ take: 500 }).take).toBe(500);
      expect(schema.safeParse({ take: "501" }).success).toBe(false);
      expect(schema.safeParse({ take: "0" }).success).toBe(false);
      expect(schema.parse({}).take).toBe(25);
    });
  }
});
