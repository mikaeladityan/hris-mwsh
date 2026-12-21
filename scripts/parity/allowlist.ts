import type { InlineBaselineEntry } from "./enum-parity.ts";

// Documented intentional FE-only surfaces (no BE module by design).
// Additions require review — this is the only escape hatch from --strict.
export const FE_ALLOWLIST: readonly string[] = [
  "(application)/settings", // pure UI page (renders rbac settings) — no data module
  "features/dashboard", // HRIS welcome page; reads the user module KPIs, no BE module
];

// Shared array name → Prisma enum name, where `normalizeName` cannot pair them (enum parity, L348).
// Without an alias the array is never compared with its Prisma enum.
export const ENUM_NAME_ALIASES: Readonly<Record<string, string>> = {
};

// Permanent exceptions: inline `z.enum([...])` copies of a Prisma enum in `packages/shared/src` (enum parity, L348).
// A frozen compat copy must keep its own values when the live enum changes, so it is not debt.
// Any other entry is debt: fix it with the array of `enums.ts`. A stale entry is an error: the list only shrinks.
// Key: repo-relative file + Prisma enum name; `count` is the number of copies. Every entry needs a reason.
export const INLINE_ENUM_BASELINE: readonly InlineBaselineEntry[] = [
];
