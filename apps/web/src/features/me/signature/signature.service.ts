import { apiFetch } from "@/lib/api";
import { ResponseSignatureSchema } from "@hris/shared/me/signature/signature.schema";
import type { ResponseSignatureDTO } from "@hris/shared/me/signature/signature.schema";

const BASE = "/me/signature";

export const getSignature = (): Promise<ResponseSignatureDTO | null> =>
    apiFetch<unknown>(BASE).then((response) => ResponseSignatureSchema.nullable().parse(response));

export const uploadSignature = (file: File): Promise<ResponseSignatureDTO> => {
    const formData = new FormData();
    formData.append("file", file);
    return apiFetch<unknown>(BASE, { method: "POST", formData })
        .then((response) => ResponseSignatureSchema.parse(response));
};

export const deleteSignature = async (): Promise<void> => {
    await apiFetch<void>(BASE, { method: "DELETE" });
};
