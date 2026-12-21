import { expect, test } from "bun:test";
import { checkPrismaClientCreation, scanPrismaClientFiles } from "./prisma-client.js";

// A06 (BR34): one PrismaClient for data and one advisoryLockPrisma, both created in src/config/prisma.ts.
// `new PrismaClient` appears in no other non-test file.
const CONFIG = "src/config/prisma.ts";
const readFixture = (name: string) => Bun.file(`src/test/arch/fixtures/prisma-client/${name}`).text();

test("A06: `new PrismaClient` outside src/config/prisma.ts fails and names the file (AC49)", async () => {
    const content = await readFixture("extra-client.fixture.ts");

    const result = checkPrismaClientCreation([{ path: "src/modules/application/item/extra-client.fixture.ts", content }]);

    expect(result.violations).toEqual([
        "[A06] new PrismaClient outside src/config/prisma.ts: src/modules/application/item/extra-client.fixture.ts",
    ]);
});

test("A06: a comment or a string that names `new PrismaClient` is not a call", async () => {
    const content = await readFixture("comment-only.fixture.ts");

    expect(checkPrismaClientCreation([{ path: "src/lib/note.ts", content }]).violations).toEqual([]);
});

test("A06: `new PrismaClient` inside a template interpolation fails (CA-F1)", async () => {
    const content = await readFixture("template-interpolation.fixture.ts");

    expect(checkPrismaClientCreation([{ path: "src/lib/hidden.ts", content }]).violations).toEqual([
        "[A06] new PrismaClient outside src/config/prisma.ts: src/lib/hidden.ts",
    ]);
});

test("A06: template text that names `new PrismaClient` is not a call", () => {
    const content = "const note = `use new PrismaClient only in config`;";

    expect(checkPrismaClientCreation([{ path: "src/lib/note.ts", content }]).violations).toEqual([]);
});

test("A06: test files are not checked", () => {
    const content = "const client = new PrismaClient({ adapter });";

    expect(checkPrismaClientCreation([{ path: "src/test/helpers/db.ts", content }, { path: "src/lib/x.test.ts", content }]).violations).toEqual([]);
});

test("A06: src/config/prisma.ts with a third client fails", () => {
    const content = "const a = new PrismaClient({});\nconst b = new PrismaClient({});\nconst c = new PrismaClient({});";

    expect(checkPrismaClientCreation([{ path: CONFIG, content }]).violations).toEqual([
        "[A06] src/config/prisma.ts creates 3 PrismaClient instances; the rule allows 2 (prisma and advisoryLockPrisma)",
    ]);
});

test("A06: the real source creates the two clients in src/config/prisma.ts only", async () => {
    const files = await scanPrismaClientFiles();

    expect(checkPrismaClientCreation(files).violations).toEqual([]);
    expect(files.some((file) => file.path === CONFIG)).toBe(true);
});

test("A06: the fixtures and the test tree are outside the real scan", async () => {
    const files = await scanPrismaClientFiles();

    expect(files.filter((file) => file.path.includes("/fixtures/") || file.path.startsWith("src/test/"))).toEqual([]);
});
