import { unwrapBff } from "@/lib/bff-result";
import { toUserQuery } from "@hris/shared/user/user.schema";
import type { AccountLinkIssued } from "@/lib/account-link";
import type {
    RequestAccountLinkIssueDTO,
    RequestUserCreateDTO,
    RequestUserProfileDTO,
    RequestUserRoleDTO,
    RequestUserStatusDTO,
    RequestUserUsernameDTO,
    ResponseOkDTO,
    ResponseRoleOptionDTO,
    ResponseUserDTO,
    ResponseUserListDTO,
} from "@/lib/contract-types";
import type { QueryUserDTO } from "./user.schema";
import {
    userAccessLinkIssueFn,
    userAccessLinkVoidFn,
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

/**
 * Make or replace the link of an account with no employee (AA-AC15). No idempotency key: a replay cannot return the same
 * secret. `replace_link_id` is the id of a state that the user confirmed, or absent.
 */
export const issueAccessLink = async (id: string, body: RequestAccountLinkIssueDTO = {}): Promise<AccountLinkIssued> =>
    unwrapBff(
        await userAccessLinkIssueFn({
            data: { params: { id }, ...(body.replace_link_id ? { body: { replace_link_id: body.replace_link_id } } : {}) },
        }),
    );

/** Void the live link. `linkId` is the id of the link that the administrator saw and confirmed. */
export const voidAccessLink = async (id: string, linkId: string): Promise<ResponseOkDTO> =>
    unwrapBff(await userAccessLinkVoidFn({ data: { params: { id }, query: { link_id: linkId } } }));

/** HR sets the username of a user without the change interval (BR59). */
export const setUsername = async (id: string, body: RequestUserUsernameDTO): Promise<{ success: true }> =>
    unwrapBff(await userSetUsernameFn({ data: { params: { id }, body } }));

export const hardDelete =async (id: string): Promise<{ message: string }> =>
    unwrapBff(await userHardDeleteFn({ data: { params: { id } } }));

/** Role choices for the user screens (`GET /users/role-options`). */
export const listRoleOptions = async (): Promise<ResponseRoleOptionDTO[]> =>
    unwrapBff(await userRoleOptionsFn({ data: {} }));
