import { test, expect } from "bun:test";
import { Project } from "ts-morph";
import { r006 } from "../../../scripts/conventions/r006-route-default-export.js";

const projectWith = (path: string, code: string): Project => {
    const p = new Project({ useInMemoryFileSystem: true });
    p.createSourceFile(path, code);
    return p;
};

test("R006: passes when route has a default export", () => {
    const p = projectWith(
        "src/modules/application/user/user.route.ts",
        `const userRoute = {};\nexport default userRoute;`,
    );
    expect(r006.check(p)).toEqual([]);
});

test("R006: flags route file without a default export", () => {
    const p = projectWith(
        "src/modules/application/user/user.route.ts",
        `export const userRoute = {};`,
    );
    const v = r006.check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.rule).toBe("R006");
});
