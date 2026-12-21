import { apiFetch } from "@/lib/api";
import type {
    RequestMePasswordDTO as RequestChangePasswordDTO,
    RequestMeProfileDTO as RequestUpdateProfileDTO,
    ResponseMeProfileDTO,
    ResponsePhotoDTO,
} from "@hris/shared/me/me.schema";

export const getProfile = async (): Promise<ResponseMeProfileDTO> => {
    return apiFetch<ResponseMeProfileDTO>("/me");
};

export const updateProfile = async (
    body: RequestUpdateProfileDTO,
): Promise<ResponseMeProfileDTO> => {
    return apiFetch<ResponseMeProfileDTO>("/me", { method: "PATCH", json: body });
};

export const changePassword = async (body: RequestChangePasswordDTO): Promise<void> => {
    await apiFetch<void>("/me/password", { method: "PATCH", json: body });
};

export const uploadPhoto = async (file: File): Promise<ResponsePhotoDTO> => {
    const formData = new FormData();
    formData.append("file", file);
    return apiFetch<ResponsePhotoDTO>("/me/photo", { method: "POST", formData });
};

export const deletePhoto = async (): Promise<void> => {
    await apiFetch<void>("/me/photo", { method: "DELETE" });
};
