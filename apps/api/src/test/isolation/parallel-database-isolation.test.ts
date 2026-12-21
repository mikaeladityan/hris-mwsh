import { describe, expect, test } from "bun:test";
import prisma from "../../config/prisma.js";
import { TEST_REDIS_PORT } from "../test-environment.js";

// AC4 (BR3): under `bun test --parallel=<N>` every worker owns its own clone `<name>_w<K>` and its
// own Redis index K. Without a worker id the file proves the serial contract instead (AC8): one
// database, the one named by .env.test, on the shared Redis.
const PREFIX = "iso-db-";
const workerId = process.env.BUN_TEST_WORKER_ID;
const databaseName = new URL(process.env.DATABASE_URL ?? "").pathname.replace(/^\//, "");

describe("parallel database isolation", () => {
    test("pins the worker to its own clone of the test database", () => {
        if (workerId !== undefined) {
            expect(databaseName.endsWith(`_w${workerId}`)).toBe(true);
            expect(process.env.REDIS_DB).toBe(workerId);
            expect(Number(process.env.REDIS_PORT)).toBe(TEST_REDIS_PORT);
            return;
        }

        expect(databaseName).not.toMatch(/_w\d+$/);
        expect(databaseName).toContain("_test");
        expect(Number(process.env.REDIS_PORT)).not.toBe(TEST_REDIS_PORT);
    });

    test("sees only the rows that this run wrote", async () => {
        const marker = `${PREFIX}${workerId ?? "serial"}-${crypto.randomUUID()}`;
        await prisma.division.deleteMany({ where: { slug: { startsWith: PREFIX } } });
        await prisma.division.create({ data: { slug: marker, name: marker } });

        // A shared database would lose this row, or show the rows of another worker, while the other
        // isolation file resets its own database at the same time.
        await Bun.sleep(500);

        const rows = await prisma.division.findMany({
            where: { slug: { startsWith: PREFIX } }, select: { slug: true }, orderBy: { slug: "asc" },
        });
        expect(rows.map((row) => row.slug)).toEqual([marker]);
        await prisma.division.deleteMany({ where: { slug: marker } });
    });
});
