import { test, expect } from "bun:test";
import { projectFiles } from "archunit";
import { expectNoViolations } from "./_helpers.js";

// L1 — schema is the lowest layer: it must not import service/controller/route.
test("L1: *.schema.ts must not depend on service/controller/route", async () => {
    for (const target of ["*.service.ts", "*.controller.ts", "*.route.ts"]) {
        await expectNoViolations(
            projectFiles()
                .withName("*.schema.ts")
                .shouldNot()
                .dependOnFiles()
                .withName(target),
        );
    }
});

// L2 — service sits below controller/route.
test("L2: *.service.ts must not depend on controller/route", async () => {
    for (const target of ["*.controller.ts", "*.route.ts"]) {
        await expectNoViolations(
            projectFiles()
                .withName("*.service.ts")
                .shouldNot()
                .dependOnFiles()
                .withName(target),
        );
    }
});

// L4 — a service never imports hono (A04): the controller reads the request and passes plain values or the request user.
test("L4: *.service.ts must not import hono", async () => {
    const offenders: string[] = [];

    for await (const path of new Bun.Glob("src/**/*.service.ts").scan(".")) {
        const source = await Bun.file(path).text();
        if (/from\s+["']hono(?:\/[^"']*)?["']/.test(source)) offenders.push(path);
    }

    expect(offenders).toEqual([]);
});

// L3 — controller sits below route.
test("L3: *.controller.ts must not depend on route", async () => {
    await expectNoViolations(
        projectFiles()
            .withName("*.controller.ts")
            .shouldNot()
            .dependOnFiles()
            .withName("*.route.ts"),
    );
});

// D1 — only service (and workers) touch the DB. Controller/route/schema must
// not import the local prisma module src/config/prisma.ts.
test("D1: controller/route/schema must not import config/prisma.ts", async () => {
    for (const layer of ["*.controller.ts", "*.route.ts", "*.schema.ts"]) {
        await expectNoViolations(
            projectFiles()
                .withName(layer)
                .shouldNot()
                .dependOnFiles()
                .inPath("**/config/prisma.ts"),
        );
    }
});

// D1 (forecast): internal modules must not import the Prisma singleton — they
// receive typed database dependencies instead.
test("D1 forecast: internal modules do not import the Prisma singleton", async () => {
    const offenders: string[] = [];
    const glob = new Bun.Glob(
        "src/modules/application/forecast/internal/**/*.ts",
    );

    for await (const path of glob.scan(".")) {
        const source = await Bun.file(path).text();
        if (/from\s+["'][^"']*config\/prisma(?:\.js|\.ts)?["']/.test(source)) {
            offenders.push(path);
        }
    }

    expect(offenders).toEqual([]);
});
