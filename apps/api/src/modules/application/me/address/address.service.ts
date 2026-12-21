import prisma from "../../../../config/prisma.js";
import type { Address } from "@prisma/client";
import { NotFoundError } from "../../../../lib/errors.js";
import { isPrismaNotFoundError } from "../../../../lib/prisma-errors.js";
import type {
    RequestAddressDTO,
    ResponseAddressListDTO,
    ResponseAddressItemDTO,
} from "./address.schema.js";

export async function listAddresses(
    userId: string,
): Promise<ResponseAddressListDTO> {
    const addresses = await prisma.address.findMany({
        where: { user_id: userId },
        orderBy: { created_at: "asc" },
    });
    return addresses.map(toAddressDTO);
}

export async function createAddress(
    userId: string,
    input: RequestAddressDTO,
): Promise<ResponseAddressItemDTO> {
    const data = { user_id: userId, ...input };

    if (input.is_default) {
        const address = await prisma.$transaction(async (tx) => {
            await tx.address.updateMany({
                where: { user_id: userId, is_default: true },
                data: { is_default: false },
            });
            return tx.address.create({ data });
        });
        return toAddressDTO(address);
    }

    const address = await prisma.address.create({ data });
    return toAddressDTO(address);
}

export async function updateAddress(
    userId: string,
    id: string,
    data: Partial<RequestAddressDTO>,
): Promise<ResponseAddressItemDTO> {
    const existing = await prisma.address.findFirst({
        where: { id, user_id: userId },
    });
    if (!existing) throw new NotFoundError("Address not found");

    if (data.is_default === true) {
        const address = await prisma.$transaction(async (tx) => {
            await tx.address.updateMany({
                where: { user_id: userId, is_default: true },
                data: { is_default: false },
            });
            return tx.address.update({ where: { id }, data });
        });
        return toAddressDTO(address);
    }

    try {
        const address = await prisma.address.update({ where: { id }, data });
        return toAddressDTO(address);
    } catch (err) {
        if (isPrismaNotFoundError(err)) throw new NotFoundError("Address not found");
        throw err;
    }
}

export async function deleteAddress(
    userId: string,
    id: string,
): Promise<{ ok: true }> {
    const result = await prisma.address.deleteMany({
        where: { id, user_id: userId },
    });
    if (result.count === 0) throw new NotFoundError("Address not found");
    return { ok: true as const };
}

export async function setDefaultAddress(
    userId: string,
    id: string,
): Promise<ResponseAddressItemDTO> {
    try {
        const address = await prisma.$transaction(async (tx) => {
            const existing = await tx.address.findFirst({
                where: { id, user_id: userId },
            });
            if (!existing) throw new NotFoundError("Address not found");

            await tx.address.updateMany({
                where: { user_id: userId, is_default: true },
                data: { is_default: false },
            });
            return tx.address.update({ where: { id }, data: { is_default: true } });
        });
        return toAddressDTO(address);
    } catch (err) {
        if (err instanceof NotFoundError) throw err;
        if (isPrismaNotFoundError(err)) throw new NotFoundError("Address not found");
        throw err;
    }
}

// --- Private Helpers ---

function toAddressDTO(a: Address): ResponseAddressItemDTO {
    return {
        id: a.id,
        label: a.label,
        street: a.street,
        city: a.city,
        province: a.province,
        postal_code: a.postal_code,
        is_default: a.is_default,
        created_at: a.created_at.toISOString(),
        updated_at: a.updated_at.toISOString(),
    };
}
