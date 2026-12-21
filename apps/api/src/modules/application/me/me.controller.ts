import type { Context } from "hono";
import { sendSuccess } from "../../../lib/api.response.js";
import { getValidated } from "../../../lib/validator.js";
import { ValidationError } from "../../../lib/errors.js";
import { logActivity } from "../../../lib/activity-logger.js";
import * as meService from "./me.service.js";
import type { RequestMeProfileDTO, RequestMePasswordDTO } from "./me.schema.js";

export function getAccountId(c: Context): string {
    return (c.get("user") as { id: string }).id;
}

export async function getProfileHandler(c: Context) {
    return sendSuccess(c, await meService.getProfile(getAccountId(c)), 200);
}

export async function updateProfileHandler(c: Context) {
    const body = getValidated<Partial<RequestMeProfileDTO>>(c, "json");
    const data = await meService.updateProfile(getAccountId(c), body);
    await logActivity(c, "UPDATE", "Updated profile");
    return sendSuccess(c, data, 200);
}

export async function uploadPhotoHandler(c: Context) {
    const body = await c.req.parseBody();
    const file = body["file"];
    if (!(file instanceof File)) throw new ValidationError("File required");
    const data = await meService.uploadPhoto(getAccountId(c), file);
    await logActivity(c, "UPDATE", "Updated profile photo");
    return sendSuccess(c, data, 200);
}

export async function deletePhotoHandler(c: Context) {
    const data = await meService.deletePhoto(getAccountId(c));
    await logActivity(c, "DELETE", "Deleted profile photo");
    return sendSuccess(c, data, 200);
}

export async function changePasswordHandler(c: Context) {
    const body = getValidated<RequestMePasswordDTO>(c, "json");
    const data = await meService.changePassword(getAccountId(c), body);
    await logActivity(c, "UPDATE", "Changed account password");
    return sendSuccess(c, data, 200);
}
