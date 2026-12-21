import prisma from "../../../config/prisma.js";
import { env } from "../../../config/env.js";

export const REFRESH_TOKEN_CLEANUP_BATCH = 1000;
const DAY_MS = 86_400_000;

/**
 * Deletes refresh token rows that expired more than REFRESH_TOKEN_RETENTION_DAYS ago, in batches
 * (data.md → Delete strategy). Only expires_at decides: a revoked or rotated row stays until it
 * qualifies, because reuse detection reads it until the token expires. The cutoff is computed once
 * per run. The delete repeats the expires_at guard, so a row that changed after the select stays.
 */
export async function cleanupRefreshTokens(now = new Date()): Promise<{ deleted: number; batches: number }> {
    const cutoff = new Date(now.getTime() - env.REFRESH_TOKEN_RETENTION_DAYS * DAY_MS);
    let deleted = 0;
    let batches = 0;
    for (;;) {
        const rows = await prisma.refreshToken.findMany({
            where: { expires_at: { lt: cutoff } },
            select: { id: true },
            take: REFRESH_TOKEN_CLEANUP_BATCH,
        });
        if (rows.length === 0) break;
        const result = await prisma.refreshToken.deleteMany({
            where: { id: { in: rows.map((row) => row.id) }, expires_at: { lt: cutoff } },
        });
        deleted += result.count;
        batches += 1;
        if (rows.length < REFRESH_TOKEN_CLEANUP_BATCH) break;
    }
    return { deleted, batches };
}
