import { test, expect } from "bun:test";

// Q1: no *.queue.ts file imports ioredis directly — all must use bullConnection
// from src/config/queue.ts. An ioredis import in a queue file is a signal that
// someone defined an inline Redis connection instead of reusing the shared one.
test("Q1: *.queue.ts must not import ioredis directly (use bullConnection from config/queue.ts)", async () => {
    const offenders: string[] = [];
    const glob = new Bun.Glob("src/**/*.queue.ts");
    for await (const path of glob.scan(".")) {
        const content = await Bun.file(path).text();
        if (/from\s+["']ioredis["']/.test(content)) {
            offenders.push(path);
        }
    }
    if (offenders.length > 0) {
        console.log(
            `[Q1] ioredis imported directly in queue file(s) — use bullConnection:\n  ` +
                offenders.join("\n  "),
        );
    }
    expect(offenders).toEqual([]);
});

// Q2: every *.queue.ts must reference bullConnection — enforces the shared
// connection is actually used, not just that ioredis is absent.
test("Q2: *.queue.ts must use bullConnection from src/config/queue.ts", async () => {
    const offenders: string[] = [];
    const glob = new Bun.Glob("src/**/*.queue.ts");
    for await (const path of glob.scan(".")) {
        const content = await Bun.file(path).text();
        if (!content.includes("bullConnection")) {
            offenders.push(path);
        }
    }
    if (offenders.length > 0) {
        console.log(
            `[Q2] bullConnection missing in queue file(s):\n  ` +
                offenders.join("\n  ") +
                "\n  → import { bullConnection } from src/config/queue.ts",
        );
    }
    expect(offenders).toEqual([]);
});

// Q3: src/worker.ts (main BullMQ entry) must not import ioredis — it registers
// workers via registerQueue() which already receives bullConnection internally.
test("Q3: src/worker.ts must not import ioredis directly", async () => {
    const content = await Bun.file("src/worker.ts").text();
    const hasIoredis = /from\s+["']ioredis["']/.test(content);
    if (hasIoredis) {
        console.log(
            "[Q3] src/worker.ts imports ioredis directly → use bullConnection from src/config/queue.ts",
        );
    }
    expect(hasIoredis).toBe(false);
});

// Q4: *.processor.ts files must not import ioredis — processors receive the
// job from BullMQ and should never open their own Redis connection.
test("Q4: *.processor.ts must not import ioredis directly", async () => {
    const offenders: string[] = [];
    const glob = new Bun.Glob("src/**/*.processor.ts");
    for await (const path of glob.scan(".")) {
        const content = await Bun.file(path).text();
        if (/from\s+["']ioredis["']/.test(content)) {
            offenders.push(path);
        }
    }
    if (offenders.length > 0) {
        console.log(
            `[Q4] ioredis imported in processor file(s) — processors must not open Redis connections:\n  ` +
                offenders.join("\n  "),
        );
    }
    expect(offenders).toEqual([]);
});
