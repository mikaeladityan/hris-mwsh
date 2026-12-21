import { unwrapBff } from "@/lib/bff-result";
import type {
    RequestMePasswordDTO as RequestChangePasswordDTO,
    RequestMeProfileDTO as RequestUpdateProfileDTO,
    ResponseMeProfileDTO,
    ResponsePhotoDTO,
} from "@hris/shared/me/me.schema";
import { postFile } from "./file-upload";
import { meChangePasswordFn, mePhotoDeleteFn, meProfileFn, meUpdateProfileFn } from "./me.functions";

export const getProfile = async (): Promise<ResponseMeProfileDTO> =>
    unwrapBff(await meProfileFn({ data: {} })) as unknown as ResponseMeProfileDTO;

export const updateProfile = async (body: RequestUpdateProfileDTO): Promise<ResponseMeProfileDTO> =>
    unwrapBff(await meUpdateProfileFn({ data: { body: body as never } })) as unknown as ResponseMeProfileDTO;

export const changePassword = async (body: RequestChangePasswordDTO): Promise<void> => {
    unwrapBff(await meChangePasswordFn({ data: { body: body as never } }));
};

// The file goes to the server route of this app, which checks the session, the CSRF rule, and the limits (ADR 0033 §10).
export const uploadPhoto = async (file: File): Promise<ResponsePhotoDTO> =>
    (await postFile("/api/files/avatar", file)) as ResponsePhotoDTO;

export const deletePhoto = async (): Promise<void> => {
    unwrapBff(await mePhotoDeleteFn({ data: {} }));
};
