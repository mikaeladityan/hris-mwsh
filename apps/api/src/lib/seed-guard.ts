/**
 * The seed rewrites master data, passwords and accounts, and `apps/api/.env`
 * can point at production. Running it therefore requires naming the target
 * database explicitly via SEED_TARGET_DB so the operator confirms where the
 * writes go on every run.
 */
export function assertSeedTarget(
    databaseUrl: string | undefined,
    confirmedDatabase: string | undefined,
): string {
    const database = databaseUrl ? new URL(databaseUrl).pathname.replace(/^\//, "") : "";
    if (!database) {
        throw new Error("Seed refused: DATABASE_URL is missing or has no database name.");
    }
    if (!confirmedDatabase) {
        throw new Error(
            `Seed refused: it would write to database "${database}". ` +
                `Re-run with SEED_TARGET_DB=${database} to confirm that target.`,
        );
    }
    if (confirmedDatabase !== database) {
        throw new Error(
            `Seed refused: SEED_TARGET_DB is "${confirmedDatabase}" but DATABASE_URL points at "${database}".`,
        );
    }
    return database;
}
