import type { Context } from "hono";
import { sendSuccess } from "../../../../lib/api.response.js";
import { getValidated } from "../../../../lib/validator.js";
import { logActivity } from "../../../../lib/activity-logger.js";
import * as RoleService from "./role.service.js";
import type { RequestUser } from "../../../../types/index.js";
import type { ParamRoleDTO, QueryRoleDTO, RequestRoleDTO, RequestRolePermissionDTO } from "./role.schema.js";

export async function listRolesHandler(c: Context) {
    const query = getValidated<QueryRoleDTO>(c, "query");
    return sendSuccess(c, await RoleService.listRoles(query));
}

export async function getRoleHandler(c: Context) {
    const { id } = getValidated<ParamRoleDTO>(c, "param");
    return sendSuccess(c, await RoleService.getRole(id));
}

export async function createRoleHandler(c: Context) {
    const body = getValidated<RequestRoleDTO>(c, "json");
    const result = await RoleService.createRole(body);
    await logActivity(c, "CREATE", `Jabatan "${result.name}" dibuat (${result.slug})`);
    return sendSuccess(c, result, 201);
}

export async function updateRolePermissionsHandler(c: Context) {
    const { id } = getValidated<ParamRoleDTO>(c, "param");
    const { permissions } = getValidated<RequestRolePermissionDTO>(c, "json");
    const actor = c.get("user") as RequestUser;
    const result = await RoleService.updateRolePermissions(id, permissions, actor.id);
    await logActivity(c, "UPDATE", `Hak akses jabatan "${result.name}" diperbarui (${result.permissions.length} key)`);
    return sendSuccess(c, result);
}

export async function deleteRoleHandler(c: Context) {
    const { id } = getValidated<ParamRoleDTO>(c, "param");
    const deleted = await RoleService.deleteRole(id);
    await logActivity(c, "DELETE", `Jabatan "${deleted.name}" dihapus`);
    return sendSuccess(c, { message: "Jabatan berhasil dihapus" });
}
