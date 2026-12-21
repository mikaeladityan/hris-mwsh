import { test, expect } from "bun:test";
import { projectFiles } from "archunit";
import { expectNoViolations } from "./_helpers.js";

// N1 — every file under src/modules/** uses an approved suffix. This catches
// typos (user.serivce.ts) and rogue layers (user.repository.ts) in one rule.
// Allowed: schema/service/controller/route/routes/shared/utils/worker/queue/upsert.
// queue  → BullMQ queue definition files inside import/queue/ sub-folders.
// upsert → bulk upsert helpers inside import/bulk/ sub-folders.
const ALLOWED_SUFFIX =
    /\.(schema|service|controller|route|routes|shared|utils|worker|queue|upsert|engine)\.ts$/;

// archunit scans the whole tree — slower than bun's 5s default when the full
// suite shares the process. Keep enough margin for slower CI runners.
test("N1: files in src/modules/** use an approved suffix", async () => {
    await expectNoViolations(
        projectFiles()
            .inFolder("src/modules/**")
            .should()
            .haveName(ALLOWED_SUFFIX),
    );
}, 120_000);

// N2 — API layer files only live under src/modules/**. The dependency graph
// also follows @hris/shared; its canonical wire schemas are outside API scope.
test("N2: canonical layer files reside only under src/modules/**", async () => {
    for (const suffix of [
        "*.service.ts",
        "*.controller.ts",
        "*.schema.ts",
        "*.route.ts",
    ]) {
        await expectNoViolations(
            projectFiles().inFolder("src/**").withName(suffix).should().beInFolder("src/modules/**"),
        );
    }
});

// N2b — no separate repository layer (repositories-rule: services double as the
// repository). Filesystem check covers both `*.repository.ts` files and any
// `repositories/` folder, which archunit naming alone cannot assert on folders.
test("N2b: no repository layer (no *.repository.ts, no repositories/ dir)", async () => {
    const offenders: string[] = [];
    const glob = new Bun.Glob("src/modules/**/*.ts");
    for await (const path of glob.scan(".")) {
        if (path.endsWith(".repository.ts") || path.includes("/repositories/")) {
            offenders.push(path);
        }
    }
    expect(offenders).toEqual([]);
});
