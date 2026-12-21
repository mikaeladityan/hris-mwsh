import { describe, expect, test } from "bun:test";

// AC7, AC8 (N3): env.ts validates when it is imported, so each case starts a child bun process.
const ENV_PATH = new URL("../../config/env.ts", import.meta.url).pathname;
const SCRIPT = `const { env } = await import(${JSON.stringify(ENV_PATH)}); console.log("DAYS=" + env.REFRESH_TOKEN_RETENTION_DAYS);`;

// The child runs from apps/api, so Bun loads .env.test the same way as in this process.
const API_DIR = new URL("../../../", import.meta.url).pathname;

async function importEnv(value: string | undefined): Promise<{ exitCode: number; stdout: string; stderr: string }> {
    const childEnv: Record<string, string | undefined> = { ...process.env, NODE_ENV: "test" };
    if (value === undefined) delete childEnv.REFRESH_TOKEN_RETENTION_DAYS;
    else childEnv.REFRESH_TOKEN_RETENTION_DAYS = value;
    const child = Bun.spawn([process.execPath, "-e", SCRIPT], { cwd: API_DIR, env: childEnv, stdout: "pipe", stderr: "pipe" });
    const [stdout, stderr] = await Promise.all([new Response(child.stdout).text(), new Response(child.stderr).text()]);
    return { exitCode: await child.exited, stdout, stderr };
}

describe("REFRESH_TOKEN_RETENTION_DAYS (BR3)", () => {
    test("AC7: defaults to 30 when it is not set", async () => {
        const result = await importEnv(undefined);

        expect(result.exitCode).toBe(0);
        expect(result.stdout).toContain("DAYS=30");
    });

    test("accepts a whole number of days", async () => {
        const result = await importEnv("7");

        expect(result.exitCode).toBe(0);
        expect(result.stdout).toContain("DAYS=7");
    });

    for (const value of ["0", "-5", "abc", "1.5"]) {
        test(`AC8: refuses to start with REFRESH_TOKEN_RETENTION_DAYS=${value}`, async () => {
            const result = await importEnv(value);

            expect(result.exitCode).not.toBe(0);
            expect(result.stdout).not.toContain("DAYS=");
        });
    }
});
