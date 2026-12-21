import { describe, expect, test } from "bun:test";
import { bunVersionError } from "../check-bun-version.ts";

describe("Bun runtime pin", () => {
    test("accepts the pinned version", () => {
        expect(bunVersionError("1.3.14", "bun@1.3.14")).toBeNull();
    });
    test("rejects older and newer runtimes with the exact install command", () => {
        for (const version of ["1.3.10", "1.4.0"]) {
            const error = bunVersionError(version, "bun@1.3.14");
            expect(error).toContain(`Bun ${version}`);
            expect(error).toContain("bun-v1.3.14");
        }
    });
    test("rejects an invalid package-manager pin", () => {
        expect(bunVersionError("1.3.14", "bun@latest")).toContain("packageManager");
    });
    test("every CI Bun setup reads the canonical package.json pin", async () => {
        const workflow = await Bun.file(new URL("../../.github/workflows/sop-gate.yml", import.meta.url)).text();
        const setups = [...workflow.matchAll(/uses: oven-sh\/setup-bun@[0-9a-f]{40} # v2\s+with:\s+([^\n]+)/g)];
        expect(setups).toHaveLength(8);
        for (const setup of setups) expect(setup[1]).toBe('bun-version-file: "package.json"');
    });
});
