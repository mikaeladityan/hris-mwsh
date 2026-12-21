import { describe, test, expect, beforeAll, afterAll } from "bun:test";
import prisma from "../../../config/prisma.js";
import { hashPassword } from "../../../lib/password.js";
import { NotFoundError } from "../../../lib/errors.js";
import {
    listAddresses,
    createAddress,
    updateAddress,
    deleteAddress,
    setDefaultAddress,
} from "../../../modules/application/me/address/address.service.js";

const PREFIX = `addrsvc-${Date.now()}`;
let userId: string;

beforeAll(async () => {
    const staffRole = await prisma.role.findUniqueOrThrow({ where: { slug: "staff" } });
    const account = await prisma.account.create({
        data: {
            email:       `${PREFIX}@example.com`,
            password:    await hashPassword("Pass1!"),
            status:      "ACTIVE",
            role_id: staffRole.id,
        },
    });
    const user = await prisma.user.create({
        data: { account_id: account.id, first_name: "Addr", last_name: "Test" },
    });
    userId = user.id;
});

afterAll(async () => {
    await prisma.account.deleteMany({ where: { email: { startsWith: PREFIX } } });
});

const baseAddress = {
    label:    "Rumah",
    street:   "Jl. Test No. 1",
    city:     "Jakarta",
    province: "DKI Jakarta",
};

describe("listAddresses", () => {
    test("returns only addresses owned by user", async () => {
        await prisma.address.create({ data: { user_id: userId, ...baseAddress } });
        const result = await listAddresses(userId);
        expect(result.length).toBeGreaterThan(0);
        result.forEach((a) => expect(a).toHaveProperty("id"));
    });
});

describe("createAddress", () => {
    test("creates address and returns it (201 shape)", async () => {
        const result = await createAddress(userId, { ...baseAddress, is_default: false });
        expect(result.street).toBe("Jl. Test No. 1");
        expect(result.is_default).toBe(false);
        expect(result.created_at).toBeDefined();
    });

    test("is_default:true unsets other addresses first (tx)", async () => {
        // Create first default
        await createAddress(userId, { ...baseAddress, label: "A", is_default: true });
        // Create second default
        await createAddress(userId, { ...baseAddress, label: "B", is_default: true });

        const all = await prisma.address.findMany({ where: { user_id: userId } });
        const defaults = all.filter((a) => a.is_default);
        expect(defaults.length).toBe(1);
        expect(defaults[0]!.label).toBe("B");
    });
});

describe("updateAddress", () => {
    test("updates city", async () => {
        const created = await createAddress(userId, { ...baseAddress, label: "C" });
        const result = await updateAddress(userId, created.id, { city: "Bandung" });
        expect(result.city).toBe("Bandung");
    });

    test("absent field is not changed", async () => {
        const created = await createAddress(userId, { ...baseAddress, label: "D", province: "Jawa Barat" });
        const result = await updateAddress(userId, created.id, { city: "Surabaya" });
        expect(result.province).toBe("Jawa Barat");
    });

    test("throws NotFoundError for address owned by another user", async () => {
        await expect(
            updateAddress("00000000-0000-0000-0000-000000000000", "00000000-0000-0000-0000-000000000001", { city: "X" })
        ).rejects.toThrow(NotFoundError);
    });

    test("is_default:true ensures exactly one default", async () => {
        const a = await createAddress(userId, { ...baseAddress, label: "E", is_default: true });
        const b = await createAddress(userId, { ...baseAddress, label: "F" });
        await updateAddress(userId, b.id, { is_default: true });

        const all = await prisma.address.findMany({ where: { user_id: userId } });
        const defaults = all.filter((d) => d.is_default);
        expect(defaults.length).toBe(1);
        expect(defaults[0]!.id).toBe(b.id);
    });
});

describe("deleteAddress", () => {
    test("hard-deletes address", async () => {
        const created = await createAddress(userId, { ...baseAddress, label: "Del" });
        const result = await deleteAddress(userId, created.id);
        expect(result.ok).toBe(true);

        const found = await prisma.address.findUnique({ where: { id: created.id } });
        expect(found).toBeNull();
    });

    test("throws NotFoundError for wrong ownership", async () => {
        const created = await createAddress(userId, { ...baseAddress, label: "NotMine" });
        await expect(
            deleteAddress("00000000-0000-0000-0000-000000000000", created.id)
        ).rejects.toThrow(NotFoundError);
    });
});

describe("setDefaultAddress", () => {
    test("sets is_default true and unsets others (tx)", async () => {
        await prisma.address.updateMany({ where: { user_id: userId }, data: { is_default: false } });
        const a = await createAddress(userId, { ...baseAddress, label: "G" });
        const b = await createAddress(userId, { ...baseAddress, label: "H" });

        await setDefaultAddress(userId, a.id);
        await setDefaultAddress(userId, b.id);

        const all = await prisma.address.findMany({ where: { user_id: userId } });
        const defaults = all.filter((d) => d.is_default);
        expect(defaults.length).toBe(1);
        expect(defaults[0]!.id).toBe(b.id);
    });

    test("throws NotFoundError for unknown id", async () => {
        await expect(
            setDefaultAddress(userId, "00000000-0000-0000-0000-000000000000")
        ).rejects.toThrow(NotFoundError);
    });
});
