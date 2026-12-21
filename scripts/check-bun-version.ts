import { readFileSync } from "node:fs";

export function bunVersionError(actual: string, packageManager: string): string | null {
    const match = /^bun@(\d+\.\d+\.\d+)$/.exec(packageManager);
    if (!match) return "packageManager wajib mem-pin versi Bun exact (bun@x.y.z).";
    const expected = match[1];
    if (actual === expected) return null;
    return `Bun ${actual} tidak sesuai pin ${expected}. Pasang versi repo: curl -fsSL https://bun.sh/install | bash -s "bun-v${expected}"`;
}

if (import.meta.main) {
    const manifest: unknown = JSON.parse(readFileSync(new URL("../package.json", import.meta.url), "utf8"));
    const packageManager = typeof manifest === "object" && manifest !== null &&
        "packageManager" in manifest && typeof manifest.packageManager === "string"
        ? manifest.packageManager : "";
    const error = bunVersionError(Bun.version, packageManager);
    if (error) {
        console.error(error);
        process.exit(1);
    }
    console.log(`Bun ${Bun.version}: sesuai packageManager`);
}
