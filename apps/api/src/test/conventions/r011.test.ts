import { test, expect } from "bun:test";
import { ModuleKind, ModuleResolutionKind, Project } from "ts-morph";
import { r011 } from "../../../scripts/conventions/r011-transaction-client.js";

const PRISMA_STUB =
    "export namespace Prisma { export type TransactionClient = { item: { create(a: unknown): Promise<unknown> } }; }\n" +
    "export const prisma = { item: { create: async (a: unknown) => a }, $queryRaw: async (s: TemplateStringsArray) => s,\n" +
    "  $transaction: async <T>(fn: (tx: Prisma.TransactionClient) => Promise<T>) => fn(prisma) };\n";

const project = (files: Record<string, string>): Project => {
    const p = new Project({
        useInMemoryFileSystem: true,
        compilerOptions: { module: ModuleKind.NodeNext, moduleResolution: ModuleResolutionKind.NodeNext },
    });
    p.createSourceFile("/src/config/prisma.ts", PRISMA_STUB);
    for (const [path, code] of Object.entries(files)) p.createSourceFile(path, code);
    return p;
};

const SERVICE = "/src/modules/application/stock/stock.service.ts";
const HEADER = 'import { prisma, Prisma } from "../../../config/prisma.js";\n';

test("R011: passes when every helper in the callback receives the transaction client", () => {
    const p = project({
        [SERVICE]:
            HEADER +
            "const save = async (id: string, db: Prisma.TransactionClient = prisma) => db.item.create({ id });\n" +
            "const link = async (tx: Prisma.TransactionClient, id: string) => tx.item.create({ id });\n" +
            "export const run = () => prisma.$transaction(async (tx) => {\n" +
            "  await save('a', tx);\n" +
            "  await link(tx, 'b');\n" +
            "  await tx.item.create({ id: 'c' });\n" +
            "});\n" +
            "export const outside = () => save('d');\n",
    });
    expect(r011.check(p)).toEqual([]);
});

test("R011: flags a helper whose transaction client argument is omitted or is the global prisma", () => {
    const p = project({
        [SERVICE]:
            HEADER +
            "const save = async (id: string, db: Prisma.TransactionClient = prisma) => db.item.create({ id });\n" +
            "const link = async (tx: Prisma.TransactionClient, id: string) => tx.item.create({ id });\n" +
            "export const run = () => prisma.$transaction(async (tx) => {\n" +
            "  await save('a');\n" +
            "  await link(prisma, 'b');\n" +
            "  await save('c', undefined);\n" +
            "});\n",
    });
    const v = r011.check(p);
    expect(v.map((item) => item.line)).toEqual([5, 6, 7]);
    expect(v[0]!.rule).toBe("R011");
    expect(v[0]!.message).toContain("tx");
});

test("R011: flags the global prisma client used inside the callback", () => {
    const p = project({
        [SERVICE]:
            HEADER +
            "export const run = () => prisma.$transaction(async (db) => {\n" +
            "  await prisma.item.create({ id: 'a' });\n" +
            "  await prisma.$queryRaw`SELECT 1`;\n" +
            "  await db.item.create({ id: 'b' });\n" +
            "});\n",
    });
    expect(r011.check(p).map((item) => item.line)).toEqual([3, 4]);
});

test("R011: resolves a helper imported from another file", () => {
    const p = project({
        "/src/modules/application/stock/stock-ledger.service.ts":
            HEADER +
            "export const writeLedger = async (id: string, db: Prisma.TransactionClient = prisma) => db.item.create({ id });\n",
        [SERVICE]:
            HEADER +
            'import { writeLedger } from "./stock-ledger.service.js";\n' +
            "export const run = () => prisma.$transaction(async (tx) => {\n" +
            "  await writeLedger('a', tx);\n" +
            "  await writeLedger('b');\n" +
            "});\n",
    });
    expect(r011.check(p).map((item) => item.line)).toEqual([5]);
});

test("R011: follows a type alias of TransactionClient and a local alias of the global client", () => {
    const p = project({
        [SERVICE]:
            HEADER +
            "type Tx = Prisma.TransactionClient;\n" +
            "const save = async (id: string, db: Tx | undefined = prisma) => db?.item.create({ id });\n" +
            "const client = prisma;\n" +
            "export const run = () => prisma.$transaction(async (tx) => {\n" +
            "  await save('a');\n" +
            "  await client.item.create({ id: 'b' });\n" +
            "  await save('c', tx);\n" +
            "});\n",
    });
    expect(r011.check(p).map((item) => item.line)).toEqual([6, 7]);
});

test("R011: follows a TransactionClient type imported under another name", () => {
    const p = project({
        "/src/config/prisma-types.ts": "export type TransactionClient = { item: { create(a: unknown): Promise<unknown> } };\n",
        [SERVICE]:
            HEADER +
            'import type { TransactionClient as Db } from "../../../config/prisma-types.js";\n' +
            "const save = async (id: string, db?: Db) => db?.item.create({ id });\n" +
            "export const run = () => prisma.$transaction(async (tx) => {\n" +
            "  await save('a');\n" +
            "  await save('b', tx);\n" +
            "});\n",
    });
    expect(r011.check(p).map((item) => item.line)).toEqual([5]);
});

test("R011: ignores a TransactionClient type that is not Prisma's, and an unresolved one", () => {
    const p = project({
        "/src/lib/ledger-db.ts": "export type TransactionClient = { commit(): Promise<void> };\n",
        [SERVICE]:
            HEADER +
            'import type { TransactionClient } from "../../../lib/ledger-db.js";\n' +
            "const post = async (id: string, db?: TransactionClient) => db?.commit();\n" +
            "const sync = async (id: string, db?: Unknown.TransactionClient) => id;\n" +
            "export const run = () => prisma.$transaction(async (tx) => {\n" +
            "  await post('a');\n" +
            "  await sync('b');\n" +
            "});\n",
    });
    expect(r011.check(p)).toEqual([]);
});

test("R011: ignores a client whose name only starts with prisma", () => {
    const p = project({
        [SERVICE]:
            HEADER +
            "const prismaReplica = { item: { create: async (a: unknown) => a } };\n" +
            "export const run = () => prisma.$transaction(async (tx) => {\n" +
            "  await prismaReplica.item.create({ id: 'a' });\n" +
            "});\n",
    });
    expect(r011.check(p)).toEqual([]);
});

test("R011: ignores test files", () => {
    const p = project({
        "/src/test/stock/stock.test.ts":
            'import { prisma } from "../../config/prisma.js";\n' +
            "await prisma.$transaction(async (tx) => { await prisma.item.create({ id: 'a' }); });\n",
    });
    expect(r011.check(p)).toEqual([]);
});
