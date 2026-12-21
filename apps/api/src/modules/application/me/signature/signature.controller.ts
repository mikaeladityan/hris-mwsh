import type { Context } from "hono";
import { sendSuccess } from "../../../../lib/api.response.js";
import { ValidationError } from "../../../../lib/errors.js";
import { logActivity } from "../../../../lib/activity-logger.js";
import { resolveUserId } from "../me.shared.js";
import { getAccountId } from "../me.controller.js";
import * as signatureService from "./signature.service.js";

export async function getSignatureHandler(c: Context) {
    const userId = await resolveUserId(getAccountId(c));
    const data = await signatureService.getSignature(userId);
    return sendSuccess(c, data, 200);
}

export async function uploadSignatureHandler(c: Context) {
    const accountId = getAccountId(c);
    const body = await c.req.parseBody();
    const file = body["file"];
    if (!(file instanceof File)) throw new ValidationError("File tanda tangan wajib diisi");
    const userId = await resolveUserId(accountId);
    const data = await signatureService.uploadSignature({ accountId, userId }, file);
    await logActivity(c, "UPDATE", "Uploaded signature");
    return sendSuccess(c, data, 201);
}

export async function deleteSignatureHandler(c: Context) {
    const userId = await resolveUserId(getAccountId(c));
    const data = await signatureService.deleteSignature(userId);
    await logActivity(c, "DELETE", "Deleted signature");
    return sendSuccess(c, data, 200);
}
