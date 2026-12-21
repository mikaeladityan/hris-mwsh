import { test, expect } from "vitest";
import { makeFa05 } from "../../../scripts/conventions/fa05-deep-relative-import.js";
import { project } from "./_fixture.js";

const FILE = "src/features/purchase/po/use.po.ts";

test("FA05: flags a ../../ import that leaves the feature folder", () => {
    const p = project({ [FILE]: `import { forecastRmKeys } from "../../forecast/rm/rm.queries";` });
    const v = makeFa05([]).check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.rule).toBe("FA05");
    expect(v[0]!.message).toContain("@/");
});

test("FA05: flags a ../../ import inside the own feature and export-from", () => {
    const p = project({
        [FILE]: `import { x } from "../../po/x";\nexport { y } from "../../../lib/y";`,
    });
    expect(makeFa05([]).check(p)).toHaveLength(2);
});

test("FA05: passes ./x, ../x, and the @/ alias", () => {
    const p = project({
        [FILE]: `import a from "./a";\nimport b from "../b";\nimport c from "@/features/forecast/rm/rm.queries";\nimport d from "zod";`,
    });
    expect(makeFa05([]).check(p)).toEqual([]);
});

test("FA05: ignores test files", () => {
    const p = project({ "src/test/a/b.test.ts": `import x from "../../fixtures";` });
    expect(makeFa05([]).check(p)).toEqual([]);
});

test("FA05: a baseline entry hides its violation; an unlisted violation fails", () => {
    const p = project({
        [FILE]: `import a from "../../a";\nimport b from "../../b";`,
    });
    const v = makeFa05([`${FILE}::../../a`]).check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("../../b");
});

test("FA05: a stale baseline entry fails", () => {
    const p = project({ [FILE]: `import a from "@/a";` });
    const v = makeFa05([`${FILE}::../../a`]).check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("Stale baseline entry");
});
