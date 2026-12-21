import { z } from "zod";
import { csvNumberMessage, parseCsvNumber } from "./csv-number.js";

/**
 * Zod preprocess for a numeric CSV cell: `z.preprocess(sanitizeNumber, schema)`.
 * A refused cell adds one issue (BR5, BR8) and returns `z.NEVER`, so an optional
 * column does not hide bad text behind its default.
 */
export function sanitizeNumber(val: unknown, ctx: z.core.$RefinementCtx): unknown {
  if (val === "" || val === null || val === undefined) return undefined;
  if (typeof val !== "string") return val;
  const parsed = parseCsvNumber(val);
  if (parsed.ok) return parsed.value;
  ctx.addIssue({ code: "custom", message: csvNumberMessage(val, parsed.reason) });
  return z.NEVER;
}
