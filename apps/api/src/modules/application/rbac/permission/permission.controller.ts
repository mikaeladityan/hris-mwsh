import type { Context } from "hono";
import { sendSuccess } from "../../../../lib/api.response.js";
import { listPermissionItems } from "./permission.service.js";

export async function listPermissionsHandler(c: Context) {
    return sendSuccess(c, await listPermissionItems());
}
