import { describe, expect, test } from "bun:test";
import prisma from "../config/prisma.js";
import { TEST_STAFF_ID, TEST_SUPERADMIN_ID, resetDatabase } from "./setup.js";

describe("resetDatabase", () => {
    test("removes notifications, activity logs, and refresh tokens, then seeds the fixed test accounts again", async () => {
        await prisma.notification.create({
            data: { slug: `reset-ntf-${crypto.randomUUID()}`, account_id: TEST_STAFF_ID, title: "Reset", message: "Reset" },
        });
        await prisma.loggingActivity.create({ data: { email: "staff@test.local", activity: "LOGIN", description: "reset" } });

        await expect(resetDatabase()).resolves.toBeUndefined();

        expect(await prisma.notification.count()).toBe(0);
        expect(await prisma.loggingActivity.count()).toBe(0);
        expect(await prisma.refreshToken.count()).toBe(0);
        const ids = (await prisma.account.findMany({ select: { id: true } })).map((row) => row.id).sort();
        expect(ids).toEqual([TEST_SUPERADMIN_ID, TEST_STAFF_ID].sort());
    });

    test("runs twice in a row", async () => {
        await resetDatabase();
        await expect(resetDatabase()).resolves.toBeUndefined();
    });
});
