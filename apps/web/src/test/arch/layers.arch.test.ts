import { test } from "vitest";
import { projectFiles } from "archunit";
import { expectNoViolations } from "./_helpers.js";

// FL1 — schema is the lowest layer within a feature: must not depend on
// service or queries files.
test("FL1: *.schema.ts must not depend on service/queries", async () => {
    for (const target of ["*.service.ts", "*.queries.ts"]) {
        await expectNoViolations(
            projectFiles()
                .inFolder("src/features/**")
                .withName("*.schema.ts")
                .shouldNot()
                .dependOnFiles()
                .withName(target),
        );
    }
});

// FL2 — service sits below queries.
test("FL2: *.service.ts must not depend on queries", async () => {
    await expectNoViolations(
        projectFiles()
            .inFolder("src/features/**")
            .withName("*.service.ts")
            .shouldNot()
            .dependOnFiles()
            .withName("*.queries.ts"),
    );
});

// FL3 — queries sits below hooks.
test("FL3: *.queries.ts must not depend on use.*.ts hooks", async () => {
    await expectNoViolations(
        projectFiles()
            .inFolder("src/features/**")
            .withName("*.queries.ts")
            .shouldNot()
            .dependOnFiles()
            .withName("use.*.ts"),
    );
});
