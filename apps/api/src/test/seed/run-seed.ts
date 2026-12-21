/** The last line of `prisma/seed.ts`, after every awaited write of the seed. */
const SEED_DONE_LINE = "Seed complete.";

/** Runs `prisma/seed.ts` in a child process against the test database. */
export async function runSeed(): Promise<void> {
    // The seed guard (src/lib/seed-guard.ts) needs the target named explicitly. The preload
    // already refused any database without `_test`, so confirm exactly that database.
    const database = new URL(process.env.DATABASE_URL ?? "").pathname.replace(/^\//, "");
    const child = Bun.spawn(["bun", "prisma/seed.ts"], {
        cwd: new URL("../../../", import.meta.url).pathname,
        env: { ...process.env, SEED_TARGET_DB: database },
        stdout: "pipe",
        stderr: "pipe",
    });
    // The pg pool of src/config/prisma.ts keeps the child alive for its 10 s idle timeout after the
    // last write; the seed closes the Prisma client only. Stop the child on its own completion line, so
    // the helper costs one seed instead of the seed plus 10 s of idle pool (BR2).
    const stderr = new Response(child.stderr).text();
    const reader = child.stdout.getReader();
    const decoder = new TextDecoder();
    let stdout = "";
    let completed = false;
    try {
        while (!completed) {
            const chunk = await reader.read();
            if (chunk.done) break;
            stdout += decoder.decode(chunk.value, { stream: true });
            if (stdout.includes(SEED_DONE_LINE)) {
                completed = true;
                child.kill();
            }
        }
    } finally {
        reader.releaseLock();
    }
    const [exitCode, stderrText] = await Promise.all([child.exited, stderr]);
    // A stopped child reports 128 + the signal (143 for the SIGTERM above): the completion line, which
    // is the last awaited step of the seed, proves the work finished.
    const stoppedAfterDone = completed && exitCode === 143;
    if (!completed || (exitCode !== 0 && !stoppedAfterDone)) throw new Error(`Seed failed (${exitCode}): ${stdout}\n${stderrText}`);
}
