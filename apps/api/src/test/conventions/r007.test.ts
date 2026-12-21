import { test, expect } from "bun:test";
import { Project } from "ts-morph";
import { r007 } from "../../../scripts/conventions/r007-single-mutation-catch.js";

const service = (code: string): Project => {
    const p = new Project({ useInMemoryFileSystem: true });
    p.createSourceFile("src/modules/application/user/user.service.ts", code);
    return p;
};

test("R007: warns on update without try/catch", () => {
    const p = service(
        `export const update = async (id: number, data: any) =>
            prisma.user.update({ where: { id }, data });`,
    );
    const v = r007.check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.severity).toBe("warn");
});

test("R007: passes when update is wrapped in try/catch", () => {
    const p = service(
        `export const update = async (id: number, data: any) => {
            try {
                return await prisma.user.update({ where: { id }, data });
            } catch (e) {
                throw e;
            }
        };`,
    );
    expect(r007.check(p)).toEqual([]);
});

test("R007: skips mutations inside $transaction (callback form)", () => {
    const p = service(
        `export const update = async (id: number, data: any) =>
            prisma.$transaction(async (tx: any) => {
                return tx.user.update({ where: { id }, data });
            });`,
    );
    expect(r007.check(p)).toEqual([]);
});

test("R007: skips mutations inside $transaction (array form)", () => {
    const p = service(
        `export const update = async (id: number, data: any) =>
            prisma.$transaction([
                prisma.user.update({ where: { id }, data }),
            ]);`,
    );
    expect(r007.check(p)).toEqual([]);
});
