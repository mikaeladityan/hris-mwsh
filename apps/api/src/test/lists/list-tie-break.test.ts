import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import prisma from "../../config/prisma.js";
import { TEST_SUPERADMIN_ID, TEST_STAFF_ID } from "../setup.js";
import { listDivisions } from "../../modules/application/rbac/division/division.service.js";
import * as userService from "../../modules/application/user/user.service.js";
import { listMasterUsers } from "../../modules/application/master/user/user.service.js";

// D10: a paged list orders rows with equal sort values by a unique key, so a row never appears on
// two pages and never drops between them. Each case inserts the later key first: without the
// tie-break, Postgres returns the rows in insert order.
const P = "ltb";
const SAME = new Date("2026-01-01T00:00:00.000Z");

async function cleanup(): Promise<void> {
    await prisma.division.deleteMany({ where: { slug: { startsWith: `${P}-` } } });
    await prisma.user.deleteMany({ where: { account: { email: { startsWith: `${P}-` } } } });
    await prisma.account.deleteMany({ where: { email: { startsWith: `${P}-` } } });
}

beforeEach(cleanup);
afterEach(cleanup);

describe("paged lists break ties by a unique key", () => {
    test("division list sorted by name", async () => {
        for (const key of ["z", "a"]) await prisma.division.create({ data: { slug: `${P}-${key}`, name: "LTB Tie Division" } });

        const page = await listDivisions({ search: "LTB Tie Division", page: 1, take: 20 }, { perms: [], is_system: true });

        expect(page.items.map((row) => row.slug)).toEqual([`${P}-a`, `${P}-z`]);
    });

    test("account list sorted by created_at", async () => {
        const { role_id } = await prisma.account.findUniqueOrThrow({ where: { id: TEST_STAFF_ID }, select: { role_id: true } });
        // The list sorts by created_at descending; a backward index scan returns ties newest first, so insert "a" first.
        for (const key of ["a", "z"]) {
            await prisma.account.create({ data: { email: `${P}-${key}@test.local`, password: "x", role_id, created_at: SAME } });
        }

        const page = await userService.list({ search: `${P}-`, page: 1, take: 20 }, TEST_SUPERADMIN_ID);

        expect(page.items.map((row) => row.email)).toEqual([`${P}-a@test.local`, `${P}-z@test.local`]);
    });

    test("master user list sorted by first name", async () => {
        const { role_id } = await prisma.account.findUniqueOrThrow({ where: { id: TEST_STAFF_ID }, select: { role_id: true } });
        for (const key of ["z", "a"]) {
            await prisma.account.create({
                data: { email: `${P}-${key}@test.local`, password: "x", role_id, status: "ACTIVE", user: { create: { first_name: "Ltbtie" } } },
            });
        }

        const page = await listMasterUsers({ search: `${P}-`, page: 1, take: 20 });

        expect(page.items.map((row) => row.email)).toEqual([`${P}-a@test.local`, `${P}-z@test.local`]);
    });

});
