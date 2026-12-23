import { unwrapBff } from "@/lib/bff-result";
import type {
    RequestMePasswordDTO as RequestChangePasswordDTO,
    RequestMeProfileDTO as RequestUpdateProfileDTO,
    RequestMeUsernameDTO,
    ResponseMeProfileDTO,
    ResponsePhotoDTO,
} from "@/lib/contract-types";
import { postFile } from "./file-upload";
import { meChangePasswordFn, mePhotoDeleteFn, meProfileFn, meSetUsernameFn, meUpdateProfileFn } from "./me.functions";

export const getProfile = async (): Promise<ResponseMeProfileDTO> =>
    unwrapBff(await meProfileFn({ data: {} }));

export const updateProfile = async (body: RequestUpdateProfileDTO): Promise<ResponseMeProfileDTO> =>
    unwrapBff(await meUpdateProfileFn({ data: { body } }));

/** Set the own username (BR59). The reply is the profile with the new `username`. */
export const setUsername = async (body: RequestMeUsernameDTO): Promise<ResponseMeProfileDTO> =>
    unwrapBff(await meSetUsernameFn({ data: { body } }));

export const changePassword =async (body: RequestChangePasswordDTO): Promise<void> => {
    unwrapBff(await meChangePasswordFn({ data: { body } }));
};

// The file goes to the server route of this app, which checks the session, the CSRF rule, and the limits (ADR 0033 §10).
export const uploadPhoto = async (file: File): Promise<ResponsePhotoDTO> =>
    postFile("/api/files/avatar", file);

export const deletePhoto = async (): Promise<void> => {
    unwrapBff(await mePhotoDeleteFn({ data: {} }));
};
