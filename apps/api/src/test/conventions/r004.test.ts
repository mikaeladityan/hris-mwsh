import { test, expect } from "bun:test";
import { Project } from "ts-morph";
import { r004 } from "../../../scripts/conventions/r004-api-response.js";

const controller = (code: string): Project => {
    const p = new Project({ useInMemoryFileSystem: true });
    p.createSourceFile("src/modules/application/user/user.controller.ts", code);
    return p;
};

test("R004: passes when handler uses ApiResponse.sendSuccess", () => {
    const p = controller(
        `export const h = async (c: any) => ApiResponse.sendSuccess(c, {}, 200);`,
    );
    expect(r004.check(p)).toEqual([]);
});

test("R004: flags raw c.json(...)", () => {
    const p = controller(`export const h = async (c: any) => c.json({ ok: true });`);
    const v = r004.check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.rule).toBe("R004");
});
