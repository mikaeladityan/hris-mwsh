import { unwrapBff } from "@/lib/bff-result";
import { ResponseRoleOptionSchema, type ResponseRoleOptionDTO } from "@hris/shared/rbac/role/role-options.schema";
import type { PaginatedResponse } from "@hris/shared";
import type {
    QueryUserDTO,
    ResponseUserDTO,
} from "./user.schema";
import { ResponseUserSchema } from "./user.schema";
import type { RequestUserDTO } from "./user.schema";
import { ResponseUserListItemSchema, type ResponseUserListItemDTO } from "@hris/shared/user/act-as-grant.schema";
import {
    userChangeRoleFn,
    userChangeStatusFn,
    userCreateFn,
    userDetailFn,
    userHardDeleteFn,
    userListFn,
    userResetPasswordFn,
    userRoleOptionsFn,
    userUpdateProfileFn,
} from "./user.functions";

type ResponseUserListDTO = PaginatedResponse<ResponseUserListItemDTO, QueryUserDTO>;

export const list = async (params: QueryUserDTO = {}): Promise<ResponseUserListDTO> => {
    const payload: unknown = unwrapBff(await userListFn({
        data: {
            query: {
                search: params.search,
                role_id: params.role_id,
                status: params.status,
                page: params.page as number | undefined,
                take: params.take as number | undefined,
            },
        },
    }));
    if (!payload || typeof payload !== "object" || !("items" in payload)) {
        throw new Error("Respons daftar user tidak valid");
    }
    const value = payload as Record<string, unknown>;
    return {
        ...(value as Omit<ResponseUserListDTO, "items">),
        items: Array.isArray(value.items) ? value.items.map((item) => ResponseUserListItemSchema.parse(item)) : [],
    };
};

export const detail = async (id: string): Promise<ResponseUserDTO> =>
    ResponseUserSchema.parse(unwrapBff(await userDetailFn({ data: { params: { id } } })));

export const create = async (body: Omit<RequestUserDTO, "status">): Promise<ResponseUserDTO> =>
    ResponseUserSchema.parse(unwrapBff(await userCreateFn({ data: { body: body as never } })));

export const updateProfile = async (
    id: string,
    body: Partial<Pick<RequestUserDTO, "first_name" | "last_name">>,
): Promise<ResponseUserDTO> =>
    ResponseUserSchema.parse(unwrapBff(await userUpdateProfileFn({ data: { params: { id }, body: body as never } })));

export const changeRole = async (
    id: string,
    body: Pick<RequestUserDTO, "role_id">,
): Promise<ResponseUserDTO> =>
    ResponseUserSchema.parse(unwrapBff(await userChangeRoleFn({ data: { params: { id }, body } })));

export const changeStatus = async (
    id: string,
    body: Pick<RequestUserDTO, "status">,
): Promise<ResponseUserDTO> =>
    ResponseUserSchema.parse(unwrapBff(await userChangeStatusFn({ data: { params: { id }, body: body as never } })));

export const resetPassword = async (id: string, password: string): Promise<{ success: true }> =>
    unwrapBff(await userResetPasswordFn({ data: { params: { id }, body: { password } } })) as { success: true };

export const hardDelete = async (id: string): Promise<{ message: string }> =>
    unwrapBff(await userHardDeleteFn({ data: { params: { id } } })) as { message: string };

/** Role choices for the user screens (`GET /users/role-options`). */
export const listRoleOptions = async (): Promise<ResponseRoleOptionDTO[]> => {
    const response: unknown = unwrapBff(await userRoleOptionsFn({ data: {} }));
    return ResponseRoleOptionSchema.array().parse(response);
};
