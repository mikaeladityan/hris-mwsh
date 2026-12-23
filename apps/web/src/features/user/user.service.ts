import { unwrapBff } from "@/lib/bff-result";
import { toUserQuery } from "@hris/shared/user/user.schema";
import type {
    RequestUserCreateDTO,
    RequestUserProfileDTO,
    RequestUserRoleDTO,
    RequestUserStatusDTO,
    RequestUserUsernameDTO,
    ResponseRoleOptionDTO,
    ResponseUserDTO,
    ResponseUserListDTO,
} from "@/lib/contract-types";
import type { QueryUserDTO } from "./user.schema";
import {
    userChangeRoleFn,
    userChangeStatusFn,
    userCreateFn,
    userDetailFn,
    userHardDeleteFn,
    userListFn,
    userResetPasswordFn,
    userRoleOptionsFn,
    userSetUsernameFn,
    userUpdateProfileFn,
} from "./user.functions";

export const list = async (params: QueryUserDTO = {}): Promise<ResponseUserListDTO> =>
    unwrapBff(await userListFn({ data: { query: toUserQuery(params) } }));

export const detail = async (id: string): Promise<ResponseUserDTO> =>
    unwrapBff(await userDetailFn({ data: { params: { id } } }));

export const create = async (body: RequestUserCreateDTO): Promise<ResponseUserDTO> =>
    unwrapBff(await userCreateFn({ data: { body } }));

export const updateProfile = async (id: string, body: RequestUserProfileDTO): Promise<ResponseUserDTO> =>
    unwrapBff(await userUpdateProfileFn({ data: { params: { id }, body } }));

export const changeRole = async (id: string, body: RequestUserRoleDTO): Promise<ResponseUserDTO> =>
    unwrapBff(await userChangeRoleFn({ data: { params: { id }, body } }));

export const changeStatus = async (id: string, body: RequestUserStatusDTO): Promise<ResponseUserDTO> =>
    unwrapBff(await userChangeStatusFn({ data: { params: { id }, body } }));

export const resetPassword = async (id: string, password: string): Promise<{ success: true }> =>
    unwrapBff(await userResetPasswordFn({ data: { params: { id }, body: { password } } }));

/** HR sets the username of a user without the change interval (BR59). */
export const setUsername = async (id: string, body: RequestUserUsernameDTO): Promise<{ success: true }> =>
    unwrapBff(await userSetUsernameFn({ data: { params: { id }, body } }));

export const hardDelete =async (id: string): Promise<{ message: string }> =>
    unwrapBff(await userHardDeleteFn({ data: { params: { id } } }));

/** Role choices for the user screens (`GET /users/role-options`). */
export const listRoleOptions = async (): Promise<ResponseRoleOptionDTO[]> =>
    unwrapBff(await userRoleOptionsFn({ data: {} }));
