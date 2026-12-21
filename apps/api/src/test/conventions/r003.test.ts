import { test, expect } from "bun:test";
import { Project } from "ts-morph";
import { r003 } from "../../../scripts/conventions/r003-transaction.js";

const service = (code: string): Project => {
    const p = new Project({ useInMemoryFileSystem: true });
    p.createSourceFile("src/modules/application/order/order.service.ts", code);
    return p;
};

test("R003: passes for a single mutation", () => {
    const p = service(
        `export const create = async (data: any) => prisma.order.create({ data });`,
    );
    expect(r003.check(p)).toEqual([]);
});

test("R003: flags two unwrapped mutations", () => {
    const p = service(
        `export const create = async (data: any) => {
            await prisma.order.create({ data });
            await prisma.itemStockMovement.create({ data });
        };`,
    );
    const v = r003.check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.rule).toBe("R003");
});

test("R003: passes when two mutations are inside $transaction", () => {
    const p = service(
        `export const create = async (data: any) =>
            prisma.$transaction(async (tx: any) => {
                await tx.order.create({ data });
                await tx.itemStockMovement.create({ data });
            });`,
    );
    expect(r003.check(p)).toEqual([]);
});
