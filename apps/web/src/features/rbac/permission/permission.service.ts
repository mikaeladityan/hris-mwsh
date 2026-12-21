import { apiFetch } from "@/lib/api";
import type { ResponsePermissionItemDTO } from "@hris/shared/rbac/permission/permission.schema";

const BASE = "/rbac/permissions";

// Read-only catalog. Gate READ_ANY (division, position, role manage or account assign).
export const list = (): Promise<ResponsePermissionItemDTO[]> => apiFetch(BASE);
