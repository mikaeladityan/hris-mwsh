import { unwrapBff } from "@/lib/bff-result";
import type { ResponsePermissionItemDTO } from "@hris/shared/rbac/permission/permission.schema";
import { permissionListFn } from "./permission.functions";

// Read-only catalog. Gate READ_ANY (division, position, role manage or account assign).
export const list = async (): Promise<ResponsePermissionItemDTO[]> =>
    unwrapBff(await permissionListFn({ data: {} })) as ResponsePermissionItemDTO[];
