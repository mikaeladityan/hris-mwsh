import { test } from "bun:test";
import { projectFiles } from "archunit";
import { expectNoViolations } from "./_helpers.js";

// B1 — lib must stay business-agnostic: src/lib/** must not import src/modules/**.
test("B1: src/lib/** must not depend on src/modules/**", async () => {
    await expectNoViolations(
        projectFiles()
            .inFolder("src/lib/**")
            .shouldNot()
            .dependOnFiles()
            .inFolder("src/modules/**"),
    );
});

// C1 — feature modules must be acyclic.
test("C1: src/modules/** has no import cycles", async () => {
    await expectNoViolations(
        projectFiles().inFolder("src/modules/**").should().haveNoCycles(),
    );
});

// C2 — reusable libs must be acyclic.
test("C2: src/lib/** has no import cycles", async () => {
    await expectNoViolations(
        projectFiles().inFolder("src/lib/**").should().haveNoCycles(),
    );
});
