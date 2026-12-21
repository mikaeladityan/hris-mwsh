import type { Context } from "hono";
import { sendSuccess } from "../../../../lib/api.response.js";
import { getValidated } from "../../../../lib/validator.js";
import { logActivity } from "../../../../lib/activity-logger.js";
import * as AccountService from "./account.service.js";
import type { RequestUser } from "../../../../types/index.js";
import type { ParamRbacAccountDTO, QueryRbacAccountDTO, RequestRbacAccountRoleDTO } from "./account.schema.js";

export async function listAccountsHandler(c: Context) {
    const query = getValidated<QueryRbacAccountDTO>(c, "query");
    return sendSuccess(c, await AccountService.listAccounts(query));
}

export async function assignAccountRoleHandler(c: Context) {
    const { id } = getValidated<ParamRbacAccountDTO>(c, "param");
    const { role_id } = getValidated<RequestRbacAccountRoleDTO>(c, "json");
    const actor = c.get("user") as RequestUser;
    const result = await AccountService.assignRole(id, role_id, actor.id);
    await logActivity(c, "UPDATE", `Akun ${result.email} ditetapkan ke jabatan "${result.role.name}"`);
    return sendSuccess(c, result);
}
