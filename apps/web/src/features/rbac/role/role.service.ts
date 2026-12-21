import { unwrapBff } from "@/lib/bff-result";
import {
    ResponseRoleListSchema,
    ResponseRoleSchema,
    type QueryRoleDTO,
    type RequestRoleDTO,
    type RequestRolePermissionDTO,
    type ResponseRoleDTO,
    type ResponseRoleListDTO,
} from "@hris/shared/rbac/role/role.schema";
import { parseRbacResponse } from "../rbac-response";
import { roleCreateFn, roleDetailFn, roleListFn, roleRemoveFn, roleUpdatePermissionsFn } from "./role.functions";

export const list = async (params: QueryRoleDTO = {}): Promise<ResponseRoleListDTO> =>
    parseRbacResponse(ResponseRoleListSchema, unwrapBff(await roleListFn({
        data: {
            query: {
                division_id: params.division_id,
                position_id: params.position_id,
                search: params.search,
                page: params.page,
                take: params.take,
            },
        },
    })));

// Detail carries `permissions` and `account_count`, never account names or emails (spec §7).
export const detail = async (id: string): Promise<ResponseRoleDTO> =>
    parseRbacResponse(ResponseRoleSchema, unwrapBff(await roleDetailFn({ data: { params: { id } } })));

export const create = async (body: RequestRoleDTO): Promise<ResponseRoleDTO> =>
    parseRbacResponse(ResponseRoleSchema, unwrapBff(await roleCreateFn({ data: { body } })));

// Replaces the full key set. BE rejects system Roles (422) and keys the actor does not hold (403).
export const updatePermissions = async (id: string, body: RequestRolePermissionDTO): Promise<ResponseRoleDTO> =>
    parseRbacResponse(ResponseRoleSchema, unwrapBff(await roleUpdatePermissionsFn({ data: { params: { id }, body } })));

export const remove = async (id: string): Promise<{ message: string }> =>
    unwrapBff(await roleRemoveFn({ data: { params: { id } } })) as { message: string };
