import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import * as meService from "./me.service";
import { meQueries } from "./me.queries";
import { errorAtom, notificationAtom } from "@/shared/store";
import { ApiClientError } from "@/lib/api-error";
import type {
    RequestMePasswordDTO as RequestChangePasswordDTO,
    RequestMeProfileDTO as RequestUpdateProfileDTO,
    ResponseMeProfileDTO,
    ResponsePhotoDTO,
} from "@hris/shared/me/me.schema";
import { ME_KEY } from "./me.queries";

export function useMe() {
    return useQuery(meQueries.profile());
}

export function useFormMe() {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const queryClient = useQueryClient();

    const updateProfile = useMutation<ResponseMeProfileDTO, ApiClientError, RequestUpdateProfileDTO>(
        {
            mutationFn: (body) => meService.updateProfile(body),
            onSuccess: () => {
                setNotif({ title: "Update Profil", message: "Berhasil memperbarui profil" });
                queryClient.invalidateQueries({ queryKey: [ME_KEY] });
            },
        },
    );

    const changePassword = useMutation<void, ApiClientError, RequestChangePasswordDTO>({
        mutationFn: (body) => meService.changePassword(body),
        onSuccess: () => {
            setNotif({ title: "Ganti Password", message: "Berhasil mengganti password" });
        },
    });

    const uploadPhoto = useMutation<ResponsePhotoDTO, ApiClientError, File>({
        mutationFn: (file) => meService.uploadPhoto(file),
        onSuccess: () => {
            setNotif({ title: "Upload Foto", message: "Berhasil mengunggah foto profil" });
            queryClient.invalidateQueries({ queryKey: [ME_KEY] });
        },
        onError: (err) => setErr({ message: err.message }),
    });

    const deletePhoto = useMutation<void, ApiClientError, void>({
        mutationFn: () => meService.deletePhoto(),
        onSuccess: () => {
            setNotif({ title: "Hapus Foto", message: "Berhasil menghapus foto profil" });
            queryClient.invalidateQueries({ queryKey: [ME_KEY] });
        },
        onError: (err) => setErr({ message: err.message }),
    });

    return { updateProfile, changePassword, uploadPhoto, deletePhoto };
}
