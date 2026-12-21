import { expect, test } from "bun:test";

const webDirectory = `${import.meta.dir}/../../apps/web`;

function discover(config: string, filters: string[] = []): string[] {
    const result = Bun.spawnSync([
        "bun", "x", "vitest", "list", "--filesOnly", "--json", "--config", config, ...filters,
    ], { cwd: webDirectory });
    if (result.exitCode !== 0) {
        throw new Error(result.stderr.toString());
    }
    const entries: unknown = JSON.parse(result.stdout.toString());
    if (!Array.isArray(entries)) throw new Error("Expected Vitest file list");
    return entries.map((entry: unknown) => {
        if (typeof entry !== "object" || entry === null || !("file" in entry) || typeof entry.file !== "string") {
            throw new Error("Invalid Vitest file entry");
        }
        return entry.file;
    });
}

test("frontend CI suites cover every test exactly once, including colocated components and JSX hooks", () => {
    const all = discover("vitest.config.ts");
    const logic = discover("vitest.logic.config.ts");
    const ui = discover("vitest.ui.config.ts");
    const architecture = discover("vitest.config.ts", ["src/test/arch/"]);
    const combined = [...logic, ...ui, ...architecture];

    expect(logic.length).toBeGreaterThan(0);
    expect(ui.length).toBeGreaterThan(0);
    expect(architecture.length).toBeGreaterThan(0);
    expect(new Set(combined).size).toBe(combined.length);
    expect(combined.sort()).toEqual(all.sort());
    expect(logic.some((file) => file.endsWith("/use.rbac.test.tsx"))).toBe(true);
    // A colocated feature component test (features/**/__tests__, not a use.* hook test) runs in the UI suite. The rule holds
    // with no such file: S12b removed the last one, and a new one in the wrong suite still fails here.
    const colocated = all.filter((file) => file.includes("/features/") && file.includes("/__tests__/") && !/\/use\.[^/]*$/.test(file));
    for (const file of colocated) expect(ui).toContain(file);
}, 30_000);
