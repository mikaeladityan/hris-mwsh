import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import * as meAddressService from "./address.service";
import { meAddressQueries } from "./address.queries";
import { errorAtom, notificationAtom } from "@/shared/store";
import { ApiClientError } from "@/lib/api-error";
import type { RequestAddressFormValues as RequestAddressDTO } from "@hris/shared/me/address/address.schema";
import type { ResponseAddressItemDTO } from "@/lib/contract-types";
import { ME_ADDRESS_KEY } from "./address.queries";

export function useMeAddress() {
    return useQuery(meAddressQueries.list());
}

export function useFormMeAddress() {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const queryClient = useQueryClient();

    const create = useMutation<ResponseAddressItemDTO, ApiClientError, RequestAddressDTO>({
        mutationFn: (body) => meAddressService.create(body),
        onSuccess: () => {
            setNotif({ title: "Tambah Alamat", message: "Berhasil menambahkan alamat baru" });
            queryClient.invalidateQueries({ queryKey: [ME_ADDRESS_KEY] });
        },
    });

    const update = useMutation<
        ResponseAddressItemDTO,
        ApiClientError,
        { id: string; body: Partial<RequestAddressDTO> }
    >({
        mutationFn: ({ id, body }) => meAddressService.update(id, body),
        onSuccess: () => {
            setNotif({ title: "Update Alamat", message: "Berhasil memperbarui alamat" });
            queryClient.invalidateQueries({ queryKey: [ME_ADDRESS_KEY] });
        },
    });

    const remove = useMutation<void, ApiClientError, string>({
        mutationFn: (id) => meAddressService.remove(id),
        onSuccess: () => {
            setNotif({ title: "Hapus Alamat", message: "Berhasil menghapus alamat" });
            queryClient.invalidateQueries({ queryKey: [ME_ADDRESS_KEY] });
        },
        onError: (err) => setErr({ message: err.message }),
    });

    const setDefault = useMutation<ResponseAddressItemDTO, ApiClientError, string>({
        mutationFn: (id) => meAddressService.setDefault(id),
        onSuccess: () => {
            setNotif({ title: "Alamat Utama", message: "Berhasil mengatur alamat utama" });
            queryClient.invalidateQueries({ queryKey: [ME_ADDRESS_KEY] });
        },
        onError: (err) => setErr({ message: err.message }),
    });

    return { create, update, remove, setDefault };
}
