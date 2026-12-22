import { test, expect } from "vitest";
import { readdirSync } from "node:fs";
import { join } from "node:path";

// FN1 — sub-module files use leaf-prefix naming: a single leaf segment
// before `.schema/.service/.queries.ts`, never a dotted compound that
// repeats an ancestor folder name (e.g. `user.profile.schema.ts` inside
// `features/user/profile/` — the exact anti-pattern frontend-dev-flow
// names). This deliberately does NOT require the leaf to equal its
// immediate parent directory name: legitimate exceptions exist —
// `features/roles/role.schema.ts` (plural folder, singular file,
// matching the backend module name per frontend-dev-flow's plural/singular
// rule) and auxiliary widget-specific files, such as a picker's own
// queries file (not a sub-module at all).
test("FN1: schema/service/queries files don't use a dotted-compound name repeating an ancestor folder", () => {
    const offenders: string[] = [];
    const root = join(process.cwd(), "src/features");

    const walk = (dir: string): void => {
        for (const entry of readdirSync(dir, { withFileTypes: true })) {
            const full = join(dir, entry.name);
            if (entry.isDirectory()) {
                if (entry.name !== "components" && entry.name !== "__tests__") walk(full);
                continue;
            }
            if (!entry.isFile()) continue;
            const m = entry.name.match(/^(.+)\.(schema|service|queries)\.ts$/);
            if (m && m[1]!.includes(".")) {
                offenders.push(full.replace(`${process.cwd()}/`, ""));
            }
        }
    };

    walk(root);
    expect(offenders).toEqual([]);
});
