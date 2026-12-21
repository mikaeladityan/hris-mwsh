import { getAllPermissions } from "../../../../lib/permissions.js";
import { permissionPrerequisites } from "@hris/shared/rbac/permission-dependencies";
import { permissionLevel } from "@hris/shared/rbac/permission-levels";
import type { ResponsePermissionItemDTO } from "./permission.schema.js";

/** Every key that the Hak Akses editor can offer: the static registry keys, each with its level and prerequisites. */
export async function listPermissionItems(): Promise<ResponsePermissionItemDTO[]> {
    return getAllPermissions().map((item): ResponsePermissionItemDTO => ({
        ...item,
        level: permissionLevel(item.key),
        depends_on: [...permissionPrerequisites(item.key)],
    }));
}
