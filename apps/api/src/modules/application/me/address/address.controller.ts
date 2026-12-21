import type { Context } from "hono";
import { sendSuccess } from "../../../../lib/api.response.js";
import { getValidated } from "../../../../lib/validator.js";
import { logActivity } from "../../../../lib/activity-logger.js";
import { resolveUserId } from "../me.shared.js";
import { getAccountId } from "../me.controller.js";
import * as addressService from "./address.service.js";
import type { RequestAddressDTO } from "./address.schema.js";

async function getUserId(c: Context) {
    return resolveUserId(getAccountId(c));
}

export async function listAddressesHandler(c: Context) {
    const userId = await getUserId(c);
    const data = await addressService.listAddresses(userId);
    return sendSuccess(c, data, 200);
}

export async function createAddressHandler(c: Context) {
    const userId = await getUserId(c);
    const body = getValidated<RequestAddressDTO>(c, "json");
    const data = await addressService.createAddress(userId, body);
    await logActivity(c, "CREATE", "Added new address");
    return sendSuccess(c, data, 201);
}

export async function updateAddressHandler(c: Context) {
    const userId = await getUserId(c);
    const { id } = getValidated<{ id: string }>(c, "param");
    const body = getValidated<Partial<RequestAddressDTO>>(c, "json");
    const data = await addressService.updateAddress(userId, id, body);
    await logActivity(c, "UPDATE", "Updated address");
    return sendSuccess(c, data, 200);
}

export async function deleteAddressHandler(c: Context) {
    const userId = await getUserId(c);
    const { id } = getValidated<{ id: string }>(c, "param");
    const data = await addressService.deleteAddress(userId, id);
    await logActivity(c, "DELETE", "Deleted address");
    return sendSuccess(c, data, 200);
}

export async function setDefaultAddressHandler(c: Context) {
    const userId = await getUserId(c);
    const { id } = getValidated<{ id: string }>(c, "param");
    const data = await addressService.setDefaultAddress(userId, id);
    await logActivity(c, "UPDATE", "Set default address");
    return sendSuccess(c, data, 200);
}
