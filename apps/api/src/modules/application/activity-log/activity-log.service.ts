import prisma from "../../../config/prisma.js";
import { GetPagination } from "../../../lib/utils/pagination.js";
import { MAX_LIST_WINDOW } from "@hris/shared/lib/boundary";
import type { Prisma } from "@prisma/client";
import type {
  QueryActivityLogDTO,
  ResponseActivityLogDTO,
} from "./activity-log.schema.js";

/**
 * Lists the activity log newest first. The order ends with the unique `id`, so a page boundary
 * never repeats or skips a row with an equal `created_at` (BR7, D10).
 */
export async function listActivityLogs(query: QueryActivityLogDTO): Promise<{
  items: ResponseActivityLogDTO[];
  total: number;
  total_capped: boolean;
  page:  number;
  take:  number;
  query: QueryActivityLogDTO;
}> {
  const { search, email, activity, date_from, date_to } = query;
  const page = Number(query.page ?? 1);
  const { skip, take } = GetPagination(page, Number(query.take ?? 20));

  const where: Prisma.LoggingActivityWhereInput = {
    ...(activity ? { activity } : {}),
    ...(email ? { email: { contains: email, mode: "insensitive" } } : {}),
    ...(search ? { description: { contains: search, mode: "insensitive" } } : {}),
    ...(date_from || date_to
      ? {
          created_at: {
            ...(date_from ? { gte: date_from } : {}),
            ...(date_to ? { lt: date_to } : {}),
          },
        }
      : {}),
  };

  const [items, counted] = await Promise.all([
    prisma.loggingActivity.findMany({
      where,
      orderBy: [{ created_at: "desc" }, { id: "desc" }],
      skip,
      take,
    }),
    // BR8, BR9: one extra row tells a capped total from an exact one. An unfiltered count takes
    // 10,001 rows; a `search` or `email` filter counts every match, because Prisma renders `take`
    // as `ORDER BY id LIMIT` and the planner then scans the primary key instead of the trigram
    // index (N5). Both queries share `where`, so a filter applies to both (BR12).
    prisma.loggingActivity.count({
      where,
      ...(search || email ? {} : { take: MAX_LIST_WINDOW + 1 }),
    }),
  ]);

  const total_capped = counted > MAX_LIST_WINDOW;
  const total = Math.min(counted, MAX_LIST_WINDOW);

  return { items, total, total_capped, page, take, query };
}

const DAY_MS = 24 * 60 * 60 * 1000;
/** Rows per delete batch, the same size the neighbor cleanup jobs use (`auth/cleanup/cleanup.service.ts`). */
export const ACTIVITY_LOG_PRUNE_BATCH = 1_000;

export type PruneActivityLogsInput = {
  /** Every row older than this many days is deleted. The caller enforces the 365-day floor (BR5). */
  days: number;
  /** Ownership gate, run before every batch. A false answer or a throw stops the run (N1). */
  keepLock?: () => boolean | Promise<boolean>;
};

export type PruneActivityLogsResult = {
  deleted: number;
  batches: number;
  /** True when the gate refused before a batch, so older rows remain (`docs/modules/activity-log/flow.md`). */
  interrupted: boolean;
};

/** A gate that throws answers false: a renewal that failed no longer proves we own the lock. */
async function gateAllows(gate: () => boolean | Promise<boolean>): Promise<boolean> {
  try {
    return await gate();
  } catch {
    return false;
  }
}

/**
 * Deletes the activity log rows older than `days` in batches (D11, `docs/modules/activity-log/data.md`).
 * The cutoff is computed once per run, so a row written during the run stays. The delete repeats the
 * cutoff guard, so a lost lock can never delete a row inside the window. deleteMany never raises
 * P2025/P2002 → no try/catch (R007 N/A).
 */
export async function pruneActivityLogs(input: PruneActivityLogsInput): Promise<PruneActivityLogsResult> {
  const cutoff = new Date(Date.now() - input.days * DAY_MS);
  const { keepLock } = input;
  let deleted = 0;
  let batches = 0;
  for (;;) {
    if (keepLock && !(await gateAllows(keepLock))) return { deleted, batches, interrupted: true };
    const rows = await prisma.loggingActivity.findMany({
      where: { created_at: { lt: cutoff } },
      select: { id: true },
      take: ACTIVITY_LOG_PRUNE_BATCH,
    });
    if (rows.length === 0) break;
    const result = await prisma.loggingActivity.deleteMany({
      where: { id: { in: rows.map((row) => row.id) }, created_at: { lt: cutoff } },
    });
    deleted += result.count;
    batches += 1;
    if (rows.length < ACTIVITY_LOG_PRUNE_BATCH) break;
  }
  return { deleted, batches, interrupted: false };
}
